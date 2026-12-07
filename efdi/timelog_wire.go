package efdi

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// timeLogTimeField is the field number of TimeLog.time, the records.
const timeLogTimeField protowire.Number = 4

// maxGroupDepth bounds the nesting of groups the wire reader follows, as
// protobuf-go bounds the recursion of its decoder.
const maxGroupDepth = 10000

var errWireFormat = errors.New("proto: cannot parse invalid wire-format data")

// timeLogWireReader reads an encoded TimeLog message field by field, so
// that its records can be read one at a time. Fields other than the records
// are skipped, or, with collect, kept raw for headFields. It only splits the
// input into fields; proto.Unmarshal checks their content.
type timeLogWireReader struct {
	r       *bufio.Reader
	collect bool
	// fields holds the raw fields other than the records, when collect.
	fields []byte
	value  bytes.Buffer
	// varint holds the bytes of the last varint read, as they were
	// encoded: unknown fields keep a varint that is longer than needed.
	varint []byte
}

func newTimeLogWireReader(r io.Reader, collect bool) *timeLogWireReader {
	return &timeLogWireReader{r: bufio.NewReader(r), collect: collect}
}

// next returns the encoding of the next record, valid until the next call,
// or io.EOF after the last field.
func (d *timeLogWireReader) next() ([]byte, error) {
	for {
		tag, err := d.readVarint()
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		if err != nil {
			return nil, wireError(err)
		}
		num, typ := protowire.DecodeTag(tag)
		isRecord := num == timeLogTimeField && typ == protowire.BytesType
		keep := isRecord || d.collect
		d.value.Reset()
		if keep && !isRecord {
			d.value.Write(d.varint)
		}
		if err := d.readValue(num, typ, keep, !isRecord, 0); err != nil {
			return nil, wireError(err)
		}
		if isRecord {
			return d.value.Bytes(), nil
		}
		if d.collect {
			d.fields = append(d.fields, d.value.Bytes()...)
		}
	}
}

// readVarint reads a varint as protowire.ConsumeVarint does. It returns
// io.EOF only when the input ends before its first byte.
func (d *timeLogWireReader) readVarint() (uint64, error) {
	var v uint64
	d.varint = d.varint[:0]
	for i := range binary.MaxVarintLen64 {
		c, err := d.r.ReadByte()
		if err != nil {
			if i > 0 && errors.Is(err, io.EOF) {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, err
		}
		if i == binary.MaxVarintLen64-1 && c > 1 {
			return 0, errWireFormat
		}
		d.varint = append(d.varint, c)
		v |= uint64(c&0x7f) << (7 * i) //nolint:mnd // seven bits per byte.
		if c < 0x80 {                  //nolint:mnd // the continuation bit.
			return v, nil
		}
	}
	return 0, errWireFormat
}

// readValue reads the value of a field and, with keep, appends it to
// d.value: with its length when withLength, and a group with its fields
// and end tag.
func (d *timeLogWireReader) readValue(num protowire.Number, typ protowire.Type, keep, withLength bool, depth int) error {
	switch typ {
	case protowire.VarintType:
		if _, err := d.readVarint(); err != nil {
			return err
		}
		if keep {
			d.value.Write(d.varint)
		}
		return nil
	case protowire.Fixed32Type:
		return d.read(4, keep) //nolint:mnd // a fixed32 has four bytes.
	case protowire.Fixed64Type:
		return d.read(8, keep) //nolint:mnd // a fixed64 has eight bytes.
	case protowire.BytesType:
		n, err := d.readVarint()
		if err != nil {
			return err
		}
		if n > math.MaxInt64 {
			return errWireFormat
		}
		if keep && withLength {
			d.value.Write(d.varint)
		}
		return d.read(int64(n), keep)
	case protowire.StartGroupType:
		return d.readGroup(num, keep, depth)
	default: // an end group without a start, or a reserved type
		return errWireFormat
	}
}

// readGroup reads the fields of a group and its end tag, as readValue
// reads a field.
func (d *timeLogWireReader) readGroup(num protowire.Number, keep bool, depth int) error {
	if depth >= maxGroupDepth {
		return errWireFormat
	}
	for {
		tag, err := d.readVarint()
		if err != nil {
			return err
		}
		if keep {
			d.value.Write(d.varint)
		}
		n, typ := protowire.DecodeTag(tag)
		if typ == protowire.EndGroupType {
			if n != num {
				return errWireFormat
			}
			return nil
		}
		if err := d.readValue(n, typ, keep, true, depth+1); err != nil {
			return err
		}
	}
}

// read reads the next n bytes and, with keep, appends them to d.value. It
// grows d.value only as bytes arrive, so a length beyond the input fails
// without allocating it.
func (d *timeLogWireReader) read(n int64, keep bool) error {
	if keep {
		_, err := io.CopyN(&d.value, d.r, n)
		return err
	}
	_, err := io.CopyN(io.Discard, d.r, n)
	return err
}

// headFields returns the fields other than the records, collected so far.
func (d *timeLogWireReader) headFields() (*TimeLog, error) {
	head := &TimeLog{}
	if err := proto.Unmarshal(d.fields, head); err != nil {
		return nil, err
	}
	return head, nil
}

// wireError reports the end of the input inside a field as invalid wire
// format, and passes other errors through.
func wireError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %w", errWireFormat, io.ErrUnexpectedEOF)
	}
	return err
}

// timeLogWriter writes a TimeLog message record by record. The bytes are
// those proto.Marshal gives for the whole message: the fields up to the
// records, the records, then the extensions and the unknown fields.
type timeLogWriter struct {
	w      *bufio.Writer
	suffix []byte
	buf    []byte
}

func newTimeLogWriter(w io.Writer, head *TimeLog) (*timeLogWriter, error) {
	prefix, err := proto.Marshal(&TimeLog{
		TimeLogType: head.GetTimeLogType(),
		Filename:    head.GetFilename(),
		Filelength:  head.GetFilelength(),
	})
	if err != nil {
		return nil, err
	}
	suffix, err := proto.Marshal(&TimeLog{Extension: head.GetExtension()})
	if err != nil {
		return nil, err
	}
	suffix = append(suffix, head.ProtoReflect().GetUnknown()...)
	e := &timeLogWriter{w: bufio.NewWriter(w), suffix: suffix}
	if _, err := e.w.Write(prefix); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *timeLogWriter) write(t *Time) error {
	size := proto.Size(t)
	b := protowire.AppendTag(e.buf[:0], timeLogTimeField, protowire.BytesType)
	b = protowire.AppendVarint(b, uint64(size)) //nolint:gosec // G115: a size is not negative.
	b, err := proto.MarshalOptions{UseCachedSize: true}.MarshalAppend(b, t)
	if err != nil {
		return err
	}
	e.buf = b
	_, err = e.w.Write(b)
	return err
}

func (e *timeLogWriter) close() error {
	if _, err := e.w.Write(e.suffix); err != nil {
		return err
	}
	return e.w.Flush()
}
