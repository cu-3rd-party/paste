// Package cmd holds the CLI entrypoints.
package cmd

import "github.com/urfave/cli/v3"

// NewMainApp builds the root CLI command.
func NewMainApp() *cli.Command {
	return &cli.Command{
		Name:  "template",
		Usage: "Todo app (Go + htmx template)",
		Commands: []*cli.Command{
			cmdWeb(),
			cmdMigrate(),
		},
		DefaultCommand: "web",
	}
}
