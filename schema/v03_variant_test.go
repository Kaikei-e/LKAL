package schema

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/Kaikei-e/LKAL"
)

const v03vSharingDef = `def "sharing" {
  type = .record
  discriminator = "mode"
  field "mode" {
    type = .enum
    required = true
    values = [.exclusive, .time-sliced, .shared]
  }
  field "note" { type = .string }
  field "prio" { type = .int, default = 1 }
  variant "exclusive" {}
  variant "time-sliced" {
    field "max-clients" { type = .int, required = true, min = 2 }
    field "slice" { type = .int, default = 50 }
  }
  variant "shared" {
    field "max-clients" { type = .string }
    field "limit" { type = .int, default = 7 }
  }
}`

const v03vSchemaS1 = "@lkal \"0.1\"\nlkal-schema = \"0.3\"\n\n" + v03vSharingDef + `

root {
  field "s" { use = &def/sharing }
}
`

const v03vSchemaS1Open = `@lkal "0.1"
lkal-schema = "0.3"

def "sharing" {
  type = .record
  open = true
  discriminator = "mode"
  field "mode" {
    type = .enum
    required = true
    values = [.exclusive, .time-sliced, .shared]
  }
  field "note" { type = .string }
  field "prio" { type = .int, default = 1 }
  variant "exclusive" {}
  variant "time-sliced" {
    field "max-clients" { type = .int, required = true, min = 2 }
    field "slice" { type = .int, default = 50 }
  }
  variant "shared" {
    field "max-clients" { type = .string }
    field "limit" { type = .int, default = 7 }
  }
}

root {
  field "s" { use = &def/sharing }
}
`

const v03vSchemaS2 = `@lkal "0.1"
lkal-schema = "0.3"

def "part" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.whole, .partition] }
  variant "whole" {}
  variant "partition" {
    discriminator = "by"
    field "by" { type = .enum, required = true, values = [.profile, .slice] }
    variant "profile" {
      field "profiles" {
        type = .list
        required = true
        min-items = 1
        items { type = .string }
      }
    }
    variant "slice" {
      field "fraction" { type = .decimal, min-exclusive = 0, max = 1 }
    }
  }
}

root {
  field "p" { use = &def/part }
}
`

type v03vWantErr struct {
	code    string
	msg     string
	path    string
	hint    string
	hintSub string
	pos     lkal.Pos
}

type v03vErrKey struct {
	code string
	path string
	hint string
}

func v03vCompileErrors(t *testing.T, src string) []*lkal.Error {
	t.Helper()
	_, err := Compile("schema.lkal", []byte(src))
	return assertErrorList(t, err)
}

func v03vMultiset(errs []*lkal.Error) map[v03vErrKey]int {
	m := make(map[v03vErrKey]int, len(errs))
	for _, e := range errs {
		m[v03vErrKey{code: e.Code, path: e.Path, hint: e.Hint}]++
	}
	return m
}

func v03vFormatErrors(errs []*lkal.Error) string {
	lines := make([]string, len(errs))
	for i, e := range errs {
		lines[i] = fmt.Sprintf("  [%d] code=%s msg=%q pos=%d:%d path=%q hint=%q",
			i, e.Code, e.Msg, e.Pos.Line, e.Pos.Col, e.Path, e.Hint)
	}
	return strings.Join(lines, "\n")
}

func v03vMatchErrors(t *testing.T, label string, errs []*lkal.Error, want []v03vWantErr, exact bool) {
	t.Helper()
	if exact && len(errs) != len(want) {
		t.Fatalf("%s: got %d error(s), want exactly %d:\n%s", label, len(errs), len(want), v03vFormatErrors(errs))
	}
	used := make([]bool, len(errs))
	for _, w := range want {
		matched := false
		for i, e := range errs {
			if used[i] {
				continue
			}
			if e.Code != w.code || e.Path != w.path {
				continue
			}
			if w.msg != "" && e.Msg != w.msg {
				continue
			}
			if w.hint != "" && e.Hint != w.hint {
				continue
			}
			if w.hintSub != "" && !strings.Contains(e.Hint, w.hintSub) {
				continue
			}
			if w.pos.Line > 0 && e.Pos != w.pos {
				continue
			}
			used[i] = true
			matched = true
			break
		}
		if !matched {
			t.Errorf("%s: missing expected error %+v in:\n%s", label, w, v03vFormatErrors(errs))
		}
	}
}

func v03vWrapRecord(key, body string) string {
	return "@lkal \"0.1\"\n" + key + " {\n" + body + "\n}\n"
}

func v03vCheckData(t *testing.T, s *Schema, docSrc string, want []v03vWantErr, exact bool) {
	t.Helper()
	doc := mustParse(t, "data.lkal", docSrc)
	errFile := s.Validate(doc)
	errVal := s.ValidateValue(doc.Data())
	if len(want) == 0 {
		if errFile != nil {
			t.Errorf("Validate: expected nil, got:\n%v", errFile)
		}
		if errVal != nil {
			t.Errorf("ValidateValue: expected nil, got:\n%v", errVal)
		}
		return
	}
	errsFile := assertErrorList(t, errFile)
	errsVal := assertErrorList(t, errVal)
	v03vMatchErrors(t, "Validate", errsFile, want, exact)
	if !maps.Equal(v03vMultiset(errsFile), v03vMultiset(errsVal)) {
		t.Errorf("Validate and ValidateValue (Code, Path, Hint) multisets differ:\nValidate:\n%s\nValidateValue:\n%s",
			v03vFormatErrors(errsFile), v03vFormatErrors(errsVal))
	}
}

func TestV03VariantValidateS1(t *testing.T) {
	s1 := mustCompile(t, v03vSchemaS1)

	tests := []struct {
		name  string
		body  string
		want  []v03vWantErr
		exact bool
	}{
		{
			name: "A1_exclusive_minimal",
			body: "  mode = .exclusive",
		},
		{
			name: "A1_exclusive_with_base_field",
			body: "  mode = .exclusive\n  note = \"x\"",
		},
		{
			name: "A2_other_variant_field_rejected",
			body: "  mode = .exclusive\n  max-clients = 4",
			want: []v03vWantErr{
				{
					code: "L503",
					msg:  "unknown field",
					path: "s/max-clients",
					hint: `field "max-clients" is not allowed when mode is .exclusive`,
					pos:  lkal.Pos{Line: 4, Col: 3},
				},
			},
			exact: true,
		},
		{
			name: "A3_missing_required_variant_field",
			body: "  mode = .time-sliced",
			want: []v03vWantErr{
				{
					code: "L502",
					path: "s/max-clients",
					hint: "add max-clients",
					pos:  lkal.Pos{Line: 2, Col: 1},
				},
			},
			exact: true,
		},
		{
			name: "A4_variant_field_min_bound",
			body: "  mode = .time-sliced\n  max-clients = 1",
			want: []v03vWantErr{
				{
					code: "L504",
					path: "s/max-clients",
					hint: "must be >= 2",
				},
			},
			exact: true,
		},
		{
			name: "A5_shared_same_name_string_ok",
			body: "  mode = .shared\n  max-clients = \"many\"",
		},
		{
			name: "A5_shared_same_name_wrong_type",
			body: "  mode = .shared\n  max-clients = 4",
			want: []v03vWantErr{
				{
					code: "L501",
					path: "s/max-clients",
					hint: "expected string, got int",
				},
			},
			exact: true,
		},
		{
			name: "A6_other_sibling_variant_field_rejected",
			body: "  mode = .time-sliced\n  max-clients = 2\n  limit = 1",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "s/limit",
					hint: `field "limit" is not allowed when mode is .time-sliced`,
				},
			},
			exact: true,
		},
		{
			name: "A7_unknown_everywhere_exclusive",
			body: "  mode = .exclusive\n  zzzzzz = 1",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "s/zzzzzz",
					hint: "allowed fields: mode, note, prio",
				},
			},
			exact: true,
		},
		{
			name: "A7_unknown_everywhere_time_sliced",
			body: "  mode = .time-sliced\n  max-clients = 2\n  zzzzzz = 1",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "s/zzzzzz",
					hint: "allowed fields: mode, note, prio, max-clients, slice",
				},
			},
			exact: true,
		},
		{
			name: "A8_missing_discriminator_skips_variant_fields",
			body: "  max-clients = 4\n  zzzzzz = 1",
			want: []v03vWantErr{
				{
					code: "L502",
					path: "s/mode",
					hint: "add mode",
				},
				{
					code: "L503",
					path: "s/zzzzzz",
					hint: "allowed fields: mode, note, prio",
				},
			},
			exact: true,
		},
		{
			name: "A9_invalid_tag_value",
			body: "  mode = .bogus\n  max-clients = \"x\"\n  limit = \"bad\"",
			want: []v03vWantErr{
				{
					code: "L506",
					path: "s/mode",
				},
			},
			exact: true,
		},
		{
			name: "A9_wrong_tag_type",
			body: "  mode = \"exclusive\"\n  slice = \"x\"",
			want: []v03vWantErr{
				{
					code: "L501",
					path: "s/mode",
				},
			},
			exact: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03vCheckData(t, s1, v03vWrapRecord("s", tc.body), tc.want, tc.exact)
		})
	}

	t.Run("A10_open_record", func(t *testing.T) {
		sOpen := mustCompile(t, v03vSchemaS1Open)

		t.Run("other_variant_field_still_rejected", func(t *testing.T) {
			v03vCheckData(t, sOpen, v03vWrapRecord("s", "  mode = .exclusive\n  max-clients = 4"), []v03vWantErr{
				{
					code: "L503",
					msg:  "unknown field",
					path: "s/max-clients",
					hint: `field "max-clients" is not allowed when mode is .exclusive`,
					pos:  lkal.Pos{Line: 4, Col: 3},
				},
			}, true)
		})

		t.Run("unknown_everywhere_allowed", func(t *testing.T) {
			v03vCheckData(t, sOpen, v03vWrapRecord("s", "  mode = .exclusive\n  zzzzzz = 1"), nil, true)
		})
	})
}

func TestV03VariantValidateS2Nested(t *testing.T) {
	s2 := mustCompile(t, v03vSchemaS2)

	tests := []struct {
		name  string
		body  string
		want  []v03vWantErr
		exact bool
	}{
		{
			name: "B1_whole_ok",
			body: "  mode = .whole",
		},
		{
			name: "B1_partition_profile_ok",
			body: "  mode = .partition\n  by = .profile\n  profiles = [\"a\"]",
		},
		{
			name: "B1_partition_slice_minimal_ok",
			body: "  mode = .partition\n  by = .slice",
		},
		{
			name: "B1_partition_slice_with_fraction_ok",
			body: "  mode = .partition\n  by = .slice\n  fraction = 0.25",
		},
		{
			name: "B2_whole_with_inner_discriminator",
			body: "  mode = .whole\n  by = .slice",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "p/by",
					hint: `field "by" is not allowed when mode is .whole`,
				},
			},
			exact: true,
		},
		{
			name: "B3_whole_with_deep_variant_field",
			body: "  mode = .whole\n  fraction = 0.5",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "p/fraction",
					hint: `field "fraction" is not allowed when mode is .whole`,
				},
			},
			exact: true,
		},
		{
			name: "B4_partition_missing_inner_discriminator",
			body: "  mode = .partition",
			want: []v03vWantErr{
				{
					code: "L502",
					path: "p/by",
					hint: "add by",
				},
			},
			exact: true,
		},
		{
			name: "B5_partition_profile_missing_profiles",
			body: "  mode = .partition\n  by = .profile",
			want: []v03vWantErr{
				{
					code: "L502",
					path: "p/profiles",
				},
			},
			exact: true,
		},
		{
			name: "B6_partition_slice_with_profile_field",
			body: "  mode = .partition\n  by = .slice\n  profiles = [\"a\"]",
			want: []v03vWantErr{
				{
					code: "L503",
					path: "p/profiles",
					hint: `field "profiles" is not allowed when by is .slice`,
				},
			},
			exact: true,
		},
		{
			name: "B7_partition_slice_fraction_min_exclusive",
			body: "  mode = .partition\n  by = .slice\n  fraction = 0.0",
			want: []v03vWantErr{
				{
					code: "L504",
					path: "p/fraction",
					hint: "must be > 0",
				},
			},
			exact: true,
		},
		{
			name: "B8_partition_invalid_inner_tag",
			body: "  mode = .partition\n  by = .bogus\n  fraction = \"x\"\n  profiles = 1",
			want: []v03vWantErr{
				{
					code: "L506",
					path: "p/by",
				},
			},
			exact: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v03vCheckData(t, s2, v03vWrapRecord("p", tc.body), tc.want, tc.exact)
		})
	}
}

func TestV03VariantCompile(t *testing.T) {
	errTests := []struct {
		name  string
		src   string
		want  []v03vWantErr
		exact bool
	}{
		{
			name: "C1_discriminator_without_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b] }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/discriminator",
					hint: "discriminator and variant must be specified together",
				},
			},
			exact: true,
		},
		{
			name: "C1_variant_without_discriminator",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant",
					hint: "discriminator and variant must be specified together",
				},
			},
			exact: true,
		},
		{
			name: "C2_discriminator_not_a_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "kind"
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/discriminator",
					hint: `discriminator "kind" is not a field of this record`,
				},
			},
			exact: true,
		},
		{
			name: "C3_discriminator_string_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .string, required = true }
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/discriminator",
					hint: `discriminator field "mode" must be an .enum`,
				},
			},
			exact: true,
		},
		{
			name: "C3_discriminator_union_field",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { types = [.enum, .string], values = [.a], required = true }
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/discriminator",
					hint: `discriminator field "mode" must be an .enum`,
				},
			},
			exact: true,
		},
		{
			name: "C4_discriminator_not_required",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, values = [.a] }
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/discriminator",
					hint: `discriminator field "mode" must be required`,
				},
			},
			exact: true,
		},
		{
			name: "C6_missing_one_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b, .c] }
  variant "a" {}
  variant "b" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant",
					hint: `add variant "c" {}`,
				},
			},
			exact: true,
		},
		{
			name: "C6_missing_two_variants",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b, .c] }
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant",
					hint: `add variant "b" {}`,
				},
				{
					code: "L606",
					path: "def/x/variant",
					hint: `add variant "c" {}`,
				},
			},
			exact: true,
		},
		{
			name: "C7_extra_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {}
  variant "bogus" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant/bogus",
					hint: `variant "bogus" is not a value of mode`,
				},
			},
			exact: true,
		},
		{
			name: "C8_variant_field_collides_with_base",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  field "note" { type = .string }
  variant "a" {
    field "note" { type = .int }
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant/a/field/note",
					hint: `field "note" is already declared outside this variant`,
				},
			},
			exact: true,
		},
		{
			name: "C8_nested_variant_field_collides_with_enclosing_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {
    discriminator = "sub"
    field "sub" { type = .enum, required = true, values = [.p] }
    field "outer" { type = .string }
    variant "p" {
      field "outer" { type = .int }
    }
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant/a/variant/p/field/outer",
					hint: `field "outer" is already declared outside this variant`,
				},
			},
			exact: true,
		},
		{
			name: "C9_variant_field_collides_with_reserved",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  reserved = ["old"]
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {
    field "old" { type = .string }
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "def/x/variant/a/field/old",
					hint: `field "old" cannot be both declared and reserved`,
				},
			},
			exact: true,
		},
		{
			name: "C10_open_inside_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {
    open = true
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L601",
					path: "def/x/variant/a/open",
				},
			},
			exact: false,
		},
		{
			name: "C10_reserved_inside_variant",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {
    reserved = ["q"]
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L601",
					path: "def/x/variant/a/reserved",
				},
			},
			exact: false,
		},
		{
			name: "C11_discriminator_on_map",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .map
  value { type = .string }
  discriminator = "mode"
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L601",
					path: "def/x/discriminator",
					hint: "discriminator is only allowed for .record",
				},
			},
			exact: false,
		},
		{
			name: "C11_variant_on_map",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .map
  value { type = .string }
  variant "a" {}
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L601",
					path: "def/x/variant",
					hint: "variant is only allowed for .record",
				},
			},
			exact: false,
		},
		{
			name: "C13_unique_by_variant_field_rejected",
			src: "@lkal \"0.1\"\nlkal-schema = \"0.3\"\n\n" + v03vSharingDef + `

root {
  field "items" {
    type = .map
    unique-by = ["max-clients"]
    value { use = &def/sharing }
  }
}
`,
			want: []v03vWantErr{
				{
					code: "L606",
					path: "root/field/items/unique-by",
					hint: `unique-by field "max-clients" is not declared in record`,
				},
			},
			exact: true,
		},
		{
			name: "C14_variant_field_default_invalid",
			src: `@lkal "0.1"
lkal-schema = "0.3"
def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a] }
  variant "a" {
    field "n" { type = .int, default = "x" }
  }
}
root {}
`,
			want: []v03vWantErr{
				{
					code: "L605",
					path: "def/x/variant/a/field/n/default",
				},
			},
			exact: true,
		},
		{
			name: "C15_discriminated_default_invalid",
			src: "@lkal \"0.1\"\nlkal-schema = \"0.3\"\n\n" + v03vSharingDef + `

root {
  field "s" {
    use = &def/sharing
    default {
      mode = .exclusive
      max-clients = 1
    }
  }
}
`,
			want: []v03vWantErr{
				{
					code:    "L605",
					path:    "root/field/s/default",
					hintSub: "is not allowed when mode is .exclusive",
				},
			},
			exact: true,
		},
	}

	for _, tc := range errTests {
		t.Run(tc.name, func(t *testing.T) {
			errs := v03vCompileErrors(t, tc.src)
			v03vMatchErrors(t, "Compile", errs, tc.want, tc.exact)
		})
	}

	t.Run("C5_discriminator_via_use", func(t *testing.T) {
		s := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "mode-enum" {
  type = .enum
  values = [.a, .b]
}

def "x" {
  type = .record
  discriminator = "mode"
  field "mode" { use = &def/mode-enum, required = true }
  variant "a" {
    field "only-a" { type = .int, required = true }
  }
  variant "b" {}
}

root {
  field "x" { use = &def/x }
}
`)
		v03vCheckData(t, s, v03vWrapRecord("x", "  mode = .a\n  only-a = 1"), nil, true)
		v03vCheckData(t, s, v03vWrapRecord("x", "  mode = .b"), nil, true)
		v03vCheckData(t, s, v03vWrapRecord("x", "  mode = .b\n  only-a = 1"), []v03vWantErr{
			{
				code: "L503",
				path: "x/only-a",
				hint: `field "only-a" is not allowed when mode is .b`,
			},
		}, true)
		v03vCheckData(t, s, v03vWrapRecord("x", "  mode = .a"), []v03vWantErr{
			{
				code: "L502",
				path: "x/only-a",
				hint: "add only-a",
			},
		}, true)
	})

	t.Run("C12_sibling_variants_same_field_different_types", func(t *testing.T) {
		mustCompile(t, v03vSchemaS1)
	})

	t.Run("C13_unique_by_base_field_ok", func(t *testing.T) {
		mustCompile(t, "@lkal \"0.1\"\nlkal-schema = \"0.3\"\n\n"+v03vSharingDef+`

root {
  field "items" {
    type = .map
    unique-by = ["prio"]
    value { use = &def/sharing }
  }
}
`)
	})

	t.Run("C15_discriminated_default_valid", func(t *testing.T) {
		mustCompile(t, "@lkal \"0.1\"\nlkal-schema = \"0.3\"\n\n"+v03vSharingDef+`

root {
  field "s" {
    use = &def/sharing
    default {
      mode = .time-sliced
      max-clients = 2
    }
  }
}
`)
	})

	t.Run("C16_root_discriminator_and_variant", func(t *testing.T) {
		s := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

root {
  discriminator = "mode"
  field "mode" {
    type = .enum
    required = true
    values = [.a, .b]
  }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {
    field "only-b" { type = .int }
  }
}
`)
		v03vCheckData(t, s, "@lkal \"0.1\"\nmode = .a\nonly-a = 1\n", nil, true)
		v03vCheckData(t, s, "@lkal \"0.1\"\nmode = .a\nonly-b = 1\n", []v03vWantErr{
			{
				code: "L503",
				path: "only-b",
				hint: `field "only-b" is not allowed when mode is .a`,
			},
		}, true)
	})
}

func TestV03VariantComplete(t *testing.T) {
	s1 := mustCompile(t, v03vSchemaS1)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "D1_time_sliced_adds_base_and_variant_defaults",
			in:   v03vWrapRecord("s", "  mode = .time-sliced\n  max-clients = 2"),
			want: v03vWrapRecord("s", "  mode = .time-sliced\n  max-clients = 2\n  prio = 1\n  slice = 50"),
		},
		{
			name: "D2_shared_adds_base_and_shared_defaults",
			in:   v03vWrapRecord("s", "  mode = .shared"),
			want: v03vWrapRecord("s", "  mode = .shared\n  prio = 1\n  limit = 7"),
		},
		{
			name: "D3_exclusive_adds_only_base_default",
			in:   v03vWrapRecord("s", "  mode = .exclusive"),
			want: v03vWrapRecord("s", "  mode = .exclusive\n  prio = 1"),
		},
		{
			name: "D4_missing_discriminator_adds_only_base_default",
			in:   v03vWrapRecord("s", "  note = \"x\""),
			want: v03vWrapRecord("s", "  note = \"x\"\n  prio = 1"),
		},
		{
			name: "D4_invalid_discriminator_adds_only_base_default",
			in:   v03vWrapRecord("s", "  mode = .bogus"),
			want: v03vWrapRecord("s", "  mode = .bogus\n  prio = 1"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inVal := mustParse(t, "in.lkal", tc.in).Data()
			inSnapshot := mustParse(t, "snapshot.lkal", tc.in).Data()
			wantVal := mustParse(t, "want.lkal", tc.want).Data()

			completed, err := s1.Complete(inVal)
			if err != nil {
				t.Fatalf("Complete failed:\n%v", err)
			}
			if !lkal.Equal(completed, wantVal) {
				t.Errorf("Complete mismatch:\ngot:  %s\nwant: %s", lkal.FormatValue(completed), lkal.FormatValue(wantVal))
			}

			// D5: Complete must not mutate its input.
			if !lkal.Equal(inVal, inSnapshot) {
				t.Errorf("Complete mutated input:\ngot:  %s\nwant: %s", lkal.FormatValue(inVal), lkal.FormatValue(inSnapshot))
			}

			// D5: Complete must be idempotent.
			completed2, err := s1.Complete(completed)
			if err != nil {
				t.Fatalf("second Complete failed:\n%v", err)
			}
			if !lkal.Equal(completed2, completed) {
				t.Errorf("Complete is not idempotent:\nfirst:  %s\nsecond: %s", lkal.FormatValue(completed), lkal.FormatValue(completed2))
			}
		})
	}

	t.Run("D6_nested_variant_defaults", func(t *testing.T) {
		s2Ext := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "part" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.whole, .partition] }
  variant "whole" {}
  variant "partition" {
    discriminator = "by"
    field "by" { type = .enum, required = true, values = [.profile, .slice] }
    variant "profile" {
      field "profiles" {
        type = .list
        required = true
        min-items = 1
        items { type = .string }
      }
    }
    variant "slice" {
      field "fraction" { type = .decimal, min-exclusive = 0, max = 1 }
      field "unit" { type = .string, default = "share" }
    }
  }
}

root {
  field "p" { use = &def/part }
}
`)
		nestedTests := []struct {
			name string
			in   string
			want string
		}{
			{
				name: "partition_slice_adds_unit",
				in:   v03vWrapRecord("p", "  mode = .partition\n  by = .slice"),
				want: v03vWrapRecord("p", "  mode = .partition\n  by = .slice\n  unit = \"share\""),
			},
			{
				name: "partition_profile_adds_nothing",
				in:   v03vWrapRecord("p", "  mode = .partition\n  by = .profile\n  profiles = [\"a\"]"),
				want: v03vWrapRecord("p", "  mode = .partition\n  by = .profile\n  profiles = [\"a\"]"),
			},
		}
		for _, tc := range nestedTests {
			t.Run(tc.name, func(t *testing.T) {
				inVal := mustParse(t, "in.lkal", tc.in).Data()
				inSnapshot := mustParse(t, "snapshot.lkal", tc.in).Data()
				wantVal := mustParse(t, "want.lkal", tc.want).Data()

				completed, err := s2Ext.Complete(inVal)
				if err != nil {
					t.Fatalf("Complete failed:\n%v", err)
				}
				if !lkal.Equal(completed, wantVal) {
					t.Errorf("Complete mismatch:\ngot:  %s\nwant: %s", lkal.FormatValue(completed), lkal.FormatValue(wantVal))
				}
				if !lkal.Equal(inVal, inSnapshot) {
					t.Errorf("Complete mutated input:\ngot:  %s\nwant: %s", lkal.FormatValue(inVal), lkal.FormatValue(inSnapshot))
				}
				completed2, err := s2Ext.Complete(completed)
				if err != nil {
					t.Fatalf("second Complete failed:\n%v", err)
				}
				if !lkal.Equal(completed2, completed) {
					t.Errorf("Complete is not idempotent:\nfirst:  %s\nsecond: %s", lkal.FormatValue(completed), lkal.FormatValue(completed2))
				}
			})
		}
	})
}

func TestV03VariantDefault(t *testing.T) {
	s1 := mustCompile(t, v03vSchemaS1)

	v, ok := s1.Default("s/prio")
	if !ok || !lkal.Equal(v, lkal.Int(1)) {
		t.Errorf("Default(s/prio) = (%v, %v), want (1, true)", v, ok)
	}

	for _, path := range []string{"s/slice", "s/limit", "s/max-clients"} {
		got, ok := s1.Default(path)
		if ok || got != nil {
			t.Errorf("Default(%q) = (%v, %v), want (nil, false)", path, got, ok)
		}
	}
}

func TestV03VariantDefaultCycleIsTypeLevel(t *testing.T) {
	const src = `@lkal "0.1"
lkal-schema = "0.3"

def "n" {
  type = .record
  discriminator = "k"
  field "k" {
    type = .enum
    required = true
    values = [.a, .b]
  }
  variant "a" {
    field "child" {
      use = &def/n
      default { k = .b }
    }
  }
  variant "b" {}
}

root {
  field "top" { use = &def/n }
}
`
	errs := v03vCompileErrors(t, src)
	v03vMatchErrors(t, "Compile", errs, []v03vWantErr{
		{
			code: "L606",
			path: "def/n/variant/a/field/child/default",
			hint: "default expansion cycles",
		},
	}, true)
}
