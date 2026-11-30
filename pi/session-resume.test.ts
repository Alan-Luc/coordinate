import assert from "node:assert/strict";
import { createHash, randomBytes, randomUUID } from "node:crypto";
import { lstat, mkdir, mkdtemp, realpath, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import test from "node:test";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { registerSessionControl, type ReserveSwitch } from "./session-control.ts";

async function protocol2Job() {
  const id = randomUUID();
  const root = await mkdtemp(join(await realpath(tmpdir()), "session-resume-"));
  const uid = process.getuid?.();
  assert.ok(typeof uid === "number");
  const owner = randomBytes(8).toString("hex");
  const job = join(root, "jobs", id);
  const socketRoot = join(await realpath("/tmp"), `ac-${uid}-${owner}`);
  const socketDir = join(socketRoot, id);
  const bootId = "3e322019-1073-4f52-afd0-abed9a17ce70";
  const pane = { boot_id: bootId, pid: process.pid, uid, start_sec: 1, start_usec: 0 };
  await mkdir(join(root, "jobs"), { mode: 0o700 });
  await mkdir(socketRoot, { mode: 0o700 });
  await Promise.all([job, socketDir].map((path) => mkdir(path, { mode: 0o700 })));
  await writeFile(join(root, "owner.json"), JSON.stringify({ schema: 1, token: owner }), { mode: 0o600 });
  await writeFile(join(job, "manifest.json"), JSON.stringify({ schema: 1, id, name: "resume-test", owner, cwd: root, pi: "/bin/pi", tmux: "/bin/tmux", coordinator: "/bin/coordinator", created: new Date().toISOString(), boot_id: bootId, boot_id_scheme: "darwin-boot-session-uuid", protocol: "2", socket: join(socketDir, "s") }), { mode: 0o600 });
  await writeFile(join(job, "launch.json"), JSON.stringify({ schema: 1, phase: "exec-intent", server: { ...pane, pid: process.pid + 1 }, pane }), { mode: 0o600 });
  const observation = { Executable: { Path: "/managed/file", Hash: "a".repeat(64), Size: 1, Mode: 0, UID: uid, Dev: 1, Ino: 1 }, Version: "1.5.2" };
  await writeFile(join(job, "intent.json"), JSON.stringify({ schema: 1, kind: "interactive", terminal_profile: "transparent-v1", argv_sha256: "a".repeat(64), native_pi: { Executable: "/bin/pi", Observation: observation } }), { mode: 0o600 });
  await writeFile(join(job, "role.json"), JSON.stringify({ schema: 1, role: "standalone" }), { mode: 0o600 });
  const previous = new Map(["AC_STATE_DIR", "AC_OWNER", "AC_JOB"].map((key) => [key, process.env[key]]));
  process.env.AC_STATE_DIR = root;
  process.env.AC_OWNER = owner;
  process.env.AC_JOB = id;
  const cleanup = async () => {
    for (const [key, value] of previous) { if (value === undefined) delete process.env[key]; else process.env[key] = value; }
    await rm(root, { recursive: true, force: true });
    await rm(socketRoot, { recursive: true, force: true });
  };
  return { id, root, pane, cleanup };
}

async function savedSession(root: string, sessionId: string) {
  const file = join(root, `${sessionId}.jsonl`);
  const header = `${JSON.stringify({ type: "session", version: 3, id: sessionId, timestamp: "2026-11-26T00:00:00Z", cwd: root })}\n`;
  await writeFile(file, header, { mode: 0o644 });
  const info = await lstat(file);
  const snapshot = { canonical_file: file, native_id: sessionId, cwd: root, device: info.dev, inode: info.ino, bytes: Buffer.byteLength(header), sha256: createHash("sha256").update(header).digest("hex") };
  return { file, snapshot, context: { cwd: root, sessionManager: { getSessionId: () => sessionId, getSessionFile: () => file } } };
}

function durableReserver(root: string, snapshot: object): ReserveSwitch {
  return async (request) => {
    const operation = randomUUID();
    await mkdir(join(root, "resume-reservations"), { mode: 0o700 }).catch(() => undefined);
    await writeFile(join(root, "resume-reservations", `${operation}.json`), JSON.stringify({ schema: 1, operation_id: operation, target: snapshot, phase: "reserved", switch: { holder: request.target } }), { mode: 0o600 });
    return snapshot;
  };
}

function harness(reserveSwitch?: ReserveSwitch) {
  const listeners = new Map<string, (...args: unknown[]) => unknown>();
  const pi: Pick<ExtensionAPI, "on" | "sendUserMessage"> = {
    on(event, listener) {
      listeners.set(event, (...args) => Reflect.apply(listener, undefined, args));
      return () => { listeners.delete(event); };
    },
    sendUserMessage() {},
  };
  const controller = registerSessionControl(pi, reserveSwitch);
  const emit = async (event: string, ...args: unknown[]) => listeners.get(event)?.(...args);
  return { controller, emit };
}

function ui(answer: string | undefined) {
  const prompts: string[] = [];
  const notifications: string[] = [];
  return { prompts, notifications, hasUI: true, ui: { input: async (title: string) => { prompts.push(title); return answer; }, notify: (message: string) => { notifications.push(message); } } };
}

test("confirmed in-Pi resume reserves the target and activates control only on the reserved session", async () => {
  const job = await protocol2Job();
  try {
    const current = await savedSession(job.root, "current-session");
    const target = await savedSession(job.root, "target-session");
    const requests: unknown[] = [];
    const reserve = durableReserver(job.root, target.snapshot);
    const { controller, emit } = harness(async (request) => { requests.push(request); return reserve(request); });
    await emit("session_start", { reason: "startup" }, current.context);
    const before = controller.status();
    assert.ok(before);
    const dialog = ui("RESUME");
    assert.equal(await emit("session_before_switch", { reason: "resume", targetSessionFile: target.file }, { ...current.context, ...dialog }), undefined);
    assert.deepEqual(requests, [{ target: { id: job.id, session_id: "current-session", generation: before.generation, pane: job.pane }, session_file: target.file }]);
    assert.match(dialog.prompts[0] ?? "", /target-session/);
    assert.match(dialog.prompts[0] ?? "", new RegExp(job.root.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")));
    await emit("session_shutdown");
    const reloaded = harness(durableReserver(job.root, target.snapshot));
    await reloaded.emit("session_start", { reason: "resume" }, target.context);
    assert.equal(controller.status(), undefined);
    assert.equal(reloaded.controller.status()?.session_id, "target-session", "Pi reloads extensions on switch; the reservation must survive the reload");
    await reloaded.emit("session_shutdown");
  } finally { await job.cleanup(); }
});

test("resumed session that differs from the reservation stays uncontrollable", async () => {
  const job = await protocol2Job();
  try {
    const current = await savedSession(job.root, "current-session");
    const target = await savedSession(job.root, "target-session");
    const unreserved = await savedSession(job.root, "unreserved-session");
    const { controller, emit } = harness(durableReserver(job.root, target.snapshot));
    await emit("session_start", { reason: "startup" }, current.context);
    assert.equal(await emit("session_before_switch", { reason: "resume", targetSessionFile: target.file }, { ...current.context, ...ui("RESUME") }), undefined);
    await emit("session_shutdown");
    await emit("session_start", { reason: "resume" }, { ...target.context, cwd: join(job.root, "jobs") });
    assert.equal(controller.status(), undefined, "cwd override must not activate control");
    await emit("session_start", { reason: "resume" }, unreserved.context);
    assert.equal(controller.status(), undefined, "an unreserved resumed session must not activate control");
  } finally { await job.cleanup(); }
});

for (const [name, answer, reserve, expectedNotice] of [
  ["declined confirmation", "resume", async () => { throw new Error("must not reserve"); }, /cancelled/i],
  ["dismissed confirmation", undefined, async () => { throw new Error("must not reserve"); }, /cancelled/i],
  ["coordinator refusal", "RESUME", async () => { throw new Error("saved session conflicts with an owned current holder"); }, /owned current holder/],
  ["malformed reservation", "RESUME", async () => ({ canonical_file: "relative" }), /refused/i],
] as const) {
  test(`in-Pi resume cancels on ${name} and keeps the current session controllable`, async () => {
    const job = await protocol2Job();
    try {
      const current = await savedSession(job.root, "current-session");
      const target = await savedSession(job.root, "target-session");
      const { controller, emit } = harness(reserve);
      await emit("session_start", { reason: "startup" }, current.context);
      const generation = controller.status()?.generation;
      const dialog = ui(answer);
      assert.deepEqual(await emit("session_before_switch", { reason: "resume", targetSessionFile: target.file }, { ...current.context, ...dialog }), { cancel: true });
      assert.match(dialog.notifications.join("\n"), expectedNotice);
      assert.equal(controller.status()?.generation, generation);
      await emit("session_shutdown");
    } finally { await job.cleanup(); }
  });
}

test("in-Pi resume cancels without UI or without a coordinator reserver", async () => {
  const job = await protocol2Job();
  try {
    const current = await savedSession(job.root, "current-session");
    const target = await savedSession(job.root, "target-session");
    let reserved = false;
    const withReserver = harness(async () => { reserved = true; return target.snapshot; });
    await withReserver.emit("session_start", { reason: "startup" }, current.context);
    assert.deepEqual(await withReserver.emit("session_before_switch", { reason: "resume", targetSessionFile: target.file }, { ...current.context, hasUI: false }), { cancel: true });
    assert.equal(reserved, false);
    await withReserver.emit("session_shutdown");
    const withoutReserver = harness();
    await withoutReserver.emit("session_start", { reason: "startup" }, current.context);
    assert.deepEqual(await withoutReserver.emit("session_before_switch", { reason: "resume", targetSessionFile: target.file }, { ...current.context, ...ui("RESUME") }), { cancel: true });
    await withoutReserver.emit("session_shutdown");
  } finally { await job.cleanup(); }
});
