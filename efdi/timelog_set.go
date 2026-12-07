package efdi

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"google.golang.org/protobuf/proto"
)

var (
	// ErrSetTooLarge means that an EFDI zip holds more bytes than
	// WithMaxBytes allows.
	ErrSetTooLarge = errors.New("efdi: time log set exceeds the size limit")
	// ErrNoDeviceDescription means that a time log set has no device
	// description where the operation needs one.
	ErrNoDeviceDescription = errors.New("efdi: no device description")
	// ErrNoTimeLog means that a time log set has no time log where the
	// operation needs one.
	ErrNoTimeLog = errors.New("efdi: no time log")
	// ErrTimeLogNotFound means that ExportOptions.TimeLog names no time log
	// of the set.
	ErrTimeLogNotFound = errors.New("efdi: time log not found")
)

// DeviceDescriptionName is the zip entry name of the device description in
// an EFDI time log set.
const DeviceDescriptionName = "DeviceDescription.bin"

// TimeLogSet is an EFDI time log set as agrirouter and IO-Tool exchange it
// in a zip: a device description (DeviceDescription.bin, an
// ISO11783_TaskData message that holds the devices) and time logs (one
// TimeLog message per .bin entry).
type TimeLogSet struct {
	// DeviceDescription is nil when the set has none.
	DeviceDescription *ISO11783_TaskData
	// TimeLogs are in zip order.
	TimeLogs []*TimeLogFile
}

// TimeLogFile is a time log of a TimeLogSet with its zip entry name.
type TimeLogFile struct {
	// Name is the zip entry name, such as "TLG00001.bin".
	Name    string
	TimeLog *TimeLog
}

// ReadOption configures how a conversion reads its input: WithMaxBytes
// limits an EFDI zip, and Relaxed skips what cannot be converted.
type ReadOption func(*readConfig)

type readConfig struct {
	maxBytes int64
	relax    *relaxer
}

func newReadConfig(opts []ReadOption) readConfig {
	var cfg readConfig
	for _, o := range opts {
		o(&cfg)
	}
	return cfg
}

// WithMaxBytes limits the uncompressed bytes ReadTimeLogSetZip reads from
// all entries together; it fails with ErrSetTooLarge beyond. Set it for
// untrusted uploads. Zero or less means no limit, the default.
func WithMaxBytes(n int64) ReadOption {
	return func(c *readConfig) { c.maxBytes = n }
}

// ReadTimeLogSetZip reads an EFDI time log set from a zip, as IO-Tool's
// EfdiParser does: the entry whose base name is DeviceDescription.bin,
// ignoring case, is the device description; every other entry whose name
// ends in .bin is a time log, named by its full entry name. Other entries
// and directories are ignored. Two differences: an entry that is not a
// valid message fails the read, where EfdiParser leaves it out, and of two
// device descriptions the last counts. IO-Tool's export reads the same zip
// slightly differently (EfdiTimeLog): it finds the device description by a
// case-sensitive name ending in DeviceDescription.bin, and keeps the last
// of two time logs with the same name.
//
// With Relaxed, an entry that cannot be read or is not a valid message is
// left out with a warning; a zip whose time log entries are all left out
// fails with ErrNoReadableTimeLog.
func ReadTimeLogSetZip(r io.ReaderAt, size int64, opts ...ReadOption) (*TimeLogSet, error) {
	cfg := newReadConfig(opts)
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("efdi: reading zip: %w", err)
	}
	remaining := cfg.maxBytes
	set := &TimeLogSet{}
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
		err := set.readEntry(f, isDD, cfg.maxBytes > 0, &remaining)
		if err != nil && !errors.Is(err, ErrSetTooLarge) {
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

// readEntry reads an entry of the zip into the set: the device
// description or a time log.
func (s *TimeLogSet) readEntry(f *zip.File, isDD, limited bool, remaining *int64) error {
	data, err := readEntry(f, limited, remaining)
	if err != nil {
		return err
	}
	if isDD {
		dd := &ISO11783_TaskData{}
		if err := proto.Unmarshal(data, dd); err != nil {
			return fmt.Errorf("efdi: %s: %w", f.Name, err)
		}
		s.DeviceDescription = dd
		return nil
	}
	tl := &TimeLog{}
	if err := proto.Unmarshal(data, tl); err != nil {
		return fmt.Errorf("efdi: %s: %w", f.Name, err)
	}
	s.TimeLogs = append(s.TimeLogs, &TimeLogFile{Name: f.Name, TimeLog: tl})
	return nil
}

func readEntry(f *zip.File, limited bool, remaining *int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", f.Name, err)
	}
	defer rc.Close() // read-only; a close error after a complete read changes nothing.
	var src io.Reader = rc
	if limited {
		src = io.LimitReader(rc, *remaining+1)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", f.Name, err)
	}
	if limited {
		*remaining -= int64(len(data))
		if *remaining < 0 {
			return nil, fmt.Errorf("%w: %s", ErrSetTooLarge, f.Name)
		}
	}
	return data, nil
}

// WriteZip writes the set as a zip: DeviceDescription.bin first, when the
// set has a device description, then the time logs under their names. Two
// entries with the same name fail with ErrDuplicateTimeLog, as in Java.
func (s *TimeLogSet) WriteZip(w io.Writer) error {
	names := map[string]bool{}
	if s.DeviceDescription != nil {
		names[DeviceDescriptionName] = true
	}
	for _, f := range s.TimeLogs {
		if names[f.Name] {
			return fmt.Errorf("%w: %s", ErrDuplicateTimeLog, f.Name)
		}
		names[f.Name] = true
	}
	zw := zip.NewWriter(w)
	if s.DeviceDescription != nil {
		if err := writeEntry(zw, DeviceDescriptionName, s.DeviceDescription); err != nil {
			return err
		}
	}
	for _, f := range s.TimeLogs {
		if err := writeEntry(zw, f.Name, f.TimeLog); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("efdi: writing zip: %w", err)
	}
	return nil
}

func writeEntry(zw *zip.Writer, name string, m proto.Message) error {
	data, err := proto.Marshal(m)
	if err != nil {
		return fmt.Errorf("efdi: %s: %w", name, err)
	}
	ew, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("efdi: %s: %w", name, err)
	}
	if _, err := ew.Write(data); err != nil {
		return fmt.Errorf("efdi: %s: %w", name, err)
	}
	return nil
}
