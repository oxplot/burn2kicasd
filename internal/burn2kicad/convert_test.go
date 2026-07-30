package burn2kicad

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConvertWritesKiCadProjectAndPreservesLibraryEntries(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "demo")
	writeFixtureComponent(t, input, "ti-abc-123")
	writeText(t, filepath.Join(input, "netlist.txt"), `
comp U1 ti-abc-123
net GND U1.1
net VDD U1.2
dnp U1
`)
	writeText(t, filepath.Join(output, "sym-lib-table"), `(sym_lib_table
  (version 7)
  (lib (name "Existing")(type "KiCad")(uri "${KIPRJMOD}/existing.kicad_sym")(options "")(descr "keep me"))
)
`)

	result, err := Convert(t.Context(), Options{InputDir: input, OutputDir: output})
	if err != nil {
		t.Fatalf("Convert() error = %v", err)
	}

	assertContains(t, result.Written, "demo.kicad_pro")
	assertContains(t, result.Written, "demo.kicad_sch")
	assertContains(t, result.Written, "symbols/ti-abc-123.kicad_sym")
	assertContains(t, result.Written, "footprints/ti-abc-123.pretty/TestFootprint.kicad_mod")
	assertContains(t, result.Written, "datasheets/ti-abc-123/datasheet.pdf")
	assertContains(t, result.Written, "models/ti-abc-123/model.step")

	schematic := readText(t, filepath.Join(output, "demo.kicad_sch"))
	for _, want := range []string{
		`(generator "burn2kicad")`,
		`(lib_id "ti-abc-123:TestSymbol")`,
		`(property "Footprint" "ti-abc-123:TestFootprint"`,
		`(property "Datasheet" "${KIPRJMOD}/datasheets/ti-abc-123/datasheet.pdf"`,
		`(label "GND"`,
		`(label "VDD"`,
		`(dnp yes)`,
	} {
		if !strings.Contains(schematic, want) {
			t.Fatalf("schematic missing %q:\n%s", want, schematic)
		}
	}

	symTable := readText(t, filepath.Join(output, "sym-lib-table"))
	for _, want := range []string{`(name "Existing")`, `(name "ti-abc-123")`, `${KIPRJMOD}/symbols/ti-abc-123.kicad_sym`} {
		if !strings.Contains(symTable, want) {
			t.Fatalf("sym-lib-table missing %q:\n%s", want, symTable)
		}
	}

	footprint := readText(t, filepath.Join(output, "footprints", "ti-abc-123.pretty", "TestFootprint.kicad_mod"))
	if !strings.Contains(footprint, `"${KIPRJMOD}/models/ti-abc-123/model.step"`) {
		t.Fatalf("footprint missing project model path:\n%s", footprint)
	}
	for _, want := range []string{`(fp_text user "${REFERENCE}"`, `(layer "F.Fab")`} {
		if !strings.Contains(footprint, want) {
			t.Fatalf("footprint missing fabrication reference field %q:\n%s", want, footprint)
		}
	}
}

func TestConvertDoesNotOverwriteExistingUserSchematic(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "demo")
	writeFixtureComponent(t, input, "ti-abc-123")
	writeText(t, filepath.Join(input, "netlist.txt"), `
comp U1 ti-abc-123
net GND U1.1
`)
	writeText(t, filepath.Join(output, "demo.kicad_sch"), "(kicad_sch (version 20240108) (generator \"eeschema\"))\n")

	_, err := Convert(t.Context(), Options{InputDir: input, OutputDir: output})
	if err != nil {
		t.Fatalf("Convert() error = %v", err)
	}

	userSchematic := readText(t, filepath.Join(output, "demo.kicad_sch"))
	if userSchematic != "(kicad_sch (version 20240108) (generator \"eeschema\"))\n" {
		t.Fatalf("user schematic was modified:\n%s", userSchematic)
	}
	generated := readText(t, filepath.Join(output, "burn2kicad.kicad_sch"))
	if !strings.Contains(generated, `(generator "burn2kicad")`) {
		t.Fatalf("generated schematic missing burn2kicad marker:\n%s", generated)
	}
	project := readText(t, filepath.Join(output, "demo.kicad_pro"))
	if !strings.Contains(project, `"filename": "burn2kicad.kicad_sch"`) {
		t.Fatalf("project file does not reference generated sheet:\n%s", project)
	}
}

func TestConvertWritesSharedComponentLibraryOnce(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "demo")
	writeFixtureComponent(t, input, "ti-abc-123")
	writeText(t, filepath.Join(input, "netlist.txt"), `
comp U1 ti-abc-123
comp U2 ti-abc-123
net GND U1.1 U2.1
`)

	result, err := Convert(t.Context(), Options{InputDir: input, OutputDir: output})
	if err != nil {
		t.Fatalf("Convert() error = %v", err)
	}

	for _, path := range []string{
		"symbols/ti-abc-123.kicad_sym",
		"footprints/ti-abc-123.pretty/TestFootprint.kicad_mod",
		"datasheets/ti-abc-123/datasheet.pdf",
	} {
		if got := countValues(result.Written, path); got != 1 {
			t.Fatalf("written path %q count = %d, want 1 in %#v", path, got, result.Written)
		}
	}

	symTable := readText(t, filepath.Join(output, "sym-lib-table"))
	if got := strings.Count(symTable, `(name "ti-abc-123")`); got != 1 {
		t.Fatalf("sym-lib-table entry count = %d, want 1:\n%s", got, symTable)
	}
	fpTable := readText(t, filepath.Join(output, "fp-lib-table"))
	if got := strings.Count(fpTable, `(name "ti-abc-123")`); got != 1 {
		t.Fatalf("fp-lib-table entry count = %d, want 1:\n%s", got, fpTable)
	}
	schematic := readText(t, filepath.Join(output, "demo.kicad_sch"))
	if got := strings.Count(schematic, `(symbol "ti-abc-123:TestSymbol"`); got != 1 {
		t.Fatalf("cached symbol definition count = %d, want 1:\n%s", got, schematic)
	}
}

func TestConvertOutputLoadsInKiCadWhenAvailable(t *testing.T) {
	kicadCLI, err := exec.LookPath("kicad-cli")
	if err != nil {
		t.Skip("kicad-cli is not installed")
	}

	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "demo")
	writeFixtureComponent(t, input, "ti-abc-123")
	writeText(t, filepath.Join(input, "netlist.txt"), `
comp U1 ti-abc-123
comp U2 ti-abc-123
net GND U1.1 U2.1
net VDD U1.2 U2.2
`)
	if _, err := Convert(t.Context(), Options{
		InputDir: input, OutputDir: output,
	}); err != nil {
		t.Fatalf("Convert() error = %v", err)
	}

	netlist := filepath.Join(t.TempDir(), "demo.net")
	command := exec.CommandContext(
		t.Context(), kicadCLI, "sch", "export", "netlist",
		"--format", "kicadsexpr", "-o", netlist,
		filepath.Join(output, "demo.kicad_sch"),
	)
	if result, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generated schematic does not load in KiCad: %v\n%s",
			err, result)
	}
}

func TestConvertRejectsUnknownSymbolPin(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "demo")
	writeFixtureComponent(t, input, "ti-abc-123")
	writeText(t, filepath.Join(input, "netlist.txt"), `
comp U1 ti-abc-123
net GND U1.99
`)

	_, err := Convert(t.Context(), Options{InputDir: input, OutputDir: output})
	if err == nil {
		t.Fatal("Convert() error = nil, want unknown pin error")
	}
	if !strings.Contains(err.Error(), `pin "99" not found`) {
		t.Fatalf("Convert() error = %v, want unknown pin", err)
	}
}

func TestRenderNetStubUsesKiCadSchematicCoordinates(t *testing.T) {
	var b strings.Builder
	component := &loadedComponent{Ref: ComponentRef{Reference: "U1"}}
	node := resolvedNode{
		Net: "VIN",
		Ref: "U1",
		Pin: SymbolPin{Number: "1", X: -12.7, Y: 3.81, Angle: 0},
	}

	renderNetStub(&b, "demo", "root", component, placement{X: 40, Y: 95}, node, 0)

	got := b.String()
	if !strings.Contains(got, `(xy 27.3 91.19) (xy 22.22 91.19)`) {
		t.Fatalf("rendered stub did not transform symbol-local Y into schematic coordinates:\n%s", got)
	}
}

func TestParseSymbolLibraryUsesBodyStyleOnePins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "symbol.kicad_sym")
	writeText(t, path, `(kicad_symbol_lib
  (version 20251024)
  (generator "test")
  (generator_version "0")
  (symbol "AltBodySymbol"
    (property "Reference" "R" (at 0 0 0))
    (property "Value" "AltBodySymbol" (at 0 0 0))
    (symbol "AltBodySymbol_1_1"
      (pin passive line
        (at 7.62 0 180)
        (length 2.54)
        (name "A")
        (number "1")
      )
    )
    (symbol "AltBodySymbol_1_2"
      (pin passive line
        (at 0 7.62 270)
        (length 2.54)
        (name "A")
        (number "1")
      )
    )
  )
)
`)

	symbols, err := ParseSymbolLibraryFile(path)
	if err != nil {
		t.Fatalf("ParseSymbolLibraryFile() error = %v", err)
	}

	pins := symbols[0].Pins
	if len(pins) != 1 {
		t.Fatalf("pin count = %d, want 1: %#v", len(pins), pins)
	}
	pin := pins[0]
	if pin.Number != "1" || pin.X != 7.62 || pin.Y != 0 || pin.Angle != 180 {
		t.Fatalf("pin = %#v, want body style 1 coordinates", pin)
	}
}

func TestEnsureFabReference(t *testing.T) {
	tests := []struct {
		name       string
		footprint  string
		wantLayer  string
		wantMirror bool
	}{
		{
			name:      "adds front reference",
			footprint: `(footprint "Front" (layer "F.Cu"))`,
			wantLayer: "F.Fab",
		},
		{
			name: "preserves official KiCad reference",
			footprint: `(footprint "Official"
  (layer "F.Cu")
  (fp_text user "${REFERENCE}" (at 0 0 0) (layer "F.Fab"))
)`,
			wantLayer: "F.Fab",
		},
		{
			name: "preserves legacy KiCad reference",
			footprint: `(footprint "Legacy"
  (layer "F.Cu")
  (fp_text user "%R" (at 0 0 0) (layer "F.Fab"))
)`,
			wantLayer: "F.Fab",
		},
		{
			name: "preserves Reference property on fabrication layer",
			footprint: `(footprint "Property"
  (layer "F.Cu")
  (property "Reference" "REF**" (at 0 0 0) (layer "F.Fab"))
)`,
			wantLayer: "F.Fab",
		},
		{
			name: "reveals hidden reference",
			footprint: `(footprint "Hidden"
  (layer "F.Cu")
  (fp_text user "${REFERENCE}" (at 0 0 0) (layer "F.Fab") (hide yes))
)`,
			wantLayer: "F.Fab",
		},
		{
			name:      "uses back fabrication layer for back footprint",
			footprint: `(footprint "Back" (layer "B.Cu"))`,
			wantLayer: "B.Fab",
			wantMirror: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			footprint, err := ParseSExpr([]byte(tt.footprint))
			if err != nil {
				t.Fatal(err)
			}

			ensureFabReference(footprint)
			ensureFabReference(footprint)

			var references []*SExpr
			for _, text := range footprint.List {
				if isFootprintReference(text) && footprintTextLayer(text) == tt.wantLayer {
					references = append(references, text)
				}
			}
			if len(references) != 1 {
				t.Fatalf("Fab reference count = %d, want 1:\n%s", len(references), FormatSExpr(footprint))
			}
			for _, item := range references[0].List {
				if item.Head() == "hide" || len(item.List) == 0 && item.Atom == "hide" {
					t.Fatalf("Fab reference is hidden:\n%s", FormatSExpr(footprint))
				}
			}
			effects := references[0].Child("effects")
			gotMirror := false
			if effects != nil {
				if justify := effects.Child("justify"); justify != nil && len(justify.List) >= 2 {
					value, _ := atomValue(justify.List[1])
					gotMirror = value == "mirror"
				}
			}
			if gotMirror != tt.wantMirror {
				t.Fatalf("Fab reference mirrored = %t, want %t:\n%s", gotMirror, tt.wantMirror, FormatSExpr(footprint))
			}
		})
	}
}

func writeFixtureComponent(t *testing.T, input, name string) {
	t.Helper()
	dir := filepath.Join(input, "components", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(dir, "symbol.kicad_sym"), `(kicad_symbol_lib
  (version 20251024)
  (generator "test")
  (generator_version "0")
  (symbol "TestSymbol"
    (pin_numbers (hide yes))
    (pin_names (offset 0.254))
    (exclude_from_sim no)
    (in_bom yes)
    (on_board yes)
    (property "Reference" "U" (at 0 0 0))
    (property "Value" "TestSymbol" (at 0 0 0))
    (property "Footprint" "" (at 0 0 0))
    (property "Datasheet" "" (at 0 0 0))
    (symbol "TestSymbol_1_1"
      (pin passive line
        (at -5 0 0)
        (length 2.54)
        (name "A")
        (number "1")
      )
      (pin passive line
        (at 5 0 180)
        (length 2.54)
        (name "B")
        (number "2")
      )
    )
  )
)
`)
	writeText(t, filepath.Join(dir, "footprint.kicad_mod"), `(footprint "TestFootprint"
  (version 20240108)
  (generator "test")
  (generator_version "0")
  (layer "F.Cu")
)
`)
	writeText(t, filepath.Join(dir, "datasheet.pdf"), "%PDF-1.7\n")
	writeText(t, filepath.Join(dir, "model.step"), "ISO-10303-21;\n")
}

func writeText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertContains(t *testing.T, values []string, want string) {
	t.Helper()
	if slices.Contains(values, want) {
		return
	}
	t.Fatalf("%q not found in %#v", want, values)
}

func countValues(values []string, want string) int {
	var count int
	for _, value := range values {
		if value == want {
			count++
		}
	}
	return count
}
