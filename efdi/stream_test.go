package efdi_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
)

// assertStreamMatchesMemory converts a case through the streaming
// functions and checks that they write what the in-memory functions write:
// the same EFDI zip byte for byte, the same ISOXML files byte for byte,
// and the same error. runConvertCases compares the in-memory output with
// the goldens, so this holds the streaming output to them too.
func assertStreamMatchesMemory(t *testing.T, dir string, c *convertCase) {
	t.Helper()
	input := filepath.Join(dir, c.Input)
	var (
		mem             *efdi.TimeLogSet
		stream          *efdi.TimeLogStream
		memErr, strmErr error
		isoxmlInput     = c.Convert == "isoxml-to-efdi" || c.Convert == "export" && c.InputType == "isoxml"
		ctx             = t.Context()
		wantOut, gotOut bytes.Buffer
	)
	if isoxmlInput {
		loc, err := time.LoadLocation(c.TimeZone)
		require.NoError(t, err)
		mem, memErr = efdi.FromTaskDataSet(readTaskDataSet(t, input), loc)
		stream, strmErr = efdi.StreamTaskDataSet(ctx, readTaskDataSet(t, input), loc)
	} else {
		data, err := os.ReadFile(input)
		require.NoError(t, err)
		mem, memErr = efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)))
		stream, strmErr = efdi.StreamTimeLogSetZip(ctx, bytes.NewReader(data), int64(len(data)))
	}
	if assertSameError(t, memErr, strmErr) {
		return
	}
	if c.Convert == "efdi-to-isoxml" {
		memErr = mem.WriteISOXMLZip(&wantOut)
		strmErr = stream.WriteISOXMLZip(ctx, &gotOut)
		if !assertSameError(t, memErr, strmErr) {
			assert.Equal(t, zipFiles(t, wantOut.Bytes()), zipFiles(t, gotOut.Bytes()), "ISOXML files")
		}
		return
	}
	var opts efdi.ExportOptions
	if c.Convert == "export" {
		opts = exportOptions(t, c)
	}
	exported, memErr := mem.Export(opts)
	if memErr == nil {
		memErr = exported.WriteZip(&wantOut)
	}
	strmErr = stream.ExportZip(ctx, &gotOut, opts)
	if !assertSameError(t, memErr, strmErr) {
		assert.True(t, bytes.Equal(wantOut.Bytes(), gotOut.Bytes()), "the streamed EFDI zip differs")
	}
}

// assertSameError checks that the in-memory and the streaming function
// fail alike, and reports whether they failed.
func assertSameError(t *testing.T, memErr, streamErr error) bool {
	t.Helper()
	if memErr == nil {
		require.NoError(t, streamErr)
		return false
	}
	require.Error(t, streamErr, "the in-memory function fails with %v", memErr)
	assert.Equal(t, memErr.Error(), streamErr.Error())
	return true
}

func TestStreamTimeLogSetZip_SizeLimitBeforeInvalidData(t *testing.T) {
	// An invalid tag, then more bytes than the limit allows: the limit
	// counts first, as ReadTimeLogSetZip reads an entry before decoding it.
	entry := append([]byte{0x07}, make([]byte, 20000)...)
	data := zipOf(t, map[string][]byte{"TLG00001.bin": entry}, "TLG00001.bin")
	_, memErr := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)), efdi.WithMaxBytes(10000))
	require.ErrorIs(t, memErr, efdi.ErrSetTooLarge)
	_, err := efdi.StreamTimeLogSetZip(t.Context(), bytes.NewReader(data), int64(len(data)), efdi.WithMaxBytes(10000))
	assertSameError(t, memErr, err)
}

func TestExportZip_InvalidTimeBeforeDuplicateNames(t *testing.T) {
	// Two time logs with the same Filename, whose moved records leave the
	// Timestamp range: Export fails on the time before WriteZip finds the
	// names.
	start := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	log := func() *efdi.TimeLog {
		return &efdi.TimeLog{Filename: "TLG", Time: []*efdi.Time{
			{Start: timestamppb.New(start)}, {Start: timestamppb.New(start.Add(48 * time.Hour))},
		}}
	}
	set := &efdi.TimeLogSet{
		DeviceDescription: &efdi.ISO11783_TaskData{},
		TimeLogs:          []*efdi.TimeLogFile{{Name: "a.bin", TimeLog: log()}, {Name: "b.bin", TimeLog: log()}},
	}
	replace := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	opts := efdi.ExportOptions{ReplaceTime: &replace}
	_, memErr := set.Export(opts)
	require.ErrorIs(t, memErr, efdi.ErrInvalidTimeLog)
	assertSameError(t, memErr, set.Stream().ExportZip(t.Context(), io.Discard, opts))

	// Without the invalid time, the names fail.
	opts.ReplaceTime = &start
	require.ErrorIs(t, set.Stream().ExportZip(t.Context(), io.Discard, opts), efdi.ErrDuplicateTimeLog)
}
