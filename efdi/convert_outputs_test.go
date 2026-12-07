package efdi_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/efdi"
)

var updateOutputs = flag.Bool("update-outputs", false, "rewrite testdata/convert/outputs.sha256 from the streaming output")

// outputsFile holds the SHA-256 of every output file of the cases in
// cases.json, and of the message of each error, as `shasum -a 256` prints
// them. They were written by the in-memory conversions before they
// streamed (commit 754e8fe), so the streaming output stays byte for byte
// what it was: EFDI zips whole, ISOXML sets file by file (their zip
// entries carry the time of writing).
const outputsFile = "outputs.sha256"

func TestConvert_OutputsUnchanged(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(convertDir, "cases.json"))
	require.NoError(t, err)
	var cases []convertCase
	require.NoError(t, json.Unmarshal(data, &cases))
	got := map[string]string{}
	for i := range cases {
		c := &cases[i]
		files, err := streamOutputs(t, convertDir, c)
		if err != nil {
			files = map[string][]byte{"ERROR": []byte(err.Error())}
		}
		for name, b := range files {
			sum := sha256.Sum256(b)
			got[c.Convert+"/"+c.Name+"/"+name] = hex.EncodeToString(sum[:])
		}
	}
	path := filepath.Join(convertDir, outputsFile)
	if *updateOutputs {
		var b strings.Builder
		for _, name := range slices.Sorted(maps.Keys(got)) {
			fmt.Fprintf(&b, "%s  %s\n", got[name], name)
		}
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o600))
	}
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	want := map[string]string{}
	for s := bufio.NewScanner(f); s.Scan(); {
		sum, name, ok := strings.Cut(s.Text(), "  ")
		require.True(t, ok, "line %q", s.Text())
		want[name] = sum
	}
	assert.Equal(t, want, got)
}

// streamOutputs converts a case with the streaming functions and returns
// the EFDI zip as out.zip, or the files of the ISOXML set by upper-case
// name.
func streamOutputs(t *testing.T, dir string, c *convertCase) (map[string][]byte, error) {
	t.Helper()
	input := filepath.Join(dir, c.Input)
	ctx := t.Context()
	var (
		stream *efdi.TimeLogStream
		err    error
	)
	if c.Convert == "isoxml-to-efdi" || c.InputType == "isoxml" {
		loc, lerr := time.LoadLocation(c.TimeZone)
		require.NoError(t, lerr)
		stream, err = efdi.StreamTaskDataSet(ctx, readTaskDataSet(t, input), loc)
	} else {
		data, rerr := os.ReadFile(input)
		require.NoError(t, rerr)
		stream, err = efdi.StreamTimeLogSetZip(ctx, bytes.NewReader(data), int64(len(data)))
	}
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if c.Convert == "efdi-to-isoxml" {
		if err := stream.WriteISOXMLZip(ctx, &buf); err != nil {
			return nil, err
		}
		return zipFiles(t, buf.Bytes()), nil
	}
	var opts efdi.ExportOptions
	if c.Convert == "export" {
		opts = exportOptions(t, c)
	}
	if err := stream.ExportZip(ctx, &buf, opts); err != nil {
		return nil, err
	}
	return map[string][]byte{"out.zip": buf.Bytes()}, nil
}
