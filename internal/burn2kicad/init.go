package burn2kicad

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// InitOptions configures InitInput.
type InitOptions struct {
	InputDir string
}

// InitResult reports what InitInput changed. Paths are relative to InputDir so
// command output remains readable regardless of where the directory lives.
type InitResult struct {
	InputDir string
	Created  []string
	Existing []string
}

// InitInput creates a documented input directory without overwriting existing
// files. The command is meant to be safe to run in a project that already has
// partial component data, so existing scaffold files are reported instead of
// being replaced.
func InitInput(opts InitOptions) (InitResult, error) {
	if opts.InputDir == "" {
		return InitResult{}, fmt.Errorf("input_dir is required")
	}

	inputDir, err := filepath.Abs(opts.InputDir)
	if err != nil {
		return InitResult{}, err
	}

	result := InitResult{InputDir: inputDir}
	if err := os.MkdirAll(filepath.Join(inputDir, "components"), 0o755); err != nil {
		return result, err
	}

	for _, file := range []initFile{
		{Path: "readme.md", Data: initReadme},
		{Path: "netlist.txt", Data: initNetlist},
		{Path: filepath.Join("components", "readme.md"), Data: initComponentsReadme},
	} {
		created, err := writeInitFile(filepath.Join(inputDir, file.Path), []byte(file.Data))
		if err != nil {
			return result, err
		}
		if created {
			result.Created = append(result.Created, filepath.ToSlash(file.Path))
		} else {
			result.Existing = append(result.Existing, filepath.ToSlash(file.Path))
		}
	}
	sort.Strings(result.Created)
	sort.Strings(result.Existing)
	return result, nil
}

type initFile struct {
	Path string
	Data string
}

func writeInitFile(path string, data []byte) (bool, error) {
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return false, fmt.Errorf("%s is a directory", path)
		}
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

const initReadme = `# burn2kicad input directory

This directory is the input to:

    burn2kicad convert ./input ./kicad-output

The converter expects:

- netlist.txt: a small text file describing which component directories exist
  and which pins belong to each named net.
- components/<component-dir>/: one directory per distinct part/library.

Each component directory must contain:

- symbol.kicad_sym: a KiCad symbol library containing exactly one top-level
  symbol, or a symbol whose name matches the component directory.
- footprint.kicad_mod: a KiCad footprint module for that part.
- datasheet.pdf: copied into the KiCad project and linked from the schematic.
- model.step: optional. If present, it is copied and referenced from the
  generated footprint.

The component directory name is the stable local library name. It should be a
single path segment, usually a lowercase normalized part number such as
lm2596s-5-0-nopb or cap-10uf-1206.

Multiple schematic references can use the same component directory. For example,
C1 and C2 can both point at cl31a106kahnnne; burn2kicad writes that symbol and
footprint library once and places two schematic symbols.

Recommended workflow for an AI agent:

1. Choose a small circuit and list every component reference needed.
2. For each distinct part, create components/<component-dir>/ with the required
   files above. When KiCad's installed standard libraries contain the exact
   physical package (for example a standard SMD resistor/capacitor or SOT
   package), copy that official KiCad footprint into the component directory as
   footprint.kicad_mod. Use vendor footprints only when no exact standard
   footprint exists. Rename/copy the remaining files to the exact names
   burn2kicad expects.
3. Read netlist.txt in this directory and replace the examples with real comp
   and net directives.
4. Run burn2kicad convert ./input ./kicad-output.
   The converter ensures every emitted footprint has a visible dynamic
   reference designator on its front/back fabrication layer.
5. If KiCad CLI is available, validate the result with:

       kicad-cli sch export netlist --format kicadsexpr \
         -o ./kicad-output/kicad-output.net ./kicad-output/kicad-output.kicad_sch

`

const initComponentsReadme = `# components

Create one subdirectory per distinct part or local library.

Required files in each part directory:

- symbol.kicad_sym
- footprint.kicad_mod
- datasheet.pdf

Optional:

- model.step

Example:

components/
  lm2596s-5-0-nopb/
    symbol.kicad_sym
    footprint.kicad_mod
    datasheet.pdf
    model.step
  cap-10uf-1206/
    symbol.kicad_sym
    footprint.kicad_mod
    datasheet.pdf

Use the directory names in netlist.txt comp lines.

For standard physical packages, copy the exact footprint from KiCad's installed
official footprint libraries instead of redrawing it or substituting a vendor
duplicate. burn2kicad copies that file into the generated project-local library
and ensures it has a visible reference designator on its fabrication layer.
`

const initNetlist = `# burn2kicad netlist
#
# This file describes enough connectivity for burn2kicad to generate a KiCad
# project. Blank lines and anything after # are ignored.
#
# Directives:
#
#   comp REF COMPONENT_DIR
#
#     Declares one schematic component reference.
#     REF is the visible schematic reference, such as U1, R3, C12, D1, J2.
#     COMPONENT_DIR is a directory under ./components containing:
#       symbol.kicad_sym
#       footprint.kicad_mod
#       datasheet.pdf
#       model.step       optional
#
#     Example:
#       comp U1 lm2596s-5-0-nopb
#
#   net NET_NAME REF.PIN REF.PIN ...
#
#     Connects component pins to a named net. PIN can be either a KiCad symbol
#     pin number or a pin name, but pin numbers are usually safer because vendor
#     pin names can vary between symbols.
#
#     Every REF used in a net line must be declared by a comp line.
#     A single REF.PIN can appear in only one net.
#     The same NET_NAME may appear on multiple net lines; pins are merged into
#     one schematic net in the order the NET_NAME first appears.
#
#     Example:
#       net GND U1.3 C1.2 D1.2
#
#   dnp REF
#
#     Marks a declared component as do-not-populate in the generated schematic.
#
#     Example:
#       dnp R5
#
# Replace the examples below with the real circuit.

# Example component declarations:
# comp U1 regulator-part-dir
# comp C1 capacitor-part-dir
# comp C2 capacitor-part-dir
# comp D1 diode-part-dir
# comp L1 inductor-part-dir

# Example nets:
# net VIN U1.1 C1.1
# net SW U1.2 D1.1 L1.1
# net GND U1.3 D1.2 C1.2 C2.2
# net VOUT U1.4 L1.2 C2.1

# Example DNP:
# dnp C2
`
