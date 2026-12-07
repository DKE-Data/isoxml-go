package efdi

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// wireTimeLogs are time logs whose streamed encoding must equal
// proto.Marshal: empty, with records only, and with every other field,
// extensions and unknown fields.
func wireTimeLogs() []*TimeLog {
	start := time.Date(2026, 5, 4, 10, 0, 0, 123456789, time.UTC)
	records := []*Time{
		{
			Start: timestamppb.New(start), Type: Time_D_EFFECTIVE,
			PositionStart: &Position{PositionNorth: 52.0005, PositionEast: 8.0005, PositionUp: -3},
			DataLogValue: []*DataLogValue{
				{ProcessDataDdi: 0x54, ProcessDataValue: 42000, DeviceElementIdRef: &UID{Number: 2, Uri: []string{"DET2"}}},
			},
		},
		{},
		{Start: timestamppb.New(start.Add(time.Second)), Duration: 1},
	}
	full := &TimeLog{
		Filename: "TLG00001", Filelength: 4096, TimeLogType: TimeLog_C_BINARY_TIMELOG, Time: records,
		Extension: []*anypb.Any{{TypeUrl: "type.googleapis.com/efdi.UID", Value: []byte{8, 1}}},
	}
	full.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 99, protowire.BytesType), []byte("x")))
	return []*TimeLog{{}, {Filename: "TLG00002"}, {Time: records}, full}
}

func TestTimeLogWriter_EncodesAsProtoMarshal(t *testing.T) {
	for _, tl := range wireTimeLogs() {
		want, err := proto.Marshal(tl)
		require.NoError(t, err)
		var buf bytes.Buffer
		w, err := newTimeLogWriter(&buf, headOf(tl))
		require.NoError(t, err)
		for _, r := range tl.GetTime() {
			require.NoError(t, w.write(r))
		}
		require.NoError(t, w.close())
		assert.True(t, bytes.Equal(want, buf.Bytes()), "%v: got %x, want %x", tl, buf.Bytes(), want)
	}
}

// decodeWire reads data with the wire reader as the streaming conversions
// do: the head fields and each record, unmarshalled.
func decodeWire(data []byte) (*TimeLog, error) {
	d := newTimeLogWireReader(bytes.NewReader(data), true)
	var records []*Time
	for {
		b, err := d.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		r := &Time{}
		if err := proto.Unmarshal(b, r); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	head, err := d.headFields()
	if err != nil {
		return nil, err
	}
	head.Time = records
	return head, nil
}

func TestTimeLogWireReader_DecodesAsProtoUnmarshal(t *testing.T) {
	for _, tl := range wireTimeLogs() {
		data, err := proto.Marshal(tl)
		require.NoError(t, err)
		got, err := decodeWire(data)
		require.NoError(t, err)
		assert.True(t, proto.Equal(tl, got), "%v", tl)
	}
}

// TestTimeLogWireReader_GroupDepth checks that the reader follows unknown
// groups exactly as deep as proto.Unmarshal does.
func TestTimeLogWireReader_GroupDepth(t *testing.T) {
	for _, depth := range []int{maxGroupDepth, maxGroupDepth + 1, maxGroupDepth + 2} {
		var data []byte
		for range depth {
			data = protowire.AppendTag(data, 7, protowire.StartGroupType)
		}
		for range depth {
			data = protowire.AppendTag(data, 7, protowire.EndGroupType)
		}
		wantErr := proto.Unmarshal(data, &TimeLog{})
		_, err := decodeWire(data)
		assert.Equal(t, wantErr == nil, err == nil, "depth %d: proto.Unmarshal fails with %v, the reader with %v", depth, wantErr, err)
	}
}

func FuzzTimeLogWireReader(f *testing.F) {
	for _, tl := range wireTimeLogs() {
		data, err := proto.Marshal(tl)
		require.NoError(f, err)
		f.Add(data)
		f.Add(data[:len(data)/2])
	}
	// The records first and the file name twice, the last of which counts.
	reordered := protowire.AppendBytes(protowire.AppendTag(nil, timeLogTimeField, protowire.BytesType), []byte{0x20, 4})
	for _, name := range []string{"a", "b"} {
		reordered = protowire.AppendString(protowire.AppendTag(reordered, 2, protowire.BytesType), name)
	}
	f.Add(reordered)
	group := protowire.AppendTag(nil, 7, protowire.StartGroupType)
	group = protowire.AppendVarint(protowire.AppendTag(group, 1, protowire.VarintType), 5)
	f.Add(protowire.AppendTag(group, 7, protowire.EndGroupType))
	f.Add(group)
	f.Add([]byte{0x22, 0x80})                                                       // a record whose length ends early
	f.Add([]byte{0x22, 2, 0xff, 0xff})                                              // a record that is no Time
	f.Add([]byte{0x20, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}) // a varint overflow
	f.Add([]byte{0x02, 0x00})                                                       // field number 0
	f.Add([]byte{0x24})                                                             // an end group alone
	f.Add([]byte{0x22, 0xff, 0xff, 0xff, 0xff, 0x0f})                               // a length beyond the input
	f.Fuzz(func(t *testing.T, data []byte) {
		want := &TimeLog{}
		wantErr := proto.Unmarshal(data, want)
		got, err := decodeWire(data)
		if wantErr != nil {
			require.Error(t, err, "proto.Unmarshal fails with %v", wantErr)
			return
		}
		require.NoError(t, err)
		require.True(t, proto.Equal(want, got))
	})
}
