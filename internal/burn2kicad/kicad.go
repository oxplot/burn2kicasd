package burn2kicad

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	schematicFileVersion = "20260306"
	symbolLibFileVersion = "20251024"
	generatorName        = "burn2kicad"
	generatorVersion     = "0.1.0"
)

// LibrarySymbol is the parsed subset of a KiCad symbol library needed to place
// symbols and resolve netlist REF.PIN tokens.
type LibrarySymbol struct {
	Name string
	Expr *SExpr
	Pins []SymbolPin
}

// SymbolPin stores coordinates in KiCad symbol-local space. Callers must apply
// KiCad's schematic Y-axis transform before using these coordinates on a sheet.
type SymbolPin struct {
	Number string
	Name   string
	Unit   int
	X      float64
	Y      float64
	Angle  int
}

// Footprint is kept as an editable s-expression so burn2kicad can add a
// project-local 3D model reference without reimplementing the KiCad footprint
// schema.
type Footprint struct {
	Name string
	Expr *SExpr
}

// ParseSymbolLibraryFile parses a KiCad .kicad_sym file while preserving the
// original symbol expression for output.
func ParseSymbolLibraryFile(path string) ([]LibrarySymbol, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root, err := ParseSExpr(data)
	if err != nil {
		return nil, err
	}
	if root.Head() != "kicad_symbol_lib" {
		return nil, fmt.Errorf("expected kicad_symbol_lib root")
	}

	var symbols []LibrarySymbol
	for _, child := range root.Children("symbol") {
		if len(child.List) < 2 {
			return nil, fmt.Errorf("symbol at line %d is missing a name", child.Line)
		}
		name, ok := atomValue(child.List[1])
		if !ok || name == "" {
			return nil, fmt.Errorf("symbol at line %d has an invalid name", child.Line)
		}
		symbols = append(symbols, LibrarySymbol{
			Name: name,
			Expr: child,
			Pins: collectSymbolPins(name, child),
		})
	}
	if len(symbols) == 0 {
		return nil, fmt.Errorf("symbol library contains no top-level symbols")
	}
	return symbols, nil
}

func selectSymbol(componentName string, symbols []LibrarySymbol) (LibrarySymbol, error) {
	if len(symbols) == 1 {
		return symbols[0], nil
	}
	for _, symbol := range symbols {
		if symbol.Name == componentName {
			return symbol, nil
		}
	}
	return LibrarySymbol{}, fmt.Errorf("symbol.kicad_sym must contain exactly one symbol or a symbol named %q", componentName)
}

func collectSymbolPins(parentName string, root *SExpr) []SymbolPin {
	// KiCad child symbols use names like Parent_1_1 where the suffix is
	// unit_bodyStyle. The generated schematic always emits body_style 1, so pins
	// from alternate De Morgan/body-style drawings must not participate in net
	// placement.
	var pins []SymbolPin
	var walk func(expr *SExpr, unit, bodyStyle int)
	walk = func(expr *SExpr, unit, bodyStyle int) {
		if expr == nil {
			return
		}
		nextUnit := unit
		nextBodyStyle := bodyStyle
		if expr.Head() == "symbol" && expr != root && len(expr.List) >= 2 {
			if name, ok := atomValue(expr.List[1]); ok {
				nextUnit, nextBodyStyle = parseSymbolUnitAndBodyStyle(parentName, name, unit, bodyStyle)
			}
		}
		if expr.Head() == "pin" && bodyStyle == 1 {
			if pin, ok := parseSymbolPin(expr, nextUnit); ok {
				pins = append(pins, pin)
			}
		}
		for _, child := range expr.List {
			if len(child.List) > 0 {
				walk(child, nextUnit, nextBodyStyle)
			}
		}
	}
	walk(root, 1, 1)
	return dedupePins(pins)
}

func parseSymbolUnit(parentName, childName string, fallback int) int {
	unit, _ := parseSymbolUnitAndBodyStyle(parentName, childName, fallback, 1)
	return unit
}

func parseSymbolUnitAndBodyStyle(parentName, childName string, fallbackUnit, fallbackBodyStyle int) (int, int) {
	prefix := parentName + "_"
	if !strings.HasPrefix(childName, prefix) {
		return fallbackUnit, fallbackBodyStyle
	}
	remainder := strings.TrimPrefix(childName, prefix)
	unitText, bodyStyleText, ok := strings.Cut(remainder, "_")
	if !ok {
		return fallbackUnit, fallbackBodyStyle
	}
	unit, err := strconv.Atoi(unitText)
	if err != nil {
		return fallbackUnit, fallbackBodyStyle
	}
	if unit == 0 {
		unit = 1
	}
	bodyStyle, err := strconv.Atoi(bodyStyleText)
	if err != nil || bodyStyle <= 0 {
		bodyStyle = fallbackBodyStyle
	}
	return unit, bodyStyle
}

func parseSymbolPin(expr *SExpr, unit int) (SymbolPin, bool) {
	var pin SymbolPin
	pin.Unit = unit
	if pin.Unit <= 0 {
		pin.Unit = 1
	}

	if at := expr.Child("at"); at != nil && len(at.List) >= 4 {
		pin.X, _ = parseFloatExpr(at.List[1])
		pin.Y, _ = parseFloatExpr(at.List[2])
		if angle, ok := parseFloatExpr(at.List[3]); ok {
			pin.Angle = int(math.Round(angle))
		}
	}
	if name := expr.Child("name"); name != nil && len(name.List) >= 2 {
		pin.Name, _ = atomValue(name.List[1])
	}
	if number := expr.Child("number"); number != nil && len(number.List) >= 2 {
		pin.Number, _ = atomValue(number.List[1])
	}
	return pin, pin.Number != "" || pin.Name != ""
}

func dedupePins(pins []SymbolPin) []SymbolPin {
	seen := make(map[string]struct{})
	var out []SymbolPin
	for _, pin := range pins {
		key := fmt.Sprintf("%s\x00%s\x00%d\x00%.6f\x00%.6f\x00%d", pin.Number, pin.Name, pin.Unit, pin.X, pin.Y, pin.Angle)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, pin)
	}
	return out
}

func resolvePin(symbol LibrarySymbol, token string) (SymbolPin, error) {
	var numberMatches []SymbolPin
	var nameMatches []SymbolPin
	for _, pin := range symbol.Pins {
		if pin.Number == token {
			numberMatches = append(numberMatches, pin)
		}
		if pin.Name == token && token != "~" {
			nameMatches = append(nameMatches, pin)
		}
	}
	if len(numberMatches) > 0 {
		return choosePinMatch(token, "number", numberMatches)
	}
	if len(nameMatches) > 0 {
		return choosePinMatch(token, "name", nameMatches)
	}
	return SymbolPin{}, fmt.Errorf("pin %q not found in symbol %q", token, symbol.Name)
}

func choosePinMatch(token, field string, matches []SymbolPin) (SymbolPin, error) {
	byUnit := make(map[int]SymbolPin)
	for _, pin := range matches {
		byUnit[pin.Unit] = pin
	}
	if len(byUnit) == 1 {
		for _, pin := range byUnit {
			return pin, nil
		}
	}
	var units []int
	for unit := range byUnit {
		units = append(units, unit)
	}
	sort.Ints(units)
	return SymbolPin{}, fmt.Errorf("%s %q is ambiguous across symbol units %v", field, token, units)
}

// ParseFootprintFile parses a KiCad .kicad_mod file and validates the footprint
// name before it is used as an output filename.
func ParseFootprintFile(path string) (Footprint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Footprint{}, err
	}
	root, err := ParseSExpr(data)
	if err != nil {
		return Footprint{}, err
	}
	if root.Head() != "footprint" {
		return Footprint{}, fmt.Errorf("expected footprint root")
	}
	if len(root.List) < 2 {
		return Footprint{}, fmt.Errorf("footprint is missing a name")
	}
	name, ok := atomValue(root.List[1])
	if !ok || name == "" {
		return Footprint{}, fmt.Errorf("footprint has an invalid name")
	}
	if strings.ContainsAny(name, `\/:`) {
		return Footprint{}, fmt.Errorf("footprint name %q must not contain path separators or ':'", name)
	}
	return Footprint{Name: name, Expr: root}, nil
}

// ensureFabReference guarantees fabrication outputs identify each placed part.
// KiCad expands ${REFERENCE} to the concrete board reference (for example C1),
// and flips front-side library graphics when a footprint is placed on the back.
func ensureFabReference(footprint *SExpr) {
	fabLayer := footprintFabLayer(footprint)
	for _, text := range footprint.List {
		if isFootprintReference(text) && footprintTextLayer(text) == fabLayer {
			makeFootprintTextVisible(text)
			return
		}
	}

	effects := List(
		Atom("effects"),
		List(
			Atom("font"),
			List(Atom("size"), Atom("0.5"), Atom("0.5")),
			List(Atom("thickness"), Atom("0.08")),
		),
	)
	if fabLayer == "B.Fab" {
		effects.List = append(effects.List, List(Atom("justify"), Atom("mirror")))
	}
	reference := List(
		Atom("fp_text"),
		Atom("user"),
		StringAtom("${REFERENCE}"),
		List(Atom("at"), Atom("0"), Atom("0"), Atom("0")),
		List(Atom("layer"), StringAtom(fabLayer)),
		effects,
	)
	insertFootprintGraphic(footprint, reference)
}

func footprintFabLayer(footprint *SExpr) string {
	if layer := footprint.Child("layer"); layer != nil && len(layer.List) >= 2 {
		if value, ok := atomValue(layer.List[1]); ok && strings.HasPrefix(value, "B.") {
			return "B.Fab"
		}
	}
	return "F.Fab"
}

func isFootprintReference(text *SExpr) bool {
	if len(text.List) < 3 {
		return false
	}
	kind, _ := atomValue(text.List[1])
	value, _ := atomValue(text.List[2])
	switch text.Head() {
	case "property":
		return kind == "Reference"
	case "fp_text":
		// KiCad upgrades the legacy %R token to ${REFERENCE}; both are dynamic.
		return kind == "reference" || (kind == "user" && (value == "${REFERENCE}" || value == "%R"))
	default:
		return false
	}
}

func footprintTextLayer(text *SExpr) string {
	layer := text.Child("layer")
	if layer == nil || len(layer.List) < 2 {
		return ""
	}
	value, _ := atomValue(layer.List[1])
	return value
}

func makeFootprintTextVisible(text *SExpr) {
	visible := text.List[:0]
	for _, item := range text.List {
		if item.Head() == "hide" || len(item.List) == 0 && item.Atom == "hide" {
			continue
		}
		visible = append(visible, item)
	}
	text.List = visible
}

func insertFootprintGraphic(footprint, graphic *SExpr) {
	index := len(footprint.List)
	for i, item := range footprint.List {
		head := item.Head()
		if head == "pad" || head == "zone" || head == "group" || head == "embedded_fonts" || head == "model" {
			index = i
			break
		}
	}

	footprint.List = append(footprint.List, nil)
	copy(footprint.List[index+1:], footprint.List[index:])
	footprint.List[index] = graphic
}

func appendModelIfMissing(footprint *SExpr, modelPath string) {
	for _, model := range footprint.Children("model") {
		if len(model.List) >= 2 {
			if value, ok := atomValue(model.List[1]); ok && value == modelPath {
				return
			}
		}
	}
	footprint.List = append(footprint.List,
		List(
			Atom("model"),
			StringAtom(modelPath),
			List(Atom("offset"), List(Atom("xyz"), Atom("0"), Atom("0"), Atom("0"))),
			List(Atom("scale"), List(Atom("xyz"), Atom("1"), Atom("1"), Atom("1"))),
			List(Atom("rotate"), List(Atom("xyz"), Atom("0"), Atom("0"), Atom("0"))),
		),
	)
}

func symbolLibraryFile(symbols []LibrarySymbol) []byte {
	root := List(
		Atom("kicad_symbol_lib"),
		List(Atom("version"), Atom(symbolLibFileVersion)),
		List(Atom("generator"), StringAtom(generatorName)),
		List(Atom("generator_version"), StringAtom(generatorVersion)),
	)
	for _, symbol := range symbols {
		root.List = append(root.List, symbol.Expr.Clone())
	}
	return FormatSExpr(root)
}

func cachedSymbolExpr(libName string, symbol LibrarySymbol) *SExpr {
	expr := symbol.Expr.Clone()
	if len(expr.List) >= 2 {
		expr.List[1] = StringAtom(libName + ":" + symbol.Name)
	}
	return expr
}

func libraryTable(rootName string, entries []libraryEntry) []byte {
	root := List(Atom(rootName), List(Atom("version"), Atom("7")))
	for _, entry := range entries {
		root.List = append(root.List, libraryEntryExpr(entry))
	}
	return FormatSExpr(root)
}

type libraryEntry struct {
	Name  string
	Type  string
	URI   string
	Descr string
}

func libraryEntryExpr(entry libraryEntry) *SExpr {
	return List(
		Atom("lib"),
		List(Atom("name"), StringAtom(entry.Name)),
		List(Atom("type"), StringAtom(entry.Type)),
		List(Atom("uri"), StringAtom(entry.URI)),
		List(Atom("options"), StringAtom("")),
		List(Atom("descr"), StringAtom(entry.Descr)),
	)
}

func mergeLibraryTable(existing []byte, rootName string, generated []libraryEntry) ([]byte, error) {
	entries := generated
	if len(strings.TrimSpace(string(existing))) > 0 {
		root, err := ParseSExpr(existing)
		if err != nil {
			return nil, err
		}
		if root.Head() != rootName {
			return nil, fmt.Errorf("expected %s root", rootName)
		}
		generatedNames := make(map[string]struct{})
		for _, entry := range generated {
			generatedNames[entry.Name] = struct{}{}
		}
		entries = nil
		for _, child := range root.Children("lib") {
			entry, err := parseLibraryEntry(child)
			if err != nil {
				return nil, err
			}
			if _, replace := generatedNames[entry.Name]; replace {
				continue
			}
			entries = append(entries, entry)
		}
		entries = append(entries, generated...)
	}
	return libraryTable(rootName, entries), nil
}

func parseLibraryEntry(expr *SExpr) (libraryEntry, error) {
	var entry libraryEntry
	for _, child := range expr.List {
		if len(child.List) < 2 {
			continue
		}
		value, _ := atomValue(child.List[1])
		switch child.Head() {
		case "name":
			entry.Name = value
		case "type":
			entry.Type = value
		case "uri":
			entry.URI = value
		case "descr":
			entry.Descr = value
		}
	}
	if entry.Name == "" {
		return entry, fmt.Errorf("library table entry missing name")
	}
	if entry.Type == "" {
		entry.Type = "KiCad"
	}
	return entry, nil
}

func parseFloatExpr(expr *SExpr) (float64, bool) {
	value, ok := atomValue(expr)
	if !ok {
		return 0, false
	}
	number, err := strconv.ParseFloat(value, 64)
	return number, err == nil
}

func quote(value string) string {
	return strconv.Quote(value)
}

func formatFloat(value float64) string {
	if math.Abs(value) < 0.0000001 {
		value = 0
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func deterministicUUID(parts ...string) string {
	// Stable UUIDs make repeated conversions diff-friendly and let KiCad keep
	// sheet identity when the generated project is refreshed.
	h := sha1.New()
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	u := make([]byte, 16)
	copy(u, sum)
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	hexed := hex.EncodeToString(u)
	return fmt.Sprintf("%s-%s-%s-%s-%s", hexed[0:8], hexed[8:12], hexed[12:16], hexed[16:20], hexed[20:32])
}

func secureExistingPath(base, path string) error {
	// Inputs may come from downloaded archives. Resolve symlinks before copying
	// so a malicious component directory cannot escape the declared input root.
	baseReal, err := filepath.EvalSymlinks(base)
	if err != nil {
		return err
	}
	pathReal, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(baseReal, pathReal)
	if err != nil {
		return err
	}
	if rel == "." || rel == "" {
		return nil
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." || filepath.IsAbs(rel) {
		return fmt.Errorf("%s escapes %s", path, base)
	}
	return nil
}
