package isoxml_test

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// fixtureRoot holds real-world TASKDATA sets; see testdata/README.md for the
// provenance and licence of every file.
const fixtureRoot = "../testdata/taskdata"

// fixtureSummary is a coarse fingerprint of a parsed TASKDATA.XML. It pins
// what the current model extracts from each fixture, so that a change which
// silently drops elements shows up as a test failure.
type fixtureSummary struct {
	VersionMajor                   isoxml.VersionMajor
	ManagementSoftwareManufacturer string
	TaskControllerManufacturer     string
	Partfields                     int
	Tasks                          int
	Devices                        int
	TimeLogs                       int
	Grids                          int
	ExternalFiles                  int
}

func summarize(td *isoxml.ISO11783TaskData) fixtureSummary {
	s := fixtureSummary{
		VersionMajor:                   td.VersionMajorAttr,
		ManagementSoftwareManufacturer: td.ManagementSoftwareManufacturerAttr,
		TaskControllerManufacturer:     td.TaskControllerManufacturerAttr,
		Partfields:                     len(td.Partfield),
		Tasks:                          len(td.Task),
		Devices:                        len(td.Device),
		ExternalFiles:                  len(td.ExternalFileReference),
	}
	for _, task := range td.Task {
		s.TimeLogs += len(task.TimeLog)
		s.Grids += len(task.Grid)
	}
	return s
}

var fixtures = []struct {
	dir  string
	want fixtureSummary
	// brokenTimeLogHeaders lists TLG headers that are truncated in the
	// published source and must fail to parse.
	brokenTimeLogHeaders []string
}{
	{
		dir: "agco-field-logistics-guidance",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "AGCO Field Logistics",
			Partfields:                     1,
		},
	},
	{
		dir: "cci-timelog-headers",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "FarmSystem",
			TaskControllerManufacturer:     "CCI",
			Partfields:                     21,
			Tasks:                          19,
			Devices:                        1,
			TimeLogs:                       21,
		},
		brokenTimeLogHeaders: []string{"TLG00003"},
	},
	{
		dir: "cnh-intelliview-guidance",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "CNH Industrial N.V.",
			TaskControllerManufacturer:     "CNH Industrial N.V.",
			Partfields:                     1,
		},
	},
	{
		dir: "deutz-fahr-external-files",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "Farmdok",
			TaskControllerManufacturer:     "SDF Guidance",
			ExternalFiles:                  11,
		},
	},
	{
		dir: "farmdok-seeding-prescription",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "Farmdok",
			Partfields:                     1,
			Tasks:                          1,
		},
	},
	{
		dir: "kverneland-imt-timelog",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2DIS,
			ManagementSoftwareManufacturer: "dev4Agriculture",
			TaskControllerManufacturer:     "Kverneland Group Mechatronics",
			Partfields:                     6,
			Tasks:                          2,
			Devices:                        18,
			TimeLogs:                       1,
			Grids:                          2,
		},
	},
	{
		dir: "onesoil-grid-type2",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2DIS,
			ManagementSoftwareManufacturer: "OneSoil AG",
			Partfields:                     1,
			Tasks:                          3,
			Grids:                          3,
		},
	},
	{
		dir: "synthetic-efdi-to-isoxml",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "isoxml-go test data",
			TaskControllerManufacturer:     "isoxml-go test data",
			Tasks:                          2,
			Devices:                        2,
			TimeLogs:                       2,
		},
	},
	{
		dir: "synthetic-geometry",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "isoxml-go test data",
			Partfields:                     1,
			Tasks:                          1,
			Grids:                          1,
		},
	},
	{
		dir: "synthetic-latin1",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "isoxml-go Testdaten",
			Partfields:                     1,
			Tasks:                          1,
			ExternalFiles:                  1,
		},
	},
	{
		dir: "synthetic-timelog",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "isoxml-go test data",
			TaskControllerManufacturer:     "isoxml-go test data",
			Tasks:                          1,
			Devices:                        1,
			TimeLogs:                       2,
		},
	},
	{
		dir: "synthetic-version4-elements",
		want: fixtureSummary{
			VersionMajor:                   isoxml.VersionMajorE2FDIS,
			ManagementSoftwareManufacturer: "isoxml-go test data",
			TaskControllerManufacturer:     "isoxml-go test data",
			Partfields:                     1,
			Tasks:                          1,
		},
	},
}

func parseFixture(t *testing.T, dir string) *isoxml.ISO11783TaskData {
	t.Helper()
	td, err := isoxml.ParseTaskData(filepath.Join(fixtureRoot, dir, "TASKDATA.XML"))
	require.NoError(t, err)
	return td
}

func TestFixtures_Parse(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			td := parseFixture(t, fx.dir)
			assert.Equal(t, fx.want, summarize(td))
		})
	}
}

func TestFixtures_CoverEveryDirectory(t *testing.T) {
	entries, err := os.ReadDir(fixtureRoot)
	require.NoError(t, err)

	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	var listed []string
	for _, fx := range fixtures {
		listed = append(listed, fx.dir)
	}
	assert.ElementsMatch(t, dirs, listed)
}

// TestFixtures_RoundTrip checks that the XML the library writes for a fixture
// keeps every element the model parsed, and that it is stable: parsing it and
// writing it again yields the same bytes and the same model. The first write
// caps Decimal9 values at nine fraction digits, so the original bytes are
// not the reference; TestWriteTaskDataSet_RoundTripsEveryFixture compares
// the canonical forms.
func TestFixtures_RoundTrip(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			first, err := isoxml.MarshalTaskData(parseFixture(t, fx.dir))
			require.NoError(t, err)

			firstModel, err := isoxml.UnmarshalTaskData(first)
			require.NoError(t, err)
			assert.Equal(t, fx.want, summarize(firstModel))
			second, err := isoxml.MarshalTaskData(firstModel)
			require.NoError(t, err)
			assert.Equal(t, string(first), string(second))

			secondModel, err := isoxml.UnmarshalTaskData(second)
			require.NoError(t, err)
			assert.Equal(t, firstModel, secondModel)
		})
	}
}

// TestFixtures_ReferencedFilesExist checks that every TLG, GRD and XFR
// reference in a fixture resolves to a companion file in the same directory.
// Binary TLG files are kept only where the source published intact ones.
func TestFixtures_ReferencedFilesExist(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			td := parseFixture(t, fx.dir)
			dir := filepath.Join(fixtureRoot, fx.dir)

			for _, xfr := range td.ExternalFileReference {
				assert.FileExists(t, findFile(t, dir, xfr.Filename+".XML"))
			}
			for _, task := range td.Task {
				for _, tlg := range task.TimeLog {
					assert.FileExists(t, findFile(t, dir, tlg.Filename+".XML"))
				}
				for _, grd := range task.Grid {
					assert.FileExists(t, findFile(t, dir, grd.Filename+".BIN"))
				}
			}
		})
	}
}

// TestFixtures_TimeLogHeaders parses every TLG header (the XML template that
// describes the binary records) into the Time model.
func TestFixtures_TimeLogHeaders(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			td := parseFixture(t, fx.dir)
			dir := filepath.Join(fixtureRoot, fx.dir)

			for _, task := range td.Task {
				for _, tlg := range task.TimeLog {
					data, err := os.ReadFile(findFile(t, dir, tlg.Filename+".XML"))
					require.NoError(t, err)

					var header isoxml.Time
					err = xml.Unmarshal(data, &header)
					if slices.Contains(fx.brokenTimeLogHeaders, tlg.Filename) {
						assert.ErrorContains(t, err, "unexpected EOF", tlg.Filename)
						continue
					}
					require.NoError(t, err, tlg.Filename)
					assert.NotEmpty(t, header.DataLogValue, tlg.Filename)
				}
			}
		})
	}
}

// findFile resolves name inside dir case-insensitively, because producers
// differ in the case of file extensions (TLG00001.XML vs TLG00001.xml).
func findFile(t *testing.T, dir, name string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return filepath.Join(dir, name)
}
