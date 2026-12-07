package efdi_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/efdi"
)

// assertStreamMatchesMemory converts a case through the streaming
// functions and checks that they write what the in-memory functions write:
// the same EFDI zip byte for byte, the same ISOXML files byte for byte,
// and the same error. runConvertCases compares the in-memory output with
// Java's, so this holds the streaming output to Java's too.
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
