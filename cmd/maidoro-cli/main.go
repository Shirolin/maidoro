package main

import (
	"os"

	"maidoro/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
