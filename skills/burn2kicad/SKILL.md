---
name: burn2kicad
description: Use burn2kicad to scaffold an input directory and convert KiCad-format component assets plus a simple text netlist into a generated KiCad project.
---

# burn2kicad

Use this skill when a user wants a small KiCad project generated from component
asset files and a simple textual netlist.

## Workflow

1. Create the input scaffold:

   ```sh
   burn2kicad init ./input
   ```

2. Read `./input/readme.md` and `./input/netlist.txt`.

3. Gather component assets in KiCad format. For each distinct part, create a
   component directory containing `symbol.kicad_sym`, `footprint.kicad_mod`,
   and `datasheet.pdf`; add `model.step` when a STEP model is available.

4. Run:

   ```sh
   burn2kicad convert ./input ./kicad-output
   ```

5. If KiCad CLI is available, validate that KiCad can parse the generated
   schematic by exporting a netlist from `./kicad-output/*.kicad_sch`.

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

- Prefer vendor or library exports already in KiCad format.
- Do not invent pin numbers. Read them from the KiCad symbol or the datasheet.
- Reuse the same component directory for repeated references that share one
  part, such as multiple identical capacitors.
- Keep generated output separate from input assets so conversion can be rerun.
