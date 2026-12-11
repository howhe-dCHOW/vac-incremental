package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Runner hides the sqlite3 shell so the package stays free of cgo and drivers.
type Runner interface {
	Run(ctx context.Context, args ...string) (string, error)
}

type execRunner struct {
	binary string
}

func (r execRunner) Run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, r.binary, args...)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			message := strings.TrimSpace(string(exitErr.Stderr))
			if message == "" {
				message = err.Error()
			}
			return "", fmt.Errorf("sqlite3: %s", message)
		}
		return "", err
	}
	return string(out), nil
}

// PageStats captures the two pragmas the report needs.
type PageStats struct {
	PageCount     int `json:"page_count"`
	FreelistCount int `json:"freelist_count"`
}

// Report is the before and after picture for one database.
type Report struct {
	Database string    `json:"database"`
	Before   PageStats `json:"before"`
	After    PageStats `json:"after"`
}

// Reclaimed is the number of pages the file shrank by.
func (r Report) Reclaimed() int {
	return r.Before.PageCount - r.After.PageCount
}

// ValidateDatabase rejects paths the sqlite3 shell cannot take as argv.
func ValidateDatabase(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("database path is required")
	}
	if strings.ContainsAny(path, "\x00\n\r") {
		return fmt.Errorf("database path %q contains a control character", path)
	}
	return nil
}

func parseCount(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, errors.New("sqlite3 returned no rows")
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("sqlite3 returned %q, want an integer", trimmed)
	}
	if value < 0 {
		return 0, fmt.Errorf("sqlite3 returned negative count %d", value)
	}
	return value, nil
}

func readPragma(ctx context.Context, runner Runner, database, statement string) (int, error) {
	out, err := runner.Run(ctx, database, statement)
	if err != nil {
		return 0, err
	}
	return parseCount(out)
}

// Inspect reads page_count and freelist_count without modifying the file.
func Inspect(ctx context.Context, runner Runner, database string) (PageStats, error) {
	pages, err := readPragma(ctx, runner, database, "PRAGMA page_count;")
	if err != nil {
		return PageStats{}, fmt.Errorf("page count: %w", err)
	}
	free, err := readPragma(ctx, runner, database, "PRAGMA freelist_count;")
	if err != nil {
		return PageStats{}, fmt.Errorf("freelist count: %w", err)
	}
	return PageStats{PageCount: pages, FreelistCount: free}, nil
}

// Vacuum hands at most pages free pages back to the filesystem in one pass.
func Vacuum(ctx context.Context, runner Runner, database string, pages int) error {
	if pages < 1 || pages > 100000 {
		return fmt.Errorf("pages must be between 1 and 100000, got %d", pages)
	}
	statement := fmt.Sprintf("PRAGMA incremental_vacuum(%d);", pages)
	if _, err := runner.Run(ctx, database, statement); err != nil {
		return fmt.Errorf("incremental vacuum: %w", err)
	}
	return nil
}

// RunVacuum measures, vacuums, then measures again.
func RunVacuum(ctx context.Context, runner Runner, database string, pages int) (Report, error) {
	if err := ValidateDatabase(database); err != nil {
		return Report{}, err
	}
	before, err := Inspect(ctx, runner, database)
	if err != nil {
		return Report{}, err
	}
	if err := Vacuum(ctx, runner, database, pages); err != nil {
		return Report{}, err
	}
	after, err := Inspect(ctx, runner, database)
	if err != nil {
		return Report{}, err
	}
	return Report{Database: database, Before: before, After: after}, nil
}
