package coordinator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"coordinate/internal/pilaunch"
)

func TestPruneUnreachableEndsOnlyUnboundVerifiedLostSockets(t *testing.T) {
	tmuxPath, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux unavailable")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node unavailable for managed-layout fixture")
	}
	root, err := canonicalCwd(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stop := filepath.Join(root, "stop")
	t.Setenv("ROLE_FIXTURE_STOP", stop)
	t.Setenv("ROLE_FIXTURE_READY", filepath.Join(root, "ready"))
	managed := interactiveManagedFixture(t)
	fixture := "#!/usr/bin/env node\n" + `const fs=require('node:fs'); setInterval(()=>{if(fs.existsSync(process.env.ROLE_FIXTURE_STOP))process.exit(0)},25);`
	if err := os.WriteFile(interactiveEntryPath(managed), []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	managed, err = pilaunch.ObserveManaged(managed.Executable)
	if err != nil {
		t.Fatal(err)
	}
	s, err := openStore(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := &Coordinator{store: s, options: Options{Executable: self, TmuxPath: tmuxPath}}
	start := func() (Manifest, Launch) {
		facts, err := c.StartInteractive(t.Context(), root, []string{}, managed)
		if err != nil {
			t.Fatal(err)
		}
		m, l, err := s.load(facts.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = os.WriteFile(stop, []byte("stop"), 0600)
			if status, err := compareProcess(*l.Server); err == nil && status == ProcessAlive {
				_ = syscall.Kill(l.Server.PID, syscall.SIGTERM)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = forgetTestJob(ctx, c, m.ID)
		})
		waitLaunch(t, c, m.ID, "submitted")
		return m, l
	}
	pruned, prunedLaunch := start()
	live, _ := start()
	bound, boundLaunch := start()
	changed, changedLaunch := start()

	for _, m := range []Manifest{pruned, bound, changed} {
		if err := os.Remove(m.Socket); err != nil {
			t.Fatal(err)
		}
	}
	waitLaunch(t, c, pruned.ID, "unreachable")
	waitLaunch(t, c, bound.ID, "unreachable")
	state, err := c.communicationLoad()
	if err != nil {
		t.Fatal(err)
	}
	state.Managers = append(state.Managers, CommunicationManager{ID: "123e4567-e89b-42d3-a456-426614174081", SessionFile: "/fixture/other.jsonl", SessionID: "other"})
	state.Bindings = append(state.Bindings, CommunicationBinding{JobID: bound.ID, ManagerID: state.Managers[0].ID})
	if err := c.communicationSave(state); err != nil {
		t.Fatal(err)
	}
	forged := changedLaunch
	forgedServer := *changedLaunch.Server
	forgedServer.StartSec--
	forged.Server = &forgedServer
	if err := writeJSON(filepath.Join(s.root, "jobs", changed.ID), "launch.json", forged); err != nil {
		t.Fatal(err)
	}
	// The forged birth time reads as an ended server, so facts() must stop the prune before repairSocket.
	waitLaunch(t, c, changed.ID, "lost-terminal")

	if err := c.PruneUnreachable(t.Context()); err != nil {
		t.Logf("prune reported: %v", err)
	}

	waitLaunch(t, c, pruned.ID, "exited")
	if status, err := compareProcess(*prunedLaunch.Server); err != nil || status != ProcessEnded {
		t.Fatalf("pruned server status = %v %v", status, err)
	}
	if facts, err := c.DoctorID(t.Context(), live.ID); err != nil || facts.Launch != "submitted" {
		t.Fatalf("live job after prune = %+v %v", facts, err)
	}
	if facts, err := c.DoctorID(t.Context(), bound.ID); err != nil || facts.Launch != "unreachable" {
		t.Fatalf("bound job after prune = %+v %v", facts, err)
	}
	for name, identity := range map[string]ProcessIdentity{"bound": *boundLaunch.Server, "identity-changed": *changedLaunch.Server} {
		if status, err := compareProcess(identity); err != nil || status != ProcessAlive {
			t.Fatalf("%s server was signalled: %v %v", name, status, err)
		}
		if _, err := os.Lstat(map[string]Manifest{"bound": bound, "identity-changed": changed}[name].Socket); err == nil {
			t.Fatalf("%s socket was repaired", name)
		}
	}
}

func waitLaunch(t *testing.T, c *Coordinator, id, want string) {
	t.Helper()
	var facts JobFacts
	var err error
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if facts, err = c.DoctorID(context.Background(), id); err == nil && facts.Launch == want {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("job %s launch = %+v %v; want %s", id, facts, err, want)
}
