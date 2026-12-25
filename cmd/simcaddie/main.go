// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command simcaddie runs Pureplay by voice: clubs, aim, mulligans and views.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

// version is set at build time by GoReleaser.
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		os.Exit(2)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("simcaddie", flag.ContinueOnError)
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintln(out, version)
		return err
	}

	// TODO: Port the application from the original source.
	_, err := fmt.Fprintln(out, "simcaddie "+version+": nothing to run yet")
	return err
}
