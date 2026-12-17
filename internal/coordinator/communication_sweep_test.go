package coordinator

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	sweepManagerID = "123e4567-e89b-42d3-a456-426614174081"
	sweepWorkerID  = "123e4567-e89b-42d3-a456-426614174000"
	sweepMessageID = "123e4567-e89b-42d3-a456-426614174003"
	sweepLeaseGen  = "123e4567-e89b-42d3-a456-426614174002"
)

func sweepStore(t *testing.T) *Coordinator {
	t.Helper()
	s, err := openStore(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	return &Coordinator{store: s}
}

func exitedIdentity(t *testing.T) ProcessIdentity {
	t.Helper()
	child := exec.Command("/bin/sleep", "0")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	identity, err := identifyProcess(child.Process.Pid)
	if err != nil {
		_ = child.Wait()
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	return identity
}

func liveIdentity(t *testing.T) ProcessIdentity {
	t.Helper()
	identity, err := identifyProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	return identity
}

// The worker is a stale-boot preexec record, so Forget treats it as exited.
func writeExitedWorker(t *testing.T, c *Coordinator, id string) {
	t.Helper()
	socket, err := c.store.socket(id, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(filepath.Dir(socket))) })
	jobDir := filepath.Join(c.store.root, "jobs", id)
	if err := os.Mkdir(jobDir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{Schema: SchemaVersion, ID: id, Name: "worker", Owner: c.store.token, Cwd: t.TempDir(), Pi: "/bin/true", Tmux: "/bin/true", Coordinator: "/bin/true", BootID: "00000000-0000-0000-0000-000000000000", BootIDScheme: BootIdentityScheme, Protocol: ProtocolVersion, Socket: socket}
	if err := writeJSON(jobDir, "manifest.json", manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(jobDir, "launch.json", Launch{Schema: SchemaVersion, Phase: "preexec"}); err != nil {
		t.Fatal(err)
	}
	if err := writeBytes(jobDir, "initial-task.txt", []byte("task")); err != nil {
		t.Fatal(err)
	}
	lock, err := privateFile(filepath.Join(jobDir, "launch.lock"), os.O_RDWR|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	_ = lock.Close()
}

func saveSweepState(t *testing.T, c *Coordinator, manager CommunicationManager, messages ...CommunicationMessage) {
	t.Helper()
	if messages == nil {
		messages = []CommunicationMessage{}
	}
	state := communicationState{Schema: 1, Protocol: CommunicationProtocol, Managers: []CommunicationManager{manager}, Bindings: []CommunicationBinding{{JobID: sweepWorkerID, ManagerID: manager.ID}}, Messages: messages, Seen: []communicationSeen{}}
	if err := c.communicationSave(state); err != nil {
		t.Fatal(err)
	}
}

func sweepAndLoad(t *testing.T, c *Coordinator) communicationState {
	t.Helper()
	if err := c.SweepEndedSessions(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	state, err := c.communicationLoad()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Managers) != 1 || state.Managers[0].ID != sweepManagerID {
		t.Fatalf("sweep must keep the manager record: %+v", state.Managers)
	}
	return state
}

func TestSweepDisablesEndedManagerAndFreesIdleWorker(t *testing.T) {
	reusedPID := liveIdentity(t)
	reusedPID.StartUsec = (reusedPID.StartUsec + 1) % 1_000_000
	cases := map[string]CommunicationManager{
		"exited lease":             {Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: exitedIdentity(t)}},
		"lease PID reused":         {Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: reusedPID}},
		"disconnected then exited": {DisconnectedProcess: ptr(exitedIdentity(t))},
		"legacy nil lease":         {},
	}
	for name, manager := range cases {
		t.Run(name, func(t *testing.T) {
			c := sweepStore(t)
			writeExitedWorker(t, c, sweepWorkerID)
			target := resumeFixture(t, filepath.Join(t.TempDir(), "manager"), "manager-session")
			manager.ID, manager.SessionFile, manager.SessionID, manager.Enabled = sweepManagerID, target.CanonicalFile, target.NativeID, true
			saveSweepState(t, c, manager)
			state := sweepAndLoad(t, c)
			if state.Managers[0].Enabled {
				t.Fatal("ended manager stayed enabled")
			}
			if len(state.Bindings) != 0 {
				t.Fatalf("idle worker stayed bound: %+v", state.Bindings)
			}
			if err := c.rejectOwnedHolders(target, nil); err == nil {
				t.Fatal("swept manager conversation lost its resume exclusion")
			}
			if err := c.Forget(context.Background(), sweepWorkerID, true); err != nil {
				t.Fatalf("freed exited worker could not be forgotten: %v", err)
			}
		})
	}
}

func TestSweepKeepsWorkerWithOpenQuestionBound(t *testing.T) {
	c := sweepStore(t)
	question := CommunicationMessage{MessageID: sweepMessageID, ManagerID: sweepManagerID, Source: SessionTarget{ID: sweepWorkerID, SessionID: "worker", Generation: sweepLeaseGen, Pane: liveIdentity(t)}, Kind: "question", Text: "pending?", CreatedAt: time.Now().UnixMilli()}
	saveSweepState(t, c, CommunicationManager{ID: sweepManagerID, SessionFile: "/fixture/manager.jsonl", SessionID: "manager", Enabled: true, Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: exitedIdentity(t)}}, question)
	state := sweepAndLoad(t, c)
	if state.Managers[0].Enabled {
		t.Fatal("ended manager stayed enabled")
	}
	if len(state.Bindings) != 1 || state.Bindings[0].JobID != sweepWorkerID {
		t.Fatalf("worker with an open question was released: %+v", state.Bindings)
	}
}

func TestSweepLeavesLiveOrUnknownManagersUnchanged(t *testing.T) {
	unknown := liveIdentity(t)
	unknown.BootID = "1791325452.900746"
	cases := map[string]CommunicationManager{
		"live lease":                {Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: liveIdentity(t)}},
		"unknown lease":             {Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: unknown}},
		"disconnected process live": {DisconnectedProcess: ptr(liveIdentity(t))},
		"disconnected unknown":      {DisconnectedProcess: &unknown},
	}
	for name, manager := range cases {
		t.Run(name, func(t *testing.T) {
			c := sweepStore(t)
			manager.ID, manager.SessionFile, manager.SessionID, manager.Enabled = sweepManagerID, "/fixture/manager.jsonl", "manager", true
			saveSweepState(t, c, manager)
			state := sweepAndLoad(t, c)
			if !state.Managers[0].Enabled || len(state.Bindings) != 1 {
				t.Fatalf("live or unknown manager was swept: %+v %+v", state.Managers, state.Bindings)
			}
		})
	}
}

func TestDisconnectRecordsProcessAndSweepWaitsForItToEnd(t *testing.T) {
	c, caller := communicationFixture(t)
	parentPID := os.Getppid()
	if _, err := c.Communication(context.Background(), CommunicationRequest{Protocol: CommunicationProtocol, Action: "enroll", Caller: &caller}, parentPID); err != nil {
		t.Fatal(err)
	}
	result, err := c.Communication(context.Background(), CommunicationRequest{Protocol: CommunicationProtocol, Action: "disconnect", Caller: &caller}, parentPID)
	if err != nil {
		t.Fatal(err)
	}
	// pi/manager.ts validates the manager result against a strict schema.
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "disconnected_process") || result.Manager == nil || result.Manager.Lease != nil {
		t.Fatalf("disconnect response changed the manager protocol: %s", encoded)
	}
	state, err := c.communicationLoad()
	if err != nil {
		t.Fatal(err)
	}
	saved := state.Managers[0].DisconnectedProcess
	if saved == nil || saved.PID != parentPID {
		t.Fatalf("disconnect did not record the exact lease process: %+v", state.Managers[0])
	}
	state.Bindings = []CommunicationBinding{{JobID: sweepWorkerID, ManagerID: state.Managers[0].ID}}
	if err := c.communicationSave(state); err != nil {
		t.Fatal(err)
	}
	if err := c.SweepEndedSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state, err = c.communicationLoad(); err != nil {
		t.Fatal(err)
	}
	if !state.Managers[0].Enabled || len(state.Bindings) != 1 {
		t.Fatalf("manager disconnected by a live process was swept: %+v %+v", state.Managers, state.Bindings)
	}

	state.Managers[0].DisconnectedProcess.StartUsec = (saved.StartUsec + 1) % 1_000_000
	if err := c.communicationSave(state); err != nil {
		t.Fatal(err)
	}
	if err := c.SweepEndedSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Communication(context.Background(), CommunicationRequest{Protocol: CommunicationProtocol, Action: "reconnect", Caller: &caller}, parentPID); err != nil {
		t.Fatalf("swept manager could not reconnect: %v", err)
	}
	if state, err = c.communicationLoad(); err != nil {
		t.Fatal(err)
	}
	m := state.Managers[0]
	if len(state.Managers) != 1 || m.Enabled || m.DisconnectedProcess != nil || m.Lease == nil || m.Lease.Process.PID != parentPID || len(state.Bindings) != 0 {
		t.Fatalf("reconnect after sweep: %+v bindings %+v", m, state.Bindings)
	}
}

func TestSweepReportsCorruptCommunicationState(t *testing.T) {
	c := sweepStore(t)
	directory := filepath.Join(c.store.root, "communication")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "state.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.SweepEndedSessions(context.Background()); err == nil {
		t.Fatal("sweep ignored corrupt communication state")
	}
}

func ptr[T any](value T) *T { return &value }

// writeLaunchedWorker records an exec-intent worker with no socket, so facts() classifies it from process identities alone.
func writeLaunchedWorker(t *testing.T, c *Coordinator, id string, server, pane ProcessIdentity) {
	t.Helper()
	socket, err := c.store.socket(id, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(filepath.Dir(socket))) })
	jobDir := filepath.Join(c.store.root, "jobs", id)
	if err := os.Mkdir(jobDir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{Schema: SchemaVersion, ID: id, Name: "worker", Owner: c.store.token, Cwd: t.TempDir(), Pi: "/usr/bin/false", Tmux: "/usr/bin/false", Coordinator: "/usr/bin/false", BootID: pane.BootID, BootIDScheme: BootIdentityScheme, Protocol: ProtocolVersion, Socket: socket}
	if err := writeJSON(jobDir, "manifest.json", manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(jobDir, "launch.json", Launch{Schema: SchemaVersion, Phase: "exec-intent", Server: &server, Pane: &pane}); err != nil {
		t.Fatal(err)
	}
}

func TestSweepFreesExitedWorkerFromLiveManager(t *testing.T) {
	ended := exitedIdentity(t)
	question := CommunicationMessage{MessageID: sweepMessageID, ManagerID: sweepManagerID, Source: SessionTarget{ID: sweepWorkerID, SessionID: "worker", Generation: sweepLeaseGen, Pane: ended}, Kind: "question", Text: "pending?", CreatedAt: time.Now().UnixMilli()}
	cases := []struct {
		name         string
		server       ProcessIdentity
		messages     []CommunicationMessage
		launch       string
		wantReleased bool
	}{
		{"exited idle worker", ended, nil, "exited", true},
		{"exited worker with open question", ended, []CommunicationMessage{question}, "exited", false},
		{"unreachable worker", liveIdentity(t), nil, "unreachable", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := sweepStore(t)
			writeLaunchedWorker(t, c, sweepWorkerID, tc.server, ended)
			m, l, err := c.store.load(sweepWorkerID)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.facts(context.Background(), m, l).Launch; got != tc.launch {
				t.Fatalf("fixture launch = %s, want %s", got, tc.launch)
			}
			saveSweepState(t, c, CommunicationManager{ID: sweepManagerID, SessionFile: "/fixture/manager.jsonl", SessionID: "manager", Enabled: true, Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: liveIdentity(t)}}, tc.messages...)
			state := sweepAndLoad(t, c)
			if !state.Managers[0].Enabled {
				t.Fatal("live manager was disabled")
			}
			if released := len(state.Bindings) == 0; released != tc.wantReleased {
				t.Fatalf("released = %v, want %v: %+v", released, tc.wantReleased, state.Bindings)
			}
		})
	}
}

func TestSweepKeepsStartingWorkerBound(t *testing.T) {
	c := sweepStore(t)
	writeExitedWorker(t, c, sweepWorkerID)
	saveSweepState(t, c, CommunicationManager{ID: sweepManagerID, SessionFile: "/fixture/manager.jsonl", SessionID: "manager", Enabled: true, Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: liveIdentity(t)}})
	if state := sweepAndLoad(t, c); len(state.Bindings) != 1 {
		t.Fatalf("starting worker was released: %+v", state.Bindings)
	}
}

func TestSweepDoesNotHoldRegistryLockOnHungTmux(t *testing.T) {
	c := sweepStore(t)
	ended := exitedIdentity(t)
	writeLaunchedWorker(t, c, sweepWorkerID, ended, ended)
	m, _, err := c.store.load(sweepWorkerID)
	if err != nil {
		t.Fatal(err)
	}
	hung := filepath.Join(t.TempDir(), "tmux")
	if err := os.WriteFile(hung, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	m.Tmux = hung
	if err := writeJSON(filepath.Join(c.store.root, "jobs", sweepWorkerID), "manifest.json", m); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", m.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	saveSweepState(t, c, CommunicationManager{ID: sweepManagerID, SessionFile: "/fixture/manager.jsonl", SessionID: "manager", Enabled: true, Lease: &CommunicationLease{Generation: sweepLeaseGen, Process: liveIdentity(t)}})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.SweepEndedSessions(ctx) }()
	time.Sleep(300 * time.Millisecond)
	lockCtx, lockCancel := context.WithTimeout(context.Background(), time.Second)
	defer lockCancel()
	unlock, err := c.store.lock(lockCtx, "registry.lock")
	if err != nil {
		t.Fatalf("sweep held registry.lock while tmux hung: %v", err)
	}
	unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("sweep did not bound the hung tmux query")
	}
	state, err := c.communicationLoad()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Bindings) != 1 {
		t.Fatalf("worker with an unanswered tmux query was released: %+v", state.Bindings)
	}
}
