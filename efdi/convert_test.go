package efdi_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the cases name time zones; do not depend on the system's data

	gocmp "github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

// convertGoldenDirEnv names a directory with a cases.json and the goldens
// it lists, for example for IO-Tool's own fixtures, which may not be
// published. testdata/convert/README.md describes the layout.
const convertGoldenDirEnv = "EFDI_CONVERT_GOLDEN_DIR"

const convertDir = "testdata/convert"

var updateGoldens = flag.Bool("update-goldens", false,
	"rewrite the goldens of the cases from the conversions' output; review the difference before committing it")

// convertCase is one entry of a cases.json: an input, a conversion and its
// expected output.
type convertCase struct {
	Name string `json:"name"`
	// Convert is isoxml-to-efdi, efdi-to-isoxml or export.
	Convert string `json:"convert"`
	// Input is a zip or a directory, relative to the cases.json.
	Input string `json:"input"`
	// InputType is isoxml or efdi, for export.
	InputType string `json:"inputType"`
	// Golden is the expected output, a zip.
	Golden      string `json:"golden"`
	TimeZone    string `json:"timeZone"`
	TimeLog     string `json:"timeLog"`
	Skip        int    `json:"skip"`
	ReplaceTime string `json:"replaceTime"`
	// Error, when set, is part of the message of the error the conversion
	// must fail with; the case has no golden.
	Error string `json:"error"`
}

func TestConvert_Synthetic(t *testing.T) {
	runConvertCases(t, convertDir)
}

func TestConvert_Golden(t *testing.T) {
	dir := os.Getenv(convertGoldenDirEnv)
	if dir == "" {
		t.Skipf("%s is not set; IO-Tool's own fixtures are skipped", convertGoldenDirEnv)
	}
	runConvertCases(t, dir)
}

func runConvertCases(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	require.NoError(t, err)
	var cases []convertCase
	require.NoError(t, json.Unmarshal(data, &cases))
	require.NotEmpty(t, cases)
	for i := range cases {
		c := &cases[i]
		t.Run(c.Convert+"/"+c.Name, func(t *testing.T) {
			// Updating runs the cases in order, so a golden that is the input
			// of a later case is rewritten first.
			if !*updateGoldens {
				assertStreamMatchesMemory(t, dir, c)
			}
			golden := filepath.Join(dir, c.Golden)
			switch c.Convert {
			case "isoxml-to-efdi":
				got, err := isoxmlToEFDI(t, filepath.Join(dir, c.Input), c.TimeZone)
				if failsAsExpected(t, c, err) {
					return
				}
				updateEFDIGolden(t, golden, got)
				assertSetsEqual(t, readEFDI(t, golden), got)
			case "efdi-to-isoxml":
				var buf bytes.Buffer
				err := readEFDI(t, filepath.Join(dir, c.Input)).WriteISOXMLZip(&buf)
				if failsAsExpected(t, c, err) {
					return
				}
				if *updateGoldens {
					require.NoError(t, os.WriteFile(golden, buf.Bytes(), 0o600))
				}
				assertISOXMLEqual(t, readFiles(t, golden), zipFiles(t, buf.Bytes()))
			case "export":
				assertExport(t, dir, c)
			default:
				t.Fatalf("unknown conversion %q", c.Convert)
			}
		})
	}
}

// failsAsExpected checks err against the case's Error and reports whether
// the case expects an error.
func failsAsExpected(t *testing.T, c *convertCase, err error) bool {
	t.Helper()
	if c.Error == "" {
		require.NoError(t, err)
		return false
	}
	require.ErrorContains(t, err, c.Error)
	return true
}

func updateEFDIGolden(t *testing.T, golden string, set *efdi.TimeLogSet) {
	t.Helper()
	if !*updateGoldens {
		return
	}
	var buf bytes.Buffer
	require.NoError(t, set.WriteZip(&buf))
	require.NoError(t, os.WriteFile(golden, buf.Bytes(), 0o600))
}

func assertExport(t *testing.T, dir string, c *convertCase) {
	t.Helper()
	input := filepath.Join(dir, c.Input)
	var set *efdi.TimeLogSet
	switch c.InputType {
	case "efdi":
		set = readEFDI(t, input)
	case "isoxml":
		var err error
		set, err = isoxmlToEFDI(t, input, c.TimeZone)
		if failsAsExpected(t, c, err) {
			return
		}
	default:
		t.Fatalf("unknown input type %q", c.InputType)
	}
	got, err := set.Export(exportOptions(t, c))
	if failsAsExpected(t, c, err) {
		return
	}
	got = roundTrip(t, got)
	golden := filepath.Join(dir, c.Golden)
	updateEFDIGolden(t, golden, got)
	assertSetsEqual(t, readEFDI(t, golden), got)
}

func exportOptions(t *testing.T, c *convertCase) efdi.ExportOptions {
	t.Helper()
	opts := efdi.ExportOptions{TimeLog: c.TimeLog, Skip: c.Skip}
	if c.ReplaceTime != "" {
		at, err := time.Parse(time.RFC3339Nano, c.ReplaceTime)
		require.NoError(t, err)
		opts.ReplaceTime = &at
	}
	return opts
}

func isoxmlToEFDI(t *testing.T, input, zone string) (*efdi.TimeLogSet, error) {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	got, err := efdi.FromTaskDataSet(readTaskDataSet(t, input), loc)
	if err != nil {
		return nil, err
	}
	return roundTrip(t, got), nil
}

// readTaskDataSet reads an ISOXML transfer set from a zip or a directory.
func readTaskDataSet(t *testing.T, input string) *isoxml.TaskDataSet {
	t.Helper()
	if info, err := os.Stat(input); err == nil && info.IsDir() {
		set, err := isoxml.ReadTaskDataSetDir(input)
		require.NoError(t, err)
		return set
	}
	data, err := os.ReadFile(input)
	require.NoError(t, err)
	set, err := isoxml.ReadTaskDataSetZip(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	return set
}

// roundTrip writes the set as a zip and reads it back, so that the test
// checks what a reader of the zip gets.
func roundTrip(t *testing.T, set *efdi.TimeLogSet) *efdi.TimeLogSet {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, set.WriteZip(&buf))
	got, err := efdi.ReadTimeLogSetZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	return got
}

func readEFDI(t *testing.T, file string) *efdi.TimeLogSet {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	set, err := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	return set
}

// assertSetsEqual compares two time log sets with proto.Equal: the device
// description and each time log, in order and by name.
func assertSetsEqual(t *testing.T, want, got *efdi.TimeLogSet) {
	t.Helper()
	require.Equal(t, want.DeviceDescription == nil, got.DeviceDescription == nil, "device description present")
	if want.DeviceDescription != nil {
		assertProtoEqual(t, want.DeviceDescription, got.DeviceDescription, "device description")
	}
	names := func(s *efdi.TimeLogSet) []string {
		var n []string
		for _, f := range s.TimeLogs {
			n = append(n, f.Name)
		}
		return n
	}
	require.Equal(t, names(want), names(got))
	for i, w := range want.TimeLogs {
		assertProtoEqual(t, w.TimeLog, got.TimeLogs[i].TimeLog, w.Name)
	}
}

// assertProtoEqual checks proto.Equal and shows a diff only on failure:
// diffing a large time log takes long.
func assertProtoEqual(t *testing.T, want, got proto.Message, what string) {
	t.Helper()
	if !proto.Equal(want, got) {
		assert.Fail(t, what+" differs", gocmp.Diff(want, got, protocmp.Transform()))
	}
}

// assertISOXMLEqual compares two ISOXML sets by file name ignoring case:
// XML files by their canonical form, other files byte for byte.
func assertISOXMLEqual(t *testing.T, want, got map[string][]byte) {
	t.Helper()
	require.ElementsMatch(t, slices.Collect(maps.Keys(want)), slices.Collect(maps.Keys(got)))
	for name, want := range want {
		if strings.HasSuffix(name, ".XML") {
			w, err := isoxml.CanonicalXML(bytes.NewReader(want))
			require.NoError(t, err, name)
			g, err := isoxml.CanonicalXML(bytes.NewReader(got[name]))
			require.NoError(t, err, name)
			assert.Equal(t, string(w), string(g), name)
			continue
		}
		assert.Equal(t, want, got[name], name)
	}
}

// readFiles reads a zip or a directory into a map by upper-case base name.
func readFiles(t *testing.T, p string) map[string][]byte {
	t.Helper()
	info, err := os.Stat(p)
	require.NoError(t, err)
	if !info.IsDir() {
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		return zipFiles(t, data)
	}
	files := map[string][]byte{}
	require.NoError(t, fs.WalkDir(os.DirFS(p), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(p, name))
		files[strings.ToUpper(path.Base(name))] = data
		return err
	}))
	return files
}

func zipFiles(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		var buf bytes.Buffer
		_, err = buf.ReadFrom(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		files[strings.ToUpper(path.Base(f.Name))] = buf.Bytes()
	}
	return files
}
