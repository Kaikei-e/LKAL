package schema

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kaikei-e/LKAL"
)

type v03bErrKey struct {
	code string
	path string
	hint string
}

const v03bQuantitySpecM = `@lkal "0.1"
lkal-schema = "0.3"
root {
  field "m" {
    type = .quantity
    unit-scales {
      Mi = 1
      Gi = 1024
      Ti = 1048576
    }
    min = 1Mi
    max = 64Ti
  }
}
`

func v03bSchema03(rootBody string) string {
	return "@lkal \"0.1\"\nlkal-schema = \"0.3\"\nroot {\n" + rootBody + "\n}\n"
}

func v03bSchema02(rootBody string) string {
	return "@lkal \"0.1\"\nlkal-schema = \"0.2\"\nroot {\n" + rootBody + "\n}\n"
}

func v03bDoc(body string) string {
	return "@lkal \"0.1\"\n" + body + "\n"
}

func v03bErrMultiset(errs []*lkal.Error) []v03bErrKey {
	keys := make([]v03bErrKey, len(errs))
	for i, e := range errs {
		keys[i] = v03bErrKey{code: e.Code, path: e.Path, hint: e.Hint}
	}
	slices.SortFunc(keys, func(a, b v03bErrKey) int {
		if a.code != b.code {
			return strings.Compare(a.code, b.code)
		}
		if a.path != b.path {
			return strings.Compare(a.path, b.path)
		}
		return strings.Compare(a.hint, b.hint)
	})
	return keys
}

func v03bValidateBoth(t *testing.T, s *Schema, dataSrc string) []*lkal.Error {
	t.Helper()
	f := mustParse(t, "data.lkal", dataSrc)
	errFile := s.Validate(f)
	errVal := s.ValidateValue(f.Data())

	if errFile == nil && errVal == nil {
		return nil
	}
	if errFile == nil || errVal == nil {
		t.Fatalf("Validate and ValidateValue disagree:\nValidate:      %v\nValidateValue: %v", errFile, errVal)
	}

	errsFile := assertErrorList(t, errFile)
	errsVal := assertErrorList(t, errVal)
	gotFile := v03bErrMultiset(errsFile)
	gotVal := v03bErrMultiset(errsVal)
	if !slices.Equal(gotFile, gotVal) {
		t.Fatalf("Validate and ValidateValue (Code, Path, Hint) multisets differ:\nValidate:      %v\nValidateValue: %v", gotFile, gotVal)
	}
	return errsFile
}

func v03bValidateExpectOK(t *testing.T, s *Schema, dataSrc string) {
	t.Helper()
	if errs := v03bValidateBoth(t, s, dataSrc); len(errs) != 0 {
		t.Errorf("expected no validation errors, got %d:\n%v", len(errs), errs)
	}
}

func v03bValidateExpectOneError(t *testing.T, s *Schema, dataSrc, wantCode, wantPath, wantHint string) {
	t.Helper()
	errs := v03bValidateBoth(t, s, dataSrc)
	if len(errs) != 1 {
		t.Fatalf("expected exactly 1 error (%s at %q hint %q), got %d:\n%v", wantCode, wantPath, wantHint, len(errs), errs)
	}
	e := errs[0]
	if e.Code != wantCode || e.Path != wantPath || e.Hint != wantHint {
		t.Errorf("got (%s, path=%q, hint=%q), want (%s, path=%q, hint=%q)",
			e.Code, e.Path, e.Hint, wantCode, wantPath, wantHint)
	}
}

func v03bCompileExpectOneError(t *testing.T, src, wantCode, wantPath, wantHint string) {
	t.Helper()
	// Ensure test schema itself is syntactically valid LKAL.
	mustParse(t, "schema.lkal", src)

	s, err := Compile("schema.lkal", []byte(src))
	if s != nil {
		t.Fatalf("expected nil *Schema on compile error, got non-nil")
	}
	errs := assertErrorList(t, err)
	if len(errs) != 1 {
		t.Fatalf("expected exactly 1 compile error (%s at %q hint %q), got %d:\n%v",
			wantCode, wantPath, wantHint, len(errs), errs)
	}
	e := errs[0]
	if e.Code != wantCode || e.Path != wantPath || e.Hint != wantHint {
		t.Errorf("got (%s, path=%q, hint=%q), want (%s, path=%q, hint=%q)",
			e.Code, e.Path, e.Hint, wantCode, wantPath, wantHint)
	}
}

func v03bCompileExpectHasError(t *testing.T, src, wantCode, wantPath, wantHint string, checkHint bool) {
	t.Helper()
	// Ensure test schema itself is syntactically valid LKAL.
	mustParse(t, "schema.lkal", src)

	s, err := Compile("schema.lkal", []byte(src))
	if s != nil {
		t.Fatalf("expected nil *Schema on compile error, got non-nil")
	}
	errs := assertErrorList(t, err)
	for _, e := range errs {
		if e.Code == wantCode && e.Path == wantPath && (!checkHint || e.Hint == wantHint) {
			return
		}
	}
	if checkHint {
		t.Errorf("expected compile error (%s, path=%q, hint=%q), got:\n%v", wantCode, wantPath, wantHint, errs)
	} else {
		t.Errorf("expected compile error (%s, path=%q), got:\n%v", wantCode, wantPath, errs)
	}
}

func v03bCompareErrListWithPos(t *testing.T, got, want []*lkal.Error) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("error count = %d, want %d\n--- got ---\n%v\n--- want ---\n%v", len(got), len(want), got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Code != w.Code || g.Path != w.Path || g.Hint != w.Hint || g.Pos != w.Pos {
			t.Errorf("error[%d] = (%s, path=%q, hint=%q, pos=%v), want (%s, path=%q, hint=%q, pos=%v)",
				i, g.Code, g.Path, g.Hint, g.Pos, w.Code, w.Path, w.Hint, w.Pos)
		}
	}
}

// --- Section A: Version ---

func TestV03VersionUnsupported(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "version_0_4",
			src:  "@lkal \"0.1\"\nlkal-schema = \"0.4\"\nfuture-keyword = \"ignored\"\nroot {}\n",
		},
		{
			name: "version_1_0",
			src:  "@lkal \"0.1\"\nlkal-schema = \"1.0\"\nroot {}\n",
		},
		{
			name: "version_0_30",
			src:  "@lkal \"0.1\"\nlkal-schema = \"0.30\"\nroot {}\n",
		},
	}

	const wantHint = `this implementation accepts "0.2" and "0.3"`
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectOneError(t, tc.src, "L607", "lkal-schema", wantHint)
		})
	}
}

func TestV03Version02Superset(t *testing.T) {
	t.Run("simple_02_features_under_03", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "name" { type = .string, required = true, min-length = 1 }
  field "count" { type = .int, min = 0, max = 10, default = 1 }
`))
		v03bValidateExpectOK(t, s, v03bDoc(`name = "ok"`))
		v03bValidateExpectOK(t, s, v03bDoc("name = \"ok\"\ncount = 5"))
	})

	t.Run("valid_testdata_rewritten_to_03", func(t *testing.T) {
		schemaPaths, err := filepath.Glob("../testdata/schema/valid/*.schema.lkal")
		if err != nil {
			t.Fatalf("filepath.Glob failed: %v", err)
		}
		slices.Sort(schemaPaths)

		checked := 0
		for _, sp := range schemaPaths {
			rawSchema, err := os.ReadFile(sp)
			if err != nil {
				t.Fatalf("read %s: %v", sp, err)
			}
			orig := string(rawSchema)
			if !strings.Contains(orig, `lkal-schema = "0.2"`) {
				continue
			}
			checked++
			name := strings.TrimSuffix(filepath.Base(sp), ".schema.lkal")
			t.Run(name, func(t *testing.T) {
				rewritten := strings.Replace(orig, `lkal-schema = "0.2"`, `lkal-schema = "0.3"`, 1)

				s, err := Compile(sp, []byte(rewritten))
				if err != nil {
					t.Fatalf("Compile(%s as 0.3) failed:\n%v", sp, err)
				}

				dataPath := strings.TrimSuffix(sp, ".schema.lkal") + ".lkal"
				rawData, err := os.ReadFile(dataPath)
				if err != nil {
					t.Fatalf("read %s: %v", dataPath, err)
				}
				dataFile := mustParse(t, dataPath, string(rawData))

				if err := s.Validate(dataFile); err != nil {
					t.Errorf("Validate(%s) under 0.3 returned unexpected error:\n%v", dataPath, err)
				}
				if err := s.ValidateValue(dataFile.Data()); err != nil {
					t.Errorf("ValidateValue(%s) under 0.3 returned unexpected error:\n%v", dataPath, err)
				}
			})
		}
		if checked == 0 {
			t.Fatalf("no v0.2 schema fixtures found under ../testdata/schema/valid/")
		}
	})

	t.Run("invalid_testdata_rewritten_to_03", func(t *testing.T) {
		schemaPaths, err := filepath.Glob("../testdata/schema/invalid/*.schema.lkal")
		if err != nil {
			t.Fatalf("filepath.Glob failed: %v", err)
		}
		slices.Sort(schemaPaths)

		checked := 0
		for _, sp := range schemaPaths {
			rawSchema, err := os.ReadFile(sp)
			if err != nil {
				t.Fatalf("read %s: %v", sp, err)
			}
			orig := string(rawSchema)
			if !strings.Contains(orig, `lkal-schema = "0.2"`) {
				continue
			}
			checked++
			name := strings.TrimSuffix(filepath.Base(sp), ".schema.lkal")
			t.Run(name, func(t *testing.T) {
				rewritten := strings.Replace(orig, `lkal-schema = "0.2"`, `lkal-schema = "0.3"`, 1)

				s02, err := Compile(sp, rawSchema)
				if err != nil {
					t.Fatalf("Compile(%s as 0.2) failed:\n%v", sp, err)
				}
				s03, err := Compile(sp, []byte(rewritten))
				if err != nil {
					t.Fatalf("Compile(%s as 0.3) failed:\n%v", sp, err)
				}

				dataPath := strings.TrimSuffix(sp, ".schema.lkal") + ".lkal"
				rawData, err := os.ReadFile(dataPath)
				if err != nil {
					t.Fatalf("read %s: %v", dataPath, err)
				}
				dataFile := mustParse(t, dataPath, string(rawData))

				errs02 := assertErrorList(t, s02.Validate(dataFile))
				errs03 := assertErrorList(t, s03.Validate(dataFile))
				v03bCompareErrListWithPos(t, errs03, errs02)

				valErrs03 := assertErrorList(t, s03.ValidateValue(dataFile.Data()))
				if !slices.Equal(v03bErrMultiset(errs03), v03bErrMultiset(valErrs03)) {
					t.Errorf("0.3 Validate vs ValidateValue multisets differ:\nValidate:      %v\nValidateValue: %v",
						v03bErrMultiset(errs03), v03bErrMultiset(valErrs03))
				}
			})
		}
		if checked == 0 {
			t.Fatalf("no v0.2 schema fixtures found under ../testdata/schema/invalid/")
		}
	})
}

func TestV03Version02Rejects03Keywords(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantPath string
		wantHint string
	}{
		{
			name:     "min_exclusive",
			src:      v03bSchema02(`  field "n" { type = .int, min-exclusive = 0 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: `min-exclusive requires lkal-schema = "0.3"`,
		},
		{
			name:     "max_exclusive",
			src:      v03bSchema02(`  field "n" { type = .int, max-exclusive = 10 }`),
			wantPath: "root/field/n/max-exclusive",
			wantHint: `max-exclusive requires lkal-schema = "0.3"`,
		},
		{
			name:     "unit_scales",
			src:      v03bSchema02(`  field "q" { type = .quantity, unit-scales { Mi = 1 } }`),
			wantPath: "root/field/q/unit-scales",
			wantHint: `unit-scales requires lkal-schema = "0.3"`,
		},
		{
			name: "discriminator",
			src: `@lkal "0.1"
lkal-schema = "0.2"
def "r" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
}
root {}
`,
			wantPath: "def/r/discriminator",
			wantHint: `discriminator requires lkal-schema = "0.3"`,
		},
		{
			name: "variant",
			src: `@lkal "0.1"
lkal-schema = "0.2"
def "r" {
  type = .record
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {}
}
root {}
`,
			wantPath: "def/r/variant",
			wantHint: `variant requires lkal-schema = "0.3"`,
		},
		{
			name: "at_least_one",
			src: `@lkal "0.1"
lkal-schema = "0.2"
def "r" {
  type = .record
  field "a" { type = .int }
  field "b" { type = .int }
  at-least-one "g" = ["a", "b"]
}
root {}
`,
			wantPath: "def/r/at-least-one",
			wantHint: `at-least-one requires lkal-schema = "0.3"`,
		},
		{
			name: "at_most_one",
			src: `@lkal "0.1"
lkal-schema = "0.2"
def "r" {
  type = .record
  field "a" { type = .int }
  field "b" { type = .int }
  at-most-one "g" = ["a", "b"]
}
root {}
`,
			wantPath: "def/r/at-most-one",
			wantHint: `at-most-one requires lkal-schema = "0.3"`,
		},
		{
			name: "non_decreasing",
			src: `@lkal "0.1"
lkal-schema = "0.2"
def "r" {
  type = .record
  field "a" { type = .int }
  field "b" { type = .int }
  non-decreasing "g" = ["a", "b"]
}
root {}
`,
			wantPath: "def/r/non-decreasing",
			wantHint: `non-decreasing requires lkal-schema = "0.3"`,
		},
		{
			name: "key_ref",
			src: v03bSchema02(`
  field "a" { type = .string }
  field "b" { type = .map, value { type = .string } }
  key-ref "k" { from = "a", to = "b" }
`),
			wantPath: "root/key-ref",
			wantHint: `key-ref requires lkal-schema = "0.3"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectHasError(t, tc.src, "L601", tc.wantPath, tc.wantHint, true)
		})
	}
}

func TestV03Version02RejectsQuantityBounds(t *testing.T) {
	src := v03bSchema02(`  field "q" { type = .quantity, units = ["Mi"], min = 1Mi }`)
	v03bCompileExpectHasError(t, src, "L601", "root/field/q/min", "", false)
}

func TestV03VersionMeta02Frozen(t *testing.T) {
	const wantSHA256 = "f93927b725f33ada8b3dc6ac7afdd1a8a3140ddabdd5633696247f68af92789c"
	got := fmt.Sprintf("%x", sha256.Sum256(metaBytes))
	if got != wantSHA256 {
		t.Errorf("sha256(metaBytes) = %s, want %s (schema/meta.lkal is frozen)", got, wantSHA256)
	}
}

func TestV03VersionMeta03SelfHosting(t *testing.T) {
	b, err := os.ReadFile("meta-0.3.lkal")
	if err != nil {
		t.Fatalf("os.ReadFile(meta-0.3.lkal) failed: %v", err)
	}

	formatted, err := lkal.Format(b)
	if err != nil {
		t.Fatalf("lkal.Format(meta-0.3.lkal) failed: %v", err)
	}
	if !bytes.Equal(formatted, b) {
		t.Fatalf("meta-0.3.lkal is not in canonical format")
	}

	compiled, err := Compile("meta-0.3.lkal", b)
	if err != nil {
		t.Fatalf("Compile(meta-0.3.lkal) failed:\n%v", err)
	}
	if compiled.ID() != "lkal:meta/0.3" {
		t.Errorf("ID() = %q, want %q", compiled.ID(), "lkal:meta/0.3")
	}
	if compiled.Version() != "0.3.0" {
		t.Errorf("Version() = %q, want %q", compiled.Version(), "0.3.0")
	}

	metaFile := mustParse(t, "meta-0.3.lkal", string(b))
	if err := compiled.Validate(metaFile); err != nil {
		t.Errorf("compiled meta-0.3.lkal failed Validate(self):\n%v", err)
	}
	if err := compiled.ValidateValue(metaFile.Data()); err != nil {
		t.Errorf("compiled meta-0.3.lkal failed ValidateValue(self):\n%v", err)
	}
}

// --- Section B: Exclusive bounds on .int / .decimal ---

func TestV03BoundsExclusiveValidation(t *testing.T) {
	t.Run("B1_int_min_exclusive", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`  field "n" { type = .int, min-exclusive = 0 }`))
		v03bValidateExpectOneError(t, s, v03bDoc("n = 0"), "L504", "n", "must be > 0")
		v03bValidateExpectOK(t, s, v03bDoc("n = 1"))
		v03bValidateExpectOneError(t, s, v03bDoc("n = -1"), "L504", "n", "must be > 0")
	})

	t.Run("B2_decimal_min_exclusive_and_max", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`  field "d" { type = .decimal, min-exclusive = 0, max = 1 }`))
		v03bValidateExpectOneError(t, s, v03bDoc("d = 0.0"), "L504", "d", "must be > 0")
		v03bValidateExpectOK(t, s, v03bDoc("d = 0.001"))
		v03bValidateExpectOK(t, s, v03bDoc("d = 1.0"))
		v03bValidateExpectOneError(t, s, v03bDoc("d = 1.01"), "L504", "d", "must be <= 1")
	})

	t.Run("B3_decimal_max_exclusive", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`  field "d" { type = .decimal, max-exclusive = 1 }`))
		v03bValidateExpectOneError(t, s, v03bDoc("d = 1.0"), "L504", "d", "must be < 1")
		v03bValidateExpectOK(t, s, v03bDoc("d = 0.999"))
	})

	t.Run("B3_decimal_max_exclusive_normalized_hint", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`  field "d" { type = .decimal, max-exclusive = 0.50 }`))
		v03bValidateExpectOneError(t, s, v03bDoc("d = 0.5"), "L504", "d", "must be < 0.5")
		v03bValidateExpectOK(t, s, v03bDoc("d = 0.49"))
	})

	t.Run("B4_union_int_decimal_min_exclusive", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`  field "x" { types = [.int, .decimal], min-exclusive = 0 }`))
		v03bValidateExpectOneError(t, s, v03bDoc("x = 0"), "L504", "x", "must be > 0")
		v03bValidateExpectOneError(t, s, v03bDoc("x = 0.0"), "L504", "x", "must be > 0")
		v03bValidateExpectOK(t, s, v03bDoc("x = 1"))
		v03bValidateExpectOK(t, s, v03bDoc("x = 0.1"))
	})
}

func TestV03BoundsCompileConflicts(t *testing.T) {
	conflictTests := []struct {
		name     string
		src      string
		wantPath string
		wantHint string
	}{
		{
			name:     "min_and_min_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, min = 0, min-exclusive = 0 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: "specify only one of min and min-exclusive",
		},
		{
			name:     "max_and_max_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, max = 1, max-exclusive = 1 }`),
			wantPath: "root/field/n/max-exclusive",
			wantHint: "specify only one of max and max-exclusive",
		},
		{
			name:     "min_exclusive_eq_max",
			src:      v03bSchema03(`  field "n" { type = .int, min-exclusive = 1, max = 1 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: "min-exclusive (1) must be < max (1)",
		},
		{
			name:     "min_eq_max_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, min = 1, max-exclusive = 1 }`),
			wantPath: "root/field/n/min",
			wantHint: "min (1) must be < max-exclusive (1)",
		},
		{
			name:     "min_exclusive_eq_max_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, min-exclusive = 1, max-exclusive = 1 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: "min-exclusive (1) must be < max-exclusive (1)",
		},
		{
			name:     "min_exclusive_gt_max",
			src:      v03bSchema03(`  field "n" { type = .int, min-exclusive = 2, max = 1 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: "min-exclusive (2) must be < max (1)",
		},
		{
			name:     "min_gt_max_under_03",
			src:      v03bSchema03(`  field "n" { type = .int, min = 5, max = 3 }`),
			wantPath: "root/field/n/min",
			wantHint: "min (5) must be <= max (3)",
		},
		{
			name:     "min_gt_max_under_02",
			src:      v03bSchema02(`  field "n" { type = .int, min = 5, max = 3 }`),
			wantPath: "root/field/n/min",
			wantHint: "min (5) must be <= max (3)",
		},
	}

	for _, tc := range conflictTests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectOneError(t, tc.src, "L606", tc.wantPath, tc.wantHint)
		})
	}

	validTests := []struct {
		name string
		src  string
	}{
		{
			name: "decimal_open_interval_0_to_1",
			src:  v03bSchema03(`  field "d" { type = .decimal, min-exclusive = 0, max-exclusive = 1 }`),
		},
		{
			name: "int_singleton_1_to_1",
			src:  v03bSchema03(`  field "n" { type = .int, min = 1, max = 1 }`),
		},
		{
			name: "int_open_interval_1_to_2_documented_limitation",
			src:  v03bSchema03(`  field "n" { type = .int, min-exclusive = 1, max-exclusive = 2 }`),
		},
	}

	for _, tc := range validTests {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			mustCompile(t, tc.src)
		})
	}
}

func TestV03BoundsCompileOneOfTypeAndDefault(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantCode string
		wantPath string
		wantHint string
	}{
		{
			name:     "B6_one_of_violates_min_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, one-of = [0, 1], min-exclusive = 0 }`),
			wantCode: "L606",
			wantPath: "root/field/n/one-of",
			wantHint: "one-of value 0 violates min-exclusive (0)",
		},
		{
			name:     "B6_one_of_violates_max_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, one-of = [0, 1], max-exclusive = 1 }`),
			wantCode: "L606",
			wantPath: "root/field/n/one-of",
			wantHint: "one-of value 1 violates max-exclusive (1)",
		},
		{
			name:     "B7_string_min_exclusive_under_03",
			src:      v03bSchema03(`  field "s" { type = .string, min-exclusive = 0 }`),
			wantCode: "L601",
			wantPath: "root/field/s/min-exclusive",
			wantHint: "min-exclusive is only allowed for .int, .decimal or .quantity",
		},
		{
			name:     "B7_string_max_exclusive_under_03",
			src:      v03bSchema03(`  field "s" { type = .string, max-exclusive = 0 }`),
			wantCode: "L601",
			wantPath: "root/field/s/max-exclusive",
			wantHint: "max-exclusive is only allowed for .int, .decimal or .quantity",
		},
		{
			name:     "B7_string_min_under_03",
			src:      v03bSchema03(`  field "s" { type = .string, min = 0 }`),
			wantCode: "L601",
			wantPath: "root/field/s/min",
			wantHint: "min is only allowed for .int, .decimal or .quantity",
		},
		{
			name:     "B7_string_min_under_02_keeps_hint",
			src:      v03bSchema02(`  field "s" { type = .string, min = 0 }`),
			wantCode: "L601",
			wantPath: "root/field/s/min",
			wantHint: "min is only allowed for .int or .decimal",
		},
		{
			name:     "B8_int_decimal_min_exclusive",
			src:      v03bSchema03(`  field "n" { type = .int, min-exclusive = 0.5 }`),
			wantCode: "L601",
			wantPath: "root/field/n/min-exclusive",
			wantHint: "min-exclusive for .int must be an int",
		},
		{
			name:     "B9_decimal_default_violates_min_exclusive",
			src:      v03bSchema03(`  field "d" { type = .decimal, min-exclusive = 0, default = 0.0 }`),
			wantCode: "L605",
			wantPath: "root/field/d/default",
			wantHint: "must be > 0",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectOneError(t, tc.src, tc.wantCode, tc.wantPath, tc.wantHint)
		})
	}
}

// --- Section C: Quantity bounds with unit-scales ---

func TestV03QuantityBoundsValidation(t *testing.T) {
	t.Run("C1_base_spec_M", func(t *testing.T) {
		s := mustCompile(t, v03bQuantitySpecM)

		validVals := []string{"512Mi", "1Gi", "1Mi", "64Ti", "65536Gi", "0.001Gi"}
		for _, v := range validVals {
			t.Run("ok_"+v, func(t *testing.T) {
				v03bValidateExpectOK(t, s, v03bDoc("m = "+v))
			})
		}

		invalidTests := []struct {
			val      string
			wantHint string
		}{
			{"0Mi", "must be >= 1Mi"},
			{"-5Mi", "must be >= 1Mi"},
			{"0.5Mi", "must be >= 1Mi"},
			{"65Ti", "must be <= 64Ti"},
			{"66560Gi", "must be <= 64Ti"},
			{"65536.5Gi", "must be <= 64Ti"},
		}
		for _, tc := range invalidTests {
			t.Run("err_"+tc.val, func(t *testing.T) {
				v03bValidateExpectOneError(t, s, v03bDoc("m = "+tc.val), "L504", "m", tc.wantHint)
			})
		}
	})

	t.Run("C2_unit_not_in_table_only_L507", func(t *testing.T) {
		s := mustCompile(t, v03bQuantitySpecM)
		v03bValidateExpectOneError(t, s, v03bDoc("m = 1GB"), "L507", "m", "use one of Mi, Gi, Ti")
	})

	t.Run("C3_unit_scales_without_bounds_whitelist", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "t" {
    type = .quantity
    unit-scales { ms = 1, s = 1000 }
  }
`))
		v03bValidateExpectOK(t, s, v03bDoc("t = 5s"))
		v03bValidateExpectOneError(t, s, v03bDoc("t = 5m"), "L507", "t", "use one of ms, s")
	})

	t.Run("C4_decimal_scales", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "t" {
    type = .quantity
    unit-scales { ms = 0.001, s = 1 }
    max = 1.5s
  }
`))
		v03bValidateExpectOK(t, s, v03bDoc("t = 1500ms"))
		v03bValidateExpectOneError(t, s, v03bDoc("t = 1501ms"), "L504", "t", "must be <= 1.5s")
		v03bValidateExpectOK(t, s, v03bDoc("t = 1.5s"))
		v03bValidateExpectOneError(t, s, v03bDoc("t = 1.50001s"), "L504", "t", "must be <= 1.5s")
	})

	t.Run("C5_exclusive_min", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales { Mi = 1, Gi = 1024 }
    min-exclusive = 0Mi
  }
`))
		v03bValidateExpectOneError(t, s, v03bDoc("m = 0Mi"), "L504", "m", "must be > 0Mi")
		v03bValidateExpectOneError(t, s, v03bDoc("m = 0Gi"), "L504", "m", "must be > 0Mi")
		v03bValidateExpectOK(t, s, v03bDoc("m = 0.0001Mi"))
	})

	t.Run("C5_exclusive_max", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales { Mi = 1, Gi = 1024 }
    max-exclusive = 1Gi
  }
`))
		v03bValidateExpectOneError(t, s, v03bDoc("m = 1024Mi"), "L504", "m", "must be < 1Gi")
		v03bValidateExpectOK(t, s, v03bDoc("m = 1023.999Mi"))
	})

	t.Run("C6_normalized_bound_literal", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales { Mi = 1, Gi = 1024 }
    min = 1.50Gi
  }
`))
		v03bValidateExpectOneError(t, s, v03bDoc("m = 1Gi"), "L504", "m", "must be >= 1.5Gi")
	})

	t.Run("C7_exactness_long_numbers", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales {
      Mi = 1
      Gi = 1024
      Ti = 1048576
    }
    min = 1Mi
    max = 1Ti
  }
`))
		v03bValidateExpectOK(t, s, v03bDoc("m = 1048576.0Mi"))
		v03bValidateExpectOneError(t, s, v03bDoc("m = 1048576.00000000000000000000000000000000001Mi"), "L504", "m", "must be <= 1Ti")
	})

	t.Run("C8_union_int_quantity", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "v" {
    types = [.int, .quantity]
    unit-scales { s = 1 }
    min = 1s
  }
`))
		v03bValidateExpectOneError(t, s, v03bDoc("v = 0s"), "L504", "v", "must be >= 1s")
		v03bValidateExpectOK(t, s, v03bDoc("v = -5"))
		v03bValidateExpectOK(t, s, v03bDoc("v = 1s"))
	})
}

func TestV03QuantityCompileErrors(t *testing.T) {
	exactTests := []struct {
		name     string
		src      string
		wantCode string
		wantPath string
		wantHint string
	}{
		{
			name:     "units_and_unit_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, units = ["Mi"], unit-scales { Mi = 1 } }`),
			wantCode: "L606",
			wantPath: "root/field/q/unit-scales",
			wantHint: "specify only one of units and unit-scales",
		},
		{
			name:     "empty_unit_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales {} }`),
			wantCode: "L606",
			wantPath: "root/field/q/unit-scales",
			wantHint: "unit-scales must not be empty",
		},
		{
			name:     "scale_zero_int",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 0 } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales/Mi",
			wantHint: "must be > 0",
		},
		{
			name:     "scale_negative_int",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = -1 } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales/Mi",
			wantHint: "must be > 0",
		},
		{
			name:     "scale_zero_decimal",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 0.0 } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales/Mi",
			wantHint: "must be > 0",
		},
		{
			name:     "unit_scales_on_int",
			src:      v03bSchema03(`  field "q" { type = .int, unit-scales { Mi = 1 } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales",
			wantHint: "unit-scales is only allowed for .quantity",
		},
		{
			name:     "min_with_units_no_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, units = ["Mi"], min = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min",
			wantHint: "min on a quantity requires unit-scales",
		},
		{
			name:     "min_without_units_or_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, min = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min",
			wantHint: "min on a quantity requires unit-scales",
		},
		{
			name:     "max_with_units_no_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, units = ["Mi"], max = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/max",
			wantHint: "max on a quantity requires unit-scales",
		},
		{
			name:     "max_without_units_or_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, max = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/max",
			wantHint: "max on a quantity requires unit-scales",
		},
		{
			name:     "min_exclusive_with_units_no_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, units = ["Mi"], min-exclusive = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min-exclusive",
			wantHint: "min-exclusive on a quantity requires unit-scales",
		},
		{
			name:     "min_exclusive_without_units_or_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, min-exclusive = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min-exclusive",
			wantHint: "min-exclusive on a quantity requires unit-scales",
		},
		{
			name:     "max_exclusive_with_units_no_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, units = ["Mi"], max-exclusive = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/max-exclusive",
			wantHint: "max-exclusive on a quantity requires unit-scales",
		},
		{
			name:     "max_exclusive_without_units_or_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, max-exclusive = 1Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/max-exclusive",
			wantHint: "max-exclusive on a quantity requires unit-scales",
		},
		{
			name:     "bound_unit_not_in_unit_scales",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 1 }, min = 1GB }`),
			wantCode: "L606",
			wantPath: "root/field/q/min",
			wantHint: "unit GB is not in unit-scales",
		},
		{
			name:     "quantity_bound_must_be_quantity",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 1 }, min = 1 }`),
			wantCode: "L601",
			wantPath: "root/field/q/min",
			wantHint: "min for .quantity must be a quantity",
		},
		{
			name:     "scaled_min_gt_max",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 1, Gi = 1024 }, min = 2Gi, max = 1024Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min",
			wantHint: "min (2Gi) must be <= max (1024Mi)",
		},
		{
			name:     "scaled_min_exclusive_eq_max",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = 1, Gi = 1024 }, min-exclusive = 1Gi, max = 1024Mi }`),
			wantCode: "L606",
			wantPath: "root/field/q/min-exclusive",
			wantHint: "min-exclusive (1Gi) must be < max (1024Mi)",
		},
		{
			name: "default_below_min",
			src: v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales {
      Mi = 1
      Gi = 1024
      Ti = 1048576
    }
    min = 1Mi
    max = 64Ti
    default = 0Mi
  }
`),
			wantCode: "L605",
			wantPath: "root/field/m/default",
			wantHint: "must be >= 1Mi",
		},
		{
			name: "default_unit_not_in_scales",
			src: v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales {
      Mi = 1
      Gi = 1024
      Ti = 1048576
    }
    min = 1Mi
    max = 64Ti
    default = 1GB
  }
`),
			wantCode: "L605",
			wantPath: "root/field/m/default",
			wantHint: "use one of Mi, Gi, Ti",
		},
	}

	for _, tc := range exactTests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectOneError(t, tc.src, tc.wantCode, tc.wantPath, tc.wantHint)
		})
	}

	hasErrorTests := []struct {
		name     string
		src      string
		wantCode string
		wantPath string
	}{
		{
			name:     "scale_string_value",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { Mi = "1" } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales/Mi",
		},
		{
			name:     "scale_invalid_unit_name",
			src:      v03bSchema03(`  field "q" { type = .quantity, unit-scales { "m2" = 1 } }`),
			wantCode: "L601",
			wantPath: "root/field/q/unit-scales/m2",
		},
		{
			name:     "int_with_quantity_bound",
			src:      v03bSchema03(`  field "n" { type = .int, min = 1Mi }`),
			wantCode: "L601",
			wantPath: "root/field/n/min",
		},
	}

	for _, tc := range hasErrorTests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectHasError(t, tc.src, tc.wantCode, tc.wantPath, "", false)
		})
	}

	t.Run("equal_after_scaling_compiles", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "q" {
    type = .quantity
    unit-scales { Mi = 1, Gi = 1024 }
    min = 1Gi
    max = 1024Mi
  }
`))
		v03bValidateExpectOK(t, s, v03bDoc("q = 1024Mi"))
		v03bValidateExpectOK(t, s, v03bDoc("q = 1Gi"))
	})
}

func TestV03QuantityCoreSemantics(t *testing.T) {
	t.Run("equal_does_not_convert_units", func(t *testing.T) {
		a := lkal.Quantity{Number: "1024", Unit: "Mi"}
		b := lkal.Quantity{Number: "1", Unit: "Gi"}
		if lkal.Equal(a, b) {
			t.Errorf("lkal.Equal(%v, %v) = true, want false", a, b)
		}
	})

	t.Run("complete_does_not_convert_default_unit", func(t *testing.T) {
		s := mustCompile(t, v03bSchema03(`
  field "m" {
    type = .quantity
    unit-scales {
      Mi = 1
      Gi = 1024
      Ti = 1048576
    }
    min = 1Mi
    max = 64Ti
    default = 1024Mi
  }
`))
		got, err := s.Complete(lkal.Record{})
		if err != nil {
			t.Fatalf("Complete({}) failed: %v", err)
		}
		want := lkal.Record{
			Fields: []lkal.Field{
				{Key: "m", Value: lkal.Quantity{Number: "1024", Unit: "Mi"}},
			},
		}
		if !lkal.Equal(got, want) {
			t.Errorf("Complete({}) = %#v, want %#v", got, want)
		}
	})
}

func TestV03Version02MisplacedKeywordKeepsHint(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantPath string
		wantHint string
	}{
		{
			name:     "min_exclusive_in_root",
			src:      v03bSchema02(`  min-exclusive = 0`),
			wantPath: "root/min-exclusive",
			wantHint: "allowed fields: doc, open, reserved, field",
		},
		{
			name: "min_exclusive_in_map_key",
			src: v03bSchema02(`  field "m" {
    type = .map
    key {
      min-exclusive = 1
    }
    value { type = .int }
  }`),
			wantPath: "root/field/m/key/min-exclusive",
			wantHint: "allowed fields: doc, min-length, max-length, pattern, one-of",
		},
		{
			name: "variant_at_top_level",
			src: `@lkal "0.1"
lkal-schema = "0.2"
variant = 1
root {}
`,
			wantPath: "variant",
			wantHint: "allowed fields: lkal-schema, id, version, doc, root, def",
		},
		{
			name:     "control_min_exclusive_on_int_field",
			src:      v03bSchema02(`  field "n" { type = .int, min-exclusive = 0 }`),
			wantPath: "root/field/n/min-exclusive",
			wantHint: `min-exclusive requires lkal-schema = "0.3"`,
		},
		{
			name:     "control_key_ref_in_root",
			src:      v03bSchema02(`  key-ref "k" { from = "a", to = "b" }`),
			wantPath: "root/key-ref",
			wantHint: `key-ref requires lkal-schema = "0.3"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03bCompileExpectOneError(t, tc.src, "L601", tc.wantPath, tc.wantHint)
		})
	}
}
