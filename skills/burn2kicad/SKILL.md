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

6. If KiCad CLI is available, validate that KiCad can parse the generated
   schematic by exporting a netlist from `./kicad-output/*.kicad_sch`.

## Notes

- Prefer vendor or library exports already in KiCad format.
- Do not invent pin numbers. Read them from the KiCad symbol or the datasheet.
- Reuse the same component directory for repeated references that share one
  part, such as multiple identical capacitors.
- Keep generated output separate from input assets so conversion can be rerun.
