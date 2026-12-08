package schema

import (
	"slices"

	"github.com/Kaikei-e/LKAL"
)

// InactiveVariantFields returns the sorted canonical `/` paths of present fields
// that belong only to non-selected variants of records whose discriminator is
// present and valid. It never mutates v or allocates schema defaults.
func (s *Schema) InactiveVariantFields(v lkal.Value) ([]string, error) {
	if s == nil || s.root == nil {
		return nil, toErrorList([]*lkal.Error{
			newError("", lkal.Pos{}, "", "L601", "use a non-nil schema"),
		})
	}
	if hint := validateStructuralValue(v, 0); hint != "" {
		return nil, toErrorList([]*lkal.Error{
			newError("", lkal.Pos{}, "", "L403", hint),
		})
	}
	rec, isRec := v.(lkal.Record)
	if !isRec {
		return nil, toErrorList([]*lkal.Error{
			newError("", lkal.Pos{}, "", "L403", "expected a record"),
		})
	}
	var out []string
	collectInactiveVariantFields(s.root, rec, nil, &out)
	slices.Sort(out)
	return out, nil
}

func collectInactiveVariantFields(spec *typeSpec, v lkal.Value, path []string, out *[]string) {
	spec = spec.deref()
	if spec == nil || spec.isUnion {
		return
	}
	rec, isRec := v.(lkal.Record)
	if !isRec {
		return
	}

	switch spec.kind {
	case kindRecord:
		var present map[string]lkal.Value
		if spec.variants != nil {
			present = make(map[string]lkal.Value, len(rec.Fields))
			for _, f := range rec.Fields {
				present[f.Key] = f.Value
			}
		}
		chain, unresolvedVS := resolveVariantChain(spec, present)
		for _, f := range rec.Fields {
			childPath := appendSeg(path, f.Key)
			if fs, declared := lookupEffectiveField(spec, chain, f.Key); declared {
				collectInactiveVariantFields(fs.spec, f.Value, childPath, out)
				continue
			}
			if status, _ := classifyUndeclaredVariantField(chain, unresolvedVS, f.Key); status == variantFieldInactive {
				*out = append(*out, formatPath(childPath))
			}
		}

	case kindMap:
		if spec.mapValue == nil {
			return
		}
		for _, entry := range rec.Fields {
			collectInactiveVariantFields(spec.mapValue, entry.Value, appendSeg(path, entry.Key), out)
		}
	}
}
