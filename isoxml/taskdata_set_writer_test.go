package isoxml_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

func canonical(t *testing.T, data []byte) string {
	t.Helper()
	out, err := isoxml.CanonicalXML(bytes.NewReader(data))
	require.NoError(t, err)
	return string(out)
}

// anyElement is a generic XML element for building expected documents.
type anyElement struct {
	XMLName  xml.Name
	Attrs    []xml.Attr    `xml:",any,attr"`
	Children []*anyElement `xml:",any"`
}

// mergedTaskData returns a fixture's TASKDATA.XML with every XFR element
// replaced by the content of the external file it names: what reading the
// set merges into TaskData.
func mergedTaskData(t *testing.T, dir string) []byte {
	t.Helper()
	parse := func(name string) *anyElement {
		data, err := os.ReadFile(findFile(t, filepath.Join(fixtureRoot, dir), name))
		require.NoError(t, err)
		var el anyElement
		require.NoError(t, isoxml.NewXMLDecoder(bytes.NewReader(data)).Decode(&el))
		return &el
	}
	root := parse("TASKDATA.XML")
	var children []*anyElement
	var external []*anyElement
	for _, c := range root.Children {
		if c.XMLName.Local != "XFR" {
			children = append(children, c)
			continue
		}
		for _, a := range c.Attrs {
			if a.Name.Local == "A" {
				external = append(external, parse(a.Value+".XML").Children...)
			}
		}
	}
	children = append(children, external...)
	root.Children = children
	out, err := xml.Marshal(root)
	require.NoError(t, err)
	return out
}

// writtenFiles returns the files of a zip by name.
func writtenFiles(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	files := map[string][]byte{}
	for _, f := range zr.File {
		r, err := f.Open()
		require.NoError(t, err)
		content, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		files[f.Name] = content
	}
	return files
}

// TestWriteTaskDataSet_RoundTripsEveryFixture reads every fixture and
// writes it again: TASKDATA.XML and LINKLIST.XML have the canonical form of
// the files read (with the external files merged in), and the time log
// headers and binary files are the same bytes.
func TestWriteTaskDataSet_RoundTripsEveryFixture(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fx.dir))
			require.NoError(t, err)
			var buf bytes.Buffer
			require.NoError(t, set.WriteZip(&buf))
			files := writtenFiles(t, buf.Bytes())

			assert.Equal(t, canonical(t, mergedTaskData(t, fx.dir)), canonical(t, files["TASKDATA.XML"]))
			if set.LinkList != nil {
				original, err := os.ReadFile(filepath.Join(fixtureRoot, fx.dir, "LINKLIST.XML"))
				require.NoError(t, err)
				assert.Equal(t, canonical(t, original), canonical(t, files["LINKLIST.XML"]))
			}
			copied := 0
			for name, data := range files {
				if name == "TASKDATA.XML" || name == "LINKLIST.XML" {
					continue
				}
				original, err := os.ReadFile(findFile(t, filepath.Join(fixtureRoot, fx.dir), name))
				require.NoError(t, err, name)
				assert.Equal(t, original, data, name)
				copied++
			}
			assert.Equal(t, companionFiles(t, fx.dir), copied, "every TLG, grid and binary point file is copied")

			// Writing is stable: the written set, read and written again,
			// gives the same TASKDATA.XML. (The first write may round
			// coordinates to nine fraction digits, so the models of the
			// fixture and of the written set can differ there.)
			again, err := isoxml.ReadTaskDataSetZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			require.NoError(t, err)
			second, err := isoxml.MarshalTaskData(again.TaskData)
			require.NoError(t, err)
			assert.Equal(t, string(files["TASKDATA.XML"]), string(second))
		})
	}
}

// companionFiles counts the files of a fixture other than TASKDATA.XML,
// LINKLIST.XML and the external XML files.
func companionFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(fixtureRoot, dir))
	require.NoError(t, err)
	n := 0
	for _, e := range entries {
		name := strings.ToUpper(e.Name())
		if strings.HasPrefix(name, "TLG") || strings.HasPrefix(name, "GRD") || strings.HasPrefix(name, "PNT") {
			n++
		}
	}
	return n
}

// TestMarshalTimeLogHeader_RoundTripsEveryFixture writes every fixture TLG
// header again from its parsed form.
func TestMarshalTimeLogHeader_RoundTripsEveryFixture(t *testing.T) {
	headers := 0
	for _, fx := range fixtures {
		set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fx.dir))
		require.NoError(t, err)
		for _, ref := range set.BinaryFiles() {
			if ref.Kind != isoxml.BinaryFileKindTimeLog || slices.Contains(fx.brokenTimeLogHeaders, ref.Name) {
				continue
			}
			original, err := os.ReadFile(filepath.Join(fixtureRoot, fx.dir, ref.HeaderPath))
			require.NoError(t, err)
			header, err := isoxml.ParseTimeLogHeader(bytes.NewReader(original))
			require.NoError(t, err, ref.Name)
			written, err := isoxml.MarshalTimeLogHeader(header)
			require.NoError(t, err)
			assert.Equal(t, canonical(t, original), canonical(t, written), "%s/%s", fx.dir, ref.Name)

			again, err := isoxml.ParseTimeLogHeader(bytes.NewReader(written))
			require.NoError(t, err)
			assert.Equal(t, header, again)
			headers++
		}
	}
	assert.Equal(t, 25, headers, "kverneland 1, synthetic-timelog 2, synthetic-efdi-to-isoxml 2 and cci 20 of 21")
}

func TestWriteTaskDataSet_Dir(t *testing.T) {
	set := readSet(t, "deutz-fahr-external-files")
	dir := filepath.Join(t.TempDir(), "TASKDATA")
	require.NoError(t, set.WriteDir(dir))

	again, err := isoxml.ReadTaskDataSetDir(dir)
	require.NoError(t, err)
	written, err := os.ReadFile(filepath.Join(dir, "TASKDATA.XML"))
	require.NoError(t, err)
	assert.Equal(t, canonical(t, mergedTaskData(t, "deutz-fahr-external-files")), canonical(t, written))
	assert.Equal(t, set.LinkList, again.LinkList)
	assert.Empty(t, again.ExternalFiles, "the external files are merged into TASKDATA.XML")

	// The directory writer does not overwrite.
	require.ErrorIs(t, set.WriteDir(dir), isoxml.ErrWritingFile)
	_, err = isoxml.NewDirSetWriter("")
	require.ErrorIs(t, err, isoxml.ErrFilePathEmpty)
}

func TestSetWriter_Files(t *testing.T) {
	var buf bytes.Buffer
	w := isoxml.NewZipSetWriter(&buf)
	f, err := w.Create("TLG00001.BIN")
	require.NoError(t, err)

	_, err = w.Create("OTHER.BIN")
	require.ErrorIs(t, err, isoxml.ErrFileOpen, "one file at a time")
	require.ErrorIs(t, w.Close(), isoxml.ErrFileOpen)

	_, err = f.Write([]byte{1, 2, 3})
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.NoError(t, f.Close(), "closing twice is harmless")
	_, err = f.Write([]byte{4})
	require.ErrorIs(t, err, isoxml.ErrWritingFile, "a closed file takes no bytes")

	for _, name := range []string{"tlg00001.bin", "", "..", "dir/TLG00002.BIN", `dir\TLG00002.BIN`} {
		_, err = w.Create(name)
		require.ErrorIs(t, err, isoxml.ErrInvalidFileName, name)
	}
	require.ErrorIs(t, w.WriteGrid(&isoxml.GridCells{Grid: &isoxml.Grid{}}), isoxml.ErrInvalidFileName)
	_, err = w.CreateTimeLog(&isoxml.TimeLog{}, &isoxml.TimeLogHeader{})
	require.ErrorIs(t, err, isoxml.ErrInvalidFileName)
	require.NoError(t, w.Close())

	assert.Equal(t, map[string][]byte{"TLG00001.BIN": {1, 2, 3}}, writtenFiles(t, buf.Bytes()))
}

// TestSetWriter_BuildsASet writes a set from scratch: a task with a time
// log and a type 2 grid, with allocated IDs and file names, and reads it
// back.
func TestSetWriter_BuildsASet(t *testing.T) {
	td := &isoxml.ISO11783TaskData{
		VersionMajorAttr: isoxml.VersionMajorE2FDIS, VersionMinorAttr: "3",
		ManagementSoftwareManufacturerAttr: "isoxml-go test", ManagementSoftwareVersionAttr: "1",
		DataTransferOriginAttr: isoxml.DataTransferOriginFMIS,
	}
	ids := isoxml.NewIDAllocator(td.DataTransferOriginAttr)
	dvcID, err := ids.Next("DVC")
	require.NoError(t, err)
	detID, err := ids.Next("DET")
	require.NoError(t, err)
	td.Device = []*isoxml.Device{{
		DeviceId: dvcID, ClientNAME: "A00086000DF95589", DeviceStructureLabel: "01", DeviceLocalizationLabel: "FF000000406564",
		DeviceElement: []*isoxml.DeviceElement{{DeviceElementId: detID, DeviceElementObjectId: 1, DeviceElementType: "1"}},
	}}
	tlg := &isoxml.TimeLog{TimeLogType: isoxml.TimeLogTypeBinary1}
	grid := &isoxml.Grid{GridMinimumNorthPosition: 52, GridMinimumEastPosition: 8, GridCellNorthSize: 0.001,
		GridCellEastSize: 0.002, GridMaximumColumn: 3, GridMaximumRow: 2, GridType: isoxml.GridTypeType2, TreatmentZoneCode: 1}
	task := &isoxml.Task{TaskStatus: isoxml.TaskStatusCompleted, TimeLog: []*isoxml.TimeLog{tlg}, Grid: []*isoxml.Grid{grid},
		TreatmentZone: []*isoxml.TreatmentZone{{TreatmentZoneCode: 1, ProcessDataVariable: []*isoxml.ProcessDataVariable{
			{ProcessDataDDI: "0001"}, {ProcessDataDDI: "0006"},
		}}}}
	td.Task = []*isoxml.Task{task}
	require.NoError(t, ids.AssignIDs(td))
	assert.Equal(t, "TSK1", task.TaskId)
	assert.Equal(t, "TLG00001", tlg.Filename)
	assert.Equal(t, "GRD00001", grid.Filename)

	var buf bytes.Buffer
	w := isoxml.NewZipSetWriter(&buf)
	header := &isoxml.TimeLogHeader{Logged: isoxml.PositionFieldNorth | isoxml.PositionFieldEast,
		DataLogValues: []*isoxml.DataLogValue{{ProcessDataDDI: "0043", DeviceElementIdRef: detID}}}
	enc, err := w.CreateTimeLog(tlg, header)
	require.NoError(t, err)
	records := []*isoxml.TimeLogRecord{
		{HasTime: true, Time: isoxml.TimeLogTime{Days: 16950, Milliseconds: 1000},
			Position: isoxml.TimeLogPosition{Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast, North: 52.5, East: 8.25},
			Values:   []isoxml.TimeLogValue{{Index: 0, DDI: 0x43, Raw: 3000}}},
		{HasTime: true, Time: isoxml.TimeLogTime{Days: 16950, Milliseconds: 2000},
			Position: isoxml.TimeLogPosition{Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast, North: -33.9, East: 18.4}},
	}
	for _, rec := range records {
		require.NoError(t, enc.Encode(rec))
	}
	require.NoError(t, enc.Close())
	tlg.Filelength = uint64(enc.Written())
	assert.Equal(t, int64(2*(6+8+1)+5), enc.Written())

	cells, err := grid.NewCells(task)
	require.NoError(t, err)
	require.NoError(t, cells.SetValues(1, 2, 100, -5))
	require.NoError(t, w.WriteGrid(cells))
	require.NoError(t, w.WriteTaskData(td))
	require.NoError(t, w.Close())

	set, err := isoxml.ReadTaskDataSetZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	assert.Equal(t, uint64(35), set.TaskData.Task[0].TimeLog[0].Filelength)
	refs := set.BinaryFiles()
	require.Len(t, refs, 2)
	dec, err := set.OpenTimeLog(&refs[0])
	require.NoError(t, err)
	defer dec.Close()
	var got []*isoxml.TimeLogRecord
	for rec, err := range dec.Records() {
		require.NoError(t, err)
		rec.Offset = 0
		got = append(got, rec)
	}
	assert.Equal(t, records, got)

	read, err := set.ReadGrid(set.TaskData.Task[0], set.TaskData.Task[0].Grid[0])
	require.NoError(t, err)
	assert.Equal(t, int64(-5), read.Cell(1, 2).Values[1].Value)
	assert.Equal(t, int64(0), read.Cell(0, 0).Values[0].Value)
}

func TestWriteTaskDataSet_CopiesAttachedFiles(t *testing.T) {
	const doc = `<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
		`<AFE A="NOTES.TXT" B="1" C="" D="1"/><AFE A="MISSING.TXT" B="1" C="" D="1"/></ISO11783_TaskData>`
	set, err := isoxml.ReadTaskDataSet(mapFSOf(map[string][]byte{
		"TASKDATA/TASKDATA.XML": []byte(doc), "TASKDATA/notes.txt": []byte("hello"),
	}))
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, set.WriteZip(&buf))
	files := writtenFiles(t, buf.Bytes())
	assert.Equal(t, []byte("hello"), files["NOTES.TXT"], "named as the AFE names it")
	assert.Len(t, files, 2, "a missing attached file is skipped")
}
