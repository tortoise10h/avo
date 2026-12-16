package main

import (
	"os"

	"github.com/tortoise10h/avo/cmd"
)

func main() {
	os.Exit(cmd.Execute(os.Args[1:], os.Stdout, os.Stderr))
}
