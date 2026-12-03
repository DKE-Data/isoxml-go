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
// One difference: IO-Tool drops the Filename of a time log whose records
// it moves, so it names the entry ".bin", and fails on a second such time
// log. Export keeps the Filename.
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
	}
	for _, log := range logs {
		if skip < len(log.GetTime()) {
			if replace != nil {
				log = moveTimeLog(log, skip, replace)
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
func moveTimeLog(log *TimeLog, skip int, start *timestamppb.Timestamp) *TimeLog {
	first := log.GetTime()[skip].GetStart()
	moved := &TimeLog{Filename: log.GetFilename()}
	for _, t := range log.GetTime()[skip:] {
		c := proto.CloneOf(t)
		c.Start = addTimestamp(start, t.GetStart(), first)
		moved.Time = append(moved.Time, c)
	}
	return moved
}

// addTimestamp returns base + (t - from) in seconds and nanoseconds, as
// protobuf-java-util's Timestamps.add(base, Timestamps.between(from, t)).
func addTimestamp(base, t, from *timestamppb.Timestamp) *timestamppb.Timestamp {
	sec := base.GetSeconds() + t.GetSeconds() - from.GetSeconds()
	nanos := int64(base.GetNanos()) + int64(t.GetNanos()) - int64(from.GetNanos())
	sec += nanos / 1e9
	nanos %= 1e9
	if nanos < 0 {
		nanos += 1e9
		sec--
	}
	return &timestamppb.Timestamp{Seconds: sec, Nanos: int32(nanos)}
}
