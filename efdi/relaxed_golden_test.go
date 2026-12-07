package efdi_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/efdi"
)

// TestConvert_Relaxed converts every case of testdata/convert in relaxed
// mode: where the strict conversion succeeds, the relaxed one gives the
// same output without warnings; where it fails, the relaxed one converts
// with warnings, which -v logs, or fails with ErrNoReadableTimeLog.
func TestConvert_Relaxed(t *testing.T) {
	runRelaxedCases(t, convertDir)
}

// TestConvert_GoldenRelaxed does the same for the cases in
// EFDI_CONVERT_GOLDEN_DIR.
func TestConvert_GoldenRelaxed(t *testing.T) {
	dir := os.Getenv(convertGoldenDirEnv)
	if dir == "" {
		t.Skipf("%s is not set; IO-Tool's own fixtures are skipped", convertGoldenDirEnv)
	}
	runRelaxedCases(t, dir)
}

func runRelaxedCases(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	require.NoError(t, err)
	var cases []convertCase
	require.NoError(t, json.Unmarshal(data, &cases))
	for i := range cases {
		c := &cases[i]
		t.Run(c.Convert+"/"+c.Name, func(t *testing.T) {
			strict, strictErr := streamOutputs(t, dir, c)
			var w efdi.Warnings
			relaxed, err := streamOutputs(t, dir, c, efdi.Relaxed(&w))
			if strictErr == nil {
				require.NoError(t, err)
				assert.Equal(t, strict, relaxed, "relaxed output of valid input")
				assert.Zero(t, w.Len(), "warnings:\n%s", &w)
				return
			}
			t.Logf("strict: %v", strictErr)
			if err != nil {
				require.ErrorIs(t, err, efdi.ErrNoReadableTimeLog)
				t.Logf("relaxed fails: %v", err)
				return
			}
			require.Positive(t, w.Len(), "a relaxed conversion of input the strict one rejects warns")
			t.Logf("relaxed: %d warnings:\n%s", w.Len(), &w)
		})
	}
}
