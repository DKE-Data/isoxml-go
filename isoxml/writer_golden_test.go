package isoxml_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// envWriterGoldenDir names a directory of ISOXML zips that IO-Tool's Java
// EFDI to ISOXML conversion wrote from IO-Tool's own fixtures, which may
// not be published. testdata/golden/isoxml-writer/README.md says how to
// make them.
const envWriterGoldenDir = "ISOXML_WRITER_GOLDEN_DIR"

// TestWriter_MatchesJavaWriter writes the sets IO-Tool's Java writer wrote
// again with this library, and compares the results; see
// assertWriterMatchesJava. The synthetic fixture always runs; IO-Tool's
// own sets run when envWriterGoldenDir is set.
func TestWriter_MatchesJavaWriter(t *testing.T) {
	t.Run("synthetic-efdi-to-isoxml", func(t *testing.T) {
		assertWriterMatchesJava(t, os.DirFS(filepath.Join(fixtureRoot, "synthetic-efdi-to-isoxml")))
	})
	dir := os.Getenv(envWriterGoldenDir)
	if dir == "" {
		t.Logf("%s is not set; IO-Tool's own sets are skipped", envWriterGoldenDir)
		return
	}
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	require.NoError(t, err)
	require.NotEmpty(t, zips, "no zip in %s", dir)
	for _, path := range zips {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path) //nolint:gosec // a test input the developer names
			require.NoError(t, err)
			assertWriterMatchesJava(t, zipFS(t, data))
		})
	}
}

// assertWriterMatchesJava reads a set that IO-Tool's Java writer wrote and
// writes it again as a converter would build it: with every object ID and
// time log file name removed and allocated again by IDAllocator, the time
// log headers written by MarshalTimeLogHeader and the records by
// TimeLogEncoder. Every XML file then has the canonical form of Java's, and
// every binary file has the same bytes.
//
// The file lengths (TLG B) stay Java's: Java computes them from the EFDI
// records, and overstates them when a record logs a value twice, so they
// are the converter's to reproduce, not the writer's.
func assertWriterMatchesJava(t *testing.T, java fs.FS) {
	t.Helper()
	set, err := isoxml.ReadTaskDataSet(java)
	require.NoError(t, err)
	type timeLog struct {
		tlg *isoxml.TimeLog
		ref isoxml.BinaryFileReference
	}
	var timeLogs []timeLog
	for _, ref := range set.BinaryFiles() {
		require.Equal(t, isoxml.BinaryFileKindTimeLog, ref.Kind, "Java writes time logs only")
		timeLogs = append(timeLogs, timeLog{tlg: ref.TimeLog, ref: ref})
	}

	td := set.TaskData
	clearIDs(td)
	require.NoError(t, isoxml.NewIDAllocator(td.DataTransferOriginAttr).AssignIDs(td))

	var buf bytes.Buffer
	w := isoxml.NewZipSetWriter(&buf)
	for _, tl := range timeLogs {
		require.Equal(t, tl.ref.Name, tl.tlg.Filename, "the allocated file name is Java's")
		dec, err := set.OpenTimeLog(&tl.ref)
		require.NoError(t, err)
		enc, err := w.CreateTimeLog(tl.tlg, dec.Header())
		require.NoError(t, err)
		for rec, err := range dec.Records() {
			require.NoError(t, err)
			require.NotEqual(t, isoxml.TimeLogIssueTruncated, rec.Issue)
			require.NotEqual(t, isoxml.TimeLogIssueSkippedBytes, rec.Issue)
			require.NotEqual(t, isoxml.TimeLogIssueValueIndex, rec.Issue)
			require.NoError(t, enc.Encode(rec))
		}
		require.NoError(t, dec.Close())
		require.NoError(t, enc.Close())
	}
	require.NoError(t, w.WriteTaskData(td))
	require.NoError(t, w.Close())

	written := zipFS(t, buf.Bytes())
	javaFiles := filesByUpperName(t, java)
	goFiles := filesByUpperName(t, written)
	require.Len(t, goFiles, len(javaFiles))
	for name, want := range javaFiles {
		got, ok := goFiles[name]
		require.True(t, ok, "%s missing", name)
		if strings.HasSuffix(name, ".XML") {
			assert.Equal(t, canonical(t, want), canonical(t, got), name)
		} else {
			assert.Equal(t, want, got, name)
		}
	}
}

// filesByUpperName reads every file of fsys, keyed by its upper-case base
// name: Java names the time log files TLG00001.xml and .bin.
func filesByUpperName(t *testing.T, fsys fs.FS) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	require.NoError(t, fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		files[strings.ToUpper(filepath.Base(p))] = data
		return nil
	}))
	return files
}

func zipFS(t *testing.T, data []byte) fs.FS {
	t.Helper()
	files := writtenFiles(t, data)
	m := fstest.MapFS{}
	for name, content := range files {
		m[name] = &fstest.MapFile{Data: content}
	}
	return m
}

