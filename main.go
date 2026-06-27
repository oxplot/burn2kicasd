package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/oxplot/burn2kicad/internal/burn2kicad"
	"github.com/urfave/cli/v3"
)

const version = "0.1.0"

func main() {
	app := &cli.Command{
		Name:    "burn2kicad",
		Usage:   "convert a component directory and netlist into a KiCad project",
		Version: version,
		Commands: []*cli.Command{
			{
				Name:      "init",
				Usage:     "create a documented burn2kicad input directory",
				ArgsUsage: "[input_dir]",
				Description: strings.TrimSpace(`
Examples:
  burn2kicad init
  burn2kicad init ./input
`),
				Action: runInit,
			},
			{
				Name:      "convert",
				Usage:     "convert input_dir into a KiCad project at output_dir",
				ArgsUsage: "input_dir output_dir",
				Description: strings.TrimSpace(`
Examples:
  burn2kicad convert ./input ./out
  burn2kicad convert --dry-run ./input ./out
`),
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "validate input and report planned writes without changing output_dir",
					},
				},
				Action: runConvert,
			},
		},
	}
	app.Writer = os.Stdout
	app.ErrWriter = os.Stderr

	if err := app.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runInit(_ context.Context, c *cli.Command) error {
	if c.NArg() > 1 {
		return cli.Exit("usage: burn2kicad init [input_dir]", 2)
	}

	inputDir := c.Args().First()
	if inputDir == "" {
		inputDir = "input"
	}

	result, err := burn2kicad.InitInput(burn2kicad.InitOptions{InputDir: inputDir})
	if err != nil {
		return err
	}

	writer := commandWriter(c)
	fmt.Fprintf(writer, "Initialized burn2kicad input directory at %s\n", result.InputDir)
	for _, path := range result.Created {
		fmt.Fprintf(writer, "  created %s\n", path)
	}
	for _, path := range result.Existing {
		fmt.Fprintf(writer, "  exists  %s\n", path)
	}
	return nil
}

func runConvert(ctx context.Context, c *cli.Command) error {
	if c.NArg() != 2 {
		return cli.Exit("usage: burn2kicad convert input_dir output_dir", 2)
	}

	result, err := burn2kicad.Convert(ctx, burn2kicad.Options{
		InputDir:  c.Args().Get(0),
		OutputDir: c.Args().Get(1),
		DryRun:    c.Bool("dry-run"),
	})
	if err != nil {
		return err
	}

	writer := commandWriter(c)
	if c.Bool("dry-run") {
		fmt.Fprintf(writer, "Would write KiCad project to %s\n", result.OutputDir)
	} else {
		fmt.Fprintf(writer, "Wrote KiCad project to %s\n", result.OutputDir)
	}

	for _, path := range result.Written {
		fmt.Fprintf(writer, "  %s\n", path)
	}

	return nil
}

func commandWriter(c *cli.Command) io.Writer {
	if c == nil {
		return os.Stdout
	}
	if c.Writer != nil {
		return c.Writer
	}
	if root := c.Root(); root != nil && root.Writer != nil {
		return root.Writer
	}
	return os.Stdout
}
