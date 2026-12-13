package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const usageText = `usage: vac <database> --pages N [--json] [--ping URL]

Runs PRAGMA incremental_vacuum against an existing SQLite file and reports
page counts before and after. The sqlite3 shell must be on PATH.`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usageText) }
	pages := fs.Int("pages", 0, "free pages to hand back to the filesystem")
	asJSON := fs.Bool("json", false, "emit the report as JSON")
	ping := fs.String("ping", "", "optional JSON-RPC endpoint to probe afterwards")
	timeout := fs.Duration("timeout", 10*time.Second, "deadline for sqlite3 and the ping")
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
	} else {
		fmt.Fprintf(stdout, "%s: %d -> %d pages, %d reclaimed, freelist %d -> %d\n",
			report.Database, report.Before.PageCount, report.After.PageCount,
			report.Reclaimed(), report.Before.FreelistCount, report.After.FreelistCount)
	}
	if *ping != "" {
		if err := pingEndpoint(ctx, http.DefaultClient, *ping); err != nil {
			fmt.Fprintf(stderr, "vac: ping: %v\n", err)
			return 1
		}
	}
	return 0
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

func pingEndpoint(ctx context.Context, client *http.Client, endpoint string) error {
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		return fmt.Errorf("endpoint %q must start with http:// or https://", endpoint)
	}
	payload, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: 1, Method: "web3_clientVersion", Params: []any{}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16)); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("endpoint answered %s", resp.Status)
	}
	return nil
}
