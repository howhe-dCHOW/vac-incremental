package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRunner struct {
	outputs []string
	calls   []string
	err     error
	next    int
}

func (f *fakeRunner) Run(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if f.err != nil {
		return "", f.err
	}
	if f.next >= len(f.outputs) {
		return "", errors.New("no scripted output left")
	}
	out := f.outputs[f.next]
	f.next++
	return out, nil
}

func TestInspectReadsBothPragmas(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"512\n", "40\n"}}
	stats, err := Inspect(context.Background(), runner, "app.db")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if stats.PageCount != 512 || stats.FreelistCount != 40 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	want := []string{"app.db PRAGMA page_count;", "app.db PRAGMA freelist_count;"}
	for i, call := range want {
		if runner.calls[i] != call {
			t.Fatalf("call %d = %q, want %q", i, runner.calls[i], call)
		}
	}
}

func TestRunVacuumReportsReclaimedPages(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"512\n", "40\n", "", "480\n", "8\n"}}
	report, err := RunVacuum(context.Background(), runner, "app.db", 200)
	if err != nil {
		t.Fatalf("RunVacuum: %v", err)
	}
	if report.Reclaimed() != 32 {
		t.Fatalf("reclaimed = %d, want 32", report.Reclaimed())
	}
	if report.After.FreelistCount != 8 {
		t.Fatalf("freelist after = %d, want 8", report.After.FreelistCount)
	}
	if runner.calls[2] != "app.db PRAGMA incremental_vacuum(200);" {
		t.Fatalf("vacuum call = %q", runner.calls[2])
	}
}

func TestVacuumBoundsPages(t *testing.T) {
	for _, pages := range []int{0, -5, 100001} {
		if err := Vacuum(context.Background(), &fakeRunner{}, "app.db", pages); err == nil {
			t.Fatalf("pages %d: expected error", pages)
		}
	}
}

func TestValidateDatabaseRejectsControlCharacters(t *testing.T) {
	if err := ValidateDatabase("   "); err == nil {
		t.Fatal("blank path should fail")
	}
	if err := ValidateDatabase("app\n.db"); err == nil {
		t.Fatal("newline in path should fail")
	}
	if err := ValidateDatabase("app.db"); err != nil {
		t.Fatalf("plain path: %v", err)
	}
}

func TestRunVacuumPropagatesRunnerError(t *testing.T) {
	runner := &fakeRunner{err: errors.New("database is locked")}
	_, err := RunVacuum(context.Background(), runner, "app.db", 100)
	if err == nil || !strings.Contains(err.Error(), "page count") {
		t.Fatalf("err = %v, want page count context", err)
	}
}
