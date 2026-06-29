// Package burn2kicad converts an explicit component asset directory and text
// netlist into a self-contained KiCad project.
//
// The package is deliberately not a general KiCad importer. Its input contract
// is the scaffold created by InitInput: netlist.txt declares component
// references and named nets, while components/<component-dir>/ contains the
// KiCad symbol, footprint, datasheet, and optional STEP model for each distinct
// part.
//
// Convert is the main entry point for generation. It validates the input before
// writing, reports planned or written paths relative to the output directory,
// and avoids overwriting user-owned schematic files. ParseNetlist and the KiCad
// parsing helpers are exported so callers can validate or reuse the same narrow
// file contracts without running a full conversion.
package burn2kicad
