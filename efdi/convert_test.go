package efdi_test

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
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

// convertGoldenDirEnv names a directory with a cases.json and the Java
// goldens it lists, for example for IO-Tool's own fixtures, which may not be
// published. testdata/convert/README.md describes the layout.
const convertGoldenDirEnv = "EFDI_CONVERT_GOLDEN_DIR"

const convertDir = "testdata/convert"

// convertCase is one entry of a cases.json: an input, a conversion and the
// output IO-Tool's Java code wrote for it.
type convertCase struct {
	Name string `json:"name"`
	// Convert is isoxml-to-efdi, efdi-to-isoxml or export.
	Convert string `json:"convert"`
	// Input is a zip or a directory, relative to the cases.json.
	Input string `json:"input"`
	// InputType is isoxml or efdi, for export.
	InputType string `json:"inputType"`
	// Golden is Java's output, a zip or a directory.
	Golden      string `json:"golden"`
	TimeZone    string `json:"timeZone"`
	TimeLog     string `json:"timeLog"`
	Skip        int    `json:"skip"`
	ReplaceTime string `json:"replaceTime"`
	// JavaEndsEarly lists time logs that Java ends early because its
	// reader mistakes the type of a header value; Go converts more of
	// their records, and Java's must be the first of Go's.
	JavaEndsEarly []string `json:"javaEndsEarly"`
	// JavaFails marks a case on which Java writes no usable output; Go
	// must return an error.
	JavaFails bool `json:"javaFails"`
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
			assertStreamMatchesMemory(t, dir, c)
			switch c.Convert {
			case "isoxml-to-efdi":
				got, err := isoxmlToEFDI(t, filepath.Join(dir, c.Input), c.TimeZone)
				if c.JavaFails {
					require.Error(t, err)
					return
				}
				require.NoError(t, err)
				assertSetsEqual(t, readEFDI(t, filepath.Join(dir, c.Golden)), got, true, c.JavaEndsEarly)
			case "efdi-to-isoxml":
				var buf bytes.Buffer
				err := readEFDI(t, filepath.Join(dir, c.Input)).WriteISOXMLZip(&buf)
				if c.JavaFails {
					require.Error(t, err)
					return
				}
				require.NoError(t, err)
				assertISOXMLEqual(t, readFiles(t, filepath.Join(dir, c.Golden)), zipFiles(t, buf.Bytes()))
			case "export":
				assertExport(t, dir, c)
			default:
				t.Fatalf("unknown conversion %q", c.Convert)
			}
		})
	}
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
		if c.JavaFails {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
	default:
		t.Fatalf("unknown input type %q", c.InputType)
	}
	got, err := set.Export(exportOptions(t, c))
	if c.JavaFails {
		require.Error(t, err)
		return
	}
	require.NoError(t, err)
	// Export of an unchanged set keeps the zip's names and order; Java's
	// keeps the names in hash order.
	ordered := c.ReplaceTime != "" || c.TimeLog != ""
	assertSetsEqual(t, readEFDI(t, filepath.Join(dir, c.Golden)), roundTrip(t, got), ordered, nil)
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
// description and each time log by name, and with ordered the order of the
// time logs. Java orders the devices of a set with one time log by a
// random key, so their order counts only when the set has more.
func assertSetsEqual(t *testing.T, java, got *efdi.TimeLogSet, ordered bool, javaEndsEarly []string) {
	t.Helper()
	wantDD, gotDD := java.DeviceDescription, got.DeviceDescription
	require.Equal(t, wantDD == nil, gotDD == nil, "device description present")
	if len(java.TimeLogs) == 1 && wantDD != nil {
		wantDD, gotDD = sortedDevices(wantDD), sortedDevices(gotDD)
	}
	if wantDD != nil {
		assertProtoEqual(t, wantDD, gotDD, "device description")
	}
	names := func(s *efdi.TimeLogSet) []string {
		var n []string
		for _, f := range s.TimeLogs {
			n = append(n, f.Name)
		}
		if !ordered {
			slices.Sort(n)
		}
		return n
	}
	require.Equal(t, names(java), names(got))
	for i, want := range java.TimeLogs {
		g := got.TimeLogs[slices.IndexFunc(got.TimeLogs, func(f *efdi.TimeLogFile) bool { return f.Name == want.Name })]
		if ordered {
			g = got.TimeLogs[i]
		}
		if slices.Contains(javaEndsEarly, want.TimeLog.GetFilename()) {
			n := len(want.TimeLog.GetTime())
			require.Greater(t, len(g.TimeLog.GetTime()), n, "%s: Go converts more records than Java", want.Name)
			prefix := proto.CloneOf(g.TimeLog)
			prefix.Time = prefix.Time[:n]
			assertProtoEqual(t, want.TimeLog, prefix, want.Name+", Java's records against Go's first ones")
			continue
		}
		assertProtoEqual(t, want.TimeLog, g.TimeLog, want.Name)
	}
}

func sortedDevices(dd *efdi.ISO11783_TaskData) *efdi.ISO11783_TaskData {
	c := proto.CloneOf(dd)
	slices.SortStableFunc(c.Device, func(a, b *efdi.Device) int {
		return cmp.Compare(a.GetDeviceId().GetNumber(), b.GetDeviceId().GetNumber())
	})
	return c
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
func assertISOXMLEqual(t *testing.T, java, got map[string][]byte) {
	t.Helper()
	require.ElementsMatch(t, slices.Collect(maps.Keys(java)), slices.Collect(maps.Keys(got)))
	for name, want := range java {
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

// readFiles reads a zip or a directory into a map by upper-case base name:
// Java names time log files TLG00001.xml and .bin.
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
