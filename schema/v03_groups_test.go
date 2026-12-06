package schema

import (
	"cmp"
	"errors"
	"slices"
	"testing"

	"github.com/Kaikei-e/LKAL"
)

const v03gSchemaG1 = `@lkal "0.1"
lkal-schema = "0.3"

def "mem" {
  type = .quantity
  unit-scales { Mi = 1, Gi = 1024 }
}

def "range" {
  type = .record
  field "min" { use = &def/mem }
  field "max" { use = &def/mem }
  field "note" { type = .string }
  at-least-one "bound" = ["min", "max"]
  non-decreasing "bounds" = ["min", "max"]
}

root {
  field "r" { use = &def/range }
}
`

const v03gSchemaNumbers = `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "lo" { type = .int }
  field "mid" { type = .decimal }
  field "hi" { type = .int }
  non-decreasing "o" = ["lo", "mid", "hi"]
}
`

const v03gSchemaAtMostOne = `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "a" { type = .int }
  field "b" { type = .int }
  field "c" { type = .int }
  field "d" { type = .int }
  at-most-one "x" = ["a", "b", "c"]
}
`

const v03gSchemaExactlyOne = `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "a" { type = .int }
  field "b" { type = .int }
  at-least-one "x1" = ["a", "b"]
  at-most-one "x2" = ["a", "b"]
}
`

const v03gSchemaVariant = `@lkal "0.1"
lkal-schema = "0.3"

def "sizing" {
  type = .record
  discriminator = "by"
  field "by" { type = .enum, required = true, values = [.profile, .slice] }
  field "label" { type = .string }
  variant "profile" {}
  variant "slice" {
    field "memory" { type = .int }
    field "fraction" { type = .decimal }
    at-least-one "size" = ["memory", "fraction"]
    at-most-one "tagged" = ["label", "memory"]
  }
}

root {
  field "z" { use = &def/sizing }
}
`

const v03gSchemaComplete = `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "lo" { type = .int, default = 10 }
  field "hi" { type = .int, default = 20 }
  non-decreasing "o" = ["lo", "hi"]
}
`

type v03gWantErr struct {
	code string
	msg  string
	path string
	hint string
	pos  lkal.Pos
}

type v03gErrTriple struct {
	code string
	path string
	hint string
}

func v03gToErrorList(t *testing.T, err error) []*lkal.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	var el *lkal.ErrorList
	if !errors.As(err, &el) {
		t.Fatalf("expected *lkal.ErrorList, got %T: %v", err, err)
	}
	if len(el.Errors) == 0 {
		t.Fatalf("expected non-empty ErrorList")
	}
	return el.Errors
}

func v03gCompile(t *testing.T, src string) *Schema {
	t.Helper()
	s, err := Compile("schema.lkal", []byte(src))
	if err != nil {
		t.Fatalf("Compile failed unexpectedly:\n%v", err)
	}
	return s
}

func v03gCompileErrors(t *testing.T, src string) []*lkal.Error {
	t.Helper()
	_, err := Compile("schema.lkal", []byte(src))
	return v03gToErrorList(t, err)
}

func v03gParse(t *testing.T, src string) *lkal.File {
	t.Helper()
	f, err := lkal.Parse("data.lkal", []byte(src))
	if err != nil {
		t.Fatalf("lkal.Parse failed unexpectedly:\n%v", err)
	}
	return f
}

func v03gMultiset(errs []*lkal.Error) []v03gErrTriple {
	out := make([]v03gErrTriple, len(errs))
	for i, e := range errs {
		out[i] = v03gErrTriple{
			code: e.Code,
			path: e.Path,
			hint: e.Hint,
		}
	}
	slices.SortFunc(out, func(a, b v03gErrTriple) int {
		if c := cmp.Compare(a.code, b.code); c != 0 {
			return c
		}
		if c := cmp.Compare(a.path, b.path); c != 0 {
			return c
		}
		return cmp.Compare(a.hint, b.hint)
	})
	return out
}

func v03gMatchErr(got *lkal.Error, want v03gWantErr) bool {
	if got.Code != want.code || got.Path != want.path {
		return false
	}
	if want.msg != "" && got.Msg != want.msg {
		return false
	}
	if want.hint != "" && got.Hint != want.hint {
		return false
	}
	if want.pos.Line > 0 && got.Pos != want.pos {
		return false
	}
	return true
}

func v03gAssertErrors(t *testing.T, errs []*lkal.Error, exactCount int, wants []v03gWantErr) {
	t.Helper()
	if exactCount > 0 && len(errs) != exactCount {
		t.Errorf("got %d error(s), want exactly %d:\n%v", len(errs), exactCount, &lkal.ErrorList{Errors: errs})
	}
	used := make([]bool, len(errs))
	for _, want := range wants {
		matched := false
		for i, got := range errs {
			if !used[i] && v03gMatchErr(got, want) {
				used[i] = true
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("missing expected error %+v; got:\n%v", want, &lkal.ErrorList{Errors: errs})
		}
	}
}

func v03gValidateOK(t *testing.T, s *Schema, doc string) {
	t.Helper()
	f := v03gParse(t, doc)
	if err := s.Validate(f); err != nil {
		t.Errorf("Validate failed unexpectedly:\n%v", err)
	}
	if err := s.ValidateValue(f.Data()); err != nil {
		t.Errorf("ValidateValue failed unexpectedly:\n%v", err)
	}
}

func v03gValidateErrors(t *testing.T, s *Schema, doc string, exactCount int, wants []v03gWantErr) {
	t.Helper()
	f := v03gParse(t, doc)

	fileErrs := v03gToErrorList(t, s.Validate(f))
	v03gAssertErrors(t, fileErrs, exactCount, wants)

	valErrs := v03gToErrorList(t, s.ValidateValue(f.Data()))
	gotFile := v03gMultiset(fileErrs)
	gotVal := v03gMultiset(valErrs)
	if !slices.Equal(gotFile, gotVal) {
		t.Errorf("Validate vs ValidateValue (Code, Path, Hint) multiset mismatch:\n  Validate:      %v\n  ValidateValue: %v", gotFile, gotVal)
	}
}

func TestV03GroupsQuantityAtLeastOneAndNonDecreasing(t *testing.T) {
	s := v03gCompile(t, v03gSchemaG1)

	okCases := []struct {
		name string
		doc  string
	}{
		{
			name: "A2_min_only",
			doc:  "@lkal \"0.1\"\nr { min = 1Gi }\n",
		},
		{
			name: "A2_max_only",
			doc:  "@lkal \"0.1\"\nr { max = 1Gi }\n",
		},
		{
			name: "A2_scaled_strictly_increasing",
			doc:  "@lkal \"0.1\"\nr { min = 512Mi, max = 1Gi }\n",
		},
		{
			name: "A2_equal_after_scaling",
			doc:  "@lkal \"0.1\"\nr { min = 1024Mi, max = 1Gi }\n",
		},
		{
			name: "A2_equal_same_unit",
			doc:  "@lkal \"0.1\"\nr { min = 1Gi, max = 1Gi }\n",
		},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateOK(t, s, tc.doc)
		})
	}

	errCases := []struct {
		name       string
		doc        string
		exactCount int
		wants      []v03gWantErr
	}{
		{
			name:       "A1_empty_record",
			doc:        "@lkal \"0.1\"\nr {}\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L502",
					msg:  "missing required field",
					path: "r/min",
					hint: "add at least one of min, max",
					pos:  lkal.Pos{Line: 2, Col: 1},
				},
			},
		},
		{
			name:       "A1_only_unrelated_field",
			doc:        "@lkal \"0.1\"\nr { note = \"x\" }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L502",
					msg:  "missing required field",
					path: "r/min",
					hint: "add at least one of min, max",
					pos:  lkal.Pos{Line: 2, Col: 1},
				},
			},
		},
		{
			name:       "A3_decreasing_same_unit",
			doc:        "@lkal \"0.1\"\nr {\n  min = 80Gi\n  max = 40Gi\n}\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "r/max",
					hint: "must be >= min (80Gi)",
					pos:  lkal.Pos{Line: 4, Col: 9},
				},
			},
		},
		{
			name:       "A3_decreasing_across_units",
			doc:        "@lkal \"0.1\"\nr {\n  min = 2Gi\n  max = 1025Mi\n}\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "r/max",
					hint: "must be >= min (2Gi)",
					pos:  lkal.Pos{Line: 4, Col: 9},
				},
			},
		},
		{
			name:       "A3_document_order_does_not_matter",
			doc:        "@lkal \"0.1\"\nr {\n  max = 40Gi\n  min = 80Gi\n}\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "r/max",
					hint: "must be >= min (80Gi)",
					pos:  lkal.Pos{Line: 3, Col: 9},
				},
			},
		},
		{
			name:       "A4_invalid_unit_skips_comparison",
			doc:        "@lkal \"0.1\"\nr { min = 1GB, max = 1Mi }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L507",
					msg:  "unit not allowed",
					path: "r/min",
				},
			},
		},
		{
			name:       "A4_type_mismatch_skips_comparison",
			doc:        "@lkal \"0.1\"\nr { min = \"x\", max = 1Mi }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L501",
					msg:  "type mismatch",
					path: "r/min",
				},
			},
		},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateErrors(t, s, tc.doc, tc.exactCount, tc.wants)
		})
	}
}

func TestV03GroupsNumbersNonDecreasing(t *testing.T) {
	s := v03gCompile(t, v03gSchemaNumbers)

	okCases := []struct {
		name string
		doc  string
	}{
		{
			name: "B1_all_equal_int_decimal",
			doc:  "@lkal \"0.1\"\nlo = 1\nmid = 1.0\nhi = 1\n",
		},
		{
			name: "B1_single_member_present",
			doc:  "@lkal \"0.1\"\nlo = 1\n",
		},
		{
			name: "B1_empty_document",
			doc:  "@lkal \"0.1\"\n",
		},
		{
			name: "B1_middle_absent_increasing",
			doc:  "@lkal \"0.1\"\nlo = 1\nhi = 5\n",
		},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateOK(t, s, tc.doc)
		})
	}

	errCases := []struct {
		name       string
		doc        string
		exactCount int
		wants      []v03gWantErr
	}{
		{
			name:       "B2_lo_gt_hi_with_mid_absent",
			doc:        "@lkal \"0.1\"\nlo = 2\nhi = 1\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "hi",
					hint: "must be >= lo (2)",
				},
			},
		},
		{
			name:       "B3_mid_lt_lo",
			doc:        "@lkal \"0.1\"\nlo = 1\nmid = 0.5\nhi = 3\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "mid",
					hint: "must be >= lo (1)",
				},
			},
		},
		{
			name:       "B4_strictly_decreasing_chain",
			doc:        "@lkal \"0.1\"\nlo = 3\nmid = 2.5\nhi = 1\n",
			exactCount: 2,
			wants: []v03gWantErr{
				{
					code: "L504",
					msg:  "value out of range",
					path: "mid",
					hint: "must be >= lo (3)",
				},
				{
					code: "L504",
					msg:  "value out of range",
					path: "hi",
					hint: "must be >= mid (2.5)",
				},
			},
		},
		{
			name:       "B5_wrong_type_mid_skipped_neighbours_compared",
			doc:        "@lkal \"0.1\"\nlo = 5\nmid = \"x\"\nhi = 1\n",
			exactCount: 2,
			wants: []v03gWantErr{
				{
					code: "L501",
					msg:  "type mismatch",
					path: "mid",
				},
				{
					code: "L504",
					msg:  "value out of range",
					path: "hi",
					hint: "must be >= lo (5)",
				},
			},
		},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateErrors(t, s, tc.doc, tc.exactCount, tc.wants)
		})
	}
}

func TestV03GroupsAtMostOneAndExactlyOne(t *testing.T) {
	t.Run("at_most_one", func(t *testing.T) {
		s := v03gCompile(t, v03gSchemaAtMostOne)

		okCases := []struct {
			name string
			doc  string
		}{
			{name: "C1_empty", doc: "@lkal \"0.1\"\n"},
			{name: "C1_single_member", doc: "@lkal \"0.1\"\na = 1\n"},
			{name: "C1_one_member_and_unrelated", doc: "@lkal \"0.1\"\nc = 1\nd = 2\n"},
		}
		for _, tc := range okCases {
			t.Run(tc.name, func(t *testing.T) {
				v03gValidateOK(t, s, tc.doc)
			})
		}

		errCases := []struct {
			name       string
			doc        string
			exactCount int
			wants      []v03gWantErr
		}{
			{
				name:       "C2_a_and_b_conflict",
				doc:        "@lkal \"0.1\"\na = 1\nb = 2\n",
				exactCount: 1,
				wants: []v03gWantErr{
					{
						code: "L511",
						msg:  "conflicting fields",
						path: "b",
						hint: "cannot be combined with a",
						pos:  lkal.Pos{Line: 3, Col: 1},
					},
				},
			},
			{
				name:       "C3_document_order_ignored_group_order_wins",
				doc:        "@lkal \"0.1\"\nc = 1\nb = 2\n",
				exactCount: 1,
				wants: []v03gWantErr{
					{
						code: "L511",
						msg:  "conflicting fields",
						path: "c",
						hint: "cannot be combined with b",
						pos:  lkal.Pos{Line: 2, Col: 1},
					},
				},
			},
			{
				name:       "C4_three_members_report_two_conflicts",
				doc:        "@lkal \"0.1\"\na = 1\nb = 2\nc = 3\n",
				exactCount: 2,
				wants: []v03gWantErr{
					{
						code: "L511",
						msg:  "conflicting fields",
						path: "b",
						hint: "cannot be combined with a",
						pos:  lkal.Pos{Line: 3, Col: 1},
					},
					{
						code: "L511",
						msg:  "conflicting fields",
						path: "c",
						hint: "cannot be combined with a",
						pos:  lkal.Pos{Line: 4, Col: 1},
					},
				},
			},
		}
		for _, tc := range errCases {
			t.Run(tc.name, func(t *testing.T) {
				v03gValidateErrors(t, s, tc.doc, tc.exactCount, tc.wants)
			})
		}
	})

	t.Run("C5_exactly_one", func(t *testing.T) {
		s := v03gCompile(t, v03gSchemaExactlyOne)

		t.Run("empty_missing", func(t *testing.T) {
			v03gValidateErrors(t, s, "@lkal \"0.1\"\n", 1, []v03gWantErr{
				{
					code: "L502",
					msg:  "missing required field",
					path: "a",
					hint: "add at least one of a, b",
				},
			})
		})

		t.Run("both_present_conflict", func(t *testing.T) {
			v03gValidateErrors(t, s, "@lkal \"0.1\"\na = 1\nb = 1\n", 1, []v03gWantErr{
				{
					code: "L511",
					msg:  "conflicting fields",
					path: "b",
					hint: "cannot be combined with a",
					pos:  lkal.Pos{Line: 3, Col: 1},
				},
			})
		})

		t.Run("one_present_ok", func(t *testing.T) {
			v03gValidateOK(t, s, "@lkal \"0.1\"\na = 1\n")
		})
	})
}

func TestV03GroupsInsideVariants(t *testing.T) {
	s := v03gCompile(t, v03gSchemaVariant)

	okCases := []struct {
		name string
		doc  string
	}{
		{
			name: "D1_profile_variant_skips_slice_groups",
			doc:  "@lkal \"0.1\"\nz { by = .profile }\n",
		},
		{
			name: "D1_profile_variant_with_label",
			doc:  "@lkal \"0.1\"\nz { by = .profile, label = \"x\" }\n",
		},
		{
			name: "D3_slice_variant_with_fraction",
			doc:  "@lkal \"0.1\"\nz { by = .slice, fraction = 0.5 }\n",
		},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateOK(t, s, tc.doc)
		})
	}

	errCases := []struct {
		name       string
		doc        string
		exactCount int
		wants      []v03gWantErr
	}{
		{
			name:       "D2_slice_variant_missing_at_least_one",
			doc:        "@lkal \"0.1\"\nz { by = .slice }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L502",
					msg:  "missing required field",
					path: "z/memory",
					hint: "add at least one of memory, fraction",
				},
			},
		},
		{
			name:       "D4_slice_variant_conflict_with_enclosing_field",
			doc:        "@lkal \"0.1\"\nz { by = .slice, label = \"x\", memory = 1 }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L511",
					msg:  "conflicting fields",
					path: "z/memory",
					hint: "cannot be combined with label",
				},
			},
		},
		{
			name:       "D5_missing_discriminator_skips_variant_groups",
			doc:        "@lkal \"0.1\"\nz { label = \"x\" }\n",
			exactCount: 1,
			wants: []v03gWantErr{
				{
					code: "L502",
					msg:  "missing required field",
					path: "z/by",
				},
			},
		},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			v03gValidateErrors(t, s, tc.doc, tc.exactCount, tc.wants)
		})
	}
}

func TestV03GroupsCompileErrors(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		exactCount int // 0 means "at least one matching error"
		want       v03gWantErr
	}{
		{
			name: "E1_at_least_one_single_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-least-one "g" = ["a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-least-one/g",
				hint: "at-least-one must list at least two fields",
			},
		},
		{
			name: "E1_at_most_one_single_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-most-one "g" = ["a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-most-one/g",
				hint: "at-most-one must list at least two fields",
			},
		},
		{
			name: "E1_non_decreasing_single_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  non-decreasing "g" = ["a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: "non-decreasing must list at least two fields",
			},
		},
		{
			name: "E2_duplicate_names_at_least_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-least-one "g" = ["a", "a"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/at-least-one/g",
			},
		},
		{
			name: "E2_duplicate_names_at_most_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-most-one "g" = ["a", "a"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/at-most-one/g",
			},
		},
		{
			name: "E2_duplicate_names_non_decreasing",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  non-decreasing "g" = ["a", "a"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/non-decreasing/g",
			},
		},
		{
			name: "E3_unknown_field_at_least_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-least-one "g" = ["a", "nope"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-least-one/g",
				hint: `"nope" is not a field of this record`,
			},
		},
		{
			name: "E3_unknown_field_at_most_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  at-most-one "g" = ["a", "nope"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-most-one/g",
				hint: `"nope" is not a field of this record`,
			},
		},
		{
			name: "E3_unknown_field_non_decreasing",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int }
  non-decreasing "g" = ["a", "nope"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: `"nope" is not a field of this record`,
			},
		},
		{
			name: "E3_record_group_naming_variant_only_field_at_least_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "tag"
  field "tag" { type = .enum, required = true, values = [.a, .b] }
  field "common" { type = .int }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {}
  at-least-one "g" = ["common", "only-a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-least-one/g",
				hint: `"only-a" is not a field of this record`,
			},
		},
		{
			name: "E3_record_group_naming_variant_only_field_at_most_one",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "tag"
  field "tag" { type = .enum, required = true, values = [.a, .b] }
  field "common" { type = .int }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {}
  at-most-one "g" = ["common", "only-a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-most-one/g",
				hint: `"only-a" is not a field of this record`,
			},
		},
		{
			name: "E3_record_group_naming_variant_only_field_non_decreasing",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "tag"
  field "tag" { type = .enum, required = true, values = [.a, .b] }
  field "common" { type = .int }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {}
  non-decreasing "g" = ["common", "only-a"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: `"only-a" is not a field of this record`,
			},
		},
		{
			name: "E4_at_least_one_required_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int, required = true }
  field "b" { type = .int }
  at-least-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-least-one/g",
				hint: `field "a" is required and cannot be in at-least-one`,
			},
		},
		{
			name: "E4_at_least_one_default_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int, default = 1 }
  field "b" { type = .int }
  at-least-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-least-one/g",
				hint: `field "a" has a default and cannot be in at-least-one`,
			},
		},
		{
			name: "E4_at_most_one_required_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int, required = true }
  field "b" { type = .int }
  at-most-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-most-one/g",
				hint: `field "a" is required and cannot be in at-most-one`,
			},
		},
		{
			name: "E4_at_most_one_default_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .int, default = 1 }
  field "b" { type = .int }
  at-most-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/at-most-one/g",
				hint: `field "a" has a default and cannot be in at-most-one`,
			},
		},
		{
			name: "E5_non_decreasing_string_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "n" { type = .int }
  field "s" { type = .string }
  non-decreasing "g" = ["n", "s"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: `non-decreasing field "s" must be .int, .decimal or a .quantity with unit-scales`,
			},
		},
		{
			name: "E5_non_decreasing_quantity_without_unit_scales",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "q" { type = .quantity, unit-scales { Mi = 1 } }
  field "s" { type = .quantity, units = ["Mi"] }
  non-decreasing "g" = ["q", "s"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: `non-decreasing field "s" must be .int, .decimal or a .quantity with unit-scales`,
			},
		},
		{
			name: "E5_non_decreasing_union_member",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "n" { type = .int }
  field "s" { types = [.int, .string] }
  non-decreasing "g" = ["n", "s"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: `non-decreasing field "s" must be .int, .decimal or a .quantity with unit-scales`,
			},
		},
		{
			name: "E6_non_decreasing_mixed_number_and_quantity",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "n" { type = .int }
  field "q" { type = .quantity, unit-scales { Mi = 1, Gi = 1024 } }
  non-decreasing "g" = ["n", "q"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: "non-decreasing fields must all be numbers or all be quantities with the same unit-scales",
			},
		},
		{
			name: "E6_non_decreasing_different_scale_values",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .quantity, unit-scales { Mi = 1, Gi = 1024 } }
  field "b" { type = .quantity, unit-scales { Mi = 1, Gi = 1000 } }
  non-decreasing "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: "non-decreasing fields must all be numbers or all be quantities with the same unit-scales",
			},
		},
		{
			name: "E6_non_decreasing_different_unit_sets",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "a" { type = .quantity, unit-scales { Mi = 1 } }
  field "b" { type = .quantity, unit-scales { Mi = 1, Gi = 1024 } }
  non-decreasing "g" = ["a", "b"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/g",
				hint: "non-decreasing fields must all be numbers or all be quantities with the same unit-scales",
			},
		},
		{
			name: "E8_non_decreasing_unordered_defaults",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  field "lo" { type = .int, default = 5 }
  field "hi" { type = .int, default = 1 }
  non-decreasing "o" = ["lo", "hi"]
}
root {}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "def/x/non-decreasing/o",
				hint: "default of hi (1) must be >= default of lo (5)",
			},
		},
		{
			name: "E9_at_least_one_on_map",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .map
  value { type = .int }
  at-least-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/at-least-one",
				hint: "at-least-one is only allowed for .record",
			},
		},
		{
			name: "E9_at_most_one_on_map",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .map
  value { type = .int }
  at-most-one "g" = ["a", "b"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/at-most-one",
				hint: "at-most-one is only allowed for .record",
			},
		},
		{
			name: "E9_non_decreasing_on_map",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .map
  value { type = .int }
  non-decreasing "g" = ["a", "b"]
}
root {}
`,
			exactCount: 0,
			want: v03gWantErr{
				code: "L601",
				msg:  "invalid schema",
				path: "def/x/non-decreasing",
				hint: "non-decreasing is only allowed for .record",
			},
		},
		{
			name: "E10_root_at_most_one_unknown_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
root {
  field "a" { type = .int }
  at-most-one "x" = ["a", "nope"]
}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "root/at-most-one/x",
				hint: `"nope" is not a field of this record`,
			},
		},
		{
			name: "E10_root_at_least_one_single_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
root {
  field "a" { type = .int }
  at-least-one "g" = ["a"]
}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "root/at-least-one/g",
				hint: "at-least-one must list at least two fields",
			},
		},
		{
			name: "E10_root_non_decreasing_unordered_defaults",
			src: `@lkal "0.1"
lkal-schema = "0.3"
root {
  field "lo" { type = .int, default = 5 }
  field "hi" { type = .int, default = 1 }
  non-decreasing "o" = ["lo", "hi"]
}
`,
			exactCount: 1,
			want: v03gWantErr{
				code: "L606",
				msg:  "conflicting constraints",
				path: "root/non-decreasing/o",
				hint: "default of hi (1) must be >= default of lo (5)",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := v03gCompileErrors(t, tc.src)
			v03gAssertErrors(t, errs, tc.exactCount, []v03gWantErr{tc.want})
		})
	}
}

func TestV03GroupsCompileValidAndEnforcement(t *testing.T) {
	t.Run("E7_equal_unit_scales_written_separately", func(t *testing.T) {
		s := v03gCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "a" {
    type = .quantity
    unit-scales { Mi = 1, Gi = 1024 }
  }
  field "b" {
    type = .quantity
    unit-scales { Gi = 1024.0, Mi = 1 }
  }
  non-decreasing "g" = ["a", "b"]
}
`)
		v03gValidateOK(t, s, "@lkal \"0.1\"\na = 1024Mi\nb = 1Gi\n")
		v03gValidateErrors(t, s, "@lkal \"0.1\"\na = 1Gi\nb = 1Mi\n", 1, []v03gWantErr{
			{
				code: "L504",
				msg:  "value out of range",
				path: "b",
				hint: "must be >= a (1Gi)",
			},
		})
	})

	t.Run("E8_ordered_defaults_compile", func(t *testing.T) {
		v03gCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "x" {
  type = .record
  field "lo" { type = .int, default = 1 }
  field "hi" { type = .int, default = 5 }
  non-decreasing "o" = ["lo", "hi"]
}

root {}
`)
	})

	t.Run("E8_equal_defaults_compile", func(t *testing.T) {
		v03gCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "x" {
  type = .record
  field "lo" { type = .int, default = 5 }
  field "hi" { type = .int, default = 5 }
  non-decreasing "o" = ["lo", "hi"]
}

root {}
`)
	})

	t.Run("E8_required_members_allowed_in_non_decreasing", func(t *testing.T) {
		v03gCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "x" {
  type = .record
  field "lo" { type = .int, required = true }
  field "hi" { type = .int, required = true }
  non-decreasing "o" = ["lo", "hi"]
}

root {}
`)
	})

	t.Run("E10_all_three_groups_directly_in_root", func(t *testing.T) {
		s := v03gCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

root {
  field "lo" { type = .int }
  field "hi" { type = .int }
  field "tag" { type = .string }
  at-least-one "req" = ["lo", "hi"]
  at-most-one "excl" = ["lo", "tag"]
  non-decreasing "ord" = ["lo", "hi"]
}
`)
		v03gValidateOK(t, s, "@lkal \"0.1\"\nhi = 10\ntag = \"ok\"\n")
		v03gValidateErrors(t, s, "@lkal \"0.1\"\n", 1, []v03gWantErr{
			{
				code: "L502",
				msg:  "missing required field",
				path: "lo",
				hint: "add at least one of lo, hi",
			},
		})
		v03gValidateErrors(t, s, "@lkal \"0.1\"\nlo = 1\ntag = \"bad\"\n", 1, []v03gWantErr{
			{
				code: "L511",
				msg:  "conflicting fields",
				path: "tag",
				hint: "cannot be combined with lo",
				pos:  lkal.Pos{Line: 3, Col: 1},
			},
		})
		v03gValidateErrors(t, s, "@lkal \"0.1\"\nlo = 10\nhi = 5\n", 1, []v03gWantErr{
			{
				code: "L504",
				msg:  "value out of range",
				path: "hi",
				hint: "must be >= lo (10)",
			},
		})
	})
}

func TestV03GroupsCompleteInteraction(t *testing.T) {
	s := v03gCompile(t, v03gSchemaComplete)
	f := v03gParse(t, "@lkal \"0.1\"\nhi = 5\n")

	if err := s.Validate(f); err != nil {
		t.Fatalf("Validate should succeed without injecting defaults, got:\n%v", err)
	}
	if err := s.ValidateValue(f.Data()); err != nil {
		t.Fatalf("ValidateValue should succeed without injecting defaults, got:\n%v", err)
	}

	completed, err := s.Complete(f.Data())
	if err != nil {
		t.Fatalf("Complete failed unexpectedly:\n%v", err)
	}
	wantCompleted := lkal.Record{
		Fields: []lkal.Field{
			{Key: "hi", Value: lkal.Int(5)},
			{Key: "lo", Value: lkal.Int(10)},
		},
	}
	if !lkal.Equal(completed, wantCompleted) {
		t.Errorf("Complete returned %v, want %v", completed, wantCompleted)
	}

	errs := v03gToErrorList(t, s.ValidateValue(completed))
	v03gAssertErrors(t, errs, 1, []v03gWantErr{
		{
			code: "L504",
			msg:  "value out of range",
			path: "hi",
			hint: "must be >= lo (10)",
		},
	})
}
