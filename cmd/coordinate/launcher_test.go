package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/creack/pty"
)

func TestKittyEligibilityUsesTTYIdentityNotGeometry(t *testing.T) {
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer terminal.Close()
	if err := pty.Setsize(terminal, &pty.Winsize{}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("KITTY_WINDOW_ID", "fixture")
	t.Setenv("TMUX", "")
	if !kittyEligible(terminal, terminal) {
		t.Fatal("a Kitty TTY with unavailable geometry must not silently bypass persistence")
	}
	var redirected bytes.Buffer
	if kittyEligible(terminal, &redirected) {
		t.Fatal("redirected output wrapped")
	}
	t.Setenv("TMUX", "/test/socket,1,0")
	if kittyEligible(terminal, terminal) {
		t.Fatal("nested tmux wrapped")
	}
}

func TestLaunchFeaturesDoNotOpenState(t *testing.T) {
	state := filepath.Join(t.TempDir(), "must-not-exist")
	t.Setenv("AC_STATE_DIR", state)
	var output, diagnostic bytes.Buffer
	if code := run([]string{"_features", "--json"}, os.Stdin, &output, &diagnostic); code != 0 {
		t.Fatalf("features exit %d: %s", code, diagnostic.String())
	}
	var result struct {
		Features struct {
			InteractiveLaunch int    `json:"interactive_launch"`
			TerminalProfile   string `json:"terminal_profile"`
			ManagerHost       int    `json:"manager_host"`
			PendingManager    int    `json:"pending_manager"`
		} `json:"features"`
	}
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Features.InteractiveLaunch != 1 || result.Features.TerminalProfile != "transparent-v1" || result.Features.ManagerHost != 1 || result.Features.PendingManager != 1 {
		t.Fatalf("unexpected features: %s", output.String())
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("feature probe touched state: %v", err)
	}
}

func TestPiNativePassthroughPreservesProcessContract(t *testing.T) {
	if os.Getenv("TEST_PI_PASSTHROUGH_CHILD") == "1" {
		os.Exit(run([]string{"pi", "--json", "", "literal $(touch malicious)", "@image.png"}, os.Stdin, os.Stdout, os.Stderr))
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "state")
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	// The synthetic native executable reports exact argv without any Pi startup.
	fixture := "#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$TEST_NATIVE_CONFIG\"\nprintf '<%s>\\n' \"$@\"\nexit 23\n"
	if err := os.WriteFile(filepath.Join(bin, "pi"), []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPiNativePassthroughPreservesProcessContract$")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TEST_PI_PASSTHROUGH_CHILD=1", "COORDINATE_PI=", "PATH="+bin, "AC_STATE_DIR="+state, "TEST_NATIVE_CONFIG=retained", "TERM=xterm-kitty", "KITTY_WINDOW_ID=fixture")
	output, err := cmd.CombinedOutput()
	var code int
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	}
	if code != 23 {
		t.Fatalf("native exit %d, want23: %s (%v)", code, output, err)
	}
	actual := bytes.Split(bytes.TrimSuffix(output, []byte("\n")), []byte("\n"))
	expected := [][]byte{[]byte(root), []byte("retained"), []byte("<--json>"), []byte("<>"), []byte("<literal $(touch malicious)>"), []byte("<@image.png>")}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("native process contract changed: %q", output)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("passthrough created coordinator state: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "malicious")); !os.IsNotExist(err) {
		t.Fatalf("argv was shell evaluated: %v", err)
	}
}

func TestCoordinatePiEnvironmentSelectsNativeExecutable(t *testing.T) {
	if os.Getenv("TEST_COORDINATE_PI_CHILD") == "1" {
		os.Exit(run([]string{"pi", "--version"}, os.Stdin, os.Stdout, os.Stderr))
	}
	root := t.TempDir()
	selected := filepath.Join(root, "pi-bolt")
	if err := os.WriteFile(selected, []byte("#!/bin/sh\necho selected-native\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, native string
		wantCode     int
		wantOutput   string
	}{
		{name: "selected", native: "pi-bolt", wantCode: 0, wantOutput: "selected-native"},
		{name: "self recursion", native: self, wantCode: 1, wantOutput: "resolves to coordinator"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestCoordinatePiEnvironmentSelectsNativeExecutable$")
			cmd.Env = append(os.Environ(), "TEST_COORDINATE_PI_CHILD=1", "PATH="+root, "COORDINATE_PI="+test.native, "TERM=xterm-kitty", "KITTY_WINDOW_ID=fixture")
			output, err := cmd.CombinedOutput()
			code := 0
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			}
			if code != test.wantCode || !bytes.Contains(output, []byte(test.wantOutput)) {
				t.Fatalf("exit %d, output %q", code, output)
			}
		})
	}
}

func TestExitTranscriptShowsOnlyResumeHintAfterCleanExit(t *testing.T) {
	transcript := "old scrollback\nPi TUI frame\n\nTo resume this session:\npi-bolt --session abc\n\n\nPane is dead (status 0)\n"
	cases := []struct {
		name       string
		status     int
		transcript string
		want       string
	}{
		{"clean exit keeps hint", 0, transcript, "To resume this session:\npi-bolt --session abc"},
		{"clean exit without hint is silent", 0, "old scrollback\nPane is dead\n", ""},
		{"failed exit keeps diagnostics", 3, "boom\n", "boom\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exitTranscript(tc.status, tc.transcript); got != tc.want {
				t.Fatalf("exitTranscript() = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestPiReportsPruneFailureAndStillLaunches(t *testing.T) {
	if os.Getenv("TEST_PI_PRUNE_CHILD") == "1" {
		forcePruneFailure(t)
		os.Exit(run([]string{"pi"}, os.Stdin, os.Stdout, os.Stderr))
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin, marker := fakeTmuxPath(t, root)
	launcher := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo '1.5.2 (fixture)'; exit 0; fi\nexec node \"${0%/*}/entry.js\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "pi"), []byte(launcher), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "entry.js"), []byte("process.exit(0)\n"), 0700); err != nil {
		t.Fatal(err)
	}
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	if err := pty.Setsize(terminal, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, master) }()
	var diagnostics bytes.Buffer
	cmd := exec.Command(os.Args[0], "-test.run=^TestPiReportsPruneFailureAndStillLaunches$")
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, &diagnostics
	cmd.Env = append(os.Environ(), "TEST_PI_PRUNE_CHILD=1", "COORDINATE_PI=", "PATH="+bin+":/usr/bin:/bin", "AC_STATE_DIR="+filepath.Join(root, "state"), "TERM=xterm-kitty", "KITTY_WINDOW_ID=fixture", "TMUX=")
	runErr := cmd.Run()
	_ = terminal.Close()
	if !strings.Contains(diagnostics.String(), "unreachable session prune failed: forced prune failure\n") {
		t.Fatalf("prune failure not reported (%v): %q", runErr, diagnostics.String())
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("pi launch did not reach tmux after the failed prune (%v): %v: %q", runErr, err, diagnostics.String())
	}
}
