package burn2kicad

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Netlist is burn2kicad's intentionally small connectivity model.
//
// It is not a KiCad netlist import format; it is a human/agent-friendly bridge
// between downloaded component assets and a generated schematic.
type Netlist struct {
	Components []ComponentRef
	Nets       []Net
	DNP        map[string]bool
}

// ComponentRef maps a schematic reference to a local component directory.
type ComponentRef struct {
	Reference string
	DirName   string
}

// Net names a schematic net and the component pins connected to it.
type Net struct {
	Name  string
	Nodes []NetNode
}

// NetNode is one REF.PIN token from a net directive.
type NetNode struct {
	Reference string
	Pin       string
}

// ParseNetlist parses netlist.txt and validates references early so conversion
// errors point at the user's input file instead of a later KiCad export step.
func ParseNetlist(r io.Reader) (Netlist, error) {
	var out Netlist
	out.DNP = make(map[string]bool)

	components := make(map[string]ComponentRef)
	netNames := make(map[string]struct{})
	pinNets := make(map[string]string)

	scanner := bufio.NewScanner(r)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := stripNetlistComment(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch fields[0] {
		case "comp":
			if len(fields) != 3 {
				return out, fmt.Errorf("netlist line %d: comp requires exactly 2 arguments", lineNumber)
			}
			ref, dir := fields[1], fields[2]
			if err := validateReference(ref); err != nil {
				return out, fmt.Errorf("netlist line %d: invalid component reference %q: %w", lineNumber, ref, err)
			}
			if err := validateComponentDirName(dir); err != nil {
				return out, fmt.Errorf("netlist line %d: invalid component directory %q: %w", lineNumber, dir, err)
			}
			if _, exists := components[ref]; exists {
				return out, fmt.Errorf("netlist line %d: duplicate component reference %q", lineNumber, ref)
			}
			component := ComponentRef{Reference: ref, DirName: dir}
			components[ref] = component
			out.Components = append(out.Components, component)

		case "net":
			if len(fields) < 3 {
				return out, fmt.Errorf("netlist line %d: net requires a name and at least one component pin", lineNumber)
			}
			name := fields[1]
			if err := validateNetName(name); err != nil {
				return out, fmt.Errorf("netlist line %d: invalid net name %q: %w", lineNumber, name, err)
			}
			if _, exists := netNames[name]; exists {
				return out, fmt.Errorf("netlist line %d: duplicate net %q", lineNumber, name)
			}
			netNames[name] = struct{}{}

			net := Net{Name: name}
			for _, token := range fields[2:] {
				node, err := parseNetNode(token)
				if err != nil {
					return out, fmt.Errorf("netlist line %d: invalid net node %q: %w", lineNumber, token, err)
				}
				key := node.Reference + "." + node.Pin
				if previousNet, exists := pinNets[key]; exists {
					return out, fmt.Errorf("netlist line %d: pin %s is already assigned to net %q", lineNumber, key, previousNet)
				}
				pinNets[key] = name
				net.Nodes = append(net.Nodes, node)
			}
			out.Nets = append(out.Nets, net)

		case "dnp":
			if len(fields) != 2 {
				return out, fmt.Errorf("netlist line %d: dnp requires exactly 1 component reference", lineNumber)
			}
			ref := fields[1]
			if err := validateReference(ref); err != nil {
				return out, fmt.Errorf("netlist line %d: invalid dnp reference %q: %w", lineNumber, ref, err)
			}
			out.DNP[ref] = true

		default:
			return out, fmt.Errorf("netlist line %d: unknown directive %q", lineNumber, fields[0])
		}
	}
	if err := scanner.Err(); err != nil {
		return out, fmt.Errorf("read netlist: %w", err)
	}

	for _, net := range out.Nets {
		for _, node := range net.Nodes {
			if _, exists := components[node.Reference]; !exists {
				return out, fmt.Errorf("net %q references unknown component %q", net.Name, node.Reference)
			}
		}
	}
	for ref := range out.DNP {
		if _, exists := components[ref]; !exists {
			return out, fmt.Errorf("dnp references unknown component %q", ref)
		}
	}

	return out, nil
}

func stripNetlistComment(line string) string {
	if before, _, ok := strings.Cut(line, "#"); ok {
		return before
	}
	return line
}

func parseNetNode(token string) (NetNode, error) {
	ref, pin, ok := strings.Cut(token, ".")
	if !ok || ref == "" || pin == "" || strings.Contains(pin, ".") {
		return NetNode{}, fmt.Errorf("expected REF.PIN")
	}
	if err := validateReference(ref); err != nil {
		return NetNode{}, err
	}
	return NetNode{Reference: ref, Pin: pin}, nil
}

func validateReference(ref string) error {
	if ref == "" {
		return fmt.Errorf("must not be empty")
	}
	if strings.ContainsAny(ref, ".\\/ \t\r\n") {
		return fmt.Errorf("must not contain whitespace, path separators, or '.'")
	}
	return nil
}

func validateComponentDirName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("must be a single non-empty path segment")
	}
	if strings.ContainsAny(name, `\/:`) {
		return fmt.Errorf("must not contain path separators or ':'")
	}
	return nil
}

func validateNetName(name string) error {
	if name == "" {
		return fmt.Errorf("must not be empty")
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return fmt.Errorf("must not contain control whitespace")
	}
	return nil
}
