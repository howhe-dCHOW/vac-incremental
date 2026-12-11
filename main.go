package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

const usageText = `usage: vac <database> --pages N [--json]`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usageText) }
	pages := fs.Int("pages", 0, "free pages to hand back to the filesystem")
	asJSON := fs.Bool("json", false, "emit the report as JSON")
	timeout := fs.Duration("timeout", 10*time.Second, "deadline for the sqlite3 call")
	if err := fs.Parse(argv); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *pages < 1 {
		fs.Usage()
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	report, err := RunVacuum(ctx, execRunner{binary: "sqlite3"}, fs.Arg(0), *pages)
	if err != nil {
		fmt.Fprintf(stderr, "vac: %v\n", err)
		return 1
	}
	if *asJSON {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			fmt.Fprintf(stderr, "vac: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "%s: %d -> %d pages, %d reclaimed, freelist %d -> %d\n",
		report.Database, report.Before.PageCount, report.After.PageCount,
		report.Reclaimed(), report.Before.FreelistCount, report.After.FreelistCount)
	return 0
}
