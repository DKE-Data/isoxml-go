package efdi_test

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/DKE-Data/isoxml-go/efdi"
)

// goldenDirEnv names a directory of EFDI Timelog zips to check in addition to
// the committed synthetic payloads, for example IO-Tool's golden payloads,
// which may not be published in this repository. testdata/README.md describes
// the layout.
const goldenDirEnv = "EFDI_GOLDEN_DIR"

const (
	syntheticDir          = "testdata/payloads"
	deviceDescriptionName = "DeviceDescription.bin"
)

func TestPayloads_Synthetic(t *testing.T) {
	compared := checkPayloadDir(t, syntheticDir)

	assert.Equal(t, 2, compared, "every synthetic entry must have a Java JSON reference")
}

func TestPayloads_Golden(t *testing.T) {
	dir := os.Getenv(goldenDirEnv)
	if dir == "" {
		t.Skipf("%s is not set; see testdata/README.md", goldenDirEnv)
	}

	compared := checkPayloadDir(t, dir)

	require.Positive(t, compared, "no entry in %s has a Java JSON reference", dir)
	t.Logf("compared %d entries with their Java JSON", compared)
}

// checkPayloadDir checks every entry of every zip in dir and returns how many
// entries were also compared with a Java JSON reference.
func checkPayloadDir(t *testing.T, dir string) int {
	t.Helper()
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	require.NoError(t, err)
	require.NotEmpty(t, zips, "no zips in %s", dir)

	compared := 0
	for _, zipPath := range zips {
		entries := readZip(t, zipPath)
		jsonDir := strings.TrimSuffix(zipPath, ".zip")
		for _, name := range sortedKeys(entries) {
			t.Run(filepath.Base(zipPath)+"/"+name, func(t *testing.T) {
				if checkPayload(t, name, entries[name], filepath.Join(jsonDir, name+".json")) {
					compared++
				}
			})
		}
	}
	return compared
}

// checkPayload checks one EFDI binary against criteria 3 and 4 of the module:
// it decodes into known fields only and re-encodes proto.Equal, and when a
// Java JSON reference exists, the JSON helpers agree with it as parsed JSON.
// It reports whether the JSON comparison ran.
func checkPayload(t *testing.T, name string, data []byte, javaJSONPath string) bool {
	t.Helper()
	msg := newMessage(name)
	require.NoError(t, proto.Unmarshal(data, msg))
	assertNoUnknownFields(t, msg.ProtoReflect(), "")

	reencoded, err := proto.Marshal(msg)
	require.NoError(t, err)
	again := newMessage(name)
	require.NoError(t, proto.Unmarshal(reencoded, again))
	assert.True(t, proto.Equal(msg, again), "re-marshalled message differs")

	javaJSON, err := os.ReadFile(javaJSONPath)
	if errors.Is(err, fs.ErrNotExist) {
		t.Logf("no Java JSON at %s; JSON comparison skipped", javaJSONPath)
		return false
	}
	require.NoError(t, err)

	goJSON, err := efdi.MarshalJSON(msg)
	require.NoError(t, err)
	assert.Equal(t, parseJSON(t, javaJSON), parseJSON(t, goJSON), "Go JSON differs from Java JSON")

	fromJava := newMessage(name)
	require.NoError(t, efdi.UnmarshalJSON(javaJSON, fromJava))
	assert.True(t, proto.Equal(msg, fromJava), "message parsed from Java JSON differs")
	return true
}

// newMessage returns the message type of an EFDI Timelog zip entry: the
// device description is task data, every other entry is a timelog.
func newMessage(entryName string) proto.Message {
	if entryName == deviceDescriptionName {
		return &efdi.ISO11783_TaskData{}
	}
	return &efdi.TimeLog{}
}

func assertNoUnknownFields(t *testing.T, m protoreflect.Message, path string) {
	t.Helper()
	assert.Empty(t, m.GetUnknown(), "unknown fields in %s", path)
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Message() == nil {
			return true
		}
		fieldPath := path + "/" + string(fd.Name())
		if fd.IsList() {
			for i := range v.List().Len() {
				assertNoUnknownFields(t, v.List().Get(i).Message(), fieldPath)
			}
			return true
		}
		assertNoUnknownFields(t, v.Message(), fieldPath)
		return true
	})
}

func parseJSON(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal(b, &v))
	return v
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer func() { require.NoError(t, r.Close()) }()

	entries := make(map[string][]byte, len(r.File))
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		entries[f.Name] = data
	}
	require.Contains(t, entries, deviceDescriptionName, "%s has no %s", path, deviceDescriptionName)
	return entries
}

func sortedKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
