package isoxml

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// ErrInvalidGrid means that a grid file does not match its GRD element or
// the treatment zones of its Task.
var ErrInvalidGrid = errors.New("invalid grid")

const (
	gridType1CellBytes  = 1 // a treatment zone code
	gridType2ValueBytes = 4 // a signed process data value
)

// GridCells is a decoded grid file. Cells are stored row by row, starting
// with the southernmost row and, in each row, the westernmost cell.
type GridCells struct {
	Grid    *Grid
	Task    *Task
	Rows    int
	Columns int
	// TreatmentZone is, for a type 2 grid, the zone that Grid.TreatmentZoneCode
	// refers to. Its process data variables give the meaning of a cell's
	// values, in order. It is nil for a type 1 grid.
	TreatmentZone *TreatmentZone

	data  []byte
	zones [math.MaxUint8 + 1]*TreatmentZone // type 1: zones by code
}

// GridCell is one cell of a grid.
type GridCell struct {
	Row    int
	Column int
	// TreatmentZone is the zone the cell refers to (type 1), or the template
	// zone of the grid (type 2).
	TreatmentZone *TreatmentZone
	// Values are one value per process data variable of TreatmentZone, in
	// order: the variable's ProcessDataValue for a type 1 grid, the cell's
	// value from the file for a type 2 grid. Nested variables are not
	// included.
	Values []GridValue
}

// GridValue is a process data value of a grid cell, unscaled.
type GridValue struct {
	ProcessDataVariable *ProcessDataVariable
	Value               int64
}

// GridBounds is the area of a grid cell in decimal degrees.
type GridBounds struct {
	MinNorth float64
	MinEast  float64
	MaxNorth float64
	MaxEast  float64
}

// Ring returns the bounds as a closed counter-clockwise ring that starts at
// the south-west corner.
func (b GridBounds) Ring() Ring {
	return Ring{
		{East: b.MinEast, North: b.MinNorth},
		{East: b.MaxEast, North: b.MinNorth},
		{East: b.MaxEast, North: b.MaxNorth},
		{East: b.MinEast, North: b.MaxNorth},
		{East: b.MinEast, North: b.MinNorth},
	}
}

// DecodeCells decodes the grid file of g, read from r. task is the Task
// that holds g; its treatment zones give the meaning of the cells.
//
// A type 1 grid holds one byte per cell, the code of a TreatmentZone of
// task. A type 2 grid holds, per cell, one signed 32-bit little-endian value
// per process data variable of the zone that g.TreatmentZoneCode refers to.
// Every direct variable of that zone counts, whatever its ProcessDataValue;
// IO-Tool's Java code counted only those with a value of 0, which gives the
// same result for every fixture of this repository.
// Unlike IO-Tool, which keeps the complete cells of a short file and ignores
// extra bytes, the file must have exactly the size that g's row and column
// counts imply,
// and every code of a type 1 grid must name a zone of task; otherwise the
// error wraps ErrInvalidGrid.
func (g *Grid) DecodeCells(task *Task, r io.Reader) (*GridCells, error) {
	if task == nil {
		return nil, fmt.Errorf("%w: %s: no task", ErrInvalidGrid, g.Filename)
	}
	c := &GridCells{Grid: g, Task: task}
	cellBytes, err := c.prepare()
	if err != nil {
		return nil, err
	}
	want, ok := gridFileSize(g.GridMaximumRow, g.GridMaximumColumn, cellBytes)
	if !ok {
		return nil, fmt.Errorf("%w: %s: %d rows and %d columns are too many", ErrInvalidGrid, g.Filename,
			g.GridMaximumRow, g.GridMaximumColumn)
	}
	c.Rows, c.Columns = int(g.GridMaximumRow), int(g.GridMaximumColumn) //nolint:gosec // gridFileSize bounds both
	c.data, err = io.ReadAll(io.LimitReader(r, want+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrReadingFile, g.Filename, err)
	}
	if int64(len(c.data)) != want {
		return nil, fmt.Errorf("%w: %s: file has %s bytes, %d rows and %d columns of %d bytes need %d",
			ErrInvalidGrid, g.Filename, sizeText(len(c.data), want), c.Rows, c.Columns, cellBytes, want)
	}
	if g.GridType == GridTypeType1 {
		for i, code := range c.data {
			if c.zones[code] == nil {
				return nil, fmt.Errorf("%w: %s: cell at row %d, column %d refers to treatment zone %d, which task %s lacks",
					ErrInvalidGrid, g.Filename, i/c.Columns, i%c.Columns, code, task.TaskId)
			}
		}
	}
	return c, nil
}

// prepare looks up the treatment zones and returns the bytes per cell.
func (c *GridCells) prepare() (int, error) {
	g := c.Grid
	switch g.GridType {
	case GridTypeType1:
		// A later zone with the same code wins, as in IO-Tool.
		for _, tzn := range c.Task.TreatmentZone {
			c.zones[tzn.TreatmentZoneCode] = tzn
		}
		if len(c.Task.TreatmentZone) == 0 {
			return 0, fmt.Errorf("%w: %s: task %s has no treatment zones for a type 1 grid", ErrInvalidGrid, g.Filename, c.Task.TaskId)
		}
		return gridType1CellBytes, nil
	case GridTypeType2:
		for _, tzn := range c.Task.TreatmentZone {
			if tzn.TreatmentZoneCode == g.TreatmentZoneCode {
				c.TreatmentZone = tzn
				break
			}
		}
		if c.TreatmentZone == nil {
			return 0, fmt.Errorf("%w: %s: task %s has no treatment zone %d", ErrInvalidGrid, g.Filename, c.Task.TaskId, g.TreatmentZoneCode)
		}
		if len(c.TreatmentZone.ProcessDataVariable) == 0 {
			return 0, fmt.Errorf("%w: %s: treatment zone %d has no process data variables", ErrInvalidGrid, g.Filename,
				g.TreatmentZoneCode)
		}
		return gridType2ValueBytes * len(c.TreatmentZone.ProcessDataVariable), nil
	default:
		return 0, fmt.Errorf("%w: %s: unknown grid type %q", ErrInvalidGrid, g.Filename, g.GridType)
	}
}

// gridFileSize returns rows·columns·cellBytes, or false when it exceeds
// what a file can hold or the counts exceed an int.
func gridFileSize(rows, columns uint64, cellBytes int) (int64, bool) {
	const maxSize = math.MaxInt64 / 2
	if rows > math.MaxInt32 || columns > math.MaxInt32 {
		return 0, false
	}
	per := uint64(cellBytes) //nolint:gosec // cellBytes is positive
	if per == 0 || rows*columns > maxSize/per {
		return 0, false
	}
	return int64(rows * columns * per), true //nolint:gosec // bounded by maxSize above
}

func sizeText(have int, want int64) string {
	if int64(have) > want {
		return "more than " + fmt.Sprint(want)
	}
	return fmt.Sprint(have)
}

// Cell returns the cell at row and column. Row 0 is the southernmost row
// and column 0 the westernmost column. It panics when row or column is out
// of range.
func (c *GridCells) Cell(row, column int) GridCell {
	if row < 0 || row >= c.Rows || column < 0 || column >= c.Columns {
		panic(fmt.Sprintf("isoxml: grid cell (%d, %d) out of range %d×%d", row, column, c.Rows, c.Columns))
	}
	index := row*c.Columns + column
	cell := GridCell{Row: row, Column: column}
	if c.Grid.GridType == GridTypeType1 {
		cell.TreatmentZone = c.zones[c.data[index]]
		for _, pdv := range cell.TreatmentZone.ProcessDataVariable {
			cell.Values = append(cell.Values, GridValue{ProcessDataVariable: pdv, Value: pdv.ProcessDataValue})
		}
		return cell
	}
	cell.TreatmentZone = c.TreatmentZone
	pdvs := c.TreatmentZone.ProcessDataVariable
	b := c.data[index*gridType2ValueBytes*len(pdvs):]
	cell.Values = make([]GridValue, len(pdvs))
	for i, pdv := range pdvs {
		v := int32(binary.LittleEndian.Uint32(b[i*gridType2ValueBytes:])) //nolint:gosec // two's complement reinterpretation of a signed value
		cell.Values[i] = GridValue{ProcessDataVariable: pdv, Value: int64(v)}
	}
	return cell
}

// Bounds returns the area of the cell at row and column, computed as IO-Tool
// does from the grid's minimum position and cell sizes.
func (c *GridCells) Bounds(row, column int) GridBounds {
	g := c.Grid
	minNorth := float64(g.GridMinimumNorthPosition) + float64(row)*g.GridCellNorthSize
	minEast := float64(g.GridMinimumEastPosition) + float64(column)*g.GridCellEastSize
	return GridBounds{
		MinNorth: minNorth,
		MinEast:  minEast,
		MaxNorth: minNorth + g.GridCellNorthSize,
		MaxEast:  minEast + g.GridCellEastSize,
	}
}

// NewCells returns cells for writing the grid file of g, which task holds:
// every cell of a type 1 grid refers to treatment zone code 0 and every
// value of a type 2 grid is 0 until set. The grid must have the type,
// row and column counts and, for type 2, the TreatmentZoneCode it will be
// written with. The cells are held in memory, rows·columns·bytes per cell,
// as DecodeCells holds them; check the counts of an untrusted Grid first.
func (g *Grid) NewCells(task *Task) (*GridCells, error) {
	if task == nil {
		return nil, fmt.Errorf("%w: %s: no task", ErrInvalidGrid, g.Filename)
	}
	c := &GridCells{Grid: g, Task: task}
	cellBytes, err := c.prepare()
	if err != nil {
		return nil, err
	}
	size, ok := gridFileSize(g.GridMaximumRow, g.GridMaximumColumn, cellBytes)
	if !ok || size > math.MaxInt {
		return nil, fmt.Errorf("%w: %s: %d rows and %d columns are too many", ErrInvalidGrid, g.Filename,
			g.GridMaximumRow, g.GridMaximumColumn)
	}
	c.Rows, c.Columns = int(g.GridMaximumRow), int(g.GridMaximumColumn) //nolint:gosec // gridFileSize bounds both
	c.data = make([]byte, size)
	return c, nil
}

// SetTreatmentZone sets the cell at row and column of a type 1 grid to the
// zone with the given code. The zone must be one of the task's.
func (c *GridCells) SetTreatmentZone(row, column int, code uint8) error {
	if c.Grid.GridType != GridTypeType1 {
		return fmt.Errorf("%w: %s: treatment zone codes are for type 1 grids", ErrInvalidGrid, c.Grid.Filename)
	}
	if err := c.checkCell(row, column); err != nil {
		return err
	}
	if c.zones[code] == nil {
		return fmt.Errorf("%w: %s: task %s has no treatment zone %d", ErrInvalidGrid, c.Grid.Filename, c.Task.TaskId, code)
	}
	c.data[row*c.Columns+column] = code
	return nil
}

// SetValues sets the values of the cell at row and column of a type 2
// grid, one per process data variable of the grid's treatment zone, in
// order.
func (c *GridCells) SetValues(row, column int, values ...int32) error {
	if c.Grid.GridType != GridTypeType2 {
		return fmt.Errorf("%w: %s: cell values are for type 2 grids", ErrInvalidGrid, c.Grid.Filename)
	}
	if err := c.checkCell(row, column); err != nil {
		return err
	}
	pdvs := len(c.TreatmentZone.ProcessDataVariable)
	if len(values) != pdvs {
		return fmt.Errorf("%w: %s: %d values for %d process data variables", ErrInvalidGrid, c.Grid.Filename, len(values), pdvs)
	}
	b := c.data[(row*c.Columns+column)*gridType2ValueBytes*pdvs:]
	for i, v := range values {
		binary.LittleEndian.PutUint32(b[i*gridType2ValueBytes:], uint32(v)) //nolint:gosec // two's complement of a signed value
	}
	return nil
}

func (c *GridCells) checkCell(row, column int) error {
	if row < 0 || row >= c.Rows || column < 0 || column >= c.Columns {
		return fmt.Errorf("%w: %s: cell (%d, %d) out of range %d×%d", ErrInvalidGrid, c.Grid.Filename, row, column, c.Rows, c.Columns)
	}
	return nil
}

// WriteTo writes the grid file: the cells row by row, starting with the
// southernmost row, in the layout DecodeCells reads. A type 1 grid fails
// with ErrInvalidGrid while a cell refers to a zone the task lacks.
func (c *GridCells) WriteTo(w io.Writer) (int64, error) {
	if c.Grid.GridType == GridTypeType1 {
		for i, code := range c.data {
			if c.zones[code] == nil {
				return 0, fmt.Errorf("%w: %s: cell at row %d, column %d refers to treatment zone %d, which task %s lacks",
					ErrInvalidGrid, c.Grid.Filename, i/c.Columns, i%c.Columns, code, c.Task.TaskId)
			}
		}
	}
	n, err := w.Write(c.data)
	if err != nil {
		return int64(n), fmt.Errorf("%w: %s: %w", ErrWritingFile, c.Grid.Filename, err)
	}
	return int64(n), nil
}
