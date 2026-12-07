package efdi

import (
	"bufio"
	"fmt"
	"io"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// layoutDecoder reads the records of a binary time log by its layout
// alone. isoxml.TimeLogDecoder, like IO-Tool's Java decoder, takes a record
// whose time is more than three days after the previous record's, or more
// than an hour before it on the same day, for damage and skips bytes until
// a later record fits; a valid time log can do both (a task paused over a
// weekend, a clock set back). layoutDecoder starts a new TimeLogDecoder for
// each record, which compares no times, on one bufio.Reader that
// NewTimeLogDecoder keeps as it is and that holds the position in the file.
type layoutDecoder struct {
	header *isoxml.TimeLogHeader
	r      *bufio.Reader
	closer io.Closer
	offset int64
	// ended is set after a truncated record: the file ends inside it.
	ended bool
}

// openLayoutDecoder opens the binary file of a time log of the set.
func openLayoutDecoder(set *isoxml.TaskDataSet, ref *isoxml.BinaryFileReference) (*layoutDecoder, error) {
	dec, err := set.OpenTimeLog(ref)
	if err != nil {
		return nil, err
	}
	header := dec.Header()
	if err := dec.Close(); err != nil {
		return nil, err
	}
	f, err := set.Open(ref.BinaryPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", isoxml.ErrReadingFile, err)
	}
	return &layoutDecoder{header: header, r: bufio.NewReader(f), closer: f}, nil
}

// Header returns the header the records are read with.
func (d *layoutDecoder) Header() *isoxml.TimeLogHeader {
	return d.header
}

// Next returns the next record with its offset in the file, or io.EOF
// after the last one.
// A truncated record is the last.
func (d *layoutDecoder) Next() (*isoxml.TimeLogRecord, error) {
	if d.ended {
		return nil, io.EOF
	}
	rec, err := isoxml.NewTimeLogDecoder(d.header, d.r).Next()
	if err != nil {
		return nil, err //nolint:wrapcheck // io.EOF and the decoder's errors pass through.
	}
	d.ended = rec.Issue == isoxml.TimeLogIssueTruncated
	rec.Offset = d.offset
	d.offset += recordSize(d.header.Logged, len(rec.Values))
	return rec, nil
}

// Close closes the binary file.
func (d *layoutDecoder) Close() error {
	return d.closer.Close()
}

// positionFieldSizes are the sizes in bytes of the binary position fields.
var positionFieldSizes = map[isoxml.PositionField]int64{
	isoxml.PositionFieldNorth:      4,
	isoxml.PositionFieldEast:       4,
	isoxml.PositionFieldUp:         4,
	isoxml.PositionFieldStatus:     1,
	isoxml.PositionFieldPDOP:       2,
	isoxml.PositionFieldHDOP:       2,
	isoxml.PositionFieldSatellites: 1,
	isoxml.PositionFieldGPSUTCTime: 4,
	isoxml.PositionFieldGPSUTCDate: 2,
}

// Sizes of the other parts of a record: the time, the value count and a
// value with its index.
const (
	recordTimeSize  = 6
	valueCountSize  = 1
	recordValueSize = 5
)

// recordSize is the size of a whole record with the given logged position
// fields and number of values.
func recordSize(logged isoxml.PositionField, values int) int64 {
	n := int64(recordTimeSize + valueCountSize + values*recordValueSize)
	for f, size := range positionFieldSizes {
		if logged.Has(f) {
			n += size
		}
	}
	return n
}
