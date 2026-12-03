package efdi

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ExportOptions are the parameters of IO-Tool's EFDI export
// (GET /files/efdi/{id}: timelog, skip and replaceTime).
type ExportOptions struct {
	// TimeLog selects one time log by its zip entry name (TimeLogFile.Name,
	// such as "TLG00001.bin"). Empty selects all, ordered by their
	// TimeLog.Filename.
	TimeLog string
	// Skip is the number of records to leave out. Negative counts as 0.
	// Like IO-Tool, Export drops single records only together with
	// ReplaceTime. Without it, Skip only drops the selected time logs that
	// it covers completely, in order, and a time log that it covers in part
	// is exported whole.
	Skip int
	// ReplaceTime, when set, moves the records in time: the first exported
	// record starts at ReplaceTime and the others keep their distance to
	// it. Each following time log starts at the last start of the one
	// before.
	ReplaceTime *time.Time
}

// Export returns the set as IO-Tool exports it with opts.
//
// With neither TimeLog nor ReplaceTime set, the set is returned unchanged,
// whatever Skip says. Otherwise the result holds the device description,
// which must exist, unchanged, and the selected time logs under the names
// <Filename>.bin. A time log whose records are moved keeps only its
// Filename and its records, and Skip is reduced by the number of records
// it exports rather than by the number it had, so a Skip larger than half
// of the time log carries over into the next one. Both follow IO-Tool.
//
// Moving records checks the times as protobuf-java-util does: a record
// start, ReplaceTime or a moved start outside the range of a
// google.protobuf.Timestamp, or a distance beyond ±10000 years, fails with
// ErrInvalidTimeLog.
func (s *TimeLogSet) Export(opts ExportOptions) (*TimeLogSet, error) {
	if opts.ReplaceTime == nil && opts.TimeLog == "" {
		return s, nil
	}
	if s.DeviceDescription == nil {
		return nil, ErrNoDeviceDescription
	}
	var logs []*TimeLog
	if opts.TimeLog == "" {
		for _, f := range s.TimeLogs {
			logs = append(logs, f.TimeLog)
		}
		if len(logs) == 0 {
			return nil, ErrNoTimeLog
		}
		slices.SortStableFunc(logs, func(a, b *TimeLog) int { return cmp.Compare(a.GetFilename(), b.GetFilename()) })
	} else {
		i := slices.IndexFunc(s.TimeLogs, func(f *TimeLogFile) bool { return f.Name == opts.TimeLog })
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrTimeLogNotFound, opts.TimeLog)
		}
		logs = append(logs, s.TimeLogs[i].TimeLog)
	}

	out := &TimeLogSet{DeviceDescription: s.DeviceDescription}
	skip := max(opts.Skip, 0)
	var replace *timestamppb.Timestamp
	if opts.ReplaceTime != nil {
		replace = timestamppb.New(*opts.ReplaceTime)
		if err := replace.CheckValid(); err != nil {
			return nil, fmt.Errorf("%w: ReplaceTime: %w", ErrInvalidTimeLog, err)
		}
	}
	for _, log := range logs {
		if skip < len(log.GetTime()) {
			if replace != nil {
				var err error
				if log, err = moveTimeLog(log, skip, replace); err != nil {
					return nil, err
				}
				replace = log.GetTime()[len(log.GetTime())-1].GetStart()
			}
			out.TimeLogs = append(out.TimeLogs, &TimeLogFile{Name: log.GetFilename() + ".bin", TimeLog: log})
		}
		skip = max(skip-len(log.GetTime()), 0)
	}
	return out, nil
}

// moveTimeLog returns the records of log from index skip on, moved so that
// the first starts at start, as IO-Tool's SimulatorUtils.replaceTime does.
func moveTimeLog(log *TimeLog, skip int, start *timestamppb.Timestamp) (*TimeLog, error) {
	first := startOf(log.GetTime()[skip])
	moved := &TimeLog{Filename: log.GetFilename()}
	for _, t := range log.GetTime()[skip:] {
		at, err := addTimestamp(start, startOf(t), first)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", log.GetFilename(), err)
		}
		c := proto.CloneOf(t)
		c.Start = at
		moved.Time = append(moved.Time, c)
	}
	return moved, nil
}

// startOf returns the start of t, the zero Timestamp when it has none, as
// protobuf-java's getStart does.
func startOf(t *Time) *timestamppb.Timestamp {
	if s := t.GetStart(); s != nil {
		return s
	}
	return &timestamppb.Timestamp{}
}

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
