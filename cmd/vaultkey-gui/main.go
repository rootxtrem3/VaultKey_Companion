package main

import (
	"os"

	"github.com/rootxtrem3/VaultKey_Companion/internal/ui"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	os.Exit(ui.Run(os.Args, ui.Build{
		Version:   version,
		Commit:    commit,
		BuildDate: buildDate,
	}))
}
