package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coordinate/internal/coordinator"
)

func TestRejectInvalidRequestsWithoutLeakingTask(t *testing.T) {
	const privateTask = "PRIVATE_TEST_TASK\n$(touch SHOULD_NOT_EXIST) </file>"
	cases := []struct {
		name string
		args []string
		task string
	}{
		{name: "missing cwd", args: []string{"start", "example", "--task-file", "-", "--json"}, task: privateTask},
		{name: "options before name", args: []string{"start", "--cwd", "/tmp", "example", "--task-file", "-", "--json"}, task: privateTask},
		{name: "unknown flag", args: []string{"list", "--force", "--json"}},
		{name: "invalid UTF-8", args: []string{"start", "example", "--cwd", "/tmp", "--task-file", "-", "--json"}, task: string([]byte{0xff})},
		{name: "blank task", args: []string{"start", "example", "--cwd", "/tmp", "--task-file", "-", "--json"}, task: " \n\t"},
		{name: "oversize task", args: []string{"start", "example", "--cwd", "/tmp", "--task-file", "-", "--json"}, task: strings.Repeat("x", coordinator.MaxTaskBytes+1)},
		{name: "invalid name", args: []string{"start", strings.Repeat("INVALID", 1000), "--cwd", "/tmp", "--task-file", "-", "--json"}, task: privateTask},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("AC_STATE_DIR", filepath.Join(t.TempDir(), "state"))
			input := inputFile(t, test.task)
			var output, errors bytes.Buffer
			if code := run(test.args, input, &output, &errors); code != 2 {
				t.Fatalf("exit code %d, expected invalid usage", code)
			}
			if strings.Contains(output.String()+errors.String(), privateTask) {
				t.Fatal("private task leaked into diagnostics")
			}
			if output.Len() > 1024 {
				t.Fatal("invalid request produced unbounded diagnostics")
			}
			var result coordinator.ErrorResult
			if err := json.Unmarshal(output.Bytes(), &result); err != nil {
				t.Fatalf("diagnostic is not JSON: %v", err)
			}
			if result.Error.Code == "" || result.Error.Uncertain {
				t.Fatal("invalid request was not a definite structured failure")
			}
		})
	}
}

func TestListAcceptsSessionInfoFlag(t *testing.T) {
	t.Setenv("AC_STATE_DIR", filepath.Join(t.TempDir(), "state"))
	for _, args := range [][]string{{"list", "--json"}, {"list", "--session-info", "--json"}} {
		input := inputFile(t, "")
		var output, errors bytes.Buffer
		if code := run(args, input, &output, &errors); code != 0 {
			t.Fatalf("list args %v: exit %d: %s", args, code, errors.String())
		}
		var result coordinator.ListResult
		if err := json.Unmarshal(output.Bytes(), &result); err != nil {
			t.Fatalf("list args %v returned invalid JSON: %v", args, err)
		}
	}
}

func TestDashboardRejectsNonTerminalWithUsageExit(t *testing.T) {
	t.Setenv("AC_STATE_DIR", filepath.Join(t.TempDir(), "state"))
	input := inputFile(t, "")
	originalInput := os.Stdin
	os.Stdin = input
	t.Cleanup(func() { os.Stdin = originalInput })
	var output, errors bytes.Buffer
	if code := run(nil, input, &output, &errors); code != 2 {
		t.Fatalf("exit code %d, expected 2 for unsupported terminal", code)
	}
}

func TestStopRequiresInteractiveConfirmationBeforeTargetLookup(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("AC_STATE_DIR", state)
	input := inputFile(t, "")
	var output, errors bytes.Buffer
	const id = "123e4567-e89b-42d3-a456-426614174000"
	if code := run([]string{"stop", id}, input, &output, &errors); code != 2 {
		t.Fatalf("non-terminal stop exit = %d, want 2", code)
	}
	entries, err := os.ReadDir(filepath.Join(state, "jobs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("stop created job-side effects before confirmation: %v", entries)
	}
}

func TestPublicUsageNamesCoordinate(t *testing.T) {
	t.Setenv("AC_STATE_DIR", filepath.Join(t.TempDir(), "state"))
	var output, diagnostics bytes.Buffer
	if code := run([]string{"unknown"}, inputFile(t, ""), &output, &diagnostics); code != 2 {
		t.Fatalf("usage exit = %d, want 2", code)
	}
	if !strings.Contains(diagnostics.String(), "usage: coordinate [") || strings.Contains(diagnostics.String(), "agent-coordinator") {
		t.Fatalf("wrong public usage: %s", diagnostics.String())
	}
}

func inputFile(t *testing.T, body string) *os.File {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stdin-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if _, err := file.WriteString(body); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestPrintListShowsUnsupportedJobs(t *testing.T) {
	var out bytes.Buffer
	printList(&out, coordinator.ListResult{Unsupported: []coordinator.UnsupportedJob{{ID: "job-1", Reason: "schema 2"}}})
	if !strings.Contains(out.String(), "job-1") || !strings.Contains(out.String(), "schema 2") {
		t.Fatalf("unsupported job hidden: %q", out.String())
	}
}

func fakeTmuxPath(t *testing.T, root string) (bin, marker string) {
	t.Helper()
	bin = filepath.Join(root, "bin")
	marker = filepath.Join(root, "tmux-ran")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\necho \"$@\" >> '"+marker+"'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return bin, marker
}

func forcePruneFailure(t *testing.T) {
	t.Helper()
	original := pruneUnreachable
	pruneUnreachable = func(*coordinator.Coordinator, context.Context) error { return errors.New("forced prune failure") }
	t.Cleanup(func() { pruneUnreachable = original })
}

func TestStartReportsPruneFailureAndStillLaunches(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AC_STATE_DIR", filepath.Join(root, "state"))
	bin, marker := fakeTmuxPath(t, root)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	forcePruneFailure(t)
	var output, diagnostics bytes.Buffer
	run([]string{"start", "example", "--cwd", root, "--task-file", "-", "--json"}, inputFile(t, "task"), &output, &diagnostics)
	if !strings.Contains(diagnostics.String(), "unreachable session prune failed: forced prune failure\n") {
		t.Fatalf("prune failure not reported: %q", diagnostics.String())
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("start did not reach tmux after the failed prune: %v", err)
	}
}

func TestStartReportsSweepFailureAndStillLaunches(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	t.Setenv("AC_STATE_DIR", state)
	if err := os.MkdirAll(filepath.Join(state, "communication"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "communication", "state.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	bin, marker := fakeTmuxPath(t, root)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	seen := recordPruneBindings(t, state)
	var output, diagnostics bytes.Buffer
	run([]string{"start", "example", "--cwd", root, "--task-file", "-", "--json"}, inputFile(t, "task"), &output, &diagnostics)
	if len(*seen) != 1 {
		t.Fatalf("prune did not run after the failed sweep: %v", *seen)
	}
	if !strings.Contains(diagnostics.String(), "ended session sweep failed: unknown or invalid communication schema\n") {
		t.Fatalf("sweep failure not reported: %q", diagnostics.String())
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("start did not reach tmux after the failed sweep: %v", err)
	}
}

func recordPruneBindings(t *testing.T, state string) *[]int {
	t.Helper()
	seen := &[]int{}
	original := pruneUnreachable
	pruneUnreachable = func(*coordinator.Coordinator, context.Context) error {
		var document struct {
			Bindings []json.RawMessage `json:"bindings"`
		}
		body, err := os.ReadFile(filepath.Join(state, "communication", "state.json"))
		if err == nil && json.Unmarshal(body, &document) == nil {
			*seen = append(*seen, len(document.Bindings))
		} else {
			*seen = append(*seen, -1)
		}
		return nil
	}
	t.Cleanup(func() { pruneUnreachable = original })
	return seen
}

func TestStartSweepsEndedManagersBeforePrune(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	t.Setenv("AC_STATE_DIR", state)
	if err := os.MkdirAll(filepath.Join(state, "communication"), 0700); err != nil {
		t.Fatal(err)
	}
	// A manager with neither lease nor disconnected process counts as ended.
	document := `{"schema":1,"protocol":1,"managers":[{"id":"123e4567-e89b-42d3-a456-426614174081","session_file":"/fixture/manager.jsonl","session_id":"manager","enabled":true}],"bindings":[{"job_id":"123e4567-e89b-42d3-a456-426614174000","manager_id":"123e4567-e89b-42d3-a456-426614174081"}],"messages":[],"seen":[]}`
	if err := os.WriteFile(filepath.Join(state, "communication", "state.json"), []byte(document), 0600); err != nil {
		t.Fatal(err)
	}
	bin, _ := fakeTmuxPath(t, root)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	seen := recordPruneBindings(t, state)
	var output, diagnostics bytes.Buffer
	run([]string{"start", "example", "--cwd", root, "--task-file", "-", "--json"}, inputFile(t, "task"), &output, &diagnostics)
	if len(*seen) != 1 || (*seen)[0] != 0 {
		t.Fatalf("prune must run once after the sweep freed the worker; bindings seen by prune = %v (%q)", *seen, diagnostics.String())
	}
}

func TestPruneCommandSweepsAndPrunes(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	t.Setenv("AC_STATE_DIR", state)
	seen := recordPruneBindings(t, state)
	var output, diagnostics bytes.Buffer
	if code := run([]string{"prune"}, inputFile(t, ""), &output, &diagnostics); code != 0 || len(*seen) != 1 {
		t.Fatalf("prune exit %d, prune calls %v: %q", code, *seen, diagnostics.String())
	}
	forcePruneFailure(t)
	diagnostics.Reset()
	if code := run([]string{"prune"}, inputFile(t, ""), &output, &diagnostics); code != 1 || !strings.Contains(diagnostics.String(), "unreachable session prune failed: forced prune failure\n") {
		t.Fatalf("failed prune exit %d: %q", code, diagnostics.String())
	}
	if err := os.MkdirAll(filepath.Join(state, "communication"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "communication", "state.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	diagnostics.Reset()
	if code := run([]string{"prune"}, inputFile(t, ""), &output, &diagnostics); code != 1 || !strings.Contains(diagnostics.String(), "ended session sweep failed: ") {
		t.Fatalf("failed sweep exit %d: %q", code, diagnostics.String())
	}
}
