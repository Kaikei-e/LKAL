package schema

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Kaikei-e/LKAL"
)

const v03kSchemaK1 = `@lkal "0.1"

lkal-schema = "0.3"

def "request" {
  type = .record
  field "kind" { type = .enum, required = true, values = [.gpu, .nic] }
}

def "topology" {
  type = .record
  field "requests" {
    type = .list
    required = true
    min-items = 1
    unique = true
    items { type = .string }
  }
  field "primary" { type = .string }
}

root {
  field "request" {
    type = .map
    value { use = &def/request }
  }
  field "topology" {
    type = .map
    value { use = &def/topology }
  }
  key-ref "topology-requests" { from = "topology/*/requests", to = "request" }
  key-ref "topology-primary" { from = "topology/*/primary", to = "request" }
}
`

const v03kSchemaK2 = `@lkal "0.1"

lkal-schema = "0.3"

def "node" {
  type = .record
  field "device" {
    type = .map
    value {
      type = .record
      field "kind" { type = .string }
    }
  }
  field "link" {
    type = .map
    value {
      type = .record
      field "peer" { type = .string, required = true }
    }
  }
  key-ref "peer" { from = "link/*/peer", to = "device" }
}

root {
  field "node" {
    type = .map
    value { use = &def/node }
  }
}
`

const v03kDocA1 = `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

request "ib-nic" {
  kind = .nic
}

topology "gpudirect" {
  requests = ["train-gpu", "ib-nic"]
  primary = "ib-nic"
}
`

type v03kErrTriple struct {
	code string
	path string
	hint string
}

func v03kErrorTriples(errs []*lkal.Error) []v03kErrTriple {
	out := make([]v03kErrTriple, 0, len(errs))
	for _, e := range errs {
		out = append(out, v03kErrTriple{code: e.Code, path: e.Path, hint: e.Hint})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].code != out[j].code {
			return out[i].code < out[j].code
		}
		if out[i].path != out[j].path {
			return out[i].path < out[j].path
		}
		return out[i].hint < out[j].hint
	})
	return out
}

func v03kValidateBothOK(t *testing.T, s *Schema, docSrc string) *lkal.File {
	t.Helper()
	f := mustParse(t, "doc.lkal", docSrc)
	if err := s.Validate(f); err != nil {
		t.Errorf("Validate failed unexpectedly:\n%v", err)
	}
	if err := s.ValidateValue(f.Data()); err != nil {
		t.Errorf("ValidateValue failed unexpectedly:\n%v", err)
	}
	return f
}

func v03kValidateBothErrs(t *testing.T, s *Schema, docSrc string) []*lkal.Error {
	t.Helper()
	f := mustParse(t, "doc.lkal", docSrc)
	fileErr := s.Validate(f)
	valErr := s.ValidateValue(f.Data())
	fileErrs := assertErrorList(t, fileErr)
	valErrs := assertErrorList(t, valErr)

	fileTriples := v03kErrorTriples(fileErrs)
	valTriples := v03kErrorTriples(valErrs)
	if !slices.Equal(fileTriples, valTriples) {
		t.Errorf("Validate and ValidateValue (Code, Path, Hint) mismatch:\nValidate:      %v\nValidateValue: %v",
			fileTriples, valTriples)
	}
	return fileErrs
}

func v03kSchemaWithRootKeyRef(keyRefBlock string) string {
	return fmt.Sprintf(`@lkal "0.1"

lkal-schema = "0.3"

def "request" {
  type = .record
  field "kind" { type = .enum, required = true, values = [.gpu, .nic] }
}

def "topology" {
  type = .record
  field "requests" {
    type = .list
    required = true
    min-items = 1
    unique = true
    items { type = .string }
  }
  field "primary" { type = .string }
  field "ports" {
    type = .list
    items { type = .int }
  }
}

root {
  field "name" { type = .string }
  field "request" {
    type = .map
    value { use = &def/request }
  }
  field "topology" {
    type = .map
    value { use = &def/topology }
  }
  %s
}
`, keyRefBlock)
}

func TestV03KeyRefValidation(t *testing.T) {
	s := mustCompile(t, v03kSchemaK1)

	t.Run("A1_valid_document", func(t *testing.T) {
		v03kValidateBothOK(t, s, v03kDocA1)
	})

	t.Run("A2_list_element_typo_suggestion", func(t *testing.T) {
		doc := `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

request "ib-nic" {
  kind = .nic
}

topology "gpudirect" {
  requests = ["train-gup", "ib-nic"]
  primary = "ib-nic"
}
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L512" || e.Msg != "unresolved key reference" {
			t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Msg, "unresolved key reference")
		}
		if e.Path != "topology/gpudirect/requests" {
			t.Errorf("got Path=%q, want %q", e.Path, "topology/gpudirect/requests")
		}
		wantHint := `element 1: did you mean "train-gpu"?`
		if e.Hint != wantHint {
			t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
		}
		wantPos := lkal.Pos{Line: 12, Col: 15}
		if e.Pos != wantPos {
			t.Errorf("got Pos=%v, want %v", e.Pos, wantPos)
		}
	})

	t.Run("A3_scalar_unresolved_no_suggestion", func(t *testing.T) {
		doc := `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

request "ib-nic" {
  kind = .nic
}

topology "gpudirect" {
  requests = ["train-gpu", "ib-nic"]
  primary = "ghost"
}
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L512" || e.Msg != "unresolved key reference" {
			t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Msg, "unresolved key reference")
		}
		if e.Path != "topology/gpudirect/primary" {
			t.Errorf("got Path=%q, want %q", e.Path, "topology/gpudirect/primary")
		}
		wantHint := `no entry "ghost" in request`
		if e.Hint != wantHint {
			t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
		}
		wantPos := lkal.Pos{Line: 13, Col: 13}
		if e.Pos != wantPos {
			t.Errorf("got Pos=%v, want %v", e.Pos, wantPos)
		}
	})

	t.Run("A4_no_target_entries_at_all", func(t *testing.T) {
		doc := `@lkal "0.1"

topology "t" {
  requests = ["a"]
}
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L512" || e.Msg != "unresolved key reference" {
			t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Msg, "unresolved key reference")
		}
		if e.Path != "topology/t/requests" {
			t.Errorf("got Path=%q, want %q", e.Path, "topology/t/requests")
		}
		wantHint := `element 1: no entry "a" in request`
		if e.Hint != wantHint {
			t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
		}
	})

	t.Run("A5_no_topology_is_ok", func(t *testing.T) {
		doc := `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}
`
		v03kValidateBothOK(t, s, doc)
		v03kValidateBothOK(t, s, "@lkal \"0.1\"\n")
	})

	t.Run("A5_two_dangling_list_elements", func(t *testing.T) {
		doc := `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

topology "t" {
  requests = ["train-gup", "ghost"]
}
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 2 {
			t.Fatalf("expected exactly 2 errors, got %d:\n%v", len(errs), errs)
		}
		wantHints := []string{
			`element 1: did you mean "train-gpu"?`,
			`element 2: no entry "ghost" in request`,
		}
		for i, wantHint := range wantHints {
			e := errs[i]
			if e.Code != "L512" || e.Msg != "unresolved key reference" {
				t.Errorf("err[%d]: got (%s, %q), want (L512, %q)", i, e.Code, e.Msg, "unresolved key reference")
			}
			if e.Path != "topology/t/requests" {
				t.Errorf("err[%d]: got Path=%q, want %q", i, e.Path, "topology/t/requests")
			}
			if e.Hint != wantHint {
				t.Errorf("err[%d]: got Hint=%q, want %q", i, e.Hint, wantHint)
			}
		}
	})

	t.Run("A6_wrong_type_skipped_silently", func(t *testing.T) {
		doc := `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

topology "t" {
  requests = ["train-gpu"]
  primary = 5
}
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error (L501 only, no L512), got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L501" || errs[0].Path != "topology/t/primary" {
			t.Errorf("got (%s, %q), want (L501, %q)", errs[0].Code, errs[0].Path, "topology/t/primary")
		}
	})

	t.Run("A7_keys_needing_quotes", func(t *testing.T) {
		doc := `@lkal "0.1"

request "a/b" {
  kind = .gpu
}

topology "t" {
  requests = ["a/b"]
}
`
		v03kValidateBothOK(t, s, doc)
	})
}

func TestV03KeyRefInstanceScope(t *testing.T) {
	s := mustCompile(t, v03kSchemaK2)

	doc := `@lkal "0.1"

node "a" {
  device "x" {
    kind = "gpu"
  }
  link "l" {
    peer = "x"
  }
}

node "b" {
  device "y" {
    kind = "gpu"
  }
  link "l" {
    peer = "x"
  }
}
`
	errs := v03kValidateBothErrs(t, s, doc)
	if len(errs) != 1 {
		t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
	}
	e := errs[0]
	if e.Code != "L512" || e.Msg != "unresolved key reference" {
		t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Msg, "unresolved key reference")
	}
	if e.Path != "node/b/link/l/peer" {
		t.Errorf("got Path=%q, want %q", e.Path, "node/b/link/l/peer")
	}
	wantHint := `did you mean "y"?`
	if e.Hint != wantHint {
		t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
	}
}

func TestV03KeyRefSuggestionCutoff(t *testing.T) {
	s := mustCompile(t, v03kSchemaK1)

	buildDoc := func(count int) string {
		var b strings.Builder
		b.WriteString("@lkal \"0.1\"\n\n")
		for i := 0; i < count; i++ {
			fmt.Fprintf(&b, "request \"r%03d\" {\n  kind = .gpu\n}\n", i)
		}
		b.WriteString("\ntopology \"t\" {\n  requests = [\"r000\"]\n  primary = \"r0000\"\n}\n")
		return b.String()
	}

	t.Run("256_entries_suggests", func(t *testing.T) {
		errs := v03kValidateBothErrs(t, s, buildDoc(256))
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L512" || e.Path != "topology/t/primary" {
			t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Path, "topology/t/primary")
		}
		wantHint := `did you mean "r000"?`
		if e.Hint != wantHint {
			t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
		}
	})

	t.Run("257_entries_no_suggestion", func(t *testing.T) {
		errs := v03kValidateBothErrs(t, s, buildDoc(257))
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L512" || e.Path != "topology/t/primary" {
			t.Errorf("got (%s, %q), want (L512, %q)", e.Code, e.Path, "topology/t/primary")
		}
		wantHint := `no entry "r0000" in request`
		if e.Hint != wantHint {
			t.Errorf("got Hint=%q, want %q", e.Hint, wantHint)
		}
	})
}

func TestV03KeyRefCompleteAndDefaultUnaffected(t *testing.T) {
	s := mustCompile(t, v03kSchemaK1)
	f := v03kValidateBothOK(t, s, v03kDocA1)

	completed, err := s.Complete(f.Data())
	if err != nil {
		t.Fatalf("Complete failed unexpectedly: %v", err)
	}
	if !lkal.Equal(completed, f.Data()) {
		t.Errorf("Complete modified A1 document:\ngot:  %s\nwant: %s",
			lkal.FormatValue(completed), lkal.FormatValue(f.Data()))
	}
	if v, ok := s.Default("topology/gpudirect/primary"); ok || v != nil {
		t.Errorf("Default(topology/gpudirect/primary) = (%v, %v), want (nil, false)", v, ok)
	}
}

func TestV03KeyRefCompileErrors(t *testing.T) {
	t.Run("B1_missing_from", func(t *testing.T) {
		src := v03kSchemaWithRootKeyRef(`key-ref "k" { to = "request" }`)
		_, err := Compile("b1_from.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		found := false
		for _, e := range errs {
			if e.Code == "L601" && e.Path == "root/key-ref/k/from" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected an L601 at root/key-ref/k/from, got:\n%v", errs)
		}
	})

	t.Run("B1_missing_to", func(t *testing.T) {
		src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "topology/*/primary" }`)
		_, err := Compile("b1_to.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		found := false
		for _, e := range errs {
			if e.Code == "L601" && e.Path == "root/key-ref/k/to" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected an L601 at root/key-ref/k/to, got:\n%v", errs)
		}
	})

	t.Run("B2_to_contains_wildcard", func(t *testing.T) {
		src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "topology/*/primary", to = "request/*" }`)
		_, err := Compile("b2.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L606" || e.Path != "root/key-ref/k/to" || e.Hint != "to must not contain *" {
			t.Errorf("got (%s, %q, %q), want (L606, %q, %q)",
				e.Code, e.Path, e.Hint, "root/key-ref/k/to", "to must not contain *")
		}
	})

	t.Run("B3_malformed_paths", func(t *testing.T) {
		badPaths := []struct {
			name string
			val  string
		}{
			{"empty", ""},
			{"leading_slash", "/topology"},
			{"double_slash", "topology//x"},
			{"trailing_slash", "topology/"},
		}
		for _, bp := range badPaths {
			t.Run("from_"+bp.name, func(t *testing.T) {
				src := v03kSchemaWithRootKeyRef(fmt.Sprintf(`key-ref "k" { from = %q, to = "request" }`, bp.val))
				_, err := Compile("b3_from.schema.lkal", []byte(src))
				errs := assertErrorList(t, err)
				if len(errs) != 1 {
					t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
				}
				e := errs[0]
				if e.Code != "L601" || e.Path != "root/key-ref/k/from" || e.Hint != "from is not a valid path" {
					t.Errorf("got (%s, %q, %q), want (L601, %q, %q)",
						e.Code, e.Path, e.Hint, "root/key-ref/k/from", "from is not a valid path")
				}
			})

			t.Run("to_"+bp.name, func(t *testing.T) {
				src := v03kSchemaWithRootKeyRef(fmt.Sprintf(`key-ref "k" { from = "topology/*/primary", to = %q }`, bp.val))
				_, err := Compile("b3_to.schema.lkal", []byte(src))
				errs := assertErrorList(t, err)
				if len(errs) != 1 {
					t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
				}
				e := errs[0]
				if e.Code != "L601" || e.Path != "root/key-ref/k/to" || e.Hint != "to is not a valid path" {
					t.Errorf("got (%s, %q, %q), want (L601, %q, %q)",
						e.Code, e.Path, e.Hint, "root/key-ref/k/to", "to is not a valid path")
				}
			})
		}
	})

	t.Run("B4_unknown_segment_and_kind_mismatch", func(t *testing.T) {
		t.Run("undeclared_field", func(t *testing.T) {
			src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "nope/*/requests", to = "request" }`)
			_, err := Compile("b4_nope.schema.lkal", []byte(src))
			errs := assertErrorList(t, err)
			if len(errs) != 1 {
				t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
			}
			e := errs[0]
			if e.Code != "L606" || e.Path != "root/key-ref/k/from" {
				t.Errorf("got (%s, %q), want (L606, %q)", e.Code, e.Path, "root/key-ref/k/from")
			}
			if !strings.Contains(e.Hint, `"nope"`) {
				t.Errorf("expected Hint to contain %q, got %q", `"nope"`, e.Hint)
			}
		})

		t.Run("wildcard_on_record", func(t *testing.T) {
			src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "*/requests", to = "request" }`)
			_, err := Compile("b4_star_rec.schema.lkal", []byte(src))
			errs := assertErrorList(t, err)
			if len(errs) != 1 {
				t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
			}
			if errs[0].Code != "L606" || errs[0].Path != "root/key-ref/k/from" {
				t.Errorf("got (%s, %q), want (L606, %q)", errs[0].Code, errs[0].Path, "root/key-ref/k/from")
			}
		})

		t.Run("field_name_on_map", func(t *testing.T) {
			src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "topology/gpudirect/requests", to = "request" }`)
			_, err := Compile("b4_field_map.schema.lkal", []byte(src))
			errs := assertErrorList(t, err)
			if len(errs) != 1 {
				t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
			}
			if errs[0].Code != "L606" || errs[0].Path != "root/key-ref/k/from" {
				t.Errorf("got (%s, %q), want (L606, %q)", errs[0].Code, errs[0].Path, "root/key-ref/k/from")
			}
		})
	})

	t.Run("B5_from_ends_at_non_string", func(t *testing.T) {
		cases := []struct {
			name string
			from string
		}{
			{"enum", "request/*/kind"},
			{"record", "topology/*"},
			{"list_of_int", "topology/*/ports"},
		}
		wantHint := "from must end at a .string or a .list of .string"
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				src := v03kSchemaWithRootKeyRef(fmt.Sprintf(`key-ref "k" { from = %q, to = "request" }`, tc.from))
				_, err := Compile("b5.schema.lkal", []byte(src))
				errs := assertErrorList(t, err)
				if len(errs) != 1 {
					t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
				}
				e := errs[0]
				if e.Code != "L606" || e.Path != "root/key-ref/k/from" || e.Hint != wantHint {
					t.Errorf("got (%s, %q, %q), want (L606, %q, %q)",
						e.Code, e.Path, e.Hint, "root/key-ref/k/from", wantHint)
				}
			})
		}
	})

	t.Run("B6_to_ends_at_non_map", func(t *testing.T) {
		src := v03kSchemaWithRootKeyRef(`key-ref "k" { from = "topology/*/primary", to = "name" }`)
		_, err := Compile("b6.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		e := errs[0]
		if e.Code != "L606" || e.Path != "root/key-ref/k/to" || e.Hint != "to must end at a .map" {
			t.Errorf("got (%s, %q, %q), want (L606, %q, %q)",
				e.Code, e.Path, e.Hint, "root/key-ref/k/to", "to must end at a .map")
		}
	})

	t.Run("B7_path_through_variant_field", func(t *testing.T) {
		src := `@lkal "0.1"

lkal-schema = "0.3"

root {
  field "request" {
    type = .map
    value { type = .string }
  }
  field "item" {
    type = .record
    discriminator = "mode"
    field "mode" { type = .enum, required = true, values = [.a, .b] }
    variant "a" {
      field "target" { type = .string }
    }
    variant "b" {}
  }
  key-ref "k" { from = "item/target", to = "request" }
}
`
		_, err := Compile("b7.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L606" || errs[0].Path != "root/key-ref/k/from" {
			t.Errorf("got (%s, %q), want (L606, %q)", errs[0].Code, errs[0].Path, "root/key-ref/k/from")
		}
	})

	t.Run("B8_key_ref_on_non_record_spec", func(t *testing.T) {
		src := `@lkal "0.1"

lkal-schema = "0.3"

root {
  field "m" {
    type = .map
    value { type = .string }
    key-ref "k" { from = "a", to = "b" }
  }
}
`
		_, err := Compile("b8_map.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		wantHint := "key-ref is only allowed for .record"
		found := false
		for _, e := range errs {
			if e.Code == "L601" && e.Path == "root/field/m/key-ref" && e.Hint == wantHint {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected L601 at root/field/m/key-ref with hint %q, got:\n%v", wantHint, errs)
		}
	})

	t.Run("B8_key_ref_inside_variant", func(t *testing.T) {
		src := `@lkal "0.1"

lkal-schema = "0.3"

root {
  discriminator = "mode"
  field "mode" { type = .enum, required = true, values = [.a, .b] }
  field "target" {
    type = .map
    value { type = .string }
  }
  variant "a" {
    field "ref" { type = .string }
    key-ref "k" { from = "ref", to = "target" }
  }
  variant "b" {}
}
`
		_, err := Compile("b8_variant.schema.lkal", []byte(src))
		errs := assertErrorList(t, err)
		found := false
		for _, e := range errs {
			if e.Code == "L601" && e.Path == "root/variant/a/key-ref" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected at least one L601 at root/variant/a/key-ref, got:\n%v", errs)
		}
	})
}

func TestV03KeyRefNestedAndQuotedPaths(t *testing.T) {
	t.Run("B9_nested_records_and_use", func(t *testing.T) {
		src := `@lkal "0.1"

lkal-schema = "0.3"

def "request" {
  type = .record
  field "kind" { type = .enum, required = true, values = [.gpu, .nic] }
}

def "topology" {
  type = .record
  field "primary" { type = .string }
}

root {
  field "spec" {
    type = .record
    field "request" {
      type = .map
      value { use = &def/request }
    }
    field "topology" {
      type = .map
      value { use = &def/topology }
    }
  }
  key-ref "nested" { from = "spec/topology/*/primary", to = "spec/request" }
}
`
		s := mustCompile(t, src)

		validDoc := `@lkal "0.1"

spec {
  request "gpu0" {
    kind = .gpu
  }
  topology "t" {
    primary = "gpu0"
  }
}
`
		v03kValidateBothOK(t, s, validDoc)

		badDoc := `@lkal "0.1"

spec {
  request "gpu0" {
    kind = .gpu
  }
  topology "t" {
    primary = "missing"
  }
}
`
		errs := v03kValidateBothErrs(t, s, badDoc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L512" || errs[0].Path != "spec/topology/t/primary" {
			t.Errorf("got (%s, %q), want (L512, %q)", errs[0].Code, errs[0].Path, "spec/topology/t/primary")
		}
	})

	t.Run("B10_literal_star_quoted_segment", func(t *testing.T) {
		src := `@lkal "0.1"

lkal-schema = "0.3"

root {
  field "*" {
    type = .map
    value { type = .string }
  }
  field "ref" { type = .string }
  key-ref "star" { from = "ref", to = "\"*\"" }
}
`
		s := mustCompile(t, src)

		validDoc := `@lkal "0.1"

"*" {
  x = "ok"
}
ref = "x"
`
		v03kValidateBothOK(t, s, validDoc)

		badDoc := `@lkal "0.1"

"*" {
  x = "ok"
}
ref = "ghost"
`
		errs := v03kValidateBothErrs(t, s, badDoc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L512" || errs[0].Path != "ref" {
			t.Errorf("got (%s, %q), want (L512, %q)", errs[0].Code, errs[0].Path, "ref")
		}
	})
}

func TestV03KeyRefTargetAbsentOrMistyped(t *testing.T) {
	const src = `@lkal "0.1"

lkal-schema = "0.3"

root {
  field "rec" {
    type = .record
    field "inner" {
      type = .map
      value { type = .int }
    }
  }
  field "s" {
    type = .list
    items { type = .string }
  }
  key-ref "e" { from = "s", to = "rec/inner" }
}
`
	s := mustCompile(t, src)

	t.Run("mistyped_outer_record", func(t *testing.T) {
		doc := `@lkal "0.1"

rec = 5
s = ["a", "b"]
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L501" || errs[0].Path != "rec" {
			t.Errorf("got (%s, %q), want (L501, %q)", errs[0].Code, errs[0].Path, "rec")
		}
	})

	t.Run("mistyped_inner_map", func(t *testing.T) {
		doc := `@lkal "0.1"

rec {
  inner = "x"
}
s = ["a", "b"]
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		if errs[0].Code != "L501" || errs[0].Path != "rec/inner" {
			t.Errorf("got (%s, %q), want (L501, %q)", errs[0].Code, errs[0].Path, "rec/inner")
		}
	})

	t.Run("absent_outer_record", func(t *testing.T) {
		doc := `@lkal "0.1"

s = ["a"]
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		wantHint := `element 1: no entry "a" in rec/inner`
		if errs[0].Code != "L512" || errs[0].Path != "s" || errs[0].Hint != wantHint {
			t.Errorf("got (%s, %q, %q), want (L512, %q, %q)",
				errs[0].Code, errs[0].Path, errs[0].Hint, "s", wantHint)
		}
	})

	t.Run("absent_inner_map", func(t *testing.T) {
		doc := `@lkal "0.1"

rec {}
s = ["a"]
`
		errs := v03kValidateBothErrs(t, s, doc)
		if len(errs) != 1 {
			t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
		}
		wantHint := `element 1: no entry "a" in rec/inner`
		if errs[0].Code != "L512" || errs[0].Path != "s" || errs[0].Hint != wantHint {
			t.Errorf("got (%s, %q, %q), want (L512, %q, %q)",
				errs[0].Code, errs[0].Path, errs[0].Hint, "s", wantHint)
		}
	})

	t.Run("present_and_resolved", func(t *testing.T) {
		doc := `@lkal "0.1"

rec {
  inner {
    a = 1
  }
}
s = ["a"]
`
		v03kValidateBothOK(t, s, doc)
	})
}

func TestV03KeyRefSuggestionLongKeys(t *testing.T) {
	const src = `@lkal "0.1"

lkal-schema = "0.3"

root {
  field "m" {
    type = .map
    value { type = .int }
  }
  field "r" {
    type = .list
    items { type = .string }
  }
  key-ref "k" { from = "r", to = "m" }
}
`
	s := mustCompile(t, src)
	p := strings.Repeat("a", 300)

	buildDoc := func(keys []string, ref string) string {
		var b strings.Builder
		b.WriteString("@lkal \"0.1\"\n\nm {\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "  %q = 1\n", k)
		}
		fmt.Fprintf(&b, "}\nr = [%q]\n", ref)
		return b.String()
	}

	cases := []struct {
		name     string
		keys     []string
		ref      string
		wantHint string
	}{
		{
			name:     "tie_breaks_lexicographically",
			keys:     []string{p + "x", p + "y"},
			ref:      p + "z",
			wantHint: fmt.Sprintf("element 1: did you mean %q?", p+"x"),
		},
		{
			name:     "distance_3_no_suggestion",
			keys:     []string{p + "bcd"},
			ref:      p,
			wantHint: fmt.Sprintf("element 1: no entry %q in m", p),
		},
		{
			name:     "distance_2_at_front",
			keys:     []string{"bb" + p},
			ref:      p,
			wantHint: fmt.Sprintf("element 1: did you mean %q?", "bb"+p),
		},
		{
			name:     "distance_1_beats_distance_2",
			keys:     []string{p + "cd", "c" + p},
			ref:      p,
			wantHint: fmt.Sprintf("element 1: did you mean %q?", "c"+p),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := v03kValidateBothErrs(t, s, buildDoc(tc.keys, tc.ref))
			if len(errs) != 1 {
				t.Fatalf("expected exactly 1 error, got %d:\n%v", len(errs), errs)
			}
			e := errs[0]
			if e.Code != "L512" || e.Path != "r" || e.Hint != tc.wantHint {
				t.Errorf("got (%s, %q, %q), want (L512, %q, %q)",
					e.Code, e.Path, e.Hint, "r", tc.wantHint)
			}
		})
	}
}
