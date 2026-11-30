package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/catalogupdate"
)

func runCatalog(args []string) int {
	if len(args) == 0 || (args[0] != "update" && args[0] != "rollback" && args[0] != "recover") {
		fmt.Fprintln(os.Stderr, "Usage: azermind catalog update|rollback|recover --addons <directory> [--archive <addon.zip> --sha256 <trusted digest>]")
		return 2
	}
	fs := flag.NewFlagSet("catalog "+args[0], flag.ContinueOnError)
	addons := fs.String("addons", "", "WoW client's Interface/AddOns directory (close WoW first)")
	archive := fs.String("archive", "", "Local addon release ZIP")
	digest := fs.String("sha256", "", "Trusted SHA-256 of the addon release ZIP")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if err := catalogupdate.Run(args[0], *addons, *archive, *digest); err != nil {
		var pathErr *os.PathError
		var linkErr *os.LinkError
		if errors.As(err, &pathErr) || errors.As(err, &linkErr) {
			fmt.Fprintln(os.Stderr, "Catalog check: could not read or replace catalog files. Check the archive, permissions and open file handles, then use catalog recover before starting WoW.")
		} else {
			fmt.Fprintln(os.Stderr, "Catalog check:", err)
		}
		return 1
	}
	fmt.Println("Catalog operation complete.")
	return 0
}
