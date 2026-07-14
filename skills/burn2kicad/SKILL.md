---
name: burn2kicad
description: Use burn2kicad to scaffold an input directory, select project-local KiCad component assets, and convert them plus a simple text netlist into a generated KiCad project. Use official KiCad footprints for standard packages and validate fabrication reference designators.
---

# burn2kicad

## Workflow

1. Create the input scaffold:

   ```sh
   burn2kicad init ./input
   ```

2. Read `./input/readme.md` and `./input/netlist.txt`.

3. Gather component assets in KiCad format. For each distinct part, create a
   component directory containing `symbol.kicad_sym`, `footprint.kicad_mod`,
   and `datasheet.pdf`; add `model.step` when a STEP model is available.

   Select each footprint in this order:

   - For a standard physical package supplied by KiCad, copy the exact
     `.kicad_mod` from KiCad's installed official footprint libraries into the
     component directory as `footprint.kicad_mod`. This includes generic SMD
     resistor/capacitor packages, SOT packages, and other standard footprints.
     Do not redraw these footprints or replace them with vendor duplicates.
   - Use a vendor footprint only when the installed KiCad libraries have no
     exact package match.

   Confirm package dimensions, pitch, pad count, and pin numbering before
   choosing a standard footprint; similar package names are not interchangeable.

4. Run:

   ```sh
   burn2kicad convert ./input ./kicad-output
   ```

5. If KiCad CLI is available, validate that KiCad can parse the generated
   schematic by exporting a netlist from `./kicad-output/*.kicad_sch`.

6. Verify every generated `.kicad_mod` contains a visible dynamic reference
   designator on `F.Fab` or `B.Fab`. Conversion adds `${REFERENCE}` on the
   footprint-side Fab layer when a valid visible Fab reference is absent.

## Netlist sections

Use comments to split a large `netlist.txt` into functional sections. Repeating
the same `net` name is allowed and burn2kicad merges those lines into one KiCad
net. Each `REF.PIN` token must still appear only once.

```txt
# Components
comp J1 dc-jack
comp F1 fuse
comp U1 buck-regulator
comp L1 inductor
comp D1 schottky-diode
comp C1 cap-10uf
comp C2 cap-22uf
comp J2 output-header

# Input connector and protection
net VIN_IN J1.1 F1.1
net GND J1.2 C1.2

# Regulator input side
net VIN F1.2 U1.1 C1.1
net GND U1.3

# Switching stage
net SW U1.2 L1.1 D1.1
net GND D1.2

# Output rail
net VOUT L1.2 C2.1 J2.1
net GND C2.2 J2.2
```

## Notes

- Prefer official KiCad library footprints for exact standard packages; prefer
  vendor exports for nonstandard packages.
- Do not invent pin numbers. Read them from the KiCad symbol or the datasheet.
- Reuse the same component directory for repeated references that share one
  part, such as multiple identical capacitors.
- Keep generated output separate from input assets so conversion can be rerun.
