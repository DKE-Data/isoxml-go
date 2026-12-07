package efdi

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"google.golang.org/protobuf/proto"
)

// RecordBatch is the number of records the streaming conversions read
// between two checks of their context: a cancelled conversion stops within
// one batch.
const RecordBatch = 1024

// TimeLogStream is an EFDI time log set whose records stay in their source,
// an EFDI zip or an ISOXML transfer set, and are read one at a time when
// they are written. Its methods hold the device description, the
// description of each time log and one record, so their memory does not
// grow with the time logs. They may read a time log more than once.
//
// StreamTaskDataSet and StreamTimeLogSetZip return one; TimeLogSet.Stream
// streams a set in memory. The methods give the output of the in-memory
// conversions: TimeLogSet.Export with WriteZip, and WriteISOXML. Unlike
// those, they write as they go: when one fails, it has written part of the
// output, which the caller must discard.
type TimeLogStream struct {
	// DeviceDescription is nil when the set has none.
	DeviceDescription *ISO11783_TaskData
	// TimeLogs are in the order of the set. A caller may reorder or drop
	// them before writing.
	TimeLogs []*TimeLogSource

	// relax, when set, makes the methods skip what they cannot write.
	relax *relaxer
}

// SetOptions applies opts to the methods of s that write it: Relaxed makes
// them skip what they cannot write, and WithMaxBytes has no effect. The
// functions that return a TimeLogStream apply their options already; this
// is for a stream made from NewTimeLogSource.
func (s *TimeLogStream) SetOptions(opts ...ReadOption) {
	s.relax = newReadConfig(opts).relax
}

// TimeLogSource is a time log of a TimeLogStream: its zip entry name, its
// fields other than the records, and a way to read its records. Its zero
// value cannot be read; NewTimeLogSource and the Stream functions make
// usable ones.
type TimeLogSource struct {
	// Name is the zip entry name, such as "TLG00001.bin".
	Name string
	// head holds the fields of the time log except its records.
	head *TimeLog
	n    int
	// owned means that each read returns new records, which the reader may
	// change.
	owned bool
	open  func() (recordReader, error)
}

// Filename returns the time log's Filename field, such as "TLG00001".
func (s *TimeLogSource) Filename() string {
	return s.head.GetFilename()
}

// Len returns the number of records.
func (s *TimeLogSource) Len() int {
	return s.n
}

// recordReader reads the records of a time log in order.
type recordReader interface {
	// next returns the next record, or io.EOF after the last.
	next() (*Time, error)
	close() error
}

// errStop ends eachRecord early without an error.
var errStop = errors.New("stop")

// eachRecord calls fn with each record of s in order, checking ctx before
// every RecordBatch records. fn may return errStop to end early.
func (s *TimeLogSource) eachRecord(ctx context.Context, fn func(*Time) error) error {
	r, err := s.open()
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		if i%RecordBatch == 0 {
			if err := ctx.Err(); err != nil {
				_ = r.close() // the context's error is the one to report.
				return err
			}
		}
		t, err := r.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			err = fn(t)
		}
		if err != nil {
			_ = r.close() // the first error is the one to report.
			if errors.Is(err, errStop) {
				return nil
			}
			return err
		}
	}
	return r.close()
}

// headOf returns a TimeLog with the fields of tl except its records. It
// shares the extensions.
func headOf(tl *TimeLog) *TimeLog {
	head := &TimeLog{
		TimeLogType: tl.GetTimeLogType(),
		Filename:    tl.GetFilename(),
		Filelength:  tl.GetFilelength(),
		Extension:   tl.GetExtension(),
	}
	if u := tl.ProtoReflect().GetUnknown(); len(u) > 0 {
		head.ProtoReflect().SetUnknown(u)
	}
	return head
}

// Stream returns the set as a TimeLogStream that reads the records from
// memory, to write it with the methods of TimeLogStream. Relaxed makes
// those methods skip what they cannot write.
func (s *TimeLogSet) Stream(opts ...ReadOption) *TimeLogStream {
	out := &TimeLogStream{DeviceDescription: s.DeviceDescription, relax: newReadConfig(opts).relax}
	for _, f := range s.TimeLogs {
		times := f.TimeLog.GetTime()
		out.TimeLogs = append(out.TimeLogs, &TimeLogSource{
			Name: f.Name,
			head: headOf(f.TimeLog),
			n:    len(times),
			open: func() (recordReader, error) { return &sliceRecords{times: times}, nil },
		})
	}
	return out
}

type sliceRecords struct {
	times []*Time
	i     int
}

func (r *sliceRecords) next() (*Time, error) {
	if r.i == len(r.times) {
		return nil, io.EOF
	}
	r.i++
	return r.times[r.i-1], nil
}

func (*sliceRecords) close() error { return nil }

// StreamTimeLogSetZip opens an EFDI time log set in a zip for streaming.
// It reads the entries as ReadTimeLogSetZip does and fails where it fails,
// but keeps only the device description and the fields of each time log
// other than its records: it reads each time log once to check it and to
// count its records, then again whenever it is written. WithMaxBytes limits
// the bytes of this first read. With Relaxed, it leaves out entries as
// ReadTimeLogSetZip does, and the stream's methods relax too.
func StreamTimeLogSetZip(ctx context.Context, r io.ReaderAt, size int64, opts ...ReadOption) (*TimeLogStream, error) {
	cfg := newReadConfig(opts)
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("efdi: reading zip: %w", err)
	}
	budget := &byteBudget{limited: cfg.maxBytes > 0, remaining: cfg.maxBytes}
	set := &TimeLogStream{relax: cfg.relax}
	entries := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := path.Base(f.Name)
		isDD := strings.EqualFold(base, DeviceDescriptionName)
		if !isDD && !strings.HasSuffix(base, ".bin") {
			continue
		}
		if !isDD {
			entries++
		}
		err := set.openEntry(ctx, f, isDD, budget)
		if err != nil && !errors.Is(err, ErrSetTooLarge) && ctx.Err() == nil {
			err = cfg.relax.skip(err, Warning{Kind: WarningSkippedEntry, File: f.Name})
		}
		if err != nil {
			return nil, err
		}
	}
	if cfg.relax.relaxed() && entries > 0 && len(set.TimeLogs) == 0 {
		return nil, cfg.relax.fail()
	}
	return set, nil
}

// openEntry reads the device description, or opens a time log, of the
// zip entry f.
func (s *TimeLogStream) openEntry(ctx context.Context, f *zip.File, isDD bool, budget *byteBudget) error {
	if !isDD {
		src, err := newTimeLogSource(ctx, f.Name, func() (io.ReadCloser, error) { return f.Open() }, budget)
		if err != nil {
			return err
		}
		s.TimeLogs = append(s.TimeLogs, src)
		return nil
	}
	data, err := readEntry(f, budget.limited, &budget.remaining)
	if err != nil {
		return err
	}
	dd := &ISO11783_TaskData{}
	if err := proto.Unmarshal(data, dd); err != nil {
		return fmt.Errorf("efdi: %s: %w", f.Name, err)
	}
	s.DeviceDescription = dd
	return nil
}

// NewTimeLogSource returns a time log for a TimeLogStream whose encoded
// TimeLog message open returns, for a caller that reads EFDI zips its own
// way. name is the zip entry name. It reads the message once to check it
// and to count its records, and calls open again whenever the time log is
// written.
func NewTimeLogSource(ctx context.Context, name string, open func() (io.ReadCloser, error)) (*TimeLogSource, error) {
	return newTimeLogSource(ctx, name, open, &byteBudget{})
}

func newTimeLogSource(ctx context.Context, name string, open func() (io.ReadCloser, error), budget *byteBudget) (*TimeLogSource, error) {
	src := &TimeLogSource{
		Name:  name,
		owned: true,
		open: func() (recordReader, error) {
			rc, err := open()
			if err != nil {
				return nil, fmt.Errorf("efdi: %s: %w", name, err)
			}
			return &wireRecords{name: name, rc: rc, d: newTimeLogWireReader(rc, false)}, nil
		},
	}
	rc, err := open()
	if err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", name, err)
	}
	defer rc.Close() // read-only; a close error after a complete read changes nothing.
	br := &budgetReader{r: rc, budget: budget, name: name}
	d := newTimeLogWireReader(br, true)
	var record Time
	for {
		if src.n%RecordBatch == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		b, err := d.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			proto.Reset(&record)
			err = proto.Unmarshal(b, &record)
		}
		if err != nil {
			return nil, entryError(name, br, err)
		}
		src.n++
	}
	if src.head, err = d.headFields(); err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", name, err)
	}
	return src, nil
}

// entryError returns the error of a time log entry that failed with err
// before its end, as ReadTimeLogSetZip, which reads a whole entry before it
// decodes it, reports it: a read error of the rest of the entry, the size
// limit, or else err.
func entryError(name string, br *budgetReader, err error) error {
	if errors.Is(err, ErrSetTooLarge) {
		return err
	}
	if _, rerr := io.Copy(io.Discard, br); rerr != nil {
		err = rerr
	}
	if errors.Is(err, ErrSetTooLarge) {
		return err
	}
	return fmt.Errorf("efdi: %s: %w", name, err)
}

// byteBudget is what remains of the bytes WithMaxBytes allows.
type byteBudget struct {
	limited   bool
	remaining int64
}

type budgetReader struct {
	r      io.Reader
	budget *byteBudget
	name   string
}

func (b *budgetReader) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if b.budget.limited {
		b.budget.remaining -= int64(n)
		if b.budget.remaining < 0 {
			return n, fmt.Errorf("%w: %s", ErrSetTooLarge, b.name)
		}
	}
	return n, err //nolint:wrapcheck // the reader's errors pass through.
}

// wireRecords reads the records of an encoded TimeLog message.
type wireRecords struct {
	name string
	rc   io.ReadCloser
	d    *timeLogWireReader
}

func (r *wireRecords) next() (*Time, error) {
	b, err := r.d.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("efdi: %s: %w", r.name, err)
	}
	t := &Time{}
	if err := proto.Unmarshal(b, t); err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", r.name, err)
	}
	return t, nil
}

func (r *wireRecords) close() error {
	return r.rc.Close()
}
