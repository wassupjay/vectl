package main

import (
	"fmt"
	"os"

	"github.com/wassupjay/vectl/internal/cli"
)

// version is set at build time via -ldflags "-X main.version=vX.Y.Z"
var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	code, err := cli.Main(os.Args[1:], version)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vectl:", err)
	}
	return code
}
