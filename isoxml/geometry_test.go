package isoxml_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

func c(east, north float64) isoxml.Coordinate {
	return isoxml.Coordinate{East: east, North: north}
}

func TestRing_Orientation(t *testing.T) {
	// A unit square, clockwise and not closed.
	cw := isoxml.Ring{c(0, 0), c(0, 1), c(1, 1), c(1, 0)}
	assert.InDelta(t, -1, cw.SignedArea(), 1e-12)
	assert.False(t, cw.IsCounterClockwise())

	closed := cw.Closed()
	assert.Equal(t, isoxml.Ring{c(0, 0), c(0, 1), c(1, 1), c(1, 0), c(0, 0)}, closed)
	assert.Len(t, cw, 4, "Closed must not change the receiver")
	assert.Equal(t, closed, closed.Closed())

	assert.Equal(t, closed, cw.Clockwise())
	ccw := cw.CounterClockwise()
	assert.Equal(t, isoxml.Ring{c(0, 0), c(1, 0), c(1, 1), c(0, 1), c(0, 0)}, ccw)
	assert.InDelta(t, 1, ccw.SignedArea(), 1e-12)
	assert.True(t, ccw.IsCounterClockwise())
	assert.Equal(t, ccw, ccw.CounterClockwise())
	assert.Equal(t, closed, ccw.Clockwise())
}

func TestRing_Validate(t *testing.T) {
	require.NoError(t, isoxml.Ring{c(0, 0), c(1, 0), c(1, 1)}.Validate())
	for name, ring := range map[string]isoxml.Ring{
		"two distinct": {c(0, 0), c(1, 1), c(0, 0), c(1, 1)},
		"collinear":    {c(0, 0), c(1, 1), c(2, 2)},
		"not finite":   {c(0, 0), c(1, 0), c(math.NaN(), 1)},
		"infinite":     {c(0, 0), c(1, 0), c(math.Inf(1), 1)},
		"empty":        nil,
	} {
		assert.ErrorIs(t, ring.Validate(), isoxml.ErrInvalidGeometry, name)
	}
}

func readSet(t *testing.T, dir string) *isoxml.TaskDataSet {
	t.Helper()
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, dir))
	require.NoError(t, err)
	return set
}

// TestPolygonGeometry_Synthetic checks the rings against IO-Tool's Java
// IsoXmlPolygonReader and ShpWriter, which produce the same vertices in
// shapefile orientation (exterior clockwise, holes counter-clockwise).
func TestPolygonGeometry_Synthetic(t *testing.T) {
	set := readSet(t, "synthetic-geometry")
	pfd := set.TaskData.Partfield[0]

	boundary, err := pfd.Polygon[0].Geometry(set)
	require.NoError(t, err)
	assert.Equal(t, isoxml.PolygonTypePartfieldBoundary, boundary.Type)
	assert.Equal(t, "Boundary", boundary.Designator)
	assert.Equal(t, "PLN1", boundary.Id)
	assert.Equal(t, uint64(60000), boundary.Area)
	assert.Equal(t, uint8(2), boundary.Colour)
	assert.Same(t, pfd.Polygon[0], boundary.Polygon)

	// The file lists the exterior clockwise, with a repeated point and
	// without closing it.
	require.Len(t, boundary.Exteriors, 1)
	assert.Equal(t, isoxml.Ring{c(8, 52), c(8.003, 52), c(8.003, 52.002), c(8, 52.002), c(8, 52.002), c(8, 52)},
		boundary.Exteriors[0])
	assert.Equal(t, isoxml.Ring{c(8, 52), c(8, 52.002), c(8, 52.002), c(8.003, 52.002), c(8.003, 52), c(8, 52)},
		boundary.Exteriors[0].Clockwise(), "IO-Tool's shapefile ring")

	// The file lists the hole counter-clockwise and closed.
	require.Len(t, boundary.Interiors, 1)
	assert.Equal(t, isoxml.Ring{c(8.001, 52.0005), c(8.001, 52.0015), c(8.002, 52.0015), c(8.002, 52.0005), c(8.001, 52.0005)},
		boundary.Interiors[0])
	assert.Equal(t, isoxml.Ring{c(8.001, 52.0005), c(8.002, 52.0005), c(8.002, 52.0015), c(8.001, 52.0015), c(8.001, 52.0005)},
		boundary.Interiors[0].CounterClockwise(), "IO-Tool's shapefile ring")

	// The third line string has two distinct points; IO-Tool drops it too.
	require.Len(t, boundary.Skipped, 1)
	assert.Equal(t, 2, boundary.Skipped[0].Index)
	assert.Same(t, pfd.Polygon[0].LineString[2], boundary.Skipped[0].LineString)
	require.ErrorIs(t, boundary.Skipped[0], isoxml.ErrInvalidGeometry)

	// The pond's exterior ring is a binary point file.
	pond, err := pfd.Polygon[1].Geometry(set)
	require.NoError(t, err)
	assert.Equal(t, isoxml.PolygonTypeObstacle, pond.Type)
	require.Len(t, pond.Exteriors, 1)
	assert.Equal(t, isoxml.Ring{c(8.0005, 52.001), c(8.0007, 52.001), c(8.0007, 52.0012), c(8.0005, 52.0012), c(8.0005, 52.001)},
		pond.Exteriors[0])
	assert.Empty(t, pond.Interiors)

	_, err = pfd.Polygon[1].Geometry(nil)
	require.ErrorIs(t, err, isoxml.ErrBinaryPoints)
}

func TestPolygonGeometry_FixturesWithHoles(t *testing.T) {
	set := readSet(t, "kverneland-imt-timelog")
	var holes []int
	for _, pfd := range set.TaskData.Partfield {
		for _, pln := range pfd.Polygon {
			g, err := pln.Geometry(nil)
			require.NoError(t, err, pfd.PartfieldId)
			assert.Empty(t, g.Skipped)
			for _, ring := range g.Exteriors {
				assertOrientedRing(t, ring, true)
			}
			for _, ring := range g.Interiors {
				assertOrientedRing(t, ring, false)
			}
			if pfd.PartfieldId == "PFD37" {
				for _, ring := range g.Interiors {
					holes = append(holes, len(ring))
				}
				assert.Len(t, g.Exteriors, 1)
				assert.Len(t, g.Exteriors[0], 11)
				assert.Equal(t, c(-50.5147241, -14.7682089), g.Exteriors[0][0])
			}
		}
	}
	assert.Equal(t, []int{7, 10, 12}, holes, "PFD37 has three holes; ring lengths include the closing point")
}

func assertOrientedRing(t *testing.T, ring isoxml.Ring, counterClockwise bool) {
	t.Helper()
	require.NoError(t, ring.Validate())
	assert.Equal(t, ring[0], ring[len(ring)-1], "ring is closed")
	assert.Equal(t, counterClockwise, ring.IsCounterClockwise())
}

func TestPolygonGeometry_NoExterior(t *testing.T) {
	pln := &isoxml.Polygon{PolygonType: isoxml.PolygonTypeObstacle, LineString: []*isoxml.LineString{
		{LinestringType: isoxml.LineStringTypePolygonInterior, Points: []*isoxml.Point{
			{PointNorth: 1, PointEast: 1}, {PointNorth: 1, PointEast: 2}, {PointNorth: 2, PointEast: 2},
		}},
		{LinestringType: isoxml.LineStringTypeFence},
	}}
	_, err := pln.Geometry(nil)
	require.ErrorIs(t, err, isoxml.ErrInvalidGeometry)
}

func TestLineStringAndPointGeometry(t *testing.T) {
	set := readSet(t, "synthetic-geometry")
	pfd := set.TaskData.Partfield[0]

	fence, err := pfd.LineString[0].Geometry(set)
	require.NoError(t, err)
	assert.Equal(t, isoxml.LineStringTypeFence, fence.Type)
	assert.Equal(t, "Fence", fence.Designator)
	assert.Equal(t, "LSG5", fence.Id)
	assert.Equal(t, uint64(500), fence.Width)
	assert.Equal(t, uint64(333), fence.Length)
	assert.Equal(t, uint8(3), fence.Colour)
	require.Len(t, fence.Points, 2)
	assert.Equal(t, int64(61000), fence.Points[0].Up)
	assert.Equal(t, int64(61500), fence.Points[1].Up)
	assert.Equal(t, uint8(4), fence.Points[1].Colour)
	assert.Equal(t, []isoxml.Coordinate{c(7.9995, 52), c(7.9995, 52.002)}, fence.Coordinates())

	gate, err := pfd.Point[0].Geometry(nil)
	require.NoError(t, err)
	require.Len(t, gate, 1)
	assert.Equal(t, isoxml.PointGeometry{
		Type:               isoxml.PointTypeFieldAccess,
		Designator:         "Gate",
		Id:                 "PNT1",
		North:              52.001,
		East:               7.9995,
		Up:                 61200,
		Colour:             5,
		HorizontalAccuracy: 0.02,
		VerticalAccuracy:   0.05,
		Point:              pfd.Point[0],
	}, gate[0])
	assert.Equal(t, c(7.9995, 52.001), gate[0].Coordinate())
}

func TestLineStringGeometry_DropsRepeatedCoordinates(t *testing.T) {
	lsg := &isoxml.LineString{LinestringType: isoxml.LineStringTypeTramLine, Points: []*isoxml.Point{
		{PointNorth: 1, PointEast: 1}, {PointNorth: 1, PointEast: 1}, {PointNorth: 2, PointEast: 1}, {PointNorth: 1, PointEast: 1},
	}}
	g, err := lsg.Geometry(nil)
	require.NoError(t, err)
	assert.Len(t, g.Points, 4)
	assert.Equal(t, []isoxml.Coordinate{c(1, 1), c(1, 2), c(1, 1)}, g.Coordinates())
}

// TestBinaryPoints_Synthetic checks the binary point file against what
// IO-Tool's Java Geo.readBinaryPoints reads from it.
func TestBinaryPoints_Synthetic(t *testing.T) {
	set := readSet(t, "synthetic-geometry")
	pnt := set.TaskData.Partfield[0].Polygon[1].LineString[0].Points[0]
	assert.Equal(t, isoxml.PointFieldType|isoxml.PointFieldNorth|isoxml.PointFieldEast|isoxml.PointFieldColour|
		isoxml.PointFieldHorizontalAccuracy|isoxml.PointFieldVerticalAccuracy, pnt.BinaryFields)

	points, err := set.ReadBinaryPoints(pnt)
	require.NoError(t, err)
	type row struct {
		north, east  float64
		colour       uint8
		hAcc, vAccur float64
	}
	want := []row{
		{52.001, 8.0005, 1, 0.02, 0.05},
		{52.001, 8.0007, 2, 0.025, 0.055},
		{52.0012, 8.0007, 3, 0.03, 0.06},
		{52.0012, 8.0005, 4, 0.035, 0.065},
	}
	require.Len(t, points, len(want))
	for i, p := range points {
		assert.Equal(t, isoxml.PointTypeObstacle, p.Type)
		assert.Equal(t, want[i], row{p.North, p.East, p.Colour, p.HorizontalAccuracy, p.VerticalAccuracy}, i)
		assert.Same(t, pnt, p.Point)
	}

	_, err = set.ReadBinaryPoints(&isoxml.Point{Filename: "PNT00099", BinaryFields: isoxml.PointFieldNorth})
	require.ErrorIs(t, err, isoxml.ErrMissingFile)
}

func TestDecodeBinaryPoints(t *testing.T) {
	pnt := &isoxml.Point{PointType: isoxml.PointTypeFlag, PointDesignator: "Stone", PointEast: 9.5, Filename: "PNT1",
		BinaryFields: isoxml.PointFieldNorth | isoxml.PointFieldUp}
	var buf bytes.Buffer
	for _, rec := range []struct {
		north int64
		up    int32
	}{{-123456789012345678, -1500}, {520000000000000001, 2000}} {
		require.NoError(t, binary.Write(&buf, binary.LittleEndian, rec))
	}

	points, err := isoxml.DecodeBinaryPoints(pnt, bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)
	require.Len(t, points, 2)
	assert.InDelta(t, -12.3456789012345678, points[0].North, 1e-15)
	assert.Equal(t, int64(-1500), points[0].Up)
	assert.Equal(t, int64(2000), points[1].Up)
	for _, p := range points {
		assert.Equal(t, isoxml.PointTypeFlag, p.Type)
		assert.Equal(t, "Stone", p.Designator)
		assert.InDelta(t, 9.5, p.East, 0)
	}

	_, err = isoxml.DecodeBinaryPoints(pnt, bytes.NewReader(buf.Bytes()[:buf.Len()-1]))
	require.ErrorIs(t, err, isoxml.ErrInvalidBinaryPoints)

	_, err = isoxml.DecodeBinaryPoints(&isoxml.Point{Filename: "PNT2"}, bytes.NewReader(nil))
	require.ErrorIs(t, err, isoxml.ErrInvalidBinaryPoints)
}

func TestPoint_BinaryRoundTrip(t *testing.T) {
	const doc = `<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
		`<PFD A="PFD1" C="F" D="1"><PNT A="" B="Row" C="" D="" E="250" H="" J="PNT00001" K="40"/>` +
		`<PNT A="2" C="52.1" D="8.1"/></PFD></ISO11783_TaskData>`
	td, err := isoxml.UnmarshalTaskData([]byte(doc))
	require.NoError(t, err)
	binaryPoint, plainPoint := td.Partfield[0].Point[0], td.Partfield[0].Point[1]
	assert.Equal(t, isoxml.PointFieldType|isoxml.PointFieldNorth|isoxml.PointFieldEast|isoxml.PointFieldHorizontalAccuracy,
		binaryPoint.BinaryFields)
	assert.Zero(t, plainPoint.BinaryFields)

	out, err := isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.Contains(t, string(out), `<PNT A="" B="Row" C="" D="" E="250" H="" J="PNT00001" K="40"></PNT>`)
	assert.Contains(t, string(out), `<PNT A="2" C="52.1" D="8.1"></PNT>`)

	again, err := isoxml.UnmarshalTaskData(out)
	require.NoError(t, err)
	assert.Equal(t, td.Partfield[0].Point, again.Partfield[0].Point)

	// A Point built in code writes its values unless BinaryFields says otherwise.
	built := &isoxml.ISO11783TaskData{Partfield: []*isoxml.Partfield{{PartfieldId: "PFD1", Point: []*isoxml.Point{
		{PointType: isoxml.PointTypeOther, PointNorth: 52, PointEast: 8, Filename: "PNT00002"},
		{PointType: isoxml.PointTypeOther, Filename: "PNT00003", BinaryFields: isoxml.PointFieldNorth | isoxml.PointFieldEast},
	}}}}
	out, err = isoxml.MarshalTaskData(built)
	require.NoError(t, err)
	assert.Contains(t, string(out), `<PNT A="2" C="52" D="8" J="PNT00002"></PNT>`)
	assert.Contains(t, string(out), `<PNT A="2" C="" D="" J="PNT00003"></PNT>`)
	assert.Equal(t, 2, strings.Count(string(out), "<PNT "))
}

func TestBinaryPointFiles(t *testing.T) {
	set := readSet(t, "synthetic-geometry")
	grids := set.BinaryFiles()
	require.Len(t, grids, 1, "BinaryFiles keeps listing TLG and grid files only")
	assert.Equal(t, isoxml.BinaryFileKindGrid, grids[0].Kind)

	refs := set.BinaryPointFiles()
	require.Len(t, refs, 1)
	pnt := refs[0]
	assert.Equal(t, isoxml.BinaryFileKindPoint, pnt.Kind)
	assert.Equal(t, "PNT00001", pnt.Name)
	assert.Equal(t, "PNT00001.BIN", pnt.BinaryPath)
	assert.Nil(t, pnt.Task)
	assert.Same(t, set.TaskData.Partfield[0].Polygon[1].LineString[0].Points[0], pnt.Point)
	assert.Empty(t, pnt.HeaderPath)
}

func TestBinaryPointFiles_EveryContainer(t *testing.T) {
	pnt := func(n string) string { return `<PNT A="" C="" D="" J="` + n + `"/>` }
	lsg := func(n string) string { return `<LSG A="1">` + pnt(n) + `</LSG>` }
	doc := `<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
		`<PFD A="PFD1" C="F" D="1"><PLN A="1">` + lsg("PNT00001") + `</PLN>` + lsg("PNT00002") + pnt("PNT00003") +
		`<PNT A="2" C="1" D="1"/>` +
		`<GGP A="GGP1"><GPN A="GPN1" C="1"><LSG A="5">` + pnt("PNT00004") + `</LSG><PLN A="1">` + lsg("PNT00005") + `</PLN></GPN>` +
		`<PLN A="1">` + lsg("PNT00006") + `</PLN></GGP></PFD>` +
		`<TSK A="TSK1" G="1"><TZN A="1"><PLN A="2">` + lsg("PNT00007") + `</PLN></TZN></TSK>` +
		`</ISO11783_TaskData>`
	set, err := isoxml.ReadTaskDataSet(fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(doc)},
		"PNT00001.BIN": {Data: []byte{}},
	})
	require.NoError(t, err)
	var names []string
	for _, ref := range set.BinaryPointFiles() {
		names = append(names, ref.Name+" "+ref.BinaryPath)
		if ref.Name == "PNT00007" {
			assert.Same(t, set.TaskData.Task[0], ref.Task)
		} else {
			assert.Nil(t, ref.Task)
		}
	}
	assert.Equal(t, []string{
		"PNT00007 ", "PNT00001 PNT00001.BIN", "PNT00002 ", "PNT00003 ", "PNT00005 ", "PNT00004 ", "PNT00006 ",
	}, names)
}

func TestPolygonGeometry_SkipsUnreadableBinaryRing(t *testing.T) {
	doc := `<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1"><PFD A="PFD1" C="F" D="1">` +
		`<PLN A="1"><LSG A="1"><PNT A="2" C="0" D="0"/><PNT A="2" C="0" D="1"/><PNT A="2" C="1" D="1"/></LSG>` +
		`<LSG A="2"><PNT A="" C="" D="" J="PNT00001"/></LSG></PLN></PFD></ISO11783_TaskData>`
	set, err := isoxml.ReadTaskDataSet(fstest.MapFS{"TASKDATA.XML": {Data: []byte(doc)}})
	require.NoError(t, err)
	g, err := set.TaskData.Partfield[0].Polygon[0].Geometry(set)
	require.NoError(t, err)
	assert.Len(t, g.Exteriors, 1)
	assert.Empty(t, g.Interiors)
	require.Len(t, g.Skipped, 1)
	assert.Equal(t, 1, g.Skipped[0].Index)
	require.ErrorIs(t, g.Skipped[0], isoxml.ErrMissingFile)
}

func TestReadBinaryPoints_MaxBinaryBytes(t *testing.T) {
	dir := filepath.Join(fixtureRoot, "synthetic-geometry")
	set, err := isoxml.ReadTaskDataSetDir(dir, isoxml.WithMaxBinaryBytes(87))
	require.NoError(t, err)
	pnt := set.TaskData.Partfield[0].Polygon[1].LineString[0].Points[0]
	_, err = set.ReadBinaryPoints(pnt)
	require.ErrorIs(t, err, isoxml.ErrSetTooLarge)
	assert.Contains(t, err.Error(), "PNT00001")

	task := set.TaskData.Task[0]
	_, err = set.ReadGrid(task, task.Grid[0])
	require.NoError(t, err, "the 12-byte grid is within the limit")

	set, err = isoxml.ReadTaskDataSetDir(dir, isoxml.WithMaxBinaryBytes(88))
	require.NoError(t, err)
	points, err := set.ReadBinaryPoints(pnt)
	require.NoError(t, err)
	assert.Len(t, points, 4)
}
