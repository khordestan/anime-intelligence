// audit-madb-theatrical produces an offline comparison report, not a catalog feed.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/khordestan/anime-intelligence/internal/providers/madb"
)

func run(args []string, out io.Writer) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: audit-madb-theatrical metadata210_json.zip metadata205_json.zip reference.json")
	}
	files := make([]*os.File, 0, len(args))
	for _, name := range args {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			return madb.ErrArchive
		}
		files = append(files, f)
	}
	report, err := madb.AuditTheatrical(files[0], files[1], files[2])
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(report)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
