// Command go-fullstack creates and extends projects from the Kratos template.
// The command line lives in internal/cli, the generator in internal/project
// and the template sources in scaffold/.
package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/viktorngo/go-fullstack/internal/cli"
	"github.com/viktorngo/go-fullstack/internal/project"
)

// goMod and goSum pin every generated project's modules (project.Pins). They
// are embedded here because go:embed cannot reach the module root from
// another package.
var (
	//go:embed go.mod
	goMod []byte
	//go:embed go.sum
	goSum []byte
)

func main() {
	pins := project.Pins{GoMod: goMod, GoSum: goSum}
	if err := cli.Run(pins, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "go-fullstack: %v\n", err)
		os.Exit(1)
	}
}
