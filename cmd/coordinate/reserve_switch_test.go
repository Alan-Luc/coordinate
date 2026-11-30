package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"coordinate/internal/coordinator"
)

func TestReserveSwitchRefusesWithoutReservation(t *testing.T) {
	saved := filepath.Join(t.TempDir(), "saved.jsonl")
	if err := os.WriteFile(saved, []byte(`{"type":"session","version":3,"id":"native-x","timestamp":"2026-10-29T00:00:00Z","cwd":"/tmp"}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	target := `{"id":"123e4567-e89b-42d3-a456-426614174099","session_id":"native-holder","generation":"123e4567-e89b-42d3-a456-426614174098","pane":{"boot_id":"00000000-0000-0000-0000-000000000001","pid":1,"uid":0,"start_sec":1,"start_usec":0}}`
	cases := []struct {
		name  string
		args  []string
		input string
		code  int
	}{
		{name: "unknown field", args: []string{"_reserve-switch", "--json"}, input: `{"target":` + target + `,"session_file":"` + saved + `","extra":1}`, code: 2},
		{name: "missing target", args: []string{"_reserve-switch", "--json"}, input: `{"session_file":"` + saved + `"}`, code: 2},
		{name: "relative file", args: []string{"_reserve-switch", "--json"}, input: `{"target":` + target + `,"session_file":"saved.jsonl"}`, code: 2},
		{name: "missing file", args: []string{"_reserve-switch", "--json"}, input: `{"target":` + target + `,"session_file":"/nonexistent/saved.jsonl"}`, code: 1},
		{name: "caller is not holder", args: []string{"_reserve-switch", "--json"}, input: `{"target":` + target + `,"session_file":"` + saved + `"}`, code: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "state")
			t.Setenv("AC_STATE_DIR", state)
			var output, errors bytes.Buffer
			if code := run(test.args, inputFile(t, test.input), &output, &errors); code != test.code {
				t.Fatalf("exit code %d, expected %d: %s %s", code, test.code, output.String(), errors.String())
			}
			var result coordinator.ErrorResult
			if err := json.Unmarshal(output.Bytes(), &result); err != nil || result.Error.Code == "" {
				t.Fatalf("refusal is not a structured error: %q %v", output.String(), err)
			}
			if entries, _ := os.ReadDir(filepath.Join(state, "resume-reservations")); len(entries) != 0 {
				t.Fatal("refusal wrote a reservation")
			}
		})
	}
}
