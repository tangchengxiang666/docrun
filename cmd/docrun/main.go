package main

import (
	"os"

	"github.com/tangchengxiang666/docrun/internal/docrun"
)

func main() {
	os.Exit(docrun.Main(os.Args[1:], os.Stdout, os.Stderr))
}
