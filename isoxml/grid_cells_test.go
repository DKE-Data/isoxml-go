package isoxml_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// cellDump prints every cell as IO-Tool's Java Grid class reads it, one line
// per cell, row by row: "CELL row column tzn=code DDI=value ...".
func cellDump(cells *isoxml.GridCells) string {
	var sb strings.Builder
	for row := range cells.Rows {
		for column := range cells.Columns {
			cell := cells.Cell(row, column)
			fmt.Fprintf(&sb, "CELL %d %d tzn=%d", row, column, cell.TreatmentZone.TreatmentZoneCode)
			for _, v := range cell.Values {
				fmt.Fprintf(&sb, " %s=%d", v.ProcessDataVariable.ProcessDataDDI, v.Value)
			}
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

// TestGridCells_MatchIOTool compares every cell with what IO-Tool's Java
// implementation (iotool backend, isoxml-parser Grid and GridEntry) reads
// from the same files. The hashes are SHA-256 sums of the Java output in the
// cellDump format; testdata/README.md says how they were produced.
func TestGridCells_MatchIOTool(t *testing.T) {
	tests := []struct {
		dir     string
		grid    string
		rows    int
		columns int
		sha256  string
		samples map[[2]int]string
	}{
		{
			dir: "kverneland-imt-timelog", grid: "GRD00001", rows: 14, columns: 14,
			sha256:  "4d611a9e7bb70e89f14ffffc096c881ad66569cd664889238a97a6130f26ae90",
			samples: map[[2]int]string{{0, 0}: "tzn=2 000B=0", {0, 1}: "tzn=2 000B=7143", {7, 7}: "tzn=2 000B=50001"},
		},
		{
			dir: "kverneland-imt-timelog", grid: "GRD00002", rows: 14, columns: 14,
			sha256: "f9c0069c95e7c8bc4a564d47e00f4a8e5889bd21439326daaec4dc4acfe90f26",
		},
		{
			dir: "onesoil-grid-type2", grid: "GRD00001", rows: 81, columns: 95,
			sha256:  "c0bcc3e6ec6dd3f80c65d50da045cb97d02729ba4acfa5db8a739401b5a0bc23",
			samples: map[[2]int]string{{0, 0}: "tzn=1 0006=0", {40, 47}: "tzn=1 0006=2000"},
		},
		{
			dir: "onesoil-grid-type2", grid: "GRD00002", rows: 81, columns: 95,
			sha256:  "38db4232bbfa8bbf2c0b6e6cf525fdf9a1171dfe6c334081ee792e7c5f94e20d",
			samples: map[[2]int]string{{40, 47}: "tzn=1 0001=200000"},
		},
		{
			dir: "onesoil-grid-type2", grid: "GRD00003", rows: 81, columns: 95,
			sha256:  "9b242a9ceaba6094b1ab3a02c48612de062ba5208127a6d2ac0490334983c48c",
			samples: map[[2]int]string{{40, 47}: "tzn=1 0006=5000"},
		},
		{
			dir: "synthetic-geometry", grid: "GRD00001", rows: 4, columns: 3,
			sha256: "8c40926361474f0eb0fd32becbb1d9a44d718d3b5fcb76749d4e253a82b5d6df",
			samples: map[[2]int]string{
				{0, 0}: "tzn=1 0006=10000 0001=50", {0, 2}: "tzn=2 0006=20000 0001=60", {3, 2}: "tzn=3 0006=30000 0001=70",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.dir+"/"+tt.grid, func(t *testing.T) {
			set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, tt.dir))
			require.NoError(t, err)
			ref := findGrid(t, set, tt.grid)

			cells, err := set.ReadGrid(ref.Task, ref.Grid)
			require.NoError(t, err)
			assert.Equal(t, tt.rows, cells.Rows)
			assert.Equal(t, tt.columns, cells.Columns)

			dump := cellDump(cells)
			sum := sha256.Sum256([]byte(dump))
			assert.Equal(t, tt.sha256, hex.EncodeToString(sum[:]))
			for pos, want := range tt.samples {
				prefix := fmt.Sprintf("CELL %d %d ", pos[0], pos[1])
				assert.Contains(t, dump, prefix+want+"\n")
			}
		})
	}
}

func findGrid(t *testing.T, set *isoxml.TaskDataSet, name string) isoxml.BinaryFileReference {
	t.Helper()
	for _, ref := range set.BinaryFiles() {
		if ref.Kind == isoxml.BinaryFileKindGrid && ref.Name == name {
			return ref
		}
	}
	require.FailNow(t, "grid not found", name)
	return isoxml.BinaryFileReference{}
}

func TestGridCells_Type1(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "synthetic-geometry"))
	require.NoError(t, err)
	task := set.TaskData.Task[0]
	cells, err := set.ReadGrid(task, task.Grid[0])
	require.NoError(t, err)
	assert.Nil(t, cells.TreatmentZone)

	cell := cells.Cell(2, 1)
	assert.Equal(t, 2, cell.Row)
	assert.Equal(t, 1, cell.Column)
	assert.Same(t, task.TreatmentZone[2], cell.TreatmentZone)
	require.Len(t, cell.Values, 2)
	assert.Same(t, task.TreatmentZone[2].ProcessDataVariable[0], cell.Values[0].ProcessDataVariable)
	assert.Equal(t, int64(30000), cell.Values[0].Value)
	assert.Equal(t, int64(70), cell.Values[1].Value)

	// Row 0 is the southernmost row, column 0 the westernmost column.
	b := cells.Bounds(2, 1)
	assert.InDelta(t, 52.001, b.MinNorth, 1e-12)
	assert.InDelta(t, 8.001, b.MinEast, 1e-12)
	assert.InDelta(t, 52.0015, b.MaxNorth, 1e-12)
	assert.InDelta(t, 8.002, b.MaxEast, 1e-12)
	ring := b.Ring()
	assert.True(t, ring.IsCounterClockwise())
	assert.Equal(t, ring[0], ring[len(ring)-1])

	assert.Panics(t, func() { cells.Cell(4, 0) })
	assert.Panics(t, func() { cells.Cell(0, -1) })
}

func TestGridCells_Type2(t *testing.T) {
	task := &isoxml.Task{TaskId: "TSK1", TreatmentZone: []*isoxml.TreatmentZone{
		{TreatmentZoneCode: 1, ProcessDataVariable: []*isoxml.ProcessDataVariable{{ProcessDataDDI: "0001"}}},
		{TreatmentZoneCode: 2, ProcessDataVariable: []*isoxml.ProcessDataVariable{{ProcessDataDDI: "0006"}, {ProcessDataDDI: "0001"}}},
	}}
	grid := &isoxml.Grid{GridType: isoxml.GridTypeType2, GridMaximumRow: 1, GridMaximumColumn: 2, TreatmentZoneCode: 2, Filename: "GRD1"}
	data := []byte{
		0x10, 0x27, 0, 0, 0xff, 0xff, 0xff, 0xff, // 10000, -1
		0, 0, 0, 0x80, 0xff, 0xff, 0xff, 0x7f, // min and max int32
	}
	cells, err := grid.DecodeCells(task, bytes.NewReader(data))
	require.NoError(t, err)
	assert.Same(t, task.TreatmentZone[1], cells.TreatmentZone)
	var got [][]int64
	for column := range 2 {
		var values []int64
		for _, v := range cells.Cell(0, column).Values {
			values = append(values, v.Value)
		}
		got = append(got, values)
	}
	assert.Equal(t, [][]int64{{10000, -1}, {-2147483648, 2147483647}}, got)
}

func TestGridCells_Errors(t *testing.T) {
	zones := []*isoxml.TreatmentZone{{TreatmentZoneCode: 1, ProcessDataVariable: []*isoxml.ProcessDataVariable{{ProcessDataDDI: "0001"}}}}
	task := &isoxml.Task{TaskId: "TSK1", TreatmentZone: zones}
	tests := []struct {
		name string
		task *isoxml.Task
		grid isoxml.Grid
		data []byte
		want string
	}{
		{"no task", nil, isoxml.Grid{GridType: isoxml.GridTypeType1}, nil, "no task"},
		{"unknown type", task, isoxml.Grid{GridType: "3"}, nil, `unknown grid type "3"`},
		{"type 1 without zones", &isoxml.Task{TaskId: "TSK2"}, isoxml.Grid{GridType: isoxml.GridTypeType1}, nil, "no treatment zones"},
		{"type 1 unknown code", task, isoxml.Grid{GridType: isoxml.GridTypeType1, GridMaximumRow: 1, GridMaximumColumn: 2},
			[]byte{1, 7}, "row 0, column 1 refers to treatment zone 7"},
		{"type 1 short file", task, isoxml.Grid{GridType: isoxml.GridTypeType1, GridMaximumRow: 2, GridMaximumColumn: 2},
			[]byte{1, 1, 1}, "file has 3 bytes"},
		{"type 1 long file", task, isoxml.Grid{GridType: isoxml.GridTypeType1, GridMaximumRow: 1, GridMaximumColumn: 1},
			[]byte{1, 1}, "file has more than 1 bytes"},
		{"type 2 missing zone", task, isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 9}, nil, "no treatment zone 9"},
		{"type 2 zone without variables", &isoxml.Task{TreatmentZone: []*isoxml.TreatmentZone{{TreatmentZoneCode: 1}}},
			isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 1}, nil, "no process data variables"},
		{"type 2 short file", task, isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 1, GridMaximumRow: 1, GridMaximumColumn: 1},
			[]byte{1, 0, 0}, "file has 3 bytes"},
		{"size overflow", &isoxml.Task{TreatmentZone: []*isoxml.TreatmentZone{{TreatmentZoneCode: 1,
			ProcessDataVariable: []*isoxml.ProcessDataVariable{{}, {}, {}, {}}}}},
			isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 1, GridMaximumRow: 1 << 30, GridMaximumColumn: 1 << 30}, nil, "too many"},
		{"too many cells", task, isoxml.Grid{GridType: isoxml.GridTypeType1, GridMaximumRow: 1 << 40, GridMaximumColumn: 1}, nil, "too many"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.grid.DecodeCells(tt.task, bytes.NewReader(tt.data))
			require.ErrorIs(t, err, isoxml.ErrInvalidGrid)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestReadGrid_MissingFile(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "synthetic-geometry"))
	require.NoError(t, err)
	task := set.TaskData.Task[0]
	_, err = set.ReadGrid(task, &isoxml.Grid{Filename: "GRD00099", GridType: isoxml.GridTypeType1})
	require.ErrorIs(t, err, isoxml.ErrMissingFile)
}

// TestGridCells_Type2CountsEveryVariable pins a deliberate divergence from
// IO-Tool: its Java code counted only template variables with a
// ProcessDataValue of 0, this library counts every direct variable.
func TestGridCells_Type2CountsEveryVariable(t *testing.T) {
	task := &isoxml.Task{TreatmentZone: []*isoxml.TreatmentZone{{TreatmentZoneCode: 1, ProcessDataVariable: []*isoxml.ProcessDataVariable{
		{ProcessDataDDI: "0006", ProcessDataValue: 0}, {ProcessDataDDI: "0001", ProcessDataValue: 150},
	}}}}
	grid := &isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 1, GridMaximumRow: 1, GridMaximumColumn: 1}
	_, err := grid.DecodeCells(task, bytes.NewReader([]byte{1, 0, 0, 0}))
	require.ErrorIs(t, err, isoxml.ErrInvalidGrid)
	cells, err := grid.DecodeCells(task, bytes.NewReader([]byte{1, 0, 0, 0, 2, 0, 0, 0}))
	require.NoError(t, err)
	values := cells.Cell(0, 0).Values
	require.Len(t, values, 2)
	assert.Equal(t, int64(1), values[0].Value)
	assert.Equal(t, int64(2), values[1].Value)
}
