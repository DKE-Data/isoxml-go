package efdi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

// readAhead is what the readers of a conversion may have read ahead of the
// record they decode: the buffer of a bufio.Reader, once for the time log
// and once more for the read that crosses a threshold.
const readAhead = 2 * 4096

// readCounter counts the bytes a conversion reads and cancels its context
// once they reach threshold.
type readCounter struct {
	threshold int64
	cancel    context.CancelFunc
	total     int64
	// atCancel is the count when the context was cancelled.
	atCancel int64
}

func (c *readCounter) add(n int) {
	c.total += int64(n)
	if c.cancel != nil && c.atCancel == 0 && c.total >= c.threshold {
		c.atCancel = c.total
		c.cancel()
	}
}

// countingFS counts the bytes read from binary files.
type countingFS struct {
	fs.FS
	c *readCounter
}

func (f countingFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil || !strings.EqualFold(path.Ext(name), ".bin") {
		return file, err
	}
	return countingFile{File: file, c: f.c}, nil
}

type countingFile struct {
	fs.File
	c *readCounter
}

func (f countingFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	f.c.add(n)
	return n, err //nolint:wrapcheck // passes the file's errors through.
}

type countingReaderAt struct {
	r *bytes.Reader
	c *readCounter
}

func (r countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.r.ReadAt(p, off)
	r.c.add(n)
	return n, err //nolint:wrapcheck // passes the reader's errors through.
}

const cancelRecords = 20 * efdi.RecordBatch

// writeCancelSet writes a set with one time log of cancelRecords records
// to a directory and returns the size of its binary file.
func writeCancelSet(t *testing.T, dir string) int64 {
	t.Helper()
	w, err := isoxml.NewDirSetWriter(dir)
	require.NoError(t, err)
	writeLargeSet(t, w, 1, cancelRecords, largeHeader(t, 2))
	require.NoError(t, w.Close())
	info, err := os.Stat(filepath.Join(dir, "TLG00001.BIN"))
	require.NoError(t, err)
	return info.Size()
}

func TestStreamTaskDataSet_StopsWithinOneBatchOfCancel(t *testing.T) {
	dir := t.TempDir()
	size := writeCancelSet(t, dir)
	recordSize := size / cancelRecords
	for _, tc := range []struct {
		name      string
		threshold int64
	}{
		{"while checking", size / 3},
		{"while writing", size + size/3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c := &readCounter{threshold: tc.threshold, cancel: cancel}
			set, err := isoxml.ReadTaskDataSet(countingFS{FS: os.DirFS(dir), c: c})
			require.NoError(t, err)
			stream, err := efdi.StreamTaskDataSet(ctx, set, time.UTC)
			if err == nil {
				err = stream.ExportZip(ctx, io.Discard, efdi.ExportOptions{})
			}
			require.ErrorIs(t, err, context.Canceled)
			require.NotZero(t, c.atCancel)
			assert.LessOrEqual(t, c.total-c.atCancel, efdi.RecordBatch*recordSize+readAhead,
				"bytes read after the cancel")
		})
	}
}

// storedEFDIZip converts a set to an EFDI zip whose entries are stored
// uncompressed, so that bytes read count records. It returns the zip and
// the size of the time log entry.
func storedEFDIZip(t *testing.T, dir string) (data []byte, entrySize int64) {
	t.Helper()
	set, err := isoxml.ReadTaskDataSetDir(dir)
	require.NoError(t, err)
	stream, err := efdi.StreamTaskDataSet(t.Context(), set, time.UTC)
	require.NoError(t, err)
	var deflated bytes.Buffer
	require.NoError(t, stream.ExportZip(t.Context(), &deflated, efdi.ExportOptions{}))
	zr, err := zip.NewReader(bytes.NewReader(deflated.Bytes()), int64(deflated.Len()))
	require.NoError(t, err)
	var stored bytes.Buffer
	zw := zip.NewWriter(&stored)
	for _, f := range zr.File {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Store})
		require.NoError(t, err)
		rc, err := f.Open()
		require.NoError(t, err)
		n, err := io.Copy(w, rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		if f.Name != efdi.DeviceDescriptionName {
			entrySize = n
		}
	}
	require.NoError(t, zw.Close())
	return stored.Bytes(), entrySize
}

func TestStreamTimeLogSetZip_StopsWithinOneBatchOfCancel(t *testing.T) {
	dir := t.TempDir()
	writeCancelSet(t, dir)
	data, entrySize := storedEFDIZip(t, dir)
	// The records are of about the same size.
	recordSize := entrySize/cancelRecords + 2

	// Without a cancel: what opening the zip reads.
	c := &readCounter{}
	_, err := efdi.StreamTimeLogSetZip(t.Context(), countingReaderAt{bytes.NewReader(data), c}, int64(len(data)))
	require.NoError(t, err)
	opened := c.total

	for _, tc := range []struct {
		name      string
		threshold int64
	}{
		{"while opening", opened / 2},
		{"while scanning", opened + entrySize/2},
		{"while writing", opened + entrySize + entrySize/2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c := &readCounter{threshold: tc.threshold, cancel: cancel}
			stream, err := efdi.StreamTimeLogSetZip(ctx, countingReaderAt{bytes.NewReader(data), c}, int64(len(data)))
			if err == nil {
				err = stream.WriteISOXMLZip(ctx, io.Discard)
			}
			require.ErrorIs(t, err, context.Canceled)
			require.NotZero(t, c.atCancel)
			assert.LessOrEqual(t, c.total-c.atCancel, efdi.RecordBatch*recordSize+readAhead,
				"bytes read after the cancel")
		})
	}
}

func TestStream_CancelledContext(t *testing.T) {
	dir := t.TempDir()
	writeCancelSet(t, dir)
	data, _ := storedEFDIZip(t, dir)
	set, err := isoxml.ReadTaskDataSetDir(dir)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = efdi.StreamTaskDataSet(ctx, set, time.UTC)
	require.ErrorIs(t, err, context.Canceled)
	_, err = efdi.StreamTimeLogSetZip(ctx, bytes.NewReader(data), int64(len(data)))
	require.ErrorIs(t, err, context.Canceled)

	stream, err := efdi.StreamTimeLogSetZip(t.Context(), bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	require.ErrorIs(t, stream.ExportZip(ctx, io.Discard, efdi.ExportOptions{}), context.Canceled)
	require.ErrorIs(t, stream.WriteISOXMLZip(ctx, io.Discard), context.Canceled)
}
