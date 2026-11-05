package main

import (
	"context"
	"fmt"
	"os"

	"github.com/pxc1984/template-go-htmx/cmd"
)

func main() {
	if err := cmd.NewMainApp().Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
