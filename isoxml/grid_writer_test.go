package isoxml_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// TestGridCells_WriteToRewritesEveryFixtureGrid writes every decoded grid
// file again, byte for byte, and builds each grid again cell by cell.
func TestGridCells_WriteToRewritesEveryFixtureGrid(t *testing.T) {
	grids := 0
	for _, fx := range fixtures {
		set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fx.dir))
		require.NoError(t, err)
		for _, ref := range set.BinaryFiles() {
			if ref.Kind != isoxml.BinaryFileKindGrid {
				continue
			}
			original, err := os.ReadFile(filepath.Join(fixtureRoot, fx.dir, ref.BinaryPath))
			require.NoError(t, err)
			cells, err := set.ReadGrid(ref.Task, ref.Grid)
			require.NoError(t, err)
			var buf bytes.Buffer
			n, err := cells.WriteTo(&buf)
			require.NoError(t, err)
			assert.Equal(t, int64(len(original)), n)
			assert.Equal(t, original, buf.Bytes(), "%s/%s", fx.dir, ref.Name)

			rebuilt, err := ref.Grid.NewCells(ref.Task)
			require.NoError(t, err)
			for row := range cells.Rows {
				for column := range cells.Columns {
					cell := cells.Cell(row, column)
					if ref.Grid.GridType == isoxml.GridTypeType1 {
						require.NoError(t, rebuilt.SetTreatmentZone(row, column, cell.TreatmentZone.TreatmentZoneCode))
						continue
					}
					values := make([]int32, len(cell.Values))
					for i, v := range cell.Values {
						values[i] = int32(v.Value)
					}
					require.NoError(t, rebuilt.SetValues(row, column, values...))
				}
			}
			buf.Reset()
			_, err = rebuilt.WriteTo(&buf)
			require.NoError(t, err)
			assert.Equal(t, original, buf.Bytes(), "%s/%s rebuilt", fx.dir, ref.Name)
			grids++
		}
	}
	assert.Equal(t, 6, grids)
}

func TestGridCells_WriteErrors(t *testing.T) {
	task := &isoxml.Task{TaskId: "TSK1", TreatmentZone: []*isoxml.TreatmentZone{
		{TreatmentZoneCode: 3, ProcessDataVariable: []*isoxml.ProcessDataVariable{{ProcessDataDDI: "0001"}}},
	}}
	type1 := &isoxml.Grid{Filename: "GRD00001", GridType: isoxml.GridTypeType1, GridMaximumRow: 2, GridMaximumColumn: 2}
	cells, err := type1.NewCells(task)
	require.NoError(t, err)
	_, err = cells.WriteTo(&bytes.Buffer{})
	require.ErrorIs(t, err, isoxml.ErrInvalidGrid, "cells still refer to zone 0, which the task lacks")
	require.ErrorIs(t, cells.SetTreatmentZone(0, 0, 4), isoxml.ErrInvalidGrid, "no zone 4")
	require.ErrorIs(t, cells.SetTreatmentZone(2, 0, 3), isoxml.ErrInvalidGrid, "row out of range")
	require.ErrorIs(t, cells.SetTreatmentZone(0, -1, 3), isoxml.ErrInvalidGrid, "column out of range")
	require.ErrorIs(t, cells.SetValues(0, 0, 1), isoxml.ErrInvalidGrid, "values are for type 2")
	for row := range 2 {
		for column := range 2 {
			require.NoError(t, cells.SetTreatmentZone(row, column, 3))
		}
	}
	_, err = cells.WriteTo(failingWriter{})
	require.ErrorIs(t, err, isoxml.ErrWritingFile)

	type2 := &isoxml.Grid{Filename: "GRD00002", GridType: isoxml.GridTypeType2, TreatmentZoneCode: 3, GridMaximumRow: 1, GridMaximumColumn: 1}
	cells, err = type2.NewCells(task)
	require.NoError(t, err)
	require.ErrorIs(t, cells.SetValues(0, 0, 1, 2), isoxml.ErrInvalidGrid, "one value per variable")
	require.ErrorIs(t, cells.SetTreatmentZone(0, 0, 3), isoxml.ErrInvalidGrid, "zones are for type 1")

	_, err = type2.NewCells(nil)
	require.ErrorIs(t, err, isoxml.ErrInvalidGrid)
	_, err = (&isoxml.Grid{GridType: isoxml.GridTypeType2, TreatmentZoneCode: 9}).NewCells(task)
	require.ErrorIs(t, err, isoxml.ErrInvalidGrid)
	_, err = (&isoxml.Grid{GridType: isoxml.GridTypeType1, GridMaximumRow: 1 << 31, GridMaximumColumn: 1 << 31}).NewCells(task)
	require.ErrorIs(t, err, isoxml.ErrInvalidGrid)
}
