package schema

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Kaikei-e/LKAL"
	"github.com/Kaikei-e/LKAL/internal/syntax"
)

const maxErrors = 20

var errorMessages = map[string]string{
	"L403": "invalid value",
	"L501": "type mismatch",
	"L502": "missing required field",
	"L503": "unknown field",
	"L504": "value out of range",
	"L505": "value does not match pattern",
	"L506": "value not allowed",
	"L507": "unit not allowed",
	"L508": "reference target not allowed",
	"L509": "duplicate value",
	"L510": "invalid map key",
	"L511": "conflicting fields",
	"L512": "unresolved key reference",
	"L601": "invalid schema",
	"L602": "unresolved definition",
	"L603": "definition cycle",
	"L604": "invalid pattern",
	"L605": "default does not match its type",
	"L606": "conflicting constraints",
	"L607": "unsupported schema version",
}

func newError(file string, pos lkal.Pos, path, code, hint string) *lkal.Error {
	return &lkal.Error{
		File: file,
		Pos:  pos,
		Code: code,
		Msg:  errorMessages[code],
		Hint: hint,
		Path: path,
	}
}

func sortErrors(errs []*lkal.Error) []*lkal.Error {
	sort.SliceStable(errs, func(i, j int) bool {
		li, lj := errs[i].Pos.Line > 0, errs[j].Pos.Line > 0
		if li != lj {
			return li
		}
		if li {
			if errs[i].Pos.Line != errs[j].Pos.Line {
				return errs[i].Pos.Line < errs[j].Pos.Line
			}
			if errs[i].Pos.Col != errs[j].Pos.Col {
				return errs[i].Pos.Col < errs[j].Pos.Col
			}
			if errs[i].Code != errs[j].Code {
				return errs[i].Code < errs[j].Code
			}
			return errs[i].Path < errs[j].Path
		}
		if errs[i].Path != errs[j].Path {
			return errs[i].Path < errs[j].Path
		}
		return errs[i].Code < errs[j].Code
	})
	if len(errs) > maxErrors {
		return errs[:maxErrors]
	}
	return errs
}

func toErrorList(errs []*lkal.Error) error {
	if len(errs) == 0 {
		return nil
	}
	return &lkal.ErrorList{Errors: sortErrors(errs)}
}

func formatPath(segs []string) string {
	if len(segs) == 0 {
		return ""
	}
	return string(lkal.FormatValue(lkal.Ref(segs))[1:])
}

func isBareKey(k string) bool { return syntax.IsBareKey(k) }

func formatKey(k string) string {
	if isBareKey(k) {
		return k
	}
	return quoteString(k)
}

func isControlChar(r rune) bool { return syntax.IsControlChar(r) }

func quoteString(s string) string { return syntax.QuoteString(s) }

func formatCanonicalValue(v lkal.Value) string {
	switch val := v.(type) {
	case lkal.String:
		return quoteString(string(val))
	case lkal.Record:
		if len(val.Fields) == 0 {
			return "{}"
		}
		var b strings.Builder
		b.WriteString("{ ")
		for i, f := range val.Fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatKey(f.Key))
			if _, isRec := f.Value.(lkal.Record); isRec {
				b.WriteByte(' ')
			} else {
				b.WriteString(" = ")
			}
			b.WriteString(formatCanonicalValue(f.Value))
		}
		b.WriteString(" }")
		return b.String()
	default:
		return string(lkal.FormatValue(v))
	}
}

func formatStringList(vals []string) string {
	parts := make([]string, len(vals))
	for i, s := range vals {
		parts[i] = quoteString(s)
	}
	return strings.Join(parts, ", ")
}

func formatIntList(vals []int64) string {
	parts := make([]string, len(vals))
	for i, n := range vals {
		parts[i] = strconv.FormatInt(n, 10)
	}
	return strings.Join(parts, ", ")
}

func formatEnumList(vals []string) string {
	parts := make([]string, len(vals))
	for i, e := range vals {
		parts[i] = "." + e
	}
	return strings.Join(parts, ", ")
}

func formatRefList(vals []lkal.Ref) string {
	parts := make([]string, len(vals))
	for i, r := range vals {
		parts[i] = string(lkal.FormatValue(r))
	}
	return strings.Join(parts, ", ")
}

func joinOr(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " or " + parts[1]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
	}
}

func runeLevenshtein(a, b string) int {
	return runeLevenshteinMax2([]rune(a), []rune(b))
}

// runeLevenshteinMax2 returns the exact rune edit distance when it is <= 2,
// and 3 otherwise, by evaluating only the diagonal band |i - j| <= 2.
func runeLevenshteinMax2(ra, rb []rune) int {
	na, nb := len(ra), len(rb)
	diff := na - nb
	if diff < 0 {
		diff = -diff
	}
	if diff > 2 {
		return 3
	}
	if na == 0 {
		return nb
	}
	if nb == 0 {
		return na
	}
	prev := [5]int{3, 3, 0, 1, 2}
	for i := 1; i <= na; i++ {
		var curr [5]int
		rowMin := 3
		for k := 0; k < 5; k++ {
			j := i + k - 2
			if j < 0 || j > nb {
				curr[k] = 3
				continue
			}
			if j == 0 {
				curr[k] = i
				if i < rowMin {
					rowMin = i
				}
				continue
			}
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[k] + cost
			if k < 4 && prev[k+1]+1 < m {
				m = prev[k+1] + 1
			}
			if k > 0 && curr[k-1]+1 < m {
				m = curr[k-1] + 1
			}
			if m > 3 {
				m = 3
			}
			curr[k] = m
			if m < rowMin {
				rowMin = m
			}
		}
		if rowMin > 2 {
			return 3
		}
		prev = curr
	}
	return prev[nb-na+2]
}

const maxKeyRefSuggestEntries = 256

func closestCandidate(key string, candidates []string) (string, bool) {
	keyLen := utf8.RuneCountInString(key)
	var keyRunes, candRunes []rune
	bestDist := 3
	best := ""
	for _, cand := range candidates {
		if len(cand) < keyLen-2 {
			continue
		}
		if candRunes == nil {
			keyRunes = []rune(key)
			candRunes = make([]rune, 0, keyLen+2)
		}
		candRunes = candRunes[:0]
		tooLong := false
		for _, r := range cand {
			if len(candRunes) >= keyLen+2 {
				tooLong = true
				break
			}
			candRunes = append(candRunes, r)
		}
		if tooLong || keyLen-len(candRunes) > 2 {
			continue
		}
		d := runeLevenshteinMax2(keyRunes, candRunes)
		if d < bestDist || (d == bestDist && cand < best) {
			bestDist = d
			best = cand
		}
	}
	if bestDist <= 2 {
		return best, true
	}
	return "", false
}

func unknownFieldHint(key string, declared []string) string {
	if len(declared) == 0 {
		return "no fields are allowed"
	}
	if best, ok := closestCandidate(key, declared); ok {
		return "did you mean " + quoteString(best) + "?"
	}
	allowed := make([]string, len(declared))
	for i, name := range declared {
		allowed[i] = formatKey(name)
	}
	return "allowed fields: " + strings.Join(allowed, ", ")
}

func keyRefHint(val string, targetKeys []string, toRaw string) string {
	if len(targetKeys) > 0 && len(targetKeys) <= maxKeyRefSuggestEntries {
		if best, ok := closestCandidate(val, targetKeys); ok {
			return "did you mean " + quoteString(best) + "?"
		}
	}
	return "no entry " + quoteString(val) + " in " + toRaw
}
