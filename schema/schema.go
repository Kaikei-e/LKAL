package schema

import (
	_ "embed"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/Kaikei-e/LKAL"
)

//go:embed meta.lkal
var metaBytes []byte

//go:embed meta-0.3.lkal
var meta03Bytes []byte

var (
	metaSchema   *Schema
	metaSchema03 *Schema
)

func init() {
	metaSchema = mustBootstrapMeta("meta.lkal", metaBytes)
	metaSchema03 = mustBootstrapMeta("meta-0.3.lkal", meta03Bytes)
}

func mustBootstrapMeta(name string, src []byte) *Schema {
	f, err := lkal.Parse(name, src)
	if err != nil {
		panic("schema: embedded " + name + " failed to parse: " + err.Error())
	}
	s, err := compileFile(f, false)
	if err != nil {
		panic("schema: embedded " + name + " failed to compile: " + err.Error())
	}
	return s
}

type valueKind uint8

const (
	kindNone valueKind = iota
	kindString
	kindInt
	kindDecimal
	kindBool
	kindEnum
	kindQuantity
	kindRef
	kindList
	kindRecord
	kindMap
	kindAny
)

func kindBit(k valueKind) uint16 {
	return 1 << k
}

const scalarKindMask uint16 = (1 << kindString) |
	(1 << kindInt) |
	(1 << kindDecimal) |
	(1 << kindBool) |
	(1 << kindEnum) |
	(1 << kindQuantity) |
	(1 << kindRef)

var enumToKind = map[string]valueKind{
	"string":   kindString,
	"int":      kindInt,
	"decimal":  kindDecimal,
	"bool":     kindBool,
	"enum":     kindEnum,
	"quantity": kindQuantity,
	"ref":      kindRef,
	"list":     kindList,
	"record":   kindRecord,
	"map":      kindMap,
	"any":      kindAny,
}

var kindNames = map[valueKind]string{
	kindString:   "string",
	kindInt:      "int",
	kindDecimal:  "decimal",
	kindBool:     "bool",
	kindEnum:     "enum",
	kindQuantity: "quantity",
	kindRef:      "ref",
	kindList:     "list",
	kindRecord:   "record",
	kindMap:      "map",
	kindAny:      "any",
}

// Schema is a compiled, immutable LKAL schema.
type Schema struct {
	id      string
	version string
	root    *typeSpec
	defs    map[string]*typeSpec
}

// ID returns the schema's optional top-level id, or "" if unset.
func (s *Schema) ID() string {
	if s == nil {
		return ""
	}
	return s.id
}

// Version returns the schema's optional top-level version, or "" if unset.
func (s *Schema) Version() string {
	if s == nil {
		return ""
	}
	return s.version
}

type typeSpec struct {
	hasUse   bool
	useName  string
	resolved *typeSpec
	broken   bool

	isUnion  bool
	kind     valueKind
	kinds    []valueKind
	kindMask uint16

	// .string constraints
	hasMinLen bool
	minLen    int64
	hasMaxLen bool
	maxLen    int64
	hasPat    bool
	patSrc    string
	patRe     *regexp.Regexp
	strOneOf  []string

	// .int / .decimal constraints
	hasMin       bool
	minVal       string
	minExclusive bool
	hasMax       bool
	maxVal       string
	maxExclusive bool
	intOneOf     []int64
	decOneOf     []string

	// .enum constraints
	enumValues []string
	enumSet    map[string]bool

	// .quantity constraints
	units      []string
	unitSet    map[string]bool
	unitScales map[string]*big.Rat
	hasQtyMin  bool
	qtyMin     qtyBound
	hasQtyMax  bool
	qtyMax     qtyBound

	// .ref constraints
	targets    []lkal.Ref
	hasMinSegs bool
	minSegs    int64
	hasMaxSegs bool
	maxSegs    int64

	// .list constraints
	items       *typeSpec
	hasMinItems bool
	minItems    int64
	hasMaxItems bool
	maxItems    int64
	unique      bool

	// .record constraints
	fields     map[string]*fieldSpec
	fieldOrder []string
	open       bool
	reserved   map[string]bool
	variants   *variantSet
	groups     *fieldGroups
	keyRefs    []keyRefSpec

	// .map constraints
	mapValue      *typeSpec
	mapKey        *keySpec
	hasMinEntries bool
	minEntries    int64
	hasMaxEntries bool
	maxEntries    int64
	uniqueBy      []string
}

type qtyBound struct {
	raw       string
	scaled    *big.Rat
	exclusive bool
}

func (ts *typeSpec) deref() *typeSpec {
	for ts != nil && ts.resolved != nil {
		ts = ts.resolved
	}
	return ts
}

func (ts *typeSpec) expectedTypeNames() string {
	parts := make([]string, len(ts.kinds))
	for i, k := range ts.kinds {
		parts[i] = kindNames[k]
	}
	return joinOr(parts)
}

type fieldSpec struct {
	name        string
	spec        *typeSpec
	required    bool
	hasDefault  bool
	defVal      lkal.Value
	defaultPath []string
}

type variantSet struct {
	discField     string
	order         []string
	variants      map[string]*variantSpec
	allFieldNames map[string]bool
	broken        bool
}

type variantSpec struct {
	fields     map[string]*fieldSpec
	fieldOrder []string
	variants   *variantSet
	groups     *fieldGroups
}

type fieldGroups struct {
	atLeastOne    [][]string
	atMostOne     [][]string
	nonDecreasing []nonDecreasingGroup
}

func (fg *fieldGroups) empty() bool {
	return fg == nil || (len(fg.atLeastOne) == 0 && len(fg.atMostOne) == 0 && len(fg.nonDecreasing) == 0)
}

type nonDecreasingGroup struct {
	fields     []string
	fieldKinds []valueKind
	unitScales map[string]*big.Rat
}

type keyRefSeg struct {
	name     string
	wildcard bool
}

type keyRefSpec struct {
	from       []keyRefSeg
	fromIsList bool
	to         []string
	toRaw      string
}

type keySpec struct {
	hasMinLen bool
	minLen    int64
	hasMaxLen bool
	maxLen    int64
	hasPat    bool
	patSrc    string
	patRe     *regexp.Regexp
	oneOf     []string
}

// Compile parses and compiles an LKAL schema document (lkal-schema "0.2" or "0.3").
func Compile(name string, src []byte) (*Schema, error) {
	f, err := lkal.Parse(name, src)
	if err != nil {
		return nil, err
	}
	return CompileFile(f)
}

// CompileFile compiles a parsed *lkal.File as an LKAL schema (lkal-schema "0.2" or "0.3").
func CompileFile(f *lkal.File) (*Schema, error) {
	if f == nil {
		return nil, toErrorList([]*lkal.Error{
			newError("", lkal.Pos{}, "", "L601", "provide a non-nil file"),
		})
	}
	if _, ok := f.Locate(nil); !ok {
		return nil, toErrorList([]*lkal.Error{
			newError(f.Name(), lkal.Pos{}, "", "L601", "provide a parsed file"),
		})
	}
	return compileFile(f, true)
}

type pendingUse struct {
	spec *typeSpec
	path []string // path to "use" field
}

type pendingListItems struct {
	listSpec  *typeSpec
	itemsPath []string // path to "items" field
}

type pendingUniqueBy struct {
	mapSpec  *typeSpec
	mapPath  []string
	elemIdxs []int
}

type pendingDefault struct {
	field *fieldSpec
	path  []string // path to "default" field
}

type pendingVariantSet struct {
	vs          *variantSet
	ownerFields map[string]*fieldSpec
	ownerPath   []string
}

type pendingNonDecreasing struct {
	owner    **fieldGroups
	path     []string
	names    []string
	elemIdxs []int
	fields   []*fieldSpec
}

type pendingKeyRef struct {
	owner    *typeSpec
	fromPath []string
	toPath   []string
	fromSegs []keyRefSeg
	fromOK   bool
	toSegs   []keyRefSeg
	toRaw    string
	toOK     bool
}

type compiler struct {
	file     *lkal.File
	name     string
	isV03    bool
	errs     []*lkal.Error
	defs     map[string]*typeSpec
	defOrder []string
	defUse   map[string][]string // def name -> path to its "use" field

	uses           []pendingUse
	listItems      []pendingListItems
	uniqueBys      []pendingUniqueBy
	variantSets    []pendingVariantSet
	nonDecreasings []pendingNonDecreasing
	keyRefs        []pendingKeyRef
	defaults       []pendingDefault
}

func compileFile(f *lkal.File, useMeta bool) (*Schema, error) {
	data := f.Data()

	// Check lkal-schema version immediately before meta-validation so unknown
	// versions do not trigger spurious keyword errors.
	isV03 := false
	if verVal, ok := findField(data, "lkal-schema"); ok {
		if verStr, isStr := verVal.(lkal.String); isStr {
			switch string(verStr) {
			case "0.2":
			case "0.3":
				isV03 = true
			default:
				loc, _ := f.Locate([]string{"lkal-schema"})
				return nil, toErrorList([]*lkal.Error{
					newError(f.Name(), loc.Value, "lkal-schema", "L607", `this implementation accepts "0.2" and "0.3"`),
				})
			}
		}
	}

	c := &compiler{
		file:   f,
		name:   f.Name(),
		isV03:  isV03,
		defs:   make(map[string]*typeSpec),
		defUse: make(map[string][]string),
	}

	if useMeta {
		c.runMetaValidation(f)
	}

	var id, version string
	if v, ok := findField(data, "id"); ok {
		if s, isStr := v.(lkal.String); isStr {
			id = string(s)
		}
	}
	if v, ok := findField(data, "version"); ok {
		if s, isStr := v.(lkal.String); isStr {
			version = string(s)
		}
	}

	if defVal, ok := findField(data, "def"); ok {
		if defRec, isRec := defVal.(lkal.Record); isRec {
			for _, df := range defRec.Fields {
				defPath := []string{"def", df.Key}
				if specRec, isSpecRec := df.Value.(lkal.Record); isSpecRec {
					ts := c.compileTypeSpec(specRec, defPath, false)
					c.defs[df.Key] = ts
					c.defOrder = append(c.defOrder, df.Key)
					if ts.hasUse {
						c.defUse[df.Key] = appendSeg(defPath, "use")
					}
				}
			}
		}
	}

	var rootSpec *typeSpec
	if rootVal, ok := findField(data, "root"); ok {
		if rootRec, isRec := rootVal.(lkal.Record); isRec {
			rootSpec = c.compileRootSpec(rootRec, []string{"root"})
		}
	}

	// Pass 2: resolve `use` references and detect alias cycles.
	c.resolveDefsAndUses()

	// Pass 3: post-resolution checks (list.items, map.unique-by, variants, field groups, key-refs, field.default).
	c.checkListItems()
	c.checkUniqueBys()
	c.checkVariants()
	c.checkNonDecreasings()
	c.checkKeyRefs()
	c.checkDefaults()
	c.checkDefaultCycles(rootSpec)

	if len(c.errs) > 0 {
		return nil, toErrorList(c.errs)
	}
	return &Schema{
		id:      id,
		version: version,
		root:    rootSpec,
		defs:    c.defs,
	}, nil
}

var v03Keywords = map[string]bool{
	"min-exclusive":  true,
	"max-exclusive":  true,
	"unit-scales":    true,
	"discriminator":  true,
	"variant":        true,
	"at-least-one":   true,
	"at-most-one":    true,
	"non-decreasing": true,
	"key-ref":        true,
}

func (c *compiler) runMetaValidation(f *lkal.File) {
	meta := metaSchema
	if c.isV03 {
		meta = metaSchema03
	}
	v := &validator{file: f, name: f.Name()}
	v.validateNode(meta.root, f.Data(), nil, -1)
	for _, mErr := range v.errs {
		code := "L601"
		hint := mErr.Hint
		if !c.isV03 && mErr.Code == "L503" {
			if kw, ok := v03KeywordAtPath(mErr.Path); ok {
				hint = kw + ` requires lkal-schema = "0.3"`
			}
		} else if mErr.Code == "L504" {
			if c.isV03 && mErr.Hint == "must have at least 2 items" {
				if kw, ok := fieldGroupKeywordForPath(mErr.Path); ok {
					code = "L606"
					hint = kw + " must list at least two fields"
					c.errs = append(c.errs, newError(mErr.File, mErr.Pos, mErr.Path, code, hint))
					continue
				}
			}
			switch lastPathSegment(mErr.Path) {
			case "max-segments":
				code = "L606"
				hint = "max-segments must be >= 1"
			case "one-of":
				code = "L606"
				hint = "one-of must not be empty"
			case "units":
				code = "L606"
				hint = "units must not be empty"
			case "unit-scales":
				if mErr.Hint == "must have at least 1 entry" {
					code = "L606"
					hint = "unit-scales must not be empty"
				}
			case "targets":
				code = "L606"
				hint = "targets must not be empty"
			case "unique-by":
				code = "L606"
				hint = "unique-by must not be empty"
			}
		}
		c.errs = append(c.errs, newError(mErr.File, mErr.Pos, mErr.Path, code, hint))
	}
}

func v03KeywordAtPath(path string) (string, bool) {
	segs, ok := parsePath(path)
	if !ok || len(segs) == 0 {
		return "", false
	}
	parent := walkSpecPath(metaSchema03.root, segs[:len(segs)-1], false)
	if parent == nil || parent.isUnion || parent.kind != kindRecord {
		return "", false
	}
	kw := segs[len(segs)-1]
	if parent.fields[kw] == nil {
		return "", false
	}
	return kw, true
}

func lastPathSegment(path string) string {
	segs, ok := parsePath(path)
	if !ok || len(segs) == 0 {
		return ""
	}
	return segs[len(segs)-1]
}

func fieldGroupKeywordForPath(path string) (string, bool) {
	segs, ok := parsePath(path)
	if !ok || len(segs) < 3 {
		return "", false
	}
	var i int
	switch segs[0] {
	case "root":
		i = 1
	case "def":
		if len(segs) < 4 {
			return "", false
		}
		i = 2
	default:
		return "", false
	}
	for i < len(segs) {
		switch segs[i] {
		case "field", "variant":
			i += 2
		case "items", "value":
			i++
		case "at-least-one", "at-most-one", "non-decreasing":
			if i+2 == len(segs) {
				return segs[i], true
			}
			return "", false
		default:
			return "", false
		}
	}
	return "", false
}

func (c *compiler) locate(path []string) lkal.Location {
	loc, _ := c.file.Locate(path)
	return loc
}

func (c *compiler) addErr(pos lkal.Pos, path []string, code, hint string) {
	c.errs = append(c.errs, newError(c.name, pos, formatPath(path), code, hint))
}

func (c *compiler) compileRootSpec(rec lkal.Record, path []string) *typeSpec {
	ts := &typeSpec{
		kind:     kindRecord,
		kinds:    []valueKind{kindRecord},
		kindMask: kindBit(kindRecord),
		fields:   make(map[string]*fieldSpec),
	}
	c.compileRecordConstraints(ts, rec, path)
	return ts
}

var useConflictKeys = map[string]bool{
	"type":         true,
	"types":        true,
	"min-length":   true,
	"max-length":   true,
	"pattern":      true,
	"one-of":       true,
	"min":          true,
	"max":          true,
	"values":       true,
	"units":        true,
	"targets":      true,
	"min-segments": true,
	"max-segments": true,
	"items":        true,
	"min-items":    true,
	"max-items":    true,
	"unique":       true,
	"field":        true,
	"open":         true,
	"reserved":     true,
	"value":        true,
	"key":          true,
	"min-entries":  true,
	"max-entries":  true,
	"unique-by":    true,
}

func (c *compiler) compileFieldSpec(name string, rec lkal.Record, path []string) *fieldSpec {
	fs := &fieldSpec{
		name: name,
	}
	if v, ok := findField(rec, "required"); ok {
		if b, isBool := v.(lkal.Bool); isBool {
			fs.required = bool(b)
		}
	}
	if defVal, ok := findField(rec, "default"); ok {
		fs.hasDefault = true
		fs.defVal = normalizeAndClone(defVal)
		if fs.required {
			defPath := appendSeg(path, "default")
			c.addErr(c.locate(defPath).Key, defPath, "L606", "cannot specify default on a required field")
		}
	}

	fs.spec = c.compileTypeSpec(rec, path, true)

	if fs.hasDefault {
		fs.defaultPath = appendSeg(path, "default")
		c.defaults = append(c.defaults, pendingDefault{
			field: fs,
			path:  fs.defaultPath,
		})
	}
	return fs
}

func (c *compiler) compileTypeSpec(rec lkal.Record, path []string, isField bool) *typeSpec {
	ts := &typeSpec{}
	if !isField {
		for _, f := range rec.Fields {
			switch f.Key {
			case "required", "default", "deprecated", "ext":
				kp := appendSeg(path, f.Key)
				c.addErr(c.locate(kp).Key, kp, "L601", f.Key+" is only allowed on a record field")
			}
		}
	}

	typeVal, hasType := findField(rec, "type")
	typesVal, hasTypes := findField(rec, "types")
	useVal, hasUse := findField(rec, "use")

	if !hasType && !hasTypes && !hasUse {
		loc := c.locate(path)
		pos := loc.Value
		if pos.Line == 0 {
			pos = loc.Key
		}
		c.addErr(pos, path, "L601", "specify one of type, types or use")
		ts.broken = true
		return ts
	}

	if hasUse {
		for _, f := range rec.Fields {
			if useConflictKeys[f.Key] || (c.isV03 && v03Keywords[f.Key]) {
				kp := appendSeg(path, f.Key)
				c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("cannot combine %s with use", formatKey(f.Key)))
			}
		}
		if ref, ok := useVal.(lkal.Ref); ok && len(ref) == 2 && ref[0] == "def" {
			ts.hasUse = true
			ts.useName = ref[1]
			c.uses = append(c.uses, pendingUse{
				spec: ts,
				path: appendSeg(path, "use"),
			})
		} else {
			ts.broken = true
		}
		return ts
	}

	if hasType && hasTypes {
		tp := appendSeg(path, "types")
		c.addErr(c.locate(tp).Key, tp, "L606", "cannot specify both type and types")
		ts.broken = true
		return ts
	}

	if hasType {
		e, ok := typeVal.(lkal.Enum)
		if !ok {
			ts.broken = true
			return ts
		}
		k, known := enumToKind[string(e)]
		if !known {
			ts.broken = true
			return ts
		}
		ts.kind = k
		ts.kinds = []valueKind{k}
		ts.kindMask = kindBit(k)
	} else {
		lst, ok := typesVal.(lkal.List)
		if !ok {
			ts.broken = true
			return ts
		}
		ts.isUnion = true
		seen := uint16(0)
		for _, el := range lst {
			e, isEnum := el.(lkal.Enum)
			if !isEnum {
				continue
			}
			k, known := enumToKind[string(e)]
			if !known || (kindBit(k)&scalarKindMask) == 0 {
				continue
			}
			if seen&kindBit(k) == 0 {
				seen |= kindBit(k)
				ts.kinds = append(ts.kinds, k)
			}
		}
		ts.kindMask = seen
		if len(ts.kinds) == 0 {
			ts.broken = true
			return ts
		}
	}

	c.compileConstraints(ts, rec, path)
	return ts
}

func (c *compiler) compileConstraints(ts *typeSpec, rec lkal.Record, path []string) {
	hasString := ts.kindMask&kindBit(kindString) != 0
	hasInt := ts.kindMask&kindBit(kindInt) != 0
	hasDecimal := ts.kindMask&kindBit(kindDecimal) != 0
	hasEnum := ts.kindMask&kindBit(kindEnum) != 0
	hasQuantity := ts.kindMask&kindBit(kindQuantity) != 0
	hasRef := ts.kindMask&kindBit(kindRef) != 0
	isList := !ts.isUnion && ts.kind == kindList
	isRecord := !ts.isUnion && ts.kind == kindRecord
	isMap := !ts.isUnion && ts.kind == kindMap

	hasValues := false
	hasItems := false
	hasMapValue := false
	hasUnits := false
	hasUnitScales := false
	var rawMin, rawMinExcl, rawMax, rawMaxExcl rawBound

	for _, f := range rec.Fields {
		kp := appendSeg(path, f.Key)
		switch f.Key {
		case "doc", "type", "types", "use", "required", "default", "deprecated", "ext":
			// Handled elsewhere or metadata.

		// .string constraints
		case "min-length":
			if !hasString {
				c.addErr(c.locate(kp).Key, kp, "L601", "min-length is only allowed for .string")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMinLen = true
				ts.minLen = int64(n)
			}
		case "max-length":
			if !hasString {
				c.addErr(c.locate(kp).Key, kp, "L601", "max-length is only allowed for .string")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMaxLen = true
				ts.maxLen = int64(n)
			}
		case "pattern":
			if !hasString {
				c.addErr(c.locate(kp).Key, kp, "L601", "pattern is only allowed for .string")
				continue
			}
			if s, ok := f.Value.(lkal.String); ok {
				ts.hasPat = true
				ts.patSrc = string(s)
				if re, ok := c.compilePattern(string(s), kp); ok {
					ts.patRe = re
				}
			}

		// .int / .decimal / .quantity bounds
		case "min":
			if c.isV03 {
				rawMin = rawBound{present: true, val: f.Value, path: kp}
				continue
			}
			if !hasInt && !hasDecimal {
				c.addErr(c.locate(kp).Key, kp, "L601", "min is only allowed for .int or .decimal")
				continue
			}
			switch v := f.Value.(type) {
			case lkal.Int:
				ts.hasMin = true
				ts.minVal = strconv.FormatInt(int64(v), 10)
			case lkal.Decimal:
				if !hasDecimal {
					c.addErr(c.locate(kp).Value, kp, "L601", "min for .int must be an int")
				} else {
					ts.hasMin = true
					ts.minVal = normalizeNumber(string(v))
				}
			}
		case "max":
			if c.isV03 {
				rawMax = rawBound{present: true, val: f.Value, path: kp}
				continue
			}
			if !hasInt && !hasDecimal {
				c.addErr(c.locate(kp).Key, kp, "L601", "max is only allowed for .int or .decimal")
				continue
			}
			switch v := f.Value.(type) {
			case lkal.Int:
				ts.hasMax = true
				ts.maxVal = strconv.FormatInt(int64(v), 10)
			case lkal.Decimal:
				if !hasDecimal {
					c.addErr(c.locate(kp).Value, kp, "L601", "max for .int must be an int")
				} else {
					ts.hasMax = true
					ts.maxVal = normalizeNumber(string(v))
				}
			}
		case "min-exclusive":
			if c.isV03 {
				rawMinExcl = rawBound{present: true, val: f.Value, path: kp}
			}
		case "max-exclusive":
			if c.isV03 {
				rawMaxExcl = rawBound{present: true, val: f.Value, path: kp}
			}

		// shared one-of (.string, .int, .decimal)
		case "one-of":
			if !hasString && !hasInt && !hasDecimal {
				c.addErr(c.locate(kp).Key, kp, "L601", "one-of is only allowed for .string, .int or .decimal")
				continue
			}
			lst, ok := f.Value.(lkal.List)
			if !ok || len(lst) == 0 {
				continue
			}
			switch lst[0].(type) {
			case lkal.String:
				if !hasString {
					c.addErr(c.locate(kp).Value, kp, "L601", "one-of elements must match "+ts.expectedTypeNames())
					continue
				}
				vals := make([]string, 0, len(lst))
				for _, el := range lst {
					if s, ok := el.(lkal.String); ok {
						vals = append(vals, string(s))
					}
				}
				ts.strOneOf = vals
			case lkal.Int:
				if !hasInt {
					c.addErr(c.locate(kp).Value, kp, "L601", "one-of elements must match "+ts.expectedTypeNames())
					continue
				}
				vals := make([]int64, 0, len(lst))
				for _, el := range lst {
					if n, ok := el.(lkal.Int); ok {
						vals = append(vals, int64(n))
					}
				}
				ts.intOneOf = vals
			case lkal.Decimal:
				if !hasDecimal {
					c.addErr(c.locate(kp).Value, kp, "L601", "one-of elements must match "+ts.expectedTypeNames())
					continue
				}
				vals := make([]string, 0, len(lst))
				for _, el := range lst {
					if d, ok := el.(lkal.Decimal); ok {
						vals = append(vals, normalizeNumber(string(d)))
					}
				}
				ts.decOneOf = vals
			}

		// .enum constraints
		case "values":
			hasValues = true
			if !hasEnum {
				c.addErr(c.locate(kp).Key, kp, "L601", "values is only allowed for .enum")
				continue
			}
			lst, ok := f.Value.(lkal.List)
			if !ok {
				c.addErr(c.locate(kp).Value, kp, "L601", "values must be a list of enums")
				continue
			}
			if len(lst) == 0 {
				c.addErr(c.locate(kp).Value, kp, "L606", "values must not be empty")
				continue
			}
			vals := make([]string, 0, len(lst))
			set := make(map[string]bool, len(lst))
			allValid := true
			var (
				valLoc    lkal.Location
				valLocSet bool
			)
			for i, el := range lst {
				e, isEnum := el.(lkal.Enum)
				if !isEnum {
					allValid = false
					if !valLocSet {
						valLoc = c.locate(kp)
						valLocSet = true
					}
					c.addErr(locElemPos(valLoc, i), kp, "L601", fmt.Sprintf("element %d: expected enum, got %s", i+1, actualTypeName(el)))
					continue
				}
				name := string(e)
				if !set[name] {
					set[name] = true
					vals = append(vals, name)
				}
			}
			if allValid {
				ts.enumValues = vals
				ts.enumSet = set
			}

		// .quantity constraints
		case "units":
			if !hasQuantity {
				c.addErr(c.locate(kp).Key, kp, "L601", "units is only allowed for .quantity")
				continue
			}
			hasUnits = true
			if lst, ok := f.Value.(lkal.List); ok && len(lst) > 0 {
				units := make([]string, 0, len(lst))
				set := make(map[string]bool, len(lst))
				for _, el := range lst {
					if s, ok := el.(lkal.String); ok {
						u := string(s)
						if !set[u] {
							set[u] = true
							units = append(units, u)
						}
					}
				}
				ts.units = units
				ts.unitSet = set
			}
		case "unit-scales":
			if !c.isV03 {
				continue
			}
			if !hasQuantity {
				c.addErr(c.locate(kp).Key, kp, "L601", "unit-scales is only allowed for .quantity")
				continue
			}
			hasUnitScales = true
			if recScales, ok := f.Value.(lkal.Record); ok && len(recScales.Fields) > 0 {
				units := make([]string, 0, len(recScales.Fields))
				set := make(map[string]bool, len(recScales.Fields))
				scales := make(map[string]*big.Rat, len(recScales.Fields))
				for _, sf := range recScales.Fields {
					var r *big.Rat
					switch sv := sf.Value.(type) {
					case lkal.Int:
						if sv > 0 {
							r = new(big.Rat).SetInt64(int64(sv))
						}
					case lkal.Decimal:
						if parsed, ok := new(big.Rat).SetString(string(sv)); ok && parsed.Sign() > 0 {
							r = parsed
						}
					}
					if r != nil {
						units = append(units, sf.Key)
						set[sf.Key] = true
						scales[sf.Key] = r
					}
				}
				if len(scales) > 0 {
					ts.units = units
					ts.unitSet = set
					ts.unitScales = scales
				}
			}

		// .ref constraints
		case "targets":
			if !hasRef {
				c.addErr(c.locate(kp).Key, kp, "L601", "targets is only allowed for .ref")
				continue
			}
			if lst, ok := f.Value.(lkal.List); ok && len(lst) > 0 {
				targets := make([]lkal.Ref, 0, len(lst))
				for _, el := range lst {
					if r, ok := el.(lkal.Ref); ok {
						targets = append(targets, slices.Clone(r))
					}
				}
				ts.targets = targets
			}
		case "min-segments":
			if !hasRef {
				c.addErr(c.locate(kp).Key, kp, "L601", "min-segments is only allowed for .ref")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMinSegs = true
				ts.minSegs = int64(n)
			}
		case "max-segments":
			if !hasRef {
				c.addErr(c.locate(kp).Key, kp, "L601", "max-segments is only allowed for .ref")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 1 {
				ts.hasMaxSegs = true
				ts.maxSegs = int64(n)
			}

		// .list constraints
		case "items":
			hasItems = true
			if !isList {
				c.addErr(c.locate(kp).Key, kp, "L601", "items is only allowed for .list")
				continue
			}
			if itemRec, ok := f.Value.(lkal.Record); ok {
				ts.items = c.compileTypeSpec(itemRec, kp, false)
				c.listItems = append(c.listItems, pendingListItems{
					listSpec:  ts,
					itemsPath: kp,
				})
			}
		case "min-items":
			if !isList {
				c.addErr(c.locate(kp).Key, kp, "L601", "min-items is only allowed for .list")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMinItems = true
				ts.minItems = int64(n)
			}
		case "max-items":
			if !isList {
				c.addErr(c.locate(kp).Key, kp, "L601", "max-items is only allowed for .list")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMaxItems = true
				ts.maxItems = int64(n)
			}
		case "unique":
			if !isList {
				c.addErr(c.locate(kp).Key, kp, "L601", "unique is only allowed for .list")
				continue
			}
			if b, ok := f.Value.(lkal.Bool); ok {
				ts.unique = bool(b)
			}

		// .record constraints
		case "field", "open", "reserved":
			if !isRecord {
				c.addErr(c.locate(kp).Key, kp, "L601", fmt.Sprintf("%s is only allowed for .record", f.Key))
			}
		case "discriminator", "variant", "at-least-one", "at-most-one", "non-decreasing", "key-ref":
			if !c.isV03 {
				continue
			}
			if !isRecord {
				c.addErr(c.locate(kp).Key, kp, "L601", fmt.Sprintf("%s is only allowed for .record", f.Key))
			}

		// .map constraints
		case "value":
			hasMapValue = true
			if !isMap {
				c.addErr(c.locate(kp).Key, kp, "L601", "value is only allowed for .map")
				continue
			}
			if valRec, ok := f.Value.(lkal.Record); ok {
				ts.mapValue = c.compileTypeSpec(valRec, kp, false)
			}
		case "key":
			if !isMap {
				c.addErr(c.locate(kp).Key, kp, "L601", "key is only allowed for .map")
				continue
			}
			if keyRec, ok := f.Value.(lkal.Record); ok {
				ts.mapKey = c.compileKeySpec(keyRec, kp)
			}
		case "min-entries":
			if !isMap {
				c.addErr(c.locate(kp).Key, kp, "L601", "min-entries is only allowed for .map")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMinEntries = true
				ts.minEntries = int64(n)
			}
		case "max-entries":
			if !isMap {
				c.addErr(c.locate(kp).Key, kp, "L601", "max-entries is only allowed for .map")
				continue
			}
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ts.hasMaxEntries = true
				ts.maxEntries = int64(n)
			}
		case "unique-by":
			if !isMap {
				c.addErr(c.locate(kp).Key, kp, "L601", "unique-by is only allowed for .map")
				continue
			}
			if lst, ok := f.Value.(lkal.List); ok && len(lst) > 0 {
				ub := make([]string, 0, len(lst))
				idxs := make([]int, 0, len(lst))
				seen := make(map[string]bool, len(lst))
				for i, el := range lst {
					if s, ok := el.(lkal.String); ok {
						name := string(s)
						if !seen[name] {
							seen[name] = true
							ub = append(ub, name)
							idxs = append(idxs, i)
						}
					}
				}
				ts.uniqueBy = ub
				c.uniqueBys = append(c.uniqueBys, pendingUniqueBy{
					mapSpec:  ts,
					mapPath:  path,
					elemIdxs: idxs,
				})
			}
		}
	}

	if c.isV03 {
		if hasUnits && hasUnitScales {
			kp := appendSeg(path, "unit-scales")
			c.addErr(c.locate(kp).Key, kp, "L606", "specify only one of units and unit-scales")
		}
		if rawMin.present && rawMinExcl.present {
			if !hasInt && !hasDecimal && !hasQuantity {
				c.addErr(c.locate(rawMin.path).Key, rawMin.path, "L601", "min is only allowed for .int, .decimal or .quantity")
				c.addErr(c.locate(rawMinExcl.path).Key, rawMinExcl.path, "L601", "min-exclusive is only allowed for .int, .decimal or .quantity")
			} else {
				c.addErr(c.locate(rawMinExcl.path).Key, rawMinExcl.path, "L606", "specify only one of min and min-exclusive")
			}
		} else if rawMin.present {
			c.compileV03Bound(ts, "min", false, false, rawMin.val, rawMin.path, hasInt, hasDecimal, hasQuantity, hasUnitScales)
		} else if rawMinExcl.present {
			c.compileV03Bound(ts, "min-exclusive", false, true, rawMinExcl.val, rawMinExcl.path, hasInt, hasDecimal, hasQuantity, hasUnitScales)
		}
		if rawMax.present && rawMaxExcl.present {
			if !hasInt && !hasDecimal && !hasQuantity {
				c.addErr(c.locate(rawMax.path).Key, rawMax.path, "L601", "max is only allowed for .int, .decimal or .quantity")
				c.addErr(c.locate(rawMaxExcl.path).Key, rawMaxExcl.path, "L601", "max-exclusive is only allowed for .int, .decimal or .quantity")
			} else {
				c.addErr(c.locate(rawMaxExcl.path).Key, rawMaxExcl.path, "L606", "specify only one of max and max-exclusive")
			}
		} else if rawMax.present {
			c.compileV03Bound(ts, "max", true, false, rawMax.val, rawMax.path, hasInt, hasDecimal, hasQuantity, hasUnitScales)
		} else if rawMaxExcl.present {
			c.compileV03Bound(ts, "max-exclusive", true, true, rawMaxExcl.val, rawMaxExcl.path, hasInt, hasDecimal, hasQuantity, hasUnitScales)
		}
	}

	if isRecord {
		ts.fields = make(map[string]*fieldSpec)
		c.compileRecordConstraints(ts, rec, path)
	}

	// Required constraint checks.
	if hasEnum && !hasValues {
		loc := c.locate(path)
		pos := loc.Value
		if pos.Line == 0 {
			pos = loc.Key
		}
		c.addErr(pos, path, "L601", "add values for .enum")
	}
	if isList && !hasItems {
		loc := c.locate(path)
		pos := loc.Value
		if pos.Line == 0 {
			pos = loc.Key
		}
		c.addErr(pos, path, "L601", "add items for .list")
	}
	if isMap && !hasMapValue {
		loc := c.locate(path)
		pos := loc.Value
		if pos.Line == 0 {
			pos = loc.Key
		}
		c.addErr(pos, path, "L601", "add value for .map")
	}

	// Range conflict checks (L606).
	if ts.hasMinLen && ts.hasMaxLen && ts.minLen > ts.maxLen {
		kp := appendSeg(path, "min-length")
		c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("min-length (%d) must be <= max-length (%d)", ts.minLen, ts.maxLen))
	}
	if ts.hasMin && ts.hasMax {
		cmp := compareBase10(ts.minVal, ts.maxVal)
		exclusive := ts.minExclusive || ts.maxExclusive
		if cmp > 0 || (exclusive && cmp == 0) {
			loKey, hiKey, op := boundConflictLabels(ts.minExclusive, ts.maxExclusive)
			kp := appendSeg(path, loKey)
			c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("%s (%s) must be %s %s (%s)", loKey, ts.minVal, op, hiKey, ts.maxVal))
		}
	}
	if ts.hasQtyMin && ts.hasQtyMax {
		cmp := ts.qtyMin.scaled.Cmp(ts.qtyMax.scaled)
		exclusive := ts.qtyMin.exclusive || ts.qtyMax.exclusive
		if cmp > 0 || (exclusive && cmp == 0) {
			loKey, hiKey, op := boundConflictLabels(ts.qtyMin.exclusive, ts.qtyMax.exclusive)
			kp := appendSeg(path, loKey)
			c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("%s (%s) must be %s %s (%s)", loKey, ts.qtyMin.raw, op, hiKey, ts.qtyMax.raw))
		}
	}
	if ts.hasMinSegs && ts.hasMaxSegs && ts.minSegs > ts.maxSegs {
		kp := appendSeg(path, "min-segments")
		c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("min-segments (%d) must be <= max-segments (%d)", ts.minSegs, ts.maxSegs))
	}
	if ts.hasMinItems && ts.hasMaxItems && ts.minItems > ts.maxItems {
		kp := appendSeg(path, "min-items")
		c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("min-items (%d) must be <= max-items (%d)", ts.minItems, ts.maxItems))
	}
	if ts.hasMinEntries && ts.hasMaxEntries && ts.minEntries > ts.maxEntries {
		kp := appendSeg(path, "min-entries")
		c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("min-entries (%d) must be <= max-entries (%d)", ts.minEntries, ts.maxEntries))
	}

	// Check one-of elements against sibling constraints on the same spec (L606).
	if len(ts.strOneOf) > 0 {
		c.checkStringOneOfConflicts(ts.strOneOf, ts.hasMinLen, ts.minLen, ts.hasMaxLen, ts.maxLen, ts.hasPat, ts.patSrc, ts.patRe, appendSeg(path, "one-of"))
	}
	if len(ts.intOneOf) > 0 && (ts.hasMin || ts.hasMax) {
		oneOfPath := appendSeg(path, "one-of")
		var (
			loc    lkal.Location
			locSet bool
		)
		getElemPos := func(i int) lkal.Pos {
			if !locSet {
				loc = c.locate(oneOfPath)
				locSet = true
			}
			return locElemPos(loc, i)
		}
		for i, n := range ts.intOneOf {
			numStr := strconv.FormatInt(n, 10)
			if ts.hasMin {
				cmp := compareBase10(numStr, ts.minVal)
				if ts.minExclusive {
					if cmp <= 0 {
						c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates min-exclusive (%s)", numStr, ts.minVal))
					}
				} else if cmp < 0 {
					c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates min (%s)", numStr, ts.minVal))
				}
			}
			if ts.hasMax {
				cmp := compareBase10(numStr, ts.maxVal)
				if ts.maxExclusive {
					if cmp >= 0 {
						c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates max-exclusive (%s)", numStr, ts.maxVal))
					}
				} else if cmp > 0 {
					c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates max (%s)", numStr, ts.maxVal))
				}
			}
		}
	}
	c.checkUnionOneOfCoverage(ts, path)

	if len(ts.decOneOf) > 0 && (ts.hasMin || ts.hasMax) {
		oneOfPath := appendSeg(path, "one-of")
		var (
			loc    lkal.Location
			locSet bool
		)
		getElemPos := func(i int) lkal.Pos {
			if !locSet {
				loc = c.locate(oneOfPath)
				locSet = true
			}
			return locElemPos(loc, i)
		}
		for i, d := range ts.decOneOf {
			if ts.hasMin {
				cmp := compareBase10(d, ts.minVal)
				if ts.minExclusive {
					if cmp <= 0 {
						c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates min-exclusive (%s)", d, ts.minVal))
					}
				} else if cmp < 0 {
					c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates min (%s)", d, ts.minVal))
				}
			}
			if ts.hasMax {
				cmp := compareBase10(d, ts.maxVal)
				if ts.maxExclusive {
					if cmp >= 0 {
						c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates max-exclusive (%s)", d, ts.maxVal))
					}
				} else if cmp > 0 {
					c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates max (%s)", d, ts.maxVal))
				}
			}
		}
	}
}

type rawBound struct {
	present bool
	val     lkal.Value
	path    []string
}

func boundConflictLabels(minExcl, maxExcl bool) (loKey, hiKey, op string) {
	loKey = "min"
	if minExcl {
		loKey = "min-exclusive"
	}
	hiKey = "max"
	if maxExcl {
		hiKey = "max-exclusive"
	}
	op = "<="
	if minExcl || maxExcl {
		op = "<"
	}
	return loKey, hiKey, op
}

func (c *compiler) compileV03Bound(ts *typeSpec, kw string, isMax, exclusive bool, val lkal.Value, kp []string, hasInt, hasDecimal, hasQuantity, hasUnitScales bool) {
	if !hasInt && !hasDecimal && !hasQuantity {
		c.addErr(c.locate(kp).Key, kp, "L601", kw+" is only allowed for .int, .decimal or .quantity")
		return
	}
	switch v := val.(type) {
	case lkal.Int:
		if !hasInt && !hasDecimal {
			c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .quantity must be a quantity")
			return
		}
		numStr := strconv.FormatInt(int64(v), 10)
		if isMax {
			ts.hasMax = true
			ts.maxVal = numStr
			ts.maxExclusive = exclusive
		} else {
			ts.hasMin = true
			ts.minVal = numStr
			ts.minExclusive = exclusive
		}
	case lkal.Decimal:
		if !hasInt && !hasDecimal {
			c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .quantity must be a quantity")
			return
		}
		if !hasDecimal {
			c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .int must be an int")
			return
		}
		numStr := normalizeNumber(string(v))
		if isMax {
			ts.hasMax = true
			ts.maxVal = numStr
			ts.maxExclusive = exclusive
		} else {
			ts.hasMin = true
			ts.minVal = numStr
			ts.minExclusive = exclusive
		}
	case lkal.Quantity:
		if !hasQuantity {
			if hasInt && !hasDecimal {
				c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .int must be an int")
			} else if !hasInt && hasDecimal {
				c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .decimal must be an int or decimal")
			} else {
				c.addErr(c.locate(kp).Value, kp, "L601", kw+" for .int or .decimal must be an int or decimal")
			}
			return
		}
		if !hasUnitScales {
			c.addErr(c.locate(kp).Key, kp, "L606", kw+" on a quantity requires unit-scales")
			return
		}
		if len(ts.unitScales) == 0 {
			return
		}
		scale, ok := ts.unitScales[v.Unit]
		if !ok {
			c.addErr(c.locate(kp).Value, kp, "L606", fmt.Sprintf("unit %s is not in unit-scales", v.Unit))
			return
		}
		normNum := normalizeNumber(v.Number)
		numRat, ok := new(big.Rat).SetString(normNum)
		if !ok {
			return
		}
		b := qtyBound{
			raw:       normNum + v.Unit,
			scaled:    new(big.Rat).Mul(numRat, scale),
			exclusive: exclusive,
		}
		if isMax {
			ts.hasQtyMax = true
			ts.qtyMax = b
		} else {
			ts.hasQtyMin = true
			ts.qtyMin = b
		}
	}
}

func (c *compiler) checkStringOneOfConflicts(vals []string, hasMinLen bool, minLen int64, hasMaxLen bool, maxLen int64, hasPat bool, patSrc string, patRe *regexp.Regexp, oneOfPath []string) {
	if !hasMinLen && !hasMaxLen && (!hasPat || patRe == nil) {
		return
	}
	var (
		loc    lkal.Location
		locSet bool
	)
	getElemPos := func(i int) lkal.Pos {
		if !locSet {
			loc = c.locate(oneOfPath)
			locSet = true
		}
		return locElemPos(loc, i)
	}
	for i, s := range vals {
		runeLen := int64(utf8.RuneCountInString(s))
		if hasMinLen && runeLen < minLen {
			c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates min-length (%d)", quoteString(s), minLen))
		}
		if hasMaxLen && runeLen > maxLen {
			c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s violates max-length (%d)", quoteString(s), maxLen))
		}
		if hasPat && patRe != nil && !patRe.MatchString(s) {
			c.addErr(getElemPos(i), oneOfPath, "L606", fmt.Sprintf("one-of value %s does not match pattern %s", quoteString(s), patSrc))
		}
	}
}

func locElemPos(loc lkal.Location, idx int) lkal.Pos {
	if idx >= 0 && idx < len(loc.Elems) {
		return loc.Elems[idx]
	}
	return loc.Value
}

func (c *compiler) compileRecordConstraints(ts *typeSpec, rec lkal.Record, path []string) {
	if openVal, ok := findField(rec, "open"); ok {
		if b, isBool := openVal.(lkal.Bool); isBool {
			ts.open = bool(b)
		}
	}
	if fieldVal, ok := findField(rec, "field"); ok {
		if fieldRec, isRec := fieldVal.(lkal.Record); isRec {
			fieldMapPath := appendSeg(path, "field")
			for _, f := range fieldRec.Fields {
				fp := appendSeg(fieldMapPath, f.Key)
				if specRec, isSpecRec := f.Value.(lkal.Record); isSpecRec {
					fs := c.compileFieldSpec(f.Key, specRec, fp)
					ts.fields[f.Key] = fs
					ts.fieldOrder = append(ts.fieldOrder, f.Key)
				}
			}
		}
	}
	if resVal, ok := findField(rec, "reserved"); ok {
		if lst, isList := resVal.(lkal.List); isList && len(lst) > 0 {
			ts.reserved = make(map[string]bool, len(lst))
			resPath := appendSeg(path, "reserved")
			var (
				resLoc    lkal.Location
				resLocSet bool
			)
			for i, el := range lst {
				s, isStr := el.(lkal.String)
				if !isStr {
					continue
				}
				name := string(s)
				ts.reserved[name] = true
				if _, declared := ts.fields[name]; declared {
					if !resLocSet {
						resLoc = c.locate(resPath)
						resLocSet = true
					}
					c.addErr(locElemPos(resLoc, i), resPath, "L606", fmt.Sprintf("field %s cannot be both declared and reserved", quoteString(name)))
				}
			}
		}
	}
	if c.isV03 {
		_, hasDisc := findField(rec, "discriminator")
		_, hasVar := findField(rec, "variant")
		if hasDisc || hasVar {
			ts.variants = c.compileVariantSet(rec, path, ts.fields, ts.fields, ts.reserved)
		}
		c.compileFieldGroups(&ts.groups, rec, path, ts.fields)
		c.compileKeyRefs(ts, rec, path)
	}
}

func (c *compiler) compileVariantSet(rec lkal.Record, ownerPath []string, ownerFields, enclosingFields map[string]*fieldSpec, reserved map[string]bool) *variantSet {
	discVal, hasDisc := findField(rec, "discriminator")
	varVal, hasVar := findField(rec, "variant")
	if !hasDisc && !hasVar {
		return nil
	}
	if hasDisc && !hasVar {
		dp := appendSeg(ownerPath, "discriminator")
		c.addErr(c.locate(dp).Key, dp, "L606", "discriminator and variant must be specified together")
		return nil
	}
	if !hasDisc && hasVar {
		vp := appendSeg(ownerPath, "variant")
		c.addErr(c.locate(vp).Key, vp, "L606", "discriminator and variant must be specified together")
		if varRec, ok := varVal.(lkal.Record); ok {
			for _, vf := range varRec.Fields {
				if vRec, isRec := vf.Value.(lkal.Record); isRec {
					c.compileVariantSpec(vRec, appendSeg(vp, vf.Key), enclosingFields, reserved)
				}
			}
		}
		return nil
	}

	discStr, discOK := discVal.(lkal.String)
	varRec, varOK := varVal.(lkal.Record)

	vs := &variantSet{
		variants:      make(map[string]*variantSpec),
		allFieldNames: make(map[string]bool),
	}
	if discOK {
		vs.discField = string(discStr)
	} else {
		vs.broken = true
	}

	if varOK {
		varMapPath := appendSeg(ownerPath, "variant")
		for _, vf := range varRec.Fields {
			vp := appendSeg(varMapPath, vf.Key)
			vRec, isRec := vf.Value.(lkal.Record)
			if !isRec {
				continue
			}
			vspec := c.compileVariantSpec(vRec, vp, enclosingFields, reserved)
			vs.order = append(vs.order, vf.Key)
			vs.variants[vf.Key] = vspec
			for _, fname := range vspec.fieldOrder {
				vs.allFieldNames[fname] = true
			}
			if vspec.variants != nil {
				for fname := range vspec.variants.allFieldNames {
					vs.allFieldNames[fname] = true
				}
			}
		}
	} else {
		vs.broken = true
	}

	if discOK && varOK {
		c.variantSets = append(c.variantSets, pendingVariantSet{
			vs:          vs,
			ownerFields: ownerFields,
			ownerPath:   ownerPath,
		})
	}
	return vs
}

func (c *compiler) compileVariantSpec(rec lkal.Record, path []string, enclosingFields map[string]*fieldSpec, reserved map[string]bool) *variantSpec {
	vspec := &variantSpec{
		fields: make(map[string]*fieldSpec),
	}
	if fieldVal, ok := findField(rec, "field"); ok {
		if fieldRec, isRec := fieldVal.(lkal.Record); isRec {
			fieldMapPath := appendSeg(path, "field")
			for _, f := range fieldRec.Fields {
				fp := appendSeg(fieldMapPath, f.Key)
				if _, shadowed := enclosingFields[f.Key]; shadowed {
					c.addErr(c.locate(fp).Key, fp, "L606", fmt.Sprintf("field %s is already declared outside this variant", quoteString(f.Key)))
				} else if reserved[f.Key] {
					c.addErr(c.locate(fp).Key, fp, "L606", fmt.Sprintf("field %s cannot be both declared and reserved", quoteString(f.Key)))
				}
				if specRec, isSpecRec := f.Value.(lkal.Record); isSpecRec {
					fs := c.compileFieldSpec(f.Key, specRec, fp)
					vspec.fields[f.Key] = fs
					vspec.fieldOrder = append(vspec.fieldOrder, f.Key)
				}
			}
		}
	}
	_, hasDisc := findField(rec, "discriminator")
	_, hasVar := findField(rec, "variant")
	hasGroups := hasFieldGroupKeyword(rec)
	if hasDisc || hasVar || hasGroups {
		visible := make(map[string]*fieldSpec, len(enclosingFields)+len(vspec.fields))
		for k, fs := range enclosingFields {
			visible[k] = fs
		}
		for k, fs := range vspec.fields {
			visible[k] = fs
		}
		if hasDisc || hasVar {
			vspec.variants = c.compileVariantSet(rec, path, vspec.fields, visible, reserved)
		}
		if hasGroups {
			c.compileFieldGroups(&vspec.groups, rec, path, visible)
		}
	}
	return vspec
}

func hasFieldGroupKeyword(rec lkal.Record) bool {
	for _, f := range rec.Fields {
		switch f.Key {
		case "at-least-one", "at-most-one", "non-decreasing":
			return true
		}
	}
	return false
}

func (c *compiler) compileFieldGroups(dst **fieldGroups, rec lkal.Record, ownerPath []string, visible map[string]*fieldSpec) {
	for _, f := range rec.Fields {
		switch f.Key {
		case "at-least-one", "at-most-one", "non-decreasing":
		default:
			continue
		}
		groupRec, ok := f.Value.(lkal.Record)
		if !ok {
			continue
		}
		kw := f.Key
		kwPath := appendSeg(ownerPath, kw)
		for _, gf := range groupRec.Fields {
			lst, ok := gf.Value.(lkal.List)
			if !ok {
				continue
			}
			groupPath := appendSeg(kwPath, gf.Key)
			var (
				loc    lkal.Location
				locSet bool
			)
			getElemPos := func(i int) lkal.Pos {
				if !locSet {
					loc = c.locate(groupPath)
					locSet = true
				}
				return locElemPos(loc, i)
			}

			valid := len(lst) >= 2
			seen := make(map[string]bool, len(lst))
			names := make([]string, 0, len(lst))
			elemIdxs := make([]int, 0, len(lst))
			fspecs := make([]*fieldSpec, 0, len(lst))

			for i, el := range lst {
				s, isStr := el.(lkal.String)
				if !isStr {
					valid = false
					continue
				}
				name := string(s)
				if seen[name] {
					valid = false
					continue
				}
				seen[name] = true
				fs, exists := visible[name]
				if !exists {
					valid = false
					c.addErr(getElemPos(i), groupPath, "L606", fmt.Sprintf("%s is not a field of this record", quoteString(name)))
					continue
				}
				if kw == "at-least-one" || kw == "at-most-one" {
					if fs.required {
						valid = false
						c.addErr(getElemPos(i), groupPath, "L606", fmt.Sprintf("field %s is required and cannot be in %s", quoteString(name), kw))
					}
					if fs.hasDefault {
						valid = false
						c.addErr(getElemPos(i), groupPath, "L606", fmt.Sprintf("field %s has a default and cannot be in %s", quoteString(name), kw))
					}
				}
				names = append(names, name)
				elemIdxs = append(elemIdxs, i)
				fspecs = append(fspecs, fs)
			}

			if !valid || len(names) < 2 {
				continue
			}
			switch kw {
			case "at-least-one":
				if *dst == nil {
					*dst = &fieldGroups{}
				}
				(*dst).atLeastOne = append((*dst).atLeastOne, names)
			case "at-most-one":
				if *dst == nil {
					*dst = &fieldGroups{}
				}
				(*dst).atMostOne = append((*dst).atMostOne, names)
			case "non-decreasing":
				c.nonDecreasings = append(c.nonDecreasings, pendingNonDecreasing{
					owner:    dst,
					path:     groupPath,
					names:    names,
					elemIdxs: elemIdxs,
					fields:   fspecs,
				})
			}
		}
	}
}

func (c *compiler) compileKeySpec(rec lkal.Record, path []string) *keySpec {
	ks := &keySpec{}
	for _, f := range rec.Fields {
		kp := appendSeg(path, f.Key)
		switch f.Key {
		case "min-length":
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ks.hasMinLen = true
				ks.minLen = int64(n)
			}
		case "max-length":
			if n, ok := f.Value.(lkal.Int); ok && n >= 0 {
				ks.hasMaxLen = true
				ks.maxLen = int64(n)
			}
		case "pattern":
			if s, ok := f.Value.(lkal.String); ok {
				ks.hasPat = true
				ks.patSrc = string(s)
				if re, ok := c.compilePattern(string(s), kp); ok {
					ks.patRe = re
				}
			}
		case "one-of":
			if lst, ok := f.Value.(lkal.List); ok && len(lst) > 0 {
				vals := make([]string, 0, len(lst))
				for _, el := range lst {
					if s, ok := el.(lkal.String); ok {
						vals = append(vals, string(s))
					}
				}
				ks.oneOf = vals
			}
		}
	}
	if ks.hasMinLen && ks.hasMaxLen && ks.minLen > ks.maxLen {
		kp := appendSeg(path, "min-length")
		c.addErr(c.locate(kp).Key, kp, "L606", fmt.Sprintf("min-length (%d) must be <= max-length (%d)", ks.minLen, ks.maxLen))
	}
	if len(ks.oneOf) > 0 {
		c.checkStringOneOfConflicts(ks.oneOf, ks.hasMinLen, ks.minLen, ks.hasMaxLen, ks.maxLen, ks.hasPat, ks.patSrc, ks.patRe, appendSeg(path, "one-of"))
	}
	return ks
}

func (c *compiler) compileKeyRefs(ts *typeSpec, rec lkal.Record, ownerPath []string) {
	krVal, ok := findField(rec, "key-ref")
	if !ok {
		return
	}
	krRec, isRec := krVal.(lkal.Record)
	if !isRec {
		return
	}
	krMapPath := appendSeg(ownerPath, "key-ref")
	for _, kf := range krRec.Fields {
		entryRec, isRec := kf.Value.(lkal.Record)
		if !isRec {
			continue
		}
		entryPath := appendSeg(krMapPath, kf.Key)
		fromPath := appendSeg(entryPath, "from")
		toPath := appendSeg(entryPath, "to")

		var fromSegs []keyRefSeg
		fromOK := false
		if fromVal, ok := findField(entryRec, "from"); ok {
			if s, isStr := fromVal.(lkal.String); isStr {
				if segs, valid := parseKeyRefPath(string(s)); valid {
					fromSegs = segs
					fromOK = true
				} else {
					c.addErr(c.locate(fromPath).Value, fromPath, "L601", "from is not a valid path")
				}
			}
		}

		var toSegs []keyRefSeg
		var toRaw string
		toOK := false
		if toVal, ok := findField(entryRec, "to"); ok {
			if s, isStr := toVal.(lkal.String); isStr {
				toRaw = string(s)
				if segs, valid := parseKeyRefPath(toRaw); valid {
					hasWildcard := false
					for _, seg := range segs {
						if seg.wildcard {
							hasWildcard = true
							break
						}
					}
					if hasWildcard {
						c.addErr(c.locate(toPath).Value, toPath, "L606", "to must not contain *")
					} else {
						toSegs = segs
						toOK = true
					}
				} else {
					c.addErr(c.locate(toPath).Value, toPath, "L601", "to is not a valid path")
				}
			}
		}

		if fromOK || toOK {
			c.keyRefs = append(c.keyRefs, pendingKeyRef{
				owner:    ts,
				fromPath: fromPath,
				toPath:   toPath,
				fromSegs: fromSegs,
				fromOK:   fromOK,
				toSegs:   toSegs,
				toRaw:    toRaw,
				toOK:     toOK,
			})
		}
	}
}

func (c *compiler) compilePattern(pat string, path []string) (*regexp.Regexp, bool) {
	if _, err := regexp.Compile(pat); err != nil {
		c.addErr(c.locate(path).Value, path, "L604", err.Error())
		return nil, false
	}
	re, err := regexp.Compile(`\A(?:` + pat + `)\z`)
	if err != nil {
		c.addErr(c.locate(path).Value, path, "L604", err.Error())
		return nil, false
	}
	return re, true
}

func (c *compiler) resolveDefsAndUses() {
	// First check all `use` targets for existence (L602).
	for _, u := range c.uses {
		if _, ok := c.defs[u.spec.useName]; !ok {
			c.addErr(c.locate(u.path).Value, u.path, "L602", fmt.Sprintf("define def %s", quoteString(u.spec.useName)))
			u.spec.broken = true
		}
	}

	// Three-color walk over def aliases to detect cycles (L603) and resolve chains.
	const (
		stateUnvisited = 0
		stateVisiting  = 1
		stateDone      = 2
	)
	state := make(map[string]int, len(c.defs))
	for _, startName := range c.defOrder {
		if state[startName] != stateUnvisited {
			continue
		}
		var chain []string
		chainIndex := make(map[string]int)
		curName := startName
		for {
			ts := c.defs[curName]
			if ts == nil {
				for _, n := range chain {
					c.defs[n].broken = true
					state[n] = stateDone
				}
				break
			}
			if state[curName] == stateDone {
				target := ts.deref()
				for _, n := range chain {
					if ts.broken || target == nil {
						c.defs[n].broken = true
					} else {
						c.defs[n].resolved = target
					}
					state[n] = stateDone
				}
				break
			}
			if idx, inChain := chainIndex[curName]; inChain {
				cycle := append(slices.Clone(chain[idx:]), curName)
				cycleFirst := cycle[0]
				usePath := c.defUse[cycleFirst]
				c.addErr(c.locate(usePath).Value, usePath, "L603", "cycle: "+joinCycle(cycle))
				for _, n := range chain {
					c.defs[n].broken = true
					state[n] = stateDone
				}
				break
			}

			state[curName] = stateVisiting
			chainIndex[curName] = len(chain)
			chain = append(chain, curName)

			if !ts.hasUse {
				// Reached a concrete def (not a `use` alias).
				for _, n := range chain[:len(chain)-1] {
					if ts.broken {
						c.defs[n].broken = true
					} else {
						c.defs[n].resolved = ts
					}
					state[n] = stateDone
				}
				state[curName] = stateDone
				break
			}
			if ts.broken {
				for _, n := range chain {
					c.defs[n].broken = true
					state[n] = stateDone
				}
				break
			}
			curName = ts.useName
		}
	}

	// Resolve all non-def `use` nodes (field, items, map value).
	for _, u := range c.uses {
		if u.spec.broken || u.spec.resolved != nil {
			continue
		}
		target, ok := c.defs[u.spec.useName]
		if !ok || target.broken {
			u.spec.broken = true
			continue
		}
		u.spec.resolved = target.deref()
	}
}

func joinCycle(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += " -> "
		}
		out += formatKey(n)
	}
	return out
}

func (c *compiler) checkListItems() {
	for _, p := range c.listItems {
		if p.listSpec.items == nil || p.listSpec.items.broken {
			continue
		}
		resolved := p.listSpec.items.deref()
		if resolved == nil || resolved.broken || resolved.kindMask == 0 {
			continue
		}
		if (resolved.kindMask &^ scalarKindMask) != 0 {
			errPath := p.itemsPath
			pos := c.locate(p.itemsPath).Value
			if p.listSpec.items.hasUse {
				up := appendSeg(p.itemsPath, "use")
				if loc := c.locate(up); loc.Value.Line > 0 {
					pos = loc.Value
				}
			} else {
				tp := appendSeg(p.itemsPath, "type")
				if loc := c.locate(tp); loc.Value.Line > 0 {
					pos = loc.Value
				}
			}
			c.addErr(pos, errPath, "L601", "list items must be a scalar type")
		}
	}
}

func (c *compiler) checkUniqueBys() {
	for _, p := range c.uniqueBys {
		if p.mapSpec.mapValue == nil || p.mapSpec.mapValue.broken {
			continue
		}
		valSpec := p.mapSpec.mapValue.deref()
		if valSpec == nil || valSpec.broken || valSpec.kindMask == 0 {
			continue
		}
		ubPath := appendSeg(p.mapPath, "unique-by")
		if valSpec.isUnion || valSpec.kind != kindRecord {
			c.addErr(c.locate(ubPath).Key, ubPath, "L606", "unique-by requires map value to be .record")
			continue
		}
		var (
			ubLoc    lkal.Location
			ubLocSet bool
		)
		getElemPos := func(i int) lkal.Pos {
			if !ubLocSet {
				ubLoc = c.locate(ubPath)
				ubLocSet = true
			}
			return locElemPos(ubLoc, i)
		}
		for i, fieldName := range p.mapSpec.uniqueBy {
			elemIdx := i
			if i < len(p.elemIdxs) {
				elemIdx = p.elemIdxs[i]
			}
			if !valSpec.open {
				if _, exists := valSpec.fields[fieldName]; !exists {
					c.addErr(getElemPos(elemIdx), ubPath, "L606", fmt.Sprintf("unique-by field %s is not declared in record", quoteString(fieldName)))
				}
			} else if valSpec.reserved[fieldName] {
				c.addErr(getElemPos(elemIdx), ubPath, "L606", fmt.Sprintf("unique-by field %s is reserved", quoteString(fieldName)))
			} else if valSpec.variants != nil && valSpec.variants.allFieldNames[fieldName] {
				c.addErr(getElemPos(elemIdx), ubPath, "L606", fmt.Sprintf("unique-by field %s is not declared in record", quoteString(fieldName)))
			}
		}
	}
}

func (c *compiler) checkVariants() {
	for _, p := range c.variantSets {
		discPath := appendSeg(p.ownerPath, "discriminator")
		discFS, exists := p.ownerFields[p.vs.discField]
		if !exists {
			p.vs.broken = true
			c.addErr(c.locate(discPath).Value, discPath, "L606", fmt.Sprintf("discriminator %s is not a field of this record", quoteString(p.vs.discField)))
			continue
		}
		if discFS.spec == nil || discFS.spec.broken {
			p.vs.broken = true
			continue
		}
		discSpec := discFS.spec.deref()
		if discSpec == nil || discSpec.broken || discSpec.kindMask == 0 {
			p.vs.broken = true
			continue
		}
		if discSpec.isUnion || discSpec.kind != kindEnum {
			p.vs.broken = true
			c.addErr(c.locate(discPath).Value, discPath, "L606", fmt.Sprintf("discriminator field %s must be an .enum", quoteString(p.vs.discField)))
			continue
		}
		if !discFS.required {
			c.addErr(c.locate(discPath).Value, discPath, "L606", fmt.Sprintf("discriminator field %s must be required", quoteString(p.vs.discField)))
		}
		if len(discSpec.enumValues) == 0 {
			p.vs.broken = true
			continue
		}
		varPath := appendSeg(p.ownerPath, "variant")
		varPos := c.locate(varPath).Key
		for _, val := range discSpec.enumValues {
			if _, ok := p.vs.variants[val]; !ok {
				p.vs.broken = true
				c.addErr(varPos, varPath, "L606", fmt.Sprintf("add variant %s {}", quoteString(val)))
			}
		}
		for _, label := range p.vs.order {
			if !discSpec.enumSet[label] {
				lp := appendSeg(varPath, label)
				c.addErr(c.locate(lp).Key, lp, "L606", fmt.Sprintf("variant %s is not a value of %s", quoteString(label), formatKey(p.vs.discField)))
			}
		}
	}
}

func (c *compiler) checkNonDecreasings() {
	for _, p := range c.nonDecreasings {
		var (
			loc    lkal.Location
			locSet bool
		)
		getElemPos := func(i int) lkal.Pos {
			if !locSet {
				loc = c.locate(p.path)
				locSet = true
			}
			return locElemPos(loc, i)
		}

		kinds := make([]valueKind, len(p.fields))
		specs := make([]*typeSpec, len(p.fields))
		allEligible := true
		anyBroken := false

		for i, fs := range p.fields {
			if fs.spec == nil || fs.spec.broken {
				anyBroken = true
				continue
			}
			resolved := fs.spec.deref()
			if resolved == nil || resolved.broken || resolved.kindMask == 0 {
				anyBroken = true
				continue
			}
			eligible := !resolved.isUnion && (resolved.kind == kindInt || resolved.kind == kindDecimal || (resolved.kind == kindQuantity && len(resolved.unitScales) > 0))
			if !eligible {
				allEligible = false
				c.addErr(getElemPos(p.elemIdxs[i]), p.path, "L606", fmt.Sprintf("non-decreasing field %s must be .int, .decimal or a .quantity with unit-scales", quoteString(p.names[i])))
				continue
			}
			kinds[i] = resolved.kind
			specs[i] = resolved
		}
		if anyBroken || !allEligible {
			continue
		}

		isQty := kinds[0] == kindQuantity
		var baseScales map[string]*big.Rat
		if isQty {
			baseScales = specs[0].unitScales
		}
		mismatchIdx := -1
		for i := 1; i < len(kinds); i++ {
			if isQty {
				if kinds[i] != kindQuantity || !unitScalesEqual(baseScales, specs[i].unitScales) {
					mismatchIdx = i
					break
				}
			} else if kinds[i] == kindQuantity {
				mismatchIdx = i
				break
			}
		}
		if mismatchIdx >= 0 {
			c.addErr(getElemPos(p.elemIdxs[mismatchIdx]), p.path, "L606", "non-decreasing fields must all be numbers or all be quantities with the same unit-scales")
			continue
		}

		g := nonDecreasingGroup{
			fields:     p.names,
			fieldKinds: kinds,
			unitScales: baseScales,
		}
		var (
			hasPrev  bool
			prevName string
			prevVal  lkal.Value
			prevOrd  orderedVal
		)
		for i, fs := range p.fields {
			if !fs.hasDefault {
				continue
			}
			ord, ok := g.extractOrdered(i, fs.defVal)
			if !ok {
				continue
			}
			if hasPrev && !orderedLessOrEqual(prevOrd, ord) {
				c.addErr(getElemPos(p.elemIdxs[i]), p.path, "L606", fmt.Sprintf("default of %s (%s) must be >= default of %s (%s)",
					formatKey(p.names[i]), formatCanonicalValue(fs.defVal), formatKey(prevName), formatCanonicalValue(prevVal)))
			}
			prevName, prevVal, prevOrd, hasPrev = p.names[i], fs.defVal, ord, true
		}

		if *p.owner == nil {
			*p.owner = &fieldGroups{}
		}
		(*p.owner).nonDecreasing = append((*p.owner).nonDecreasing, g)
	}
}

type orderedVal struct {
	numStr string
	scaled *big.Rat
}

func (g *nonDecreasingGroup) extractOrdered(idx int, val lkal.Value) (orderedVal, bool) {
	if g.unitScales != nil {
		q, ok := val.(lkal.Quantity)
		if !ok {
			return orderedVal{}, false
		}
		scaled := scaledQuantity(q, g.unitScales)
		if scaled == nil {
			return orderedVal{}, false
		}
		return orderedVal{scaled: scaled}, true
	}
	numStr, ok := numericValueString(g.fieldKinds[idx], val)
	if !ok {
		return orderedVal{}, false
	}
	return orderedVal{numStr: numStr}, true
}

func orderedLessOrEqual(a, b orderedVal) bool {
	if a.scaled != nil {
		return a.scaled.Cmp(b.scaled) <= 0
	}
	return compareBase10(a.numStr, b.numStr) <= 0
}

func unitScalesEqual(a, b map[string]*big.Rat) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || va.Cmp(vb) != 0 {
			return false
		}
	}
	return true
}

func numericValueString(k valueKind, val lkal.Value) (string, bool) {
	switch k {
	case kindInt:
		if n, ok := val.(lkal.Int); ok {
			return strconv.FormatInt(int64(n), 10), true
		}
	case kindDecimal:
		if d, ok := val.(lkal.Decimal); ok {
			return string(d), true
		}
	}
	return "", false
}

func (c *compiler) checkKeyRefs() {
	for _, p := range c.keyRefs {
		fromValid := false
		fromIsList := false
		if p.fromOK {
			if endSpec, ok := c.resolveKeyRefPath(p.owner, p.fromSegs, p.fromPath); ok {
				if !endSpec.isUnion && endSpec.kind == kindString {
					fromValid = true
				} else if !endSpec.isUnion && endSpec.kind == kindList {
					if endSpec.items != nil && !endSpec.items.broken {
						itemSpec := endSpec.items.deref()
						if itemSpec != nil && !itemSpec.broken && itemSpec.kindMask != 0 {
							if !itemSpec.isUnion && itemSpec.kind == kindString {
								fromValid = true
								fromIsList = true
							} else {
								c.addErr(c.locate(p.fromPath).Value, p.fromPath, "L606", "from must end at a .string or a .list of .string")
							}
						}
					}
				} else {
					c.addErr(c.locate(p.fromPath).Value, p.fromPath, "L606", "from must end at a .string or a .list of .string")
				}
			}
		}

		toValid := false
		if p.toOK {
			if endSpec, ok := c.resolveKeyRefPath(p.owner, p.toSegs, p.toPath); ok {
				if !endSpec.isUnion && endSpec.kind == kindMap {
					toValid = true
				} else {
					c.addErr(c.locate(p.toPath).Value, p.toPath, "L606", "to must end at a .map")
				}
			}
		}

		if fromValid && toValid {
			toNames := make([]string, len(p.toSegs))
			for i, seg := range p.toSegs {
				toNames[i] = seg.name
			}
			p.owner.keyRefs = append(p.owner.keyRefs, keyRefSpec{
				from:       p.fromSegs,
				fromIsList: fromIsList,
				to:         toNames,
				toRaw:      p.toRaw,
			})
		}
	}
}

func (c *compiler) resolveKeyRefPath(owner *typeSpec, segs []keyRefSeg, errPath []string) (*typeSpec, bool) {
	cur := owner
	for _, seg := range segs {
		if cur == nil || cur.broken {
			return nil, false
		}
		cur = cur.deref()
		if cur == nil || cur.broken || cur.kindMask == 0 {
			return nil, false
		}
		if seg.wildcard {
			if cur.isUnion || cur.kind != kindMap {
				c.addErr(c.locate(errPath).Value, errPath, "L606", "* is only allowed on a .map")
				return nil, false
			}
			cur = cur.mapValue
			continue
		}
		if cur.isUnion || cur.kind != kindRecord {
			c.addErr(c.locate(errPath).Value, errPath, "L606", fmt.Sprintf("segment %s requires a .record", quoteString(seg.name)))
			return nil, false
		}
		fs, exists := cur.fields[seg.name]
		if !exists {
			c.addErr(c.locate(errPath).Value, errPath, "L606", fmt.Sprintf("%s is not a field of this record", quoteString(seg.name)))
			return nil, false
		}
		cur = fs.spec
	}
	if cur == nil || cur.broken {
		return nil, false
	}
	cur = cur.deref()
	if cur == nil || cur.broken || cur.kindMask == 0 {
		return nil, false
	}
	return cur, true
}

func (c *compiler) checkDefaults() {
	for _, p := range c.defaults {
		if p.field.spec == nil || p.field.spec.broken {
			continue
		}
		target := p.field.spec.deref()
		if target == nil || target.broken || target.kindMask == 0 {
			continue
		}
		v := &validator{}
		v.validateNode(target, p.field.defVal, nil, -1)
		if len(v.errs) > 0 {
			first := sortErrors(v.errs)[0]
			hint := first.Hint
			if first.Path != "" {
				hint = first.Path + ": " + first.Hint
			}
			c.addErr(c.locate(p.path).Value, p.path, "L605", hint)
		}
	}
}

func (c *compiler) checkUnionOneOfCoverage(ts *typeSpec, path []string) {
	if !ts.isUnion || (!ts.hasNumericOneOf() && len(ts.strOneOf) == 0) {
		return
	}
	var missing []string
	for _, k := range ts.kinds {
		if !unionOneOfCovers(ts, k) {
			missing = append(missing, kindNames[k])
		}
	}
	if len(missing) == 0 {
		return
	}
	kp := appendSeg(path, "one-of")
	c.addErr(c.locate(kp).Key, kp, "L606", "one-of does not cover "+joinOr(missing))
}

func unionOneOfCovers(ts *typeSpec, k valueKind) bool {
	switch k {
	case kindString:
		return len(ts.strOneOf) > 0
	case kindInt, kindDecimal:
		return ts.hasNumericOneOf()
	default:
		return false
	}
}

func (c *compiler) checkDefaultCycles(root *typeSpec) {
	expanded := map[*typeSpec]bool{}
	var expand func(spec *typeSpec, stack map[*typeSpec]bool, via []string)
	var expandVariants func(vs *variantSet, stack map[*typeSpec]bool)
	expandVariants = func(vs *variantSet, stack map[*typeSpec]bool) {
		if vs == nil {
			return
		}
		for _, vname := range vs.order {
			vspec := vs.variants[vname]
			if vspec == nil {
				continue
			}
			for _, name := range vspec.fieldOrder {
				fs := vspec.fields[name]
				if fs == nil || !fs.hasDefault {
					continue
				}
				expand(fs.spec, stack, fs.defaultPath)
			}
			expandVariants(vspec.variants, stack)
		}
	}
	expand = func(spec *typeSpec, stack map[*typeSpec]bool, via []string) {
		if spec == nil || spec.broken {
			return
		}
		spec = spec.deref()
		if spec == nil || spec.broken || spec.isUnion {
			return
		}
		if stack[spec] {
			if via != nil {
				c.addErr(c.locate(via).Value, via, "L606", "default expansion cycles")
			}
			return
		}
		if spec.kind == kindMap {
			expand(spec.mapValue, stack, via)
			return
		}
		if spec.kind != kindRecord || expanded[spec] {
			return
		}
		expanded[spec] = true
		stack[spec] = true
		for _, name := range spec.fieldOrder {
			fs := spec.fields[name]
			if fs == nil || !fs.hasDefault {
				continue
			}
			expand(fs.spec, stack, fs.defaultPath)
		}
		expandVariants(spec.variants, stack)
		stack[spec] = false
	}
	visited := map[*typeSpec]bool{}
	var visit func(spec *typeSpec)
	var visitVariants func(vs *variantSet)
	visitVariants = func(vs *variantSet) {
		if vs == nil {
			return
		}
		for _, vname := range vs.order {
			vspec := vs.variants[vname]
			if vspec == nil {
				continue
			}
			for _, name := range vspec.fieldOrder {
				if fs := vspec.fields[name]; fs != nil {
					visit(fs.spec)
				}
			}
			visitVariants(vspec.variants)
		}
	}
	visit = func(spec *typeSpec) {
		if spec == nil || spec.broken {
			return
		}
		spec = spec.deref()
		if spec == nil || spec.broken || spec.isUnion || visited[spec] {
			return
		}
		visited[spec] = true
		switch spec.kind {
		case kindRecord:
			expand(spec, map[*typeSpec]bool{}, nil)
			for _, name := range spec.fieldOrder {
				if fs := spec.fields[name]; fs != nil {
					visit(fs.spec)
				}
			}
			visitVariants(spec.variants)
		case kindMap:
			visit(spec.mapValue)
		case kindList:
			visit(spec.items)
		}
	}
	visit(root)
	for _, name := range c.defOrder {
		visit(c.defs[name])
	}
}

func findField(rec lkal.Record, key string) (lkal.Value, bool) {
	for _, f := range rec.Fields {
		if f.Key == key {
			return f.Value, true
		}
	}
	return nil, false
}

func appendSeg(path []string, seg string) []string {
	out := make([]string, len(path)+1)
	copy(out, path)
	out[len(path)] = seg
	return out
}
