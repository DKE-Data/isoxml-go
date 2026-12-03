package isoxml_test

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// isoID is the ISO 11783-10 object ID format: the element code and a
// number from 1 to 2147483647, negative with a minus sign.
var isoID = regexp.MustCompile(`^[A-Z]{3}-?[1-9]\d{0,9}$`)

func TestIDAllocator_Next(t *testing.T) {
	a := isoxml.NewIDAllocator(isoxml.DataTransferOriginFMIS)
	var got []string
	for _, code := range []string{"DVC", "DET", "DET", "TSK", "DVC"} {
		id, err := a.Next(code)
		require.NoError(t, err)
		got = append(got, id)
	}
	assert.Equal(t, []string{"DVC1", "DET1", "DET2", "TSK1", "DVC2"}, got)

	mics := isoxml.NewIDAllocator(isoxml.DataTransferOriginMICS)
	require.NoError(t, mics.Reserve("TSK-7"))
	require.NoError(t, mics.Reserve("TSK9"), "a positive ID does not count for negative ones")
	id, err := mics.Next("TSK")
	require.NoError(t, err)
	assert.Equal(t, "TSK-8", id)

	for _, code := range []string{"", "TS", "TSKX", "tsk", "T1K"} {
		_, err := a.Next(code)
		require.ErrorIs(t, err, isoxml.ErrInvalidID, code)
	}
}

func TestIDAllocator_ReusesGapsAfterTheHighestNumber(t *testing.T) {
	a := isoxml.NewIDAllocator(isoxml.DataTransferOriginFMIS)
	require.NoError(t, a.Reserve("TSK2147483647"))
	require.NoError(t, a.Reserve("TSK01"), "another spelling of TSK1")
	id, err := a.Next("TSK")
	require.NoError(t, err)
	assert.Equal(t, "TSK2", id)
	id, err = a.Next("TSK")
	require.NoError(t, err)
	assert.Equal(t, "TSK3", id)
}

func TestParseID(t *testing.T) {
	for id, want := range map[string]struct {
		code string
		n    int64
	}{
		"TSK1": {"TSK", 1}, "DET-450": {"DET", -450}, "PFD2147483647": {"PFD", 2147483647}, "CTR007": {"CTR", 7},
	} {
		code, n, err := isoxml.ParseID(id)
		require.NoError(t, err, id)
		assert.Equal(t, want.code, code, id)
		assert.Equal(t, want.n, n, id)
	}
	for _, id := range []string{"", "TSK", "TSK0", "TSK-0", "TSK+1", "TSK--1", "tsk1", "TS1", "TSK2147483648", "TSK1a", "TSK 1"} {
		_, _, err := isoxml.ParseID(id)
		require.ErrorIs(t, err, isoxml.ErrInvalidID, id)
	}
}

func TestIDAllocator_Filenames(t *testing.T) {
	a := isoxml.NewIDAllocator(isoxml.DataTransferOriginMICS)
	a.ReserveFilename("TLG00004")
	a.ReserveFilename("TLG-0001") // not a file name of the form, ignored
	a.ReserveFilename("grd00003") // case does not count
	name, err := a.NextFilename("TLG")
	require.NoError(t, err)
	assert.Equal(t, "TLG00005", name, "file names are never negative")
	name, err = a.NextFilename("GRD")
	require.NoError(t, err)
	assert.Equal(t, "GRD00004", name)
	_, err = a.NextFilename("tlg")
	require.ErrorIs(t, err, isoxml.ErrInvalidID)

	full := isoxml.NewIDAllocator(isoxml.DataTransferOriginFMIS)
	for n := 1; n <= 99999; n++ {
		full.ReserveFilename(fmt.Sprintf("PNT%05d", n))
	}
	_, err = full.NextFilename("PNT")
	require.ErrorIs(t, err, isoxml.ErrNoFreeID)
}

// clearIDs empties every object ID that AssignIDs fills, and the file
// names of time logs and grids.
func clearIDs(td *isoxml.ISO11783TaskData) {
	var clearValue func(v reflect.Value)
	clearValue = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				clearValue(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				clearValue(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				f := v.Type().Field(i)
				switch {
				case !f.IsExported():
				case f.Type.Kind() == reflect.String && strings.HasSuffix(f.Name, "Id") && !strings.Contains(f.Tag.Get("xml"), "omitempty"):
					v.Field(i).SetString("")
				case f.Name == "Filename" && (v.Type() == reflect.TypeFor[isoxml.TimeLog]() || v.Type() == reflect.TypeFor[isoxml.Grid]()):
					v.Field(i).SetString("")
				default:
					clearValue(v.Field(i))
				}
			}
		default:
		}
	}
	clearValue(reflect.ValueOf(td))
}

// collectIDs returns every object ID of td with the element it belongs to,
// and the file names of time logs and grids.
func collectIDs(t *testing.T, td *isoxml.ISO11783TaskData) map[string][]string {
	t.Helper()
	ids := map[string][]string{}
	var walk func(name string, v reflect.Value)
	walk = func(name string, v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(name, v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(name, v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				f := v.Type().Field(i)
				tag, _, _ := strings.Cut(f.Tag.Get("xml"), ",")
				switch {
				case !f.IsExported():
				case f.Type.Kind() == reflect.String && strings.HasSuffix(f.Name, "Id"):
					if id := v.Field(i).String(); id != "" {
						ids[id] = append(ids[id], name)
					}
				case f.Name == "Filename" && (name == "TLG" || name == "GRD"):
					ids[v.Field(i).String()] = append(ids[v.Field(i).String()], name+" file")
				default:
					walk(tag, v.Field(i))
				}
			}
		default:
		}
	}
	walk("ISO11783_TaskData", reflect.ValueOf(td))
	return ids
}

// TestIDAllocator_AssignIDsToEveryFixture empties the IDs of every fixture
// and lets AssignIDs allocate them again: each is unique, follows the
// ISO 11783-10 format and carries the code of its element.
func TestIDAllocator_AssignIDsToEveryFixture(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.dir, func(t *testing.T) {
			set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fx.dir))
			require.NoError(t, err)
			td := set.TaskData
			before := len(collectIDs(t, td))
			clearIDs(td)
			require.NoError(t, isoxml.NewIDAllocator(td.DataTransferOriginAttr).AssignIDs(td))

			ids := collectIDs(t, td)
			assert.GreaterOrEqual(t, len(ids), before, "every required ID and file name is back")
			for id, owners := range ids {
				require.Len(t, owners, 1, "%s is used by %v", id, owners)
				if strings.HasSuffix(owners[0], " file") {
					assert.Regexp(t, `^(TLG|GRD)[0-9]{5}$`, id)
					assert.Equal(t, strings.TrimSuffix(owners[0], " file"), id[:3])
					continue
				}
				assert.Regexp(t, isoID, id)
				assert.Equal(t, owners[0], id[:3], id)
				if owners[0] == "PLN" || owners[0] == "LSG" || owners[0] == "PNT" {
					continue // optional IDs are kept as the producer gave them
				}
				_, n, err := isoxml.ParseID(id)
				require.NoError(t, err)
				assert.Equal(t, td.DataTransferOriginAttr == isoxml.DataTransferOriginMICS, n < 0, id)
			}
		})
	}
}

// TestIDAllocator_AssignIDsKeepsExistingOnes adds elements without IDs to
// a fixture whose IDs are kept: the new IDs follow the highest ones in use.
func TestIDAllocator_AssignIDsKeepsExistingOnes(t *testing.T) {
	set := readSet(t, "kverneland-imt-timelog")
	td := set.TaskData
	before := collectIDs(t, td)
	task := &isoxml.Task{TimeLog: []*isoxml.TimeLog{{}}}
	td.Task = append(td.Task, task)
	td.Customer = append(td.Customer, &isoxml.Customer{})
	require.NoError(t, isoxml.NewIDAllocator(td.DataTransferOriginAttr).AssignIDs(td))

	after := collectIDs(t, td)
	assert.Len(t, after, len(before)+3)
	for id, owners := range before {
		assert.Equal(t, owners, after[id], "existing ID %s kept", id)
	}
	assert.Equal(t, "TLG00002", task.TimeLog[0].Filename)
	assert.Equal(t, "CTR-1", td.Customer[len(td.Customer)-1].CustomerId, "the set comes from a task controller, so new IDs are negative")
	_, n, err := isoxml.ParseID(task.TaskId)
	require.NoError(t, err)
	for id := range before {
		if code, m, err := isoxml.ParseID(id); err == nil && code == "TSK" {
			assert.NotEqual(t, m, n)
		}
	}
}

// TestIDAllocator_RandomReservations allocates IDs among random existing
// ones: none is handed out twice or collides with a reserved one.
func TestIDAllocator_RandomReservations(t *testing.T) {
	r := rand.New(rand.NewPCG(10, 11))
	for _, origin := range []isoxml.DataTransferOrigin{isoxml.DataTransferOriginFMIS, isoxml.DataTransferOriginMICS} {
		a := isoxml.NewIDAllocator(origin)
		seen := map[string]bool{}
		for range 500 {
			id := fmt.Sprintf("DET%d", r.IntN(2000)+1)
			if r.IntN(2) == 0 {
				id = fmt.Sprintf("DET-%d", r.IntN(2000)+1)
			}
			require.NoError(t, a.Reserve(id))
			seen[id] = true
		}
		for range 3000 {
			id, err := a.Next("DET")
			require.NoError(t, err)
			require.False(t, seen[id], id)
			require.Regexp(t, isoID, id)
			seen[id] = true
		}
	}
}

func TestDevice_NextObjectID(t *testing.T) {
	d := &isoxml.Device{DeviceId: "DVC1"}
	id, err := d.NextObjectID()
	require.NoError(t, err)
	assert.Equal(t, uint16(1), id)

	d.DeviceElement = []*isoxml.DeviceElement{{DeviceElementObjectId: 3}}
	d.DeviceProcessData = []*isoxml.DeviceProcessData{{DeviceProcessDataObjectId: 7}}
	d.DeviceProperty = []*isoxml.DeviceProperty{{DevicePropertyObjectId: 5}}
	d.DeviceValuePresentation = []*isoxml.DeviceValuePresentation{{DeviceValuePresentationObjectId: 9}}
	id, err = d.NextObjectID()
	require.NoError(t, err)
	assert.Equal(t, uint16(10), id)

	d.DeviceValuePresentation[0].DeviceValuePresentationObjectId = 65534
	_, err = d.NextObjectID()
	require.ErrorIs(t, err, isoxml.ErrNoFreeID)
}
