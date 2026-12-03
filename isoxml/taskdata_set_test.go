package isoxml_test

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// fixtureFiles returns the files of a fixture directory keyed by the name
// that rename gives them.
func fixtureFiles(t *testing.T, dir string, rename func(string) string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(fixtureRoot, dir))
	require.NoError(t, err)
	files := map[string][]byte{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(fixtureRoot, dir, e.Name()))
		require.NoError(t, err)
		files[rename(e.Name())] = data
	}
	return files
}

func keepName(name string) string { return name }

func zipOf(t *testing.T, files map[string][]byte) *isoxml.TaskDataSet {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		require.NoError(t, err)
		_, err = f.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	set, err := isoxml.ReadTaskDataSetZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	return set
}

func mapFSOf(files map[string][]byte) fstest.MapFS {
	m := fstest.MapFS{}
	for name, data := range files {
		m[name] = &fstest.MapFile{Data: data}
	}
	return m
}

// TestReadTaskDataSet_SourcesAgree reads every fixture from a directory, an
// fs.FS and a zip and expects the same model from each.
func TestReadTaskDataSet_SourcesAgree(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			fromDir, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fx.dir))
			require.NoError(t, err)

			files := fixtureFiles(t, fx.dir, keepName)
			fromFS, err := isoxml.ReadTaskDataSet(mapFSOf(files))
			require.NoError(t, err)
			fromZip := zipOf(t, files)

			for _, other := range []*isoxml.TaskDataSet{fromFS, fromZip} {
				assert.Equal(t, fromDir.TaskData, other.TaskData)
				assert.Equal(t, fromDir.LinkList, other.LinkList)
				assert.Equal(t, fromDir.ExternalFiles, other.ExternalFiles)
				assert.Equal(t, fromDir.TaskDataPath, other.TaskDataPath)
				assert.Equal(t, fromDir.BinaryFiles(), other.BinaryFiles())
			}
		})
	}
}

// TestReadTaskDataSet_NestedAndCaseInsensitive puts a fixture into a
// sub-directory of a zip with lower-case file names, as some exports do.
func TestReadTaskDataSet_NestedAndCaseInsensitive(t *testing.T) {
	for _, dir := range []string{"deutz-fahr-external-files", "kverneland-imt-timelog", "synthetic-latin1"} {
		t.Run(dir, func(t *testing.T) {
			flat, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, dir))
			require.NoError(t, err)

			files := fixtureFiles(t, dir, func(name string) string {
				return "Export/Betrieb/" + strings.ToLower(name)
			})
			// A deeper TASKDATA.XML must not shadow the one closer to the root.
			files["Export/Betrieb/backup/TASKDATA.XML"] = []byte("not xml")
			nested := zipOf(t, files)

			assert.Equal(t, "Export/Betrieb/taskdata.xml", nested.TaskDataPath)
			assert.Equal(t, flat.TaskData, nested.TaskData)
			assert.Equal(t, flat.LinkList, nested.LinkList)

			flatRefs, nestedRefs := flat.BinaryFiles(), nested.BinaryFiles()
			require.Len(t, nestedRefs, len(flatRefs))
			for i, ref := range nestedRefs {
				assert.Equal(t, flatRefs[i].Name, ref.Name)
				assert.Equal(t, path.Join("Export/Betrieb", strings.ToLower(flatRefs[i].BinaryPath)), ref.BinaryPath)
			}
		})
	}
}

func TestReadTaskDataSet_CompanionsOutsideTaskDataDirectory(t *testing.T) {
	files := fixtureFiles(t, "kverneland-imt-timelog", func(name string) string {
		if name == "TASKDATA.XML" {
			return "TASKDATA/TASKDATA.XML"
		}
		return "bin/" + name
	})
	set, err := isoxml.ReadTaskDataSet(mapFSOf(files))
	require.NoError(t, err)
	refs := set.BinaryFiles()
	require.NotEmpty(t, refs)
	assert.Equal(t, "bin/TLG00001.BIN", refs[0].BinaryPath)
	assert.Equal(t, "bin/TLG00001.XML", refs[0].HeaderPath)
}

func TestReadTaskDataSet_MergesExternalFiles(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "deutz-fahr-external-files"))
	require.NoError(t, err)

	td := set.TaskData
	assert.Empty(t, td.ExternalFileReference)
	require.Len(t, set.ExternalFiles, 11)
	assert.Equal(t, "CTP00000", set.ExternalFiles[0].Filename)

	assert.Len(t, td.CropType, 1)
	assert.Equal(t, "Körnermais", td.CropType[0].CropTypeDesignator)
	assert.Len(t, td.CulturalPractice, 1)
	assert.Len(t, td.Farm, 1)
	assert.Len(t, td.Device, 3)
	assert.Len(t, td.OperationTechnique, 2)
	assert.Len(t, td.Partfield, 1)
	assert.Len(t, td.Product, 1)
	assert.Len(t, td.ProductGroup, 1)
	assert.Len(t, td.Task, 2)
	assert.Len(t, td.ValuePresentation, 2)
	require.Len(t, td.TaskControllerCapabilities, 1)
	assert.Equal(t, isoxml.VersionMajorE2DIS, td.TaskControllerCapabilities[0].VersionNumber)

	// The merged model references resolve across files.
	assert.Equal(t, "Training Nutzer", isoxml.GetFarmName(td.Task[0], td))

	require.NotNil(t, set.LinkList)
	assert.NotEmpty(t, set.LinkList.LinkGroup)

	// The merged model marshals into one self-contained TASKDATA.XML.
	out, err := isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "<XFR")
	reparsed, err := isoxml.UnmarshalTaskData(out)
	require.NoError(t, err)
	assert.Equal(t, summarize(td), summarize(reparsed))
	assert.Len(t, reparsed.CropType, 1)
	assert.Len(t, reparsed.TaskControllerCapabilities, 1)
}

func TestReadTaskDataSet_LinkList(t *testing.T) {
	cnh, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "cnh-intelliview-guidance"))
	require.NoError(t, err)
	require.Len(t, cnh.TaskData.AttachedFile, 1)
	assert.Equal(t, isoxml.LinkListFilename, cnh.TaskData.AttachedFile[0].FilenameWithExtension)
	require.NotNil(t, cnh.LinkList)
	assert.Equal(t, "CNH Industrial N.V.", cnh.LinkList.ManagementSoftwareManufacturerAttr)

	agco, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "agco-field-logistics-guidance"))
	require.NoError(t, err)
	assert.Nil(t, agco.LinkList)
}

func TestReadTaskDataSet_Latin1(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "synthetic-latin1"))
	require.NoError(t, err)

	td := set.TaskData
	assert.Equal(t, "de-DE", td.LangAttr)
	assert.Equal(t, "Musterbetrieb Grünwiese", td.Customer[0].CustomerDesignator)
	assert.Equal(t, "Großdorf", td.Customer[0].CustomerCity)
	assert.Equal(t, "Hof Süd", td.Farm[0].FarmDesignator)
	assert.Equal(t, "Große Äcker", td.Partfield[0].PartfieldDesignator)
	assert.Equal(t, "Düngung Große Äcker", td.Task[0].TaskDesignator)
	assert.Equal(t, "Jörg", td.Worker[0].WorkerFirstName)
	assert.Equal(t, "Musterbetrieb Grünwiese", isoxml.GetCustomerName(td.Task[0], td))

	// PDT00001.XML is windows-1252.
	require.Len(t, td.Product, 1)
	assert.Equal(t, "Kalkammonsalpeter „KAS“ – 27 € je dt", td.Product[0].ProductIdDesignator)

	// LINKLIST.XML is UTF-8 with a byte-order mark.
	require.NotNil(t, set.LinkList)
	links := set.LinkList.LinksFor("PFD1")
	require.Len(t, links, 2)
	assert.Equal(t, isoxml.LinkGroupTypeUUID, links[0].Group.LinkGroupType)
	assert.Equal(t, "{6f1c2a9e-3b7d-4c51-9a0e-2d8f4b6c1e37}", links[0].Link.LinkValue)
	assert.Equal(t, isoxml.LinkGroupTypeUniqueResolvableURI, links[1].Group.LinkGroupType)
	assert.Equal(t, "Schläge", links[1].Group.LinkGroupDesignator)
	assert.Equal(t, "Große Äcker", links[1].Link.LinkDesignator)
	assert.Empty(t, set.LinkList.LinksFor("CTR1"))
}

func TestReadTaskDataSet_BinaryFiles(t *testing.T) {
	kverneland, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "kverneland-imt-timelog"))
	require.NoError(t, err)
	refs := kverneland.BinaryFiles()
	require.Len(t, refs, 3)

	tlg := refs[0]
	assert.Equal(t, isoxml.BinaryFileKindTimeLog, tlg.Kind)
	assert.Equal(t, "TLG00001", tlg.Name)
	assert.Equal(t, "TLG00001.XML", tlg.HeaderPath)
	assert.Equal(t, "TLG00001.BIN", tlg.BinaryPath)
	require.NotNil(t, tlg.TimeLog)
	assert.Nil(t, tlg.Grid)
	assert.Same(t, tlg.Task.TimeLog[0], tlg.TimeLog)

	var grids []string
	for _, ref := range refs[1:] {
		assert.Equal(t, isoxml.BinaryFileKindGrid, ref.Kind)
		assert.Empty(t, ref.HeaderPath)
		require.NotNil(t, ref.Grid)
		assert.Equal(t, ref.Grid.Filename, ref.Name)
		grids = append(grids, ref.BinaryPath)
	}
	assert.Equal(t, []string{"GRD00001.BIN", "GRD00002.BIN"}, grids)

	f, err := kverneland.Open(tlg.BinaryPath)
	require.NoError(t, err)
	data, err := io.ReadAll(f)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	assert.NotEmpty(t, data)

	// OneSoil names its grid files in lower case.
	onesoil, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "onesoil-grid-type2"))
	require.NoError(t, err)
	var onesoilGrids []string
	for _, ref := range onesoil.BinaryFiles() {
		onesoilGrids = append(onesoilGrids, ref.Name+" "+ref.BinaryPath)
	}
	assert.Equal(t, []string{"GRD00001 GRD00001.bin", "GRD00002 GRD00002.bin", "GRD00003 GRD00003.bin"}, onesoilGrids)

	// The CCI set publishes the timelog headers without their binaries.
	cci, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "cci-timelog-headers"))
	require.NoError(t, err)
	cciRefs := cci.BinaryFiles()
	require.Len(t, cciRefs, 21)
	for _, ref := range cciRefs {
		assert.NotEmpty(t, ref.HeaderPath, ref.Name)
		assert.Empty(t, ref.BinaryPath, ref.Name)
	}
}

func TestReadTaskDataSet_Errors(t *testing.T) {
	taskData := func(children string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
			children + `</ISO11783_TaskData>`)}
	}

	_, err := isoxml.ReadTaskDataSet(fstest.MapFS{"readme.txt": {Data: []byte("x")}})
	assert.ErrorIs(t, err, isoxml.ErrTaskDataNotFound)

	_, err = isoxml.ReadTaskDataSet(fstest.MapFS{"TASKDATA.XML": taskData(`<XFR A="CTR00001" B="1"/>`)})
	assert.ErrorIs(t, err, isoxml.ErrMissingFile)
	assert.ErrorContains(t, err, "CTR00001.XML")

	_, err = isoxml.ReadTaskDataSet(fstest.MapFS{"TASKDATA.XML": taskData(`<AFE A="LINKLIST.XML" B="1" C="0" D="1"/>`)})
	assert.ErrorIs(t, err, isoxml.ErrMissingFile)
	assert.ErrorContains(t, err, "LINKLIST.XML")

	_, err = isoxml.ReadTaskDataSet(fstest.MapFS{
		"TASKDATA.XML": taskData(`<XFR A="CTR00001" B="1"/>`),
		"CTR00001.XML": {Data: []byte(`<CTR A="CTR1" B="not wrapped in XFC"/>`)},
	})
	assert.ErrorIs(t, err, isoxml.ErrParsingXML)
	assert.ErrorContains(t, err, "CTR00001.XML")

	_, err = isoxml.ReadTaskDataSet(fstest.MapFS{"TASKDATA.XML": {Data: []byte("<ISO11783_TaskData")}})
	assert.ErrorIs(t, err, isoxml.ErrParsingXML)

	_, err = isoxml.ReadTaskDataSetDir("")
	assert.ErrorIs(t, err, isoxml.ErrFilePathEmpty)

	_, err = isoxml.ReadTaskDataSetDir(filepath.Join(t.TempDir(), "missing"))
	assert.ErrorIs(t, err, isoxml.ErrReadingFile)

	_, err = isoxml.ReadTaskDataSetZip(bytes.NewReader([]byte("not a zip")), 9)
	assert.ErrorIs(t, err, isoxml.ErrReadingFile)

	_, err = isoxml.ReadTaskDataSet(fstest.MapFS{
		"TASKDATA.XML": taskData(""),
		"LINKLIST.XML": {Data: []byte("<ISO11783LinkList")},
	})
	assert.ErrorIs(t, err, isoxml.ErrParsingXML)
}

func TestReadTaskDataSet_OpenUnknownFile(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "agco-field-logistics-guidance"))
	require.NoError(t, err)
	_, err = set.Open("TLG99999.BIN")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestReadTaskDataSet_MaxXMLBytes(t *testing.T) {
	dir := filepath.Join(fixtureRoot, "deutz-fahr-external-files")
	var total int64
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		info, err := e.Info()
		require.NoError(t, err)
		total += info.Size()
	}

	_, err = isoxml.ReadTaskDataSetDir(dir, isoxml.WithMaxXMLBytes(total))
	require.NoError(t, err)

	_, err = isoxml.ReadTaskDataSetDir(dir, isoxml.WithMaxXMLBytes(total/2))
	require.ErrorIs(t, err, isoxml.ErrSetTooLarge)
	assert.NotErrorIs(t, err, isoxml.ErrParsingXML)

	files := fixtureFiles(t, "deutz-fahr-external-files", keepName)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		require.NoError(t, err)
		_, err = f.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	_, err = isoxml.ReadTaskDataSetZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()), isoxml.WithMaxXMLBytes(100))
	assert.ErrorIs(t, err, isoxml.ErrSetTooLarge)
}

func TestReadTaskDataSet_KeepsTransferSetsApart(t *testing.T) {
	taskData := func(children string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
			children + `</ISO11783_TaskData>`)}
	}
	customers := &fstest.MapFile{Data: []byte(`<XFC><CTR A="CTR1" B="Other set"/></XFC>`)}
	brokenLinkList := &fstest.MapFile{Data: []byte("<ISO11783LinkList")}

	// B's external file is not A's, even though A names a file of that name.
	_, err := isoxml.ReadTaskDataSet(fstest.MapFS{
		"A/TASKDATA.XML": taskData(`<XFR A="CTR00001" B="1"/>`),
		"B/TASKDATA.XML": taskData(""),
		"B/CTR00001.XML": customers,
	})
	assert.ErrorIs(t, err, isoxml.ErrMissingFile)

	// An unannounced link list elsewhere in the archive is not read.
	set, err := isoxml.ReadTaskDataSet(fstest.MapFS{
		"TASKDATA.XML":     taskData(""),
		"old/LINKLIST.XML": brokenLinkList,
	})
	require.NoError(t, err)
	assert.Nil(t, set.LinkList)

	// A file named by two XFR elements is merged once.
	set, err = isoxml.ReadTaskDataSet(fstest.MapFS{
		"TASKDATA.XML": taskData(`<XFR A="CTR00001" B="1"/><XFR A="ctr00001" B="1"/>`),
		"CTR00001.XML": customers,
	})
	require.NoError(t, err)
	assert.Len(t, set.TaskData.Customer, 1)
	assert.Len(t, set.ExternalFiles, 2)

	// Outside the TASKDATA directory, the closest match wins.
	set, err = isoxml.ReadTaskDataSet(fstest.MapFS{
		"set/TASKDATA.XML":       taskData(`<XFR A="CTR00001" B="1"/>`),
		"a/deep/er/CTR00001.XML": {Data: []byte(`<XFC><CTR A="CTR1" B="deep"/></XFC>`)},
		"z/CTR00001.XML":         {Data: []byte(`<XFC><CTR A="CTR1" B="close"/></XFC>`)},
	})
	require.NoError(t, err)
	assert.Equal(t, "close", set.TaskData.Customer[0].CustomerDesignator)
}
