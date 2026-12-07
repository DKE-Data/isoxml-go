package efdi

import (
	"archive/zip"
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ExportOptions are the parameters of IO-Tool's EFDI download
// (GET /files/efdi/{id}: timelog, skip and replaceTime).
type ExportOptions struct {
	// TimeLog selects one time log by its zip entry name (TimeLogFile.Name,
	// such as "TLG00001.bin"). Empty selects all, ordered by their
	// TimeLog.Filename.
	TimeLog string
	// Skip is the number of records to leave out at the start of each
	// exported time log. Negative counts as 0. A time log that has no more
	// records is exported without records.
	Skip int
	// ReplaceTime, when set, moves the records in time: the first exported
	// record starts at ReplaceTime and the others keep their distance to
	// it. Each following time log starts at the last start of the one
	// before.
	ReplaceTime *time.Time
}

// Export returns the set exported with opts, the parameters of IO-Tool's
// EFDI download.
//
// With neither TimeLog nor ReplaceTime set, the time logs keep their names
// and order, and without a Skip the set is returned unchanged. Otherwise
// the result holds the device description, which must exist, unchanged,
// and the selected time logs under the names <Filename>.bin. Moving the
// records changes only their starts.
//
// Moving records checks the times as protobuf-java-util does: a record
// without a start, a record start, ReplaceTime or a moved start outside
// the range of a google.protobuf.Timestamp, or a distance beyond ±10000
// years, fails with ErrInvalidTimeLog, naming the time log and the record.
//
// The result shares the records that it does not move with s.
// TimeLogStream.ExportZip writes the same zip without holding the records.
func (s *TimeLogSet) Export(opts ExportOptions) (*TimeLogSet, error) {
	if opts.ReplaceTime == nil && opts.TimeLog == "" && opts.Skip <= 0 {
		return s, nil
	}
	plan, err := s.Stream().exportPlan(opts)
	if err != nil {
		return nil, err
	}
	out := &TimeLogSet{DeviceDescription: plan.deviceDescription}
	var current *TimeLog
	err = plan.run(context.Background(), func(name string, head *TimeLog) error {
		current = headOf(head)
		out.TimeLogs = append(out.TimeLogs, &TimeLogFile{Name: name, TimeLog: current})
		return nil
	}, func(t *Time) error {
		current.Time = append(current.Time, t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ExportZip writes the zip that Export with opts and then WriteZip write,
// and fails where they fail, but reads the records one at a time. It
// checks ctx before every RecordBatch records. On an error, part of the
// zip may be written.
//
// A relaxed stream (see Relaxed) leaves out, with a warning, the second
// and later time logs with the same name, and the records that have no
// start or whose moved start is out of range when ReplaceTime moves them.
// When it leaves out every record it would move, it fails with
// ErrNoReadableTimeLog.
func (s *TimeLogStream) ExportZip(ctx context.Context, w io.Writer, opts ExportOptions) error {
	plan, err := s.exportPlan(opts)
	if err != nil {
		return err
	}
	if err := plan.dropDuplicateNames(); err != nil {
		return err
	}
	if err := plan.checkNames(ctx); err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	if err := plan.writeEntries(ctx, zw); err != nil {
		return err
	}
	if plan.skipped > 0 && plan.moved == 0 {
		return plan.relax.fail()
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("efdi: writing zip: %w", err)
	}
	return nil
}

// exportPlan is what an export writes: the device description, and the
// time logs with their names and the records to skip and move.
type exportPlan struct {
	deviceDescription *ISO11783_TaskData
	items             []exportItem
	// replace is where the first moved record starts; nil moves none.
	replace *timestamppb.Timestamp
	// relax, when set, skips what cannot be exported; skipped and moved
	// count the records it skipped and moved.
	relax          *relaxer
	skipped, moved int
}

type exportItem struct {
	src  *TimeLogSource
	name string
	head *TimeLog
	// skip is the number of records left out at the start.
	skip int
}

func (s *TimeLogStream) exportPlan(opts ExportOptions) (*exportPlan, error) {
	plan := &exportPlan{deviceDescription: s.DeviceDescription, relax: s.relax}
	skip := max(opts.Skip, 0)
	if opts.ReplaceTime == nil && opts.TimeLog == "" {
		for _, src := range s.TimeLogs {
			plan.items = append(plan.items, exportItem{src: src, name: src.Name, head: src.head, skip: skip})
		}
		return plan, nil
	}
	if s.DeviceDescription == nil {
		return nil, ErrNoDeviceDescription
	}
	var logs []*TimeLogSource
	if opts.TimeLog == "" {
		logs = slices.Clone(s.TimeLogs)
		if len(logs) == 0 {
			return nil, ErrNoTimeLog
		}
		slices.SortStableFunc(logs, func(a, b *TimeLogSource) int { return cmp.Compare(a.Filename(), b.Filename()) })
	} else {
		i := slices.IndexFunc(s.TimeLogs, func(src *TimeLogSource) bool { return src.Name == opts.TimeLog })
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrTimeLogNotFound, opts.TimeLog)
		}
		logs = append(logs, s.TimeLogs[i])
	}
	if opts.ReplaceTime != nil {
		plan.replace = timestamppb.New(*opts.ReplaceTime)
		if err := plan.replace.CheckValid(); err != nil {
			return nil, fmt.Errorf("%w: ReplaceTime: %w", ErrInvalidTimeLog, err)
		}
	}
	for _, src := range logs {
		plan.items = append(plan.items, exportItem{src: src, name: src.Filename() + ".bin", head: src.head, skip: skip})
	}
	return plan, nil
}

// checkNames fails with ErrDuplicateTimeLog where two entries of the zip
// would have the same name, as WriteZip does. Export, which moves the
// records before WriteZip checks the names, reports an invalid time first,
// so checkNames then moves them without writing.
func (p *exportPlan) checkNames(ctx context.Context) error {
	err := p.duplicateName()
	if err == nil || p.replace == nil {
		return err
	}
	if merr := p.run(ctx, func(string, *TimeLog) error { return nil }, func(*Time) error { return nil }); merr != nil {
		return merr
	}
	return err
}

// dropDuplicateNames leaves out, in relaxed mode, the items whose name an
// earlier item has, with a warning.
func (p *exportPlan) dropDuplicateNames() error {
	if !p.relax.relaxed() {
		return nil
	}
	names := map[string]bool{}
	if p.deviceDescription != nil {
		names[DeviceDescriptionName] = true
	}
	kept := p.items[:0]
	for _, it := range p.items {
		if names[it.name] {
			err := fmt.Errorf("%w: %s", ErrDuplicateTimeLog, it.name)
			if err := p.relax.skip(err, Warning{Kind: WarningSkippedTimeLog, File: it.name, TimeLog: it.src.Filename()}); err != nil {
				return err
			}
			continue
		}
		names[it.name] = true
		kept = append(kept, it)
	}
	p.items = kept
	return nil
}

func (p *exportPlan) duplicateName() error {
	names := map[string]bool{}
	if p.deviceDescription != nil {
		names[DeviceDescriptionName] = true
	}
	for _, it := range p.items {
		if names[it.name] {
			return fmt.Errorf("%w: %s", ErrDuplicateTimeLog, it.name)
		}
		names[it.name] = true
	}
	return nil
}

// run calls begin for each time log of the plan and then record with each
// of its records, moved where the plan moves them.
func (p *exportPlan) run(ctx context.Context, begin func(name string, head *TimeLog) error, record func(*Time) error) error {
	replace := p.replace
	for _, it := range p.items {
		if err := begin(it.name, it.head); err != nil {
			return err
		}
		if replace == nil {
			i := 0
			err := it.src.eachRecord(ctx, func(t *Time) error {
				i++
				if i <= it.skip {
					return nil
				}
				return record(t)
			})
			if err != nil {
				return err
			}
			continue
		}
		var err error
		if replace, err = p.move(ctx, &it, replace, record); err != nil {
			return err
		}
	}
	return nil
}

// move calls record with the records of the item after its skip, moved
// so that the first starts at start and the others keep their distance to
// it, and returns the start of the last, or
// start when it moves none. In relaxed mode, it skips a record that has
// no start or whose moved start is out of range.
func (p *exportPlan) move(ctx context.Context, it *exportItem, start *timestamppb.Timestamp, record func(*Time) error) (
	*timestamppb.Timestamp, error) {
	var (
		i           int
		first, last *timestamppb.Timestamp
	)
	err := it.src.eachRecord(ctx, func(t *Time) error {
		i++
		if i <= it.skip {
			return nil
		}
		at, err := moveRecord(t, start, first, it.src.Filename(), i)
		if err != nil {
			w := Warning{Kind: WarningSkippedRecord, File: it.name, TimeLog: it.src.Filename(), Record: i}
			if err := p.relax.skip(err, w); err != nil {
				return err
			}
			p.skipped++
			return nil
		}
		if first == nil {
			first = t.GetStart()
		}
		if !it.src.owned {
			t = proto.CloneOf(t)
		}
		t.Start = at
		last = at
		p.moved++
		return record(t)
	})
	if last == nil {
		last = start
	}
	return last, err
}

// moveRecord returns the start of t, the ith record of the time log name,
// moved by start - first, or by nothing when first is nil: t is the first
// record moved.
func moveRecord(t *Time, start, first *timestamppb.Timestamp, name string, i int) (*timestamppb.Timestamp, error) {
	if t.GetStart() == nil {
		return nil, fmt.Errorf("%w: %s: record %d has no start", ErrInvalidTimeLog, name, i)
	}
	if first == nil {
		first = t.GetStart()
	}
	at, err := addTimestamp(start, t.GetStart(), first)
	if err != nil {
		return nil, fmt.Errorf("%s: record %d: %w", name, i, err)
	}
	return at, nil
}

// nanosPerSecond carries nanoseconds into seconds.
const nanosPerSecond = 1e9

// maxDurationSeconds is the range of a google.protobuf.Duration.
const maxDurationSeconds = 315_576_000_000

// addTimestamp returns base + (t - from), as protobuf-java-util's
// Timestamps.add(base, Timestamps.between(from, t)), with its checks.
func addTimestamp(base, t, from *timestamppb.Timestamp) (*timestamppb.Timestamp, error) {
	for _, ts := range []*timestamppb.Timestamp{base, t, from} {
		if err := ts.CheckValid(); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidTimeLog, err)
		}
	}
	dSec, dNanos := normalize(t.GetSeconds()-from.GetSeconds(), int64(t.GetNanos())-int64(from.GetNanos()))
	if dSec < -maxDurationSeconds || dSec > maxDurationSeconds {
		return nil, fmt.Errorf("%w: time distance of %d s", ErrInvalidTimeLog, dSec)
	}
	sec, nanos := normalize(base.GetSeconds()+dSec, int64(base.GetNanos())+dNanos)
	at := &timestamppb.Timestamp{Seconds: sec, Nanos: int32(nanos)} //nolint:gosec // G115: normalized to [0, 1e9).
	if err := at.CheckValid(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTimeLog, err)
	}
	return at, nil
}

// normalize carries nanoseconds into seconds so that 0 <= nanos < 1e9.
func normalize(s, n int64) (sec, nanos int64) {
	sec, nanos = s+n/nanosPerSecond, n%nanosPerSecond
	if nanos < 0 {
		nanos += nanosPerSecond
		sec--
	}
	return sec, nanos
}

// writeEntries writes the device description and the time logs of the
// plan to zw.
func (p *exportPlan) writeEntries(ctx context.Context, zw *zip.Writer) error {
	if p.deviceDescription != nil {
		if err := writeEntry(zw, DeviceDescriptionName, p.deviceDescription); err != nil {
			return err
		}
	}
	var (
		entry *timeLogWriter
		name  string
	)
	finish := func() error {
		if entry == nil {
			return nil
		}
		if err := entry.close(); err != nil {
			return fmt.Errorf("efdi: %s: %w", name, err)
		}
		return nil
	}
	err := p.run(ctx, func(n string, head *TimeLog) error {
		if err := finish(); err != nil {
			return err
		}
		name = n
		ew, err := zw.Create(name)
		if err == nil {
			entry, err = newTimeLogWriter(ew, head)
		}
		if err != nil {
			return fmt.Errorf("efdi: %s: %w", name, err)
		}
		return nil
	}, func(t *Time) error {
		if err := entry.write(t); err != nil {
			return fmt.Errorf("efdi: %s: %w", name, err)
		}
		return nil
	})
	if err == nil {
		err = finish()
	}
	return err
}
