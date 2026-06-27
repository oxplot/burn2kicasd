# `burn2kicad`

`burn2kicad` converts its input to KiCad project. If project exists already, it
modifies it without overwriting/modifying irrelevant parts.

## Input

burn2kicad's input is a directory with following structure:

```txt
components/
  ti-abc-123/
    datasheet.pdf
    footprint.kicad_mod
    symbol.kicad_sym
    model.step
  nxp-5533-ag/
    ...
  vishay-34-1234/
    ...
netlist.txt
```

`components/` is a directory that contains one directory per real manufactured
component. Each component must have a footprint, a symbol file and a datasheet.
3d model is optional.

`netlist.txt` is defined as:

```txt
comp U1 ti-abc-123
comp Q1 nxp-5533-ag
comp R1 vishay-34-1234

net GND U1.1 U1.5 Q1.9 Q1.11
net VDD U1.4 Q1.9

dnp R1
```

where:
- `comp` defines a component with its schematic label and its directory name
  under `components/` dir.
- `net` defines a named net with list of component pins that connect to it.
- `dnp` defines components that should not be placed during assembly.

pin names MUST be valid per component symbol provided.

## Output

Output is defined as a directory path to write the KiCad project files, symbols,
footprints and other resources to. Output must be compatible with KiCad 10.0.4
and use as many features of KiCAD as needed.

## Usage

```sh
burn2kicad convert input_dir output_dir
```
