package schema

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/Kaikei-e/LKAL"
)

func assertInactivePaths(t *testing.T, got, want []string) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("InactiveVariantFields = %#v, want nil", got)
		}
		return
	}
	if !slices.Equal(got, want) {
		t.Fatalf("InactiveVariantFields =\n  got:  %q\n  want: %q", got, want)
	}
}

func TestInactiveVariantFieldsSemantics(t *testing.T) {
	s1 := mustCompile(t, v03vSchemaS1)
	s1Open := mustCompile(t, v03vSchemaS1Open)

	sRoot := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

root {
  discriminator = "kind"
  field "kind" { type = .enum, required = true, values = [.a, .b] }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {
    field "only-b" { type = .int }
  }
}
`)

	sRich := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "inner-disc" {
  type = .record
  discriminator = "sub"
  field "sub" { type = .enum, required = true, values = [.x, .y] }
  variant "x" {
    field "only-x" { type = .int }
  }
  variant "y" {
    field "only-y" { type = .int }
  }
}

def "item" {
  type = .record
  reserved = ["legacy"]
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b] }
  field "label" { type = .string }
  field "meta" { type = .any }
  variant "a" {
    field "tags" {
      type = .list
      items { type = .string }
    }
  }
  variant "b" {
    field "codes" {
      type = .list
      items { type = .int }
    }
    field "b-sub" { use = &def/inner-disc }
  }
}

root {
  field "r" { use = &def/item }
}
`)

	tests := []struct {
		name   string
		schema *Schema
		doc    string
		want   []string
	}{
		{
			name:   "active_variant_only_no_inactive",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = .time-sliced\n  max-clients = 2\n  slice = 50\n  note = \"ok\""),
			want:   nil,
		},
		{
			name:   "single_inactive_field_when_exclusive",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = .exclusive\n  max-clients = 4"),
			want:   []string{"s/max-clients"},
		},
		{
			name:   "sibling_shared_name_allowed_other_inactive",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = .time-sliced\n  max-clients = 2\n  limit = 7"),
			want:   []string{"s/limit"},
		},
		{
			name:   "multiple_inactive_fields_sorted",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = .exclusive\n  slice = 50\n  max-clients = 2\n  limit = 7"),
			want:   []string{"s/limit", "s/max-clients", "s/slice"},
		},
		{
			name:   "open_record_reports_inactive_ignores_unknown",
			schema: s1Open,
			doc:    v03vWrapRecord("s", "  mode = .exclusive\n  max-clients = 4\n  extra = \"allowed\""),
			want:   []string{"s/max-clients"},
		},
		{
			name:   "closed_record_ignores_unknown_and_reserved",
			schema: sRich,
			doc:    v03vWrapRecord("r", "  mode = .a\n  codes = [1]\n  unknown = 2\n  legacy = 3"),
			want:   []string{"r/codes"},
		},
		{
			name:   "root_level_discriminator",
			schema: sRoot,
			doc:    "@lkal \"0.1\"\nkind = .a\nonly-a = 1\nonly-b = 2\n",
			want:   []string{"only-b"},
		},
		{
			name:   "no_descent_into_inactive_variant_record",
			schema: sRich,
			doc: v03vWrapRecord("r", `  mode = .a
  b-sub {
    sub = .x
    only-y = 99
  }`),
			want: []string{"r/b-sub"},
		},
		{
			name:   "inactive_list_field_reported_active_list_ignored",
			schema: sRich,
			doc:    v03vWrapRecord("r", "  mode = .a\n  tags = [\"x\", \"y\"]\n  codes = [1, 2]"),
			want:   []string{"r/codes"},
		},
		{
			name:   "type_mismatches_and_any_do_not_descend_or_crash",
			schema: sRich,
			doc: v03vWrapRecord("r", `  mode = .a
  label { sub = .x, only-y = 1 }
  meta { mode = .b, tags = ["ignored"] }
  codes = [3]`),
			want: []string{"r/codes"},
		},
		{
			name:   "record_field_holding_scalar_ignored",
			schema: sRich,
			doc:    "@lkal \"0.1\"\nr = 42\n",
			want:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustParse(t, "data.lkal", tc.doc)
			got, err := tc.schema.InactiveVariantFields(doc.Data())
			if err != nil {
				t.Fatalf("InactiveVariantFields returned unexpected error: %v", err)
			}
			assertInactivePaths(t, got, tc.want)
		})
	}
}

func TestInactiveVariantFieldsAbsentAndInvalidDiscriminator(t *testing.T) {
	s1 := mustCompile(t, v03vSchemaS1)

	sWithBaseChild := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "child" {
  type = .record
  discriminator = "kind"
  field "kind" { type = .enum, required = true, values = [.a, .b] }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {
    field "only-b" { type = .int }
  }
}

def "parent" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.fast, .slow] }
  field "child" { use = &def/child }
  variant "fast" {
    field "burst" { type = .int }
  }
  variant "slow" {
    field "delay" { type = .int }
  }
}

root {
  field "p" { use = &def/parent }
}
`)

	tests := []struct {
		name   string
		schema *Schema
		doc    string
		want   []string
	}{
		{
			name:   "missing_discriminator_suppresses_variant_fields",
			schema: s1,
			doc:    v03vWrapRecord("s", "  max-clients = 4\n  limit = 7\n  unknown = 1"),
			want:   nil,
		},
		{
			name:   "wrong_type_discriminator_suppresses_variant_fields",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = \"exclusive\"\n  max-clients = 4\n  limit = 7"),
			want:   nil,
		},
		{
			name:   "unknown_enum_discriminator_suppresses_variant_fields",
			schema: s1,
			doc:    v03vWrapRecord("s", "  mode = .bogus\n  max-clients = 4\n  limit = 7"),
			want:   nil,
		},
		{
			name:   "missing_parent_disc_still_walks_base_child_record",
			schema: sWithBaseChild,
			doc: v03vWrapRecord("p", `  burst = 10
  delay = 20
  child {
    kind = .a
    only-b = 5
  }`),
			want: []string{"p/child/only-b"},
		},
		{
			name:   "invalid_parent_disc_still_walks_base_child_record",
			schema: sWithBaseChild,
			doc: v03vWrapRecord("p", `  mode = .unknown
  burst = 10
  child {
    kind = .b
    only-a = 3
  }`),
			want: []string{"p/child/only-a"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustParse(t, "data.lkal", tc.doc)
			got, err := tc.schema.InactiveVariantFields(doc.Data())
			if err != nil {
				t.Fatalf("InactiveVariantFields returned unexpected error: %v", err)
			}
			assertInactivePaths(t, got, tc.want)
		})
	}
}

func TestInactiveVariantFieldsNestedVariants(t *testing.T) {
	sNested := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "sub-rec" {
  type = .record
  discriminator = "sub"
  field "sub" { type = .enum, required = true, values = [.x, .y] }
  variant "x" {
    field "only-x" { type = .int }
  }
  variant "y" {
    field "only-y" { type = .int }
  }
}

def "part" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.whole, .partition] }
  variant "whole" {
    field "whole-opt" { type = .int }
    field "shared-name" { type = .string }
  }
  variant "partition" {
    discriminator = "by"
    field "by" { type = .enum, required = true, values = [.profile, .slice] }
    field "nested" { use = &def/sub-rec }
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
      field "shared-name" { type = .int }
    }
  }
}

root {
  field "p" { use = &def/part }
}
`)

	tests := []struct {
		name string
		doc  string
		want []string
	}{
		{
			name: "outer_whole_reports_inner_disc_and_inner_variant_fields",
			doc:  v03vWrapRecord("p", "  mode = .whole\n  by = .slice\n  fraction = 0.5\n  profiles = [\"a\"]"),
			want: []string{"p/by", "p/fraction", "p/profiles"},
		},
		{
			name: "outer_partition_inner_profile_reports_outer_and_inner_inactive",
			doc:  v03vWrapRecord("p", "  mode = .partition\n  by = .profile\n  profiles = [\"a\"]\n  whole-opt = 1\n  fraction = 0.5\n  shared-name = 10"),
			want: []string{"p/fraction", "p/shared-name", "p/whole-opt"},
		},
		{
			name: "outer_partition_inner_slice_allows_shared_name",
			doc:  v03vWrapRecord("p", "  mode = .partition\n  by = .slice\n  fraction = 0.5\n  shared-name = 10\n  profiles = [\"a\"]\n  whole-opt = 1"),
			want: []string{"p/profiles", "p/whole-opt"},
		},
		{
			name: "outer_partition_inner_missing_disc_suppresses_inner_keeps_outer_inactive",
			doc:  v03vWrapRecord("p", "  mode = .partition\n  profiles = [\"a\"]\n  fraction = 0.5\n  shared-name = 10\n  whole-opt = 1"),
			want: []string{"p/whole-opt"},
		},
		{
			name: "outer_partition_inner_invalid_disc_suppresses_inner_keeps_outer_inactive",
			doc:  v03vWrapRecord("p", "  mode = .partition\n  by = .bogus\n  profiles = [\"a\"]\n  fraction = 0.5\n  shared-name = 10\n  whole-opt = 1"),
			want: []string{"p/whole-opt"},
		},
		{
			name: "active_variant_child_record_with_own_discriminator",
			doc: v03vWrapRecord("p", `  mode = .partition
  by = .slice
  nested {
    sub = .x
    only-y = 7
  }`),
			want: []string{"p/nested/only-y"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustParse(t, "data.lkal", tc.doc)
			got, err := sNested.InactiveVariantFields(doc.Data())
			if err != nil {
				t.Fatalf("InactiveVariantFields returned unexpected error: %v", err)
			}
			assertInactivePaths(t, got, tc.want)
		})
	}
}

func TestInactiveVariantFieldsMapValuesAndListElements(t *testing.T) {
	sMap := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "entry" {
  type = .record
  discriminator = "kind"
  field "kind" { type = .enum, required = true, values = [.a, .b] }
  field "tags" {
    type = .list
    items { type = .string }
  }
  variant "a" {
    field "only-a" { type = .int }
  }
  variant "b" {
    field "only-b" { type = .int }
  }
}

root {
  field "items" {
    type = .map
    value { use = &def/entry }
  }
  field "strict" {
    type = .map
    key { pattern = "^[a-z]+$" }
    value { use = &def/entry }
  }
  field "groups" {
    type = .map
    value {
      type = .map
      value { use = &def/entry }
    }
  }
}
`)

	t.Run("map_special_keys_lossless_adr0006_paths_and_roundtrip", func(t *testing.T) {
		docSrc := `@lkal "0.1"

items "web" {
  kind = .a
  tags = ["prod", "v1"]
  only-b = 1
}

items "a/b" {
  kind = .a
  only-b = 2
}

items "my svc" {
  kind = .a
  only-b = 3
}

items "" {
  kind = .a
  only-b = 4
}

items "q\"\\k" {
  kind = .a
  only-b = 5
}

items "k\u{0}\n" {
  kind = .a
  only-b = 6
}

items "日本語" {
  kind = .a
  only-b = 7
}

items "true" {
  kind = .a
  only-b = 8
}

strict "BAD_KEY" {
  kind = .b
  only-a = 9
}

groups "g1" "m/2" {
  kind = .a
  only-b = 10
}
`
		f := mustParse(t, "maps.lkal", docSrc)
		got, err := sMap.InactiveVariantFields(f.Data())
		if err != nil {
			t.Fatalf("InactiveVariantFields error: %v", err)
		}
		want := []string{
			`groups/g1/"m/2"/only-b`,
			`items/""/only-b`,
			`items/"a/b"/only-b`,
			`items/"k\u{0}\n"/only-b`,
			`items/"my svc"/only-b`,
			`items/"q\"\\k"/only-b`,
			`items/"日本語"/only-b`,
			`items/true/only-b`,
			`items/web/only-b`,
			`strict/BAD_KEY/only-a`,
		}
		assertInactivePaths(t, got, want)

		// Every returned path must round-trip losslessly through File.Get and File.Delete.
		for _, p := range got {
			if _, err := f.Get(p); err != nil {
				t.Errorf("File.Get(%q) failed: %v", p, err)
			}
			if err := f.Delete(p); err != nil {
				t.Errorf("File.Delete(%q) failed: %v", p, err)
			}
		}
		after, err := sMap.InactiveVariantFields(f.Data())
		if err != nil {
			t.Fatalf("InactiveVariantFields after delete error: %v", err)
		}
		assertInactivePaths(t, after, nil)
	})

	t.Run("map_more_than_20_entries_not_capped", func(t *testing.T) {
		entries := make([]lkal.Field, 25)
		want := make([]string, 25)
		for i := range 25 {
			k := fmt.Sprintf("e%02d", i)
			entries[i] = lkal.Field{
				Key: k,
				Value: lkal.Record{
					Fields: []lkal.Field{
						{Key: "kind", Value: lkal.Enum("a")},
						{Key: "only-b", Value: lkal.Int(int64(i))},
					},
				},
			}
			want[i] = "items/" + k + "/only-b"
		}
		val := lkal.Record{
			Fields: []lkal.Field{
				{Key: "items", Value: lkal.Record{Fields: entries}},
			},
		}
		got, err := sMap.InactiveVariantFields(val)
		if err != nil {
			t.Fatalf("InactiveVariantFields error: %v", err)
		}
		assertInactivePaths(t, got, want)
	})

	t.Run("list_with_record_element_rejected_as_L403", func(t *testing.T) {
		val := lkal.Record{
			Fields: []lkal.Field{
				{
					Key: "items",
					Value: lkal.Record{
						Fields: []lkal.Field{
							{
								Key: "web",
								Value: lkal.Record{
									Fields: []lkal.Field{
										{Key: "kind", Value: lkal.Enum("a")},
										{Key: "tags", Value: lkal.List{lkal.Record{}}},
									},
								},
							},
						},
					},
				},
			},
		}
		got, err := sMap.InactiveVariantFields(val)
		if got != nil {
			t.Errorf("expected nil paths on error, got %q", got)
		}
		errs := assertErrorList(t, err)
		if len(errs) != 1 || errs[0].Code != "L403" || errs[0].Hint != "use only scalars as list elements" {
			t.Fatalf("got errors %+v, want single L403 with hint %q", errs, "use only scalars as list elements")
		}
	})
}

func TestInactiveVariantFieldsDeterminism(t *testing.T) {
	s := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "node" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b] }
  variant "a" {
    field "alpha" { type = .int }
    field "zeta" { type = .int }
  }
  variant "b" {
    field "beta" { type = .int }
    field "gamma" { type = .int }
  }
}

root {
  field "nodes" {
    type = .map
    value { use = &def/node }
  }
  field "primary" { use = &def/node }
}
`)

	docOrder1 := lkal.Record{
		Fields: []lkal.Field{
			{
				Key: "primary",
				Value: lkal.Record{
					Fields: []lkal.Field{
						{Key: "mode", Value: lkal.Enum("a")},
						{Key: "gamma", Value: lkal.Int(1)},
						{Key: "beta", Value: lkal.Int(2)},
					},
				},
			},
			{
				Key: "nodes",
				Value: lkal.Record{
					Fields: []lkal.Field{
						{
							Key: "z-node",
							Value: lkal.Record{
								Fields: []lkal.Field{
									{Key: "zeta", Value: lkal.Int(1)},
									{Key: "mode", Value: lkal.Enum("b")},
									{Key: "alpha", Value: lkal.Int(2)},
								},
							},
						},
						{
							Key: "a/node",
							Value: lkal.Record{
								Fields: []lkal.Field{
									{Key: "mode", Value: lkal.Enum("a")},
									{Key: "gamma", Value: lkal.Int(3)},
								},
							},
						},
					},
				},
			},
		},
	}

	// Semantically identical (lkal.Equal == true) with reversed field and map-entry orders.
	docOrder2 := lkal.Record{
		Fields: []lkal.Field{
			{
				Key: "nodes",
				Value: lkal.Record{
					Fields: []lkal.Field{
						{
							Key: "a/node",
							Value: lkal.Record{
								Fields: []lkal.Field{
									{Key: "gamma", Value: lkal.Int(3)},
									{Key: "mode", Value: lkal.Enum("a")},
								},
							},
						},
						{
							Key: "z-node",
							Value: lkal.Record{
								Fields: []lkal.Field{
									{Key: "alpha", Value: lkal.Int(2)},
									{Key: "zeta", Value: lkal.Int(1)},
									{Key: "mode", Value: lkal.Enum("b")},
								},
							},
						},
					},
				},
			},
			{
				Key: "primary",
				Value: lkal.Record{
					Fields: []lkal.Field{
						{Key: "beta", Value: lkal.Int(2)},
						{Key: "gamma", Value: lkal.Int(1)},
						{Key: "mode", Value: lkal.Enum("a")},
					},
				},
			},
		},
	}

	if !lkal.Equal(docOrder1, docOrder2) {
		t.Fatalf("test setup error: docOrder1 and docOrder2 must be lkal.Equal")
	}

	want := []string{
		`nodes/"a/node"/gamma`,
		`nodes/z-node/alpha`,
		`nodes/z-node/zeta`,
		`primary/beta`,
		`primary/gamma`,
	}
	if !slices.IsSorted(want) {
		t.Fatalf("test setup error: want must be sorted: %q", want)
	}

	for i := range 20 {
		got1, err := s.InactiveVariantFields(docOrder1)
		if err != nil {
			t.Fatalf("run %d (docOrder1) error: %v", i, err)
		}
		got2, err := s.InactiveVariantFields(docOrder2)
		if err != nil {
			t.Fatalf("run %d (docOrder2) error: %v", i, err)
		}
		assertInactivePaths(t, got1, want)
		assertInactivePaths(t, got2, want)
	}
}

func makeNestedRecord(depth int) lkal.Record {
	cur := lkal.Record{}
	for range depth {
		cur = lkal.Record{
			Fields: []lkal.Field{{Key: "n", Value: cur}},
		}
	}
	return cur
}

func TestInactiveVariantFieldsErrors(t *testing.T) {
	s := mustCompile(t, v03vSchemaS1)
	sOpen := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"
root { open = true }
`)

	tests := []struct {
		name     string
		schema   *Schema
		val      lkal.Value
		wantCode string
		wantHint string
	}{
		{
			name:     "nil_schema",
			schema:   nil,
			val:      lkal.Record{},
			wantCode: "L601",
			wantHint: "use a non-nil schema",
		},
		{
			name:     "zero_value_schema",
			schema:   &Schema{},
			val:      lkal.Record{},
			wantCode: "L601",
			wantHint: "use a non-nil schema",
		},
		{
			name:     "nil_value",
			schema:   s,
			val:      nil,
			wantCode: "L403",
			wantHint: "use a non-nil value",
		},
		{
			name:     "non_record_scalar_int",
			schema:   s,
			val:      lkal.Int(1),
			wantCode: "L403",
			wantHint: "expected a record",
		},
		{
			name:     "non_record_list",
			schema:   s,
			val:      lkal.List{lkal.String("a")},
			wantCode: "L403",
			wantHint: "expected a record",
		},
		{
			name:     "non_record_structurally_invalid_list",
			schema:   s,
			val:      lkal.List{lkal.Record{}},
			wantCode: "L403",
			wantHint: "use only scalars as list elements",
		},
		{
			name:   "duplicate_key_in_record",
			schema: s,
			val: lkal.Record{
				Fields: []lkal.Field{
					{Key: "a", Value: lkal.Int(1)},
					{Key: "a", Value: lkal.Int(2)},
				},
			},
			wantCode: "L403",
			wantHint: "remove the duplicate key",
		},
		{
			name:   "dollar_prefixed_key",
			schema: s,
			val: lkal.Record{
				Fields: []lkal.Field{
					{Key: "$bad", Value: lkal.Int(1)},
				},
			},
			wantCode: "L403",
			wantHint: "rename keys that start with $",
		},
		{
			name:   "invalid_utf8_key",
			schema: s,
			val: lkal.Record{
				Fields: []lkal.Field{
					{Key: "\xff", Value: lkal.Int(1)},
				},
			},
			wantCode: "L403",
			wantHint: "use valid UTF-8 text",
		},
		{
			name:     "nesting_depth_1001_rejected",
			schema:   sOpen,
			val:      makeNestedRecord(1001),
			wantCode: "L403",
			wantHint: "nest blocks at most 1000 levels deep",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.schema.InactiveVariantFields(tc.val)
			if got != nil {
				t.Errorf("expected nil paths on error, got %q", got)
			}
			errs := assertErrorList(t, err)
			if len(errs) != 1 {
				t.Fatalf("got %d errors, want 1: %+v", len(errs), errs)
			}
			e := errs[0]
			if e.Code != tc.wantCode || e.Hint != tc.wantHint || e.File != "" || e.Pos != (lkal.Pos{}) || e.Path != "" {
				t.Fatalf("got error %+v, want Code=%q Hint=%q File=\"\" Pos={} Path=\"\"", e, tc.wantCode, tc.wantHint)
			}

			// Verify parity with Complete on the exact same error inputs.
			_, compErr := tc.schema.Complete(tc.val)
			compErrs := assertErrorList(t, compErr)
			if len(compErrs) != 1 || *compErrs[0] != *e {
				t.Errorf("error mismatch with Complete:\n  InactiveVariantFields: %+v\n  Complete:              %+v", e, compErrs[0])
			}
		})
	}

	t.Run("nesting_depth_1000_allowed", func(t *testing.T) {
		val := makeNestedRecord(1000)
		got, err := sOpen.InactiveVariantFields(val)
		if err != nil {
			t.Fatalf("depth 1000 failed unexpectedly: %v", err)
		}
		assertInactivePaths(t, got, nil)
	})
}

func TestInactiveVariantFieldsNonMutationAndNoDefaults(t *testing.T) {
	s := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "cfg" {
  type = .record
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.exclusive, .shared] }
  field "prio" { type = .int, default = 1 }
  field "ratio" { type = .decimal }
  field "sub" {
    type = .record
    default { x = 10 }
    field "x" { type = .int, default = 10 }
  }
  variant "exclusive" {
    field "ex-default" { type = .string, default = "none" }
  }
  variant "shared" {
    field "limit" { type = .int, default = 7 }
  }
}

root {
  field "s" { use = &def/cfg }
}
`)

	makeInput := func() lkal.Record {
		return lkal.Record{
			Fields: []lkal.Field{
				{
					Key: "s",
					Value: lkal.Record{
						Fields: []lkal.Field{
							{Key: "limit", Value: lkal.Int(4)},
							{Key: "ratio", Value: lkal.Decimal("1.00")},
							{Key: "mode", Value: lkal.Enum("exclusive")},
						},
					},
				},
			},
		}
	}

	in := makeInput()
	snapshot := makeInput()

	got, err := s.InactiveVariantFields(in)
	if err != nil {
		t.Fatalf("InactiveVariantFields error: %v", err)
	}
	assertInactivePaths(t, got, []string{"s/limit"})

	// Exact structural equality: field order, unnormalized Decimal("1.00"), and
	// absence of defaulted fields (prio, sub, ex-default) must all remain untouched.
	if !reflect.DeepEqual(in, snapshot) {
		t.Fatalf("InactiveVariantFields mutated input:\n  got:  %#v\n  want: %#v", in, snapshot)
	}
}

func TestInactiveVariantFieldsV02Schema(t *testing.T) {
	s02 := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.2"

def "svc" {
  type = .record
  field "name" { type = .string, required = true }
  field "replicas" { type = .int, default = 1 }
}

root {
  field "services" {
    type = .map
    value { use = &def/svc }
  }
}
`)

	doc := mustParse(t, "v02.lkal", `@lkal "0.1"
services "web" {
  name = "web"
  unknown-extra = 123
}
`)

	got, err := s02.InactiveVariantFields(doc.Data())
	if err != nil {
		t.Fatalf("v0.2 InactiveVariantFields returned error: %v", err)
	}
	assertInactivePaths(t, got, nil)

	// Error behavior must still match Complete on v0.2 schemas.
	if _, err := s02.InactiveVariantFields(lkal.Int(7)); err == nil {
		t.Fatalf("v0.2 InactiveVariantFields(Int) = nil error, want L403")
	} else {
		errs := assertErrorList(t, err)
		if len(errs) != 1 || errs[0].Code != "L403" || errs[0].Hint != "expected a record" {
			t.Fatalf("v0.2 InactiveVariantFields(Int) got %+v, want L403 expected a record", errs)
		}
	}
}

func deleteEmptyRecordAtSegs(rec lkal.Record, segs []string) lkal.Record {
	if len(segs) == 0 {
		return rec
	}
	out := make([]lkal.Field, 0, len(rec.Fields))
	for _, f := range rec.Fields {
		if f.Key != segs[0] {
			out = append(out, f)
			continue
		}
		if len(segs) == 1 {
			if sub, ok := f.Value.(lkal.Record); ok && len(sub.Fields) == 0 {
				continue
			}
			out = append(out, f)
			continue
		}
		if sub, ok := f.Value.(lkal.Record); ok {
			out = append(out, lkal.Field{
				Key:   f.Key,
				Value: deleteEmptyRecordAtSegs(sub, segs[1:]),
			})
		} else {
			out = append(out, f)
		}
	}
	return lkal.Record{Fields: out}
}

func TestInactiveVariantFieldsVariantSwitchCleanupWorkflow(t *testing.T) {
	s := mustCompile(t, `@lkal "0.1"
lkal-schema = "0.3"

def "job" {
  type = .record
  discriminator = "backend"
  field "backend" { type = .enum, required = true, values = [.local, .remote] }
  variant "local" {
    field "local-opts" {
      type = .record
      field "threads" { type = .int, default = 4 }
    }
  }
  variant "remote" {
    field "remote-opts" {
      type = .record
      field "retries" { type = .int, default = 3 }
    }
  }
}

root {
  field "primary" { use = &def/job }
  field "jobs" {
    type = .map
    value { use = &def/job }
  }
}
`)

	// Document after stripping schema-defaulted leaves (leaving local-opts {} empty)
	// and switching backend from .local to .remote.
	switchedSrc := `@lkal "0.1"

primary {
  backend = .remote
  local-opts {}
  remote-opts {}
}

jobs "train" {
  backend = .remote
  local-opts {}
  remote-opts {}
}
`
	f := mustParse(t, "switched.lkal", switchedSrc)

	// Confirm the motivating problem: before cleanup, Complete+Validate fails with L503.
	beforeComp, err := s.Complete(f.Data())
	if err != nil {
		t.Fatalf("Complete before cleanup failed: %v", err)
	}
	beforeErrs := assertErrorList(t, s.ValidateValue(beforeComp))
	if !hasErrorCode(beforeErrs, "L503") {
		t.Fatalf("expected L503 before cleanup, got: %+v", beforeErrs)
	}

	// Query inactive variant fields on the switched document.
	inactive, err := s.InactiveVariantFields(f.Data())
	if err != nil {
		t.Fatalf("InactiveVariantFields error: %v", err)
	}
	wantInactive := []string{
		"jobs/train/local-opts",
		"primary/local-opts",
	}
	assertInactivePaths(t, inactive, wantInactive)

	// Workflow A: remove reported empty records from lkal.Value, then Complete + ValidateValue.
	cleanedVal := f.Data()
	for _, p := range inactive {
		segs, ok := parsePath(p)
		if !ok {
			t.Fatalf("parsePath(%q) failed", p)
		}
		cleanedVal = deleteEmptyRecordAtSegs(cleanedVal, segs)
	}
	completedVal, err := s.Complete(cleanedVal)
	if err != nil {
		t.Fatalf("Complete after value cleanup failed: %v", err)
	}
	if err := s.ValidateValue(completedVal); err != nil {
		t.Fatalf("ValidateValue after cleanup failed (want no L503): %v", err)
	}

	// Verify Complete populated the newly active variant's default (retries = 3).
	wantCompleted := mustParse(t, "want.lkal", `@lkal "0.1"
primary {
  backend = .remote
  remote-opts { retries = 3 }
}
jobs "train" {
  backend = .remote
  remote-opts { retries = 3 }
}
`).Data()
	if !lkal.Equal(completedVal, wantCompleted) {
		t.Fatalf("completed value mismatch:\n  got:  %s\n  want: %s",
			lkal.FormatValue(completedVal), lkal.FormatValue(wantCompleted))
	}

	// Workflow B: delete reported empty records directly on *lkal.File via File.Delete.
	for _, p := range inactive {
		v, err := f.Get(p)
		if err != nil {
			t.Fatalf("File.Get(%q) failed: %v", p, err)
		}
		if rec, ok := v.(lkal.Record); ok && len(rec.Fields) == 0 {
			if err := f.Delete(p); err != nil {
				t.Fatalf("File.Delete(%q) failed: %v", p, err)
			}
		}
	}
	if err := s.Validate(f); err != nil {
		t.Fatalf("Validate(File) after Delete failed (want no L503): %v", err)
	}
}
