package burn2kicad

import (
	"slices"
	"strings"
	"testing"
)

func TestParseNetlistMergesRepeatedNetDirectives(t *testing.T) {
	netlist, err := ParseNetlist(strings.NewReader(`
comp U1 regulator
comp C1 capacitor
comp C2 capacitor

net GND U1.1 C1.2
net VDD U1.2
net GND C2.2 # grouped with a later board section
`))
	if err != nil {
		t.Fatalf("ParseNetlist() error = %v", err)
	}

	if len(netlist.Nets) != 2 {
		t.Fatalf("net count = %d, want 2: %#v", len(netlist.Nets), netlist.Nets)
	}
	gnd := netlist.Nets[0]
	if gnd.Name != "GND" {
		t.Fatalf("first net name = %q, want GND", gnd.Name)
	}
	wantGND := []NetNode{
		{Reference: "U1", Pin: "1"},
		{Reference: "C1", Pin: "2"},
		{Reference: "C2", Pin: "2"},
	}
	if !slices.Equal(gnd.Nodes, wantGND) {
		t.Fatalf("GND nodes = %#v, want %#v", gnd.Nodes, wantGND)
	}
	if netlist.Nets[1].Name != "VDD" {
		t.Fatalf("second net name = %q, want VDD", netlist.Nets[1].Name)
	}
}

func TestParseNetlistRejectsRepeatedPinInMergedNet(t *testing.T) {
	_, err := ParseNetlist(strings.NewReader(`
comp U1 regulator
net GND U1.1
net GND U1.1
`))
	if err == nil {
		t.Fatal("ParseNetlist() error = nil, want repeated pin error")
	}
	if !strings.Contains(err.Error(), `netlist line 4: pin U1.1 is already assigned to net "GND"`) {
		t.Fatalf("ParseNetlist() error = %v, want repeated pin in GND", err)
	}
}
