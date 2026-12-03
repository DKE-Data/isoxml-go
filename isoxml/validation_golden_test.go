package isoxml_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// javaGoldenRoot holds the output of IO-Tool's Java validator for the public
// fixtures; see testdata/README.md for how it was produced.
const (
	javaGoldenRoot = "../testdata/validation/java"
	validationRoot = "../testdata/validation"
)

// Environment variables for the parity check against IO-Tool's own fixtures,
// which are not published. ISOXML_VALIDATION_GOLDEN_DIR holds <name>.zip
// with <name>.validate.txt and optionally <name>.deep.txt from the harness
// in testdata/validation/java-harness. ISOXML_VALIDATION_RULES optionally
// names the rule file to load instead of the embedded one.
const (
	envGoldenDir = "ISOXML_VALIDATION_GOLDEN_DIR"
	envRules     = "ISOXML_VALIDATION_RULES"
)

var (
	javaAttributeLine = regexp.MustCompile(`^.+\.[^.()]+\([a-z]+\): (Missing attribute|Invalid attribute type|` +
		`Attribute value out of range|Attribute value is too long|Value format is invalid|` +
		`Attribute value has not the right length|Unknown token -?\d+|Unknown attribute|` +
		`Couldn't find global reference '.*'|Couldn't find object reference '-?\d+')$`)
	javaElementLine = regexp.MustCompile(`^.+: (Contains less than \d+ elements of \S+|` +
		`Must not contain more than \d+ elements of \S+|Unknown element: \S+|Unknown element)$`)
	javaMissingFile = regexp.MustCompile(`^(?:(\S+): )?Couldn't find (\S+)$`)
)

// javaKeys reads the output of the Java validator and keeps the findings of
// its rule engine, as comparison keys. Geometry, timelog and grid checks are
// not part of the rule engine and are dropped.
func javaKeys(t *testing.T, file string) []string {
	t.Helper()
	f, err := os.Open(file)
	require.NoError(t, err)
	defer f.Close()
	var keys []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sev, text, ok := strings.Cut(sc.Text(), "] ")
		require.True(t, ok, "unexpected line %q", sc.Text())
		sev = strings.ToLower(strings.TrimPrefix(sev, "["))
		switch {
		case sev == "fatal":
			if m := javaMissingFile.FindStringSubmatch(text); m != nil {
				keys = append(keys, "fatal file.missing "+strings.ToLower(m[2]))
			} else {
				keys = append(keys, "fatal xml.malformed")
			}
		case javaAttributeLine.MatchString(text) || javaElementLine.MatchString(text):
			keys = append(keys, sev+" "+text)
		}
	}
	require.NoError(t, sc.Err())
	slices.Sort(keys)
	return keys
}

// goKeys renders findings as comparison keys. keep drops findings the Java
// output has no counterpart for.
func goKeys(findings []isoxml.Finding, keep func(*isoxml.Finding) bool) []string {
	var keys []string
	for i := range findings {
		f := &findings[i]
		if keep != nil && !keep(f) {
			continue
		}
		if f.Severity == isoxml.SeverityFatal {
			if f.Rule == isoxml.RuleFileMissing {
				keys = append(keys, "fatal file.missing "+strings.ToLower(f.Value))
			} else {
				keys = append(keys, "fatal "+string(f.Rule))
			}
			continue
		}
		keys = append(keys, f.Severity.String()+" "+f.String())
	}
	slices.Sort(keys)
	return keys
}

// inJavaDeepScope drops what the Java harness never checks: TLG headers,
// the root element of external files, files that only a full validation
// reads, and reference targets.
func inJavaDeepScope(f *isoxml.Finding) bool {
	if f.Rule == isoxml.RuleReferenceTarget {
		return false
	}
	if f.Severity != isoxml.SeverityFatal && (f.Rule == isoxml.RuleFileMissing || f.Rule == isoxml.RuleXMLMalformed) {
		return false
	}
	els := f.Location.Elements
	if len(els) == 0 {
		return true
	}
	return els[0].Tag != "TIM" && (len(els) > 1 || els[0].Tag != "XFC")
}

// deepDeviation lists findings in which this package deliberately differs
// from the Java full-depth harness.
type deepDeviation struct {
	javaOnly []string
	goOnly   []string
}

// knownDeepDeviations are differences from the Java full-depth harness,
// which IO-Tool's validator never shows because it does not check elements
// that deep and does not read LINKLIST.XML:
//   - Java parses decimal attributes as 32-bit floats, so 99.9 becomes
//     99.90000153 and exceeds a maximum of 99.9.
//   - Java reads LINKLIST.XML only when an AFE element announces it; this
//     package also reads one next to TASKDATA.XML, as ReadTaskDataSet does.
var knownDeepDeviations = map[string]deepDeviation{
	"synthetic-rule-violations": {javaOnly: []string{
		"warning ISO11783_TaskData(ISO11783_TaskData).TSK(TSK1).TIM(Time).PTN(Position).pdop(decimal): " +
			"Attribute value out of range",
	}},
	"deutz-fahr-external-files": {goOnly: []string{
		"error ISO11783LinkList(ISO11783LinkList).LGP(LinkGroup).linkGroupId(id): Missing attribute",
	}},
}

func withoutKeys(keys, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return slices.Contains(drop, k) })
}

func goldenFixtureDir(t *testing.T, name string) string {
	t.Helper()
	for _, dir := range []string{filepath.Join(fixtureRoot, name), filepath.Join(validationRoot, name)} {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}
	require.Failf(t, "no fixture", "no fixture directory for golden %s", name)
	return ""
}

func TestValidation_MatchesJavaGoldens(t *testing.T) {
	goldens, err := filepath.Glob(filepath.Join(javaGoldenRoot, "*.validate.txt"))
	require.NoError(t, err)
	require.NotEmpty(t, goldens)
	rules := isoxml.DefaultRuleSet()
	for _, golden := range goldens {
		name := strings.TrimSuffix(filepath.Base(golden), ".validate.txt")
		t.Run(name, func(t *testing.T) {
			dir := goldenFixtureDir(t, name)

			scoped, err := rules.ValidateTaskDataSetDir(dir, isoxml.WithIOToolScope())
			require.NoError(t, err)
			assert.Equal(t, javaKeys(t, golden), goKeys(scoped, nil), "IO-Tool scope")

			full, err := rules.ValidateTaskDataSetDir(dir)
			require.NoError(t, err)
			dev := knownDeepDeviations[name]
			want := withoutKeys(javaKeys(t, filepath.Join(javaGoldenRoot, name+".deep.txt")), dev.javaOnly)
			assert.Equal(t, want, withoutKeys(goKeys(full, inJavaDeepScope), dev.goOnly), "full depth")
		})
	}
}

func TestValidation_GoldensCoverEveryFixture(t *testing.T) {
	dirs, err := os.ReadDir(fixtureRoot)
	require.NoError(t, err)
	for _, d := range append(dirs, mustReadDir(t, validationRoot)...) {
		if !d.IsDir() || d.Name() == "java" || d.Name() == "java-harness" {
			continue
		}
		assert.FileExists(t, filepath.Join(javaGoldenRoot, d.Name()+".validate.txt"))
		assert.FileExists(t, filepath.Join(javaGoldenRoot, d.Name()+".deep.txt"))
	}
}

func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	return entries
}

// TestValidation_MatchesIOToolGoldens compares against IO-Tool's own
// fixtures, which may not be published. It runs only when envGoldenDir is
// set.
func TestValidation_MatchesIOToolGoldens(t *testing.T) {
	dir := os.Getenv(envGoldenDir)
	if dir == "" {
		t.Skipf("%s is not set", envGoldenDir)
	}
	rules := isoxml.DefaultRuleSet()
	if file := os.Getenv(envRules); file != "" {
		f, err := os.Open(file)
		require.NoError(t, err)
		rules, err = isoxml.LoadRuleSet(f)
		require.NoError(t, f.Close())
		require.NoError(t, err)
	}
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	require.NoError(t, err)
	require.NotEmpty(t, zips)
	for _, z := range zips {
		name := strings.TrimSuffix(z, ".zip")
		t.Run(filepath.Base(name), func(t *testing.T) {
			f, err := os.Open(z)
			require.NoError(t, err)
			defer f.Close()
			info, err := f.Stat()
			require.NoError(t, err)

			scoped, err := rules.ValidateTaskDataSetZip(f, info.Size(), isoxml.WithIOToolScope())
			require.NoError(t, err)
			want := javaKeys(t, name+".validate.txt")
			assert.Equal(t, want, goKeys(scoped, nil), "IO-Tool scope")
			t.Logf("IO-Tool scope: %d rule findings match", len(want))

			if _, err := os.Stat(name + ".deep.txt"); err != nil {
				return
			}
			full, err := rules.ValidateTaskDataSetZip(f, info.Size())
			require.NoError(t, err)
			want = javaKeys(t, name+".deep.txt")
			assert.Equal(t, want, goKeys(full, inJavaDeepScope), "full depth")
			t.Logf("full depth: %d rule findings match", len(want))
		})
	}
}
