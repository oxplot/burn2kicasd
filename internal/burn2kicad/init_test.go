package burn2kicad

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInitInputCreatesDocumentedScaffoldAndPreservesExistingFiles(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input")

	result, err := InitInput(InitOptions{InputDir: input})
	if err != nil {
		t.Fatalf("InitInput() error = %v", err)
	}
	for _, path := range []string{"readme.md", "netlist.txt", "components/readme.md"} {
		assertContains(t, result.Created, path)
	}

	netlistPath := filepath.Join(input, "netlist.txt")
	writeText(t, netlistPath, "# user-owned netlist\n")

	result, err = InitInput(InitOptions{InputDir: input})
	if err != nil {
		t.Fatalf("InitInput() second run error = %v", err)
	}
	assertContains(t, result.Existing, "netlist.txt")

	netlist := readText(t, netlistPath)
	if netlist != "# user-owned netlist\n" {
		t.Fatalf("InitInput() overwrote existing netlist:\n%s", netlist)
	}

	readme := readText(t, filepath.Join(input, "readme.md"))
	if !strings.Contains(readme, "Recommended workflow for an AI agent") {
		t.Fatalf("readme missing AI agent workflow:\n%s", readme)
	}
	if !strings.Contains(readme, "official KiCad footprint") {
		t.Fatalf("readme missing standard footprint policy:\n%s", readme)
	}
}
