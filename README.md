# Coordinate

## Renaming an existing installation

Build `bin/coordinate` from `cmd/coordinate`, then update the CLI on PATH and the
Pi package together. Reload/restart Pi only when you choose to activate the new
`coordinate` tool and `/coordinate` command; no old-name aliases are registered.
Keep the old installed `agent-coordinator` executable at its recorded absolute
path while existing jobs or a loaded old extension still reference it. Do not
replace that binary or restart jobs just for this rename.

State stays under `agent-coordinator` with the same `AC_STATE_DIR`, environment,
manifest keys, sockets, ownership proofs and task envelope. No migration is
needed. Renaming the GitHub repository, moving the checkout and updating personal
package paths or shell aliases are separate operator actions.

A local macOS CLI and Bubble Tea dashboard for independent native Pi sessions.
Each job has its own hidden tmux server. Closing the dashboard does not stop an
established session; restarting it discovers existing jobs.

## Prerequisites and build

- macOS, Go 1.27+, tmux 3.5+, and native Pi on `PATH`.
- An ordinary terminal outside tmux for native Enter/full-screen CLI Observe.
  Listing, starting jobs and read-only dashboard capture also work inside tmux.
- Node 22.19+ for the optional Pi extension and CLI resume picker (development tests use Node 24).

```sh
go build -o bin/coordinate ./cmd/coordinate
export PATH="$PWD/bin:$PATH"
coordinate
```

The coordinator executable must have an absolute path containing only letters,
digits, `_`, `.`, `/`, and `-`, to avoid tmux command-parser ambiguity.

## Start interactive Pi with an independent lifetime

```sh
coordinate pi
coordinate pi --model MODEL @image.png
```

In an ordinary Kitty shell, this starts Pi in a private owned terminal runtime.
Closing that Kitty client leaves the same Pi running; open `coordinate`
from another ordinary Kitty shell and press Enter to reconnect. You do not need
any tmux commands. Kitty still owns its windows, tabs and splits. This applies
only to future wrapped starts, not already-running unwrapped Pi.

Activation is opt-in. After building and separately enabling the compatible Pi
extension, you can add this interactive-shell alias yourself:

```sh
alias pi='/absolute/path/to/coordinate pi'
```

No installer changes your shell, Pi, Kitty or global tmux settings. Roll back by
removing that alias (`unalias pi` in the current shell); retained jobs stay
available through coordinator. `command pi` explicitly bypasses the wrapper.
Scripts and absolute native invocations are outside its persistence guarantees.

Support limits:
- Wrapped invocation requires Kitty TTY input/output, an owner-controlled Pi
  executable that answers `--version`, and supported native argument grammar.
  `COORDINATE_PI` selects the executable (default `pi`; for example `pi-bolt`).
  Coordinate hashes it at launch and refuses if it changes before exec. Unknown extension
  flags, startup continue/IDs/fork and malformed arguments refuse before creating
  coordinator state. Resume supports only the forms described below.
- Noninteractive/piped modes, help/version and maintenance commands execute Pi
  directly. `--api-key`, `--no-session` and `--no-extensions`/`-ne` also bypass;
  they do not create a retained manageable runtime.
- Original-client F12 and Ctrl+Z reach Pi. Coordinate Enter reserves F12 Return
  for detaching only that client. Ctrl+Z stops Pi rather than returning to a shell;
  use coordinator Continue from another ordinary window to recover.
- Pi conversation/tool-output scrolling and file/clipboard image input are
  required. Inline image previews and identical Kitty raw-terminal history are
  not provided; generated image paths can be opened in macOS Preview.
- Missing/stale compatible adapter status means terminal-only/control-unverified:
  Enter and native quit remain available, but manage/adopt/message refuse. No
  automatic reload or replacement Pi is launched.
- Taskless `manage on` waits for a deliberately persisted conversation before
  enrollment/delivery. Manager-host identity stays reserved even after manage-off;
  that runtime cannot later become another manager's worker.
- The hidden tmux server is reserved for Pi's two views. Tools needing tmux must
  select a separate server (`tmux -L NAME ...`); extra sessions/windows/panes in
  Pi's server make Enter/control fail closed. They are not removed automatically.
- Enter must run outside tmux, including the wrapper's hidden runtime. From a
  wrapped Pi's tools, open another ordinary Kitty window instead; no nested or
  automatic GUI attachment is attempted. In-app import remains cancelled.

Native quit really exits. A successful detach is not Pi completion; early-exit
status and bounded diagnostics are reported only after owned-process proof.
Uncertain launch/attachment leaves its UUID discoverable: inspect list/doctor,
never automatically retry or start a replacement.

## Resume a saved conversation

```sh
coordinate pi --resume
coordinate pi -r --session-dir /absolute/session-directory
coordinate pi --session ./saved-conversation.jsonl
```

With the shell alias, use `pi --resume`. The native picker supports search and
current/all-project selection. It uses a built-in theme in selection-only mode:
rename and deletion are disabled, although native deletion hints can remain.
With a Node-packaged Pi the picker uses Node on PATH. Compiled Pi such as
Pi-Bolt gets a built-in selection-only picker instead: Tab toggles all projects,
typing filters, Enter selects and Esc cancels.
Cancelling selection does not open a conversation or create coordinator state.

Resume accepts one selector and optional `--session-dir DIR`. Prompt, model,
resource and name overrides are not supported on this path. Session IDs/prefixes,
`--continue` and `--fork` remain unsupported. Native bypass is `command pi --resume`;
it does not provide the wrapper's persistence or writer checks.

Before launch, Coordinate displays the exact file, native ID and saved project.
Close every other writer of that conversation, then answer `y` in the terminal.
Coordinate refuses known active/unknown holders and concurrent reservations.
It cannot detect every unmanaged Pi or another coordinator state root. Closing a
wrapped terminal does not stop Pi: use `coordinate list` and `coordinate enter NAME`
to reconnect to a still-running session instead of opening a second writer.

Inside a wrapped Pi, native `/resume` applies the same checks. Pi asks you to
confirm with Yes or No, then Coordinate reserves the conversation before Pi opens it. A
refusal leaves the current conversation open and shows the reason. A wrapped Pi
may return to a conversation it held earlier.

Resume preserves the native ID, existing saved project directory and history;
it starts no model turn. Enrolled and formerly enrolled manager conversations
are excluded. Unsupported/legacy/malformed sessions, unsafe links/permissions,
changed files and missing saved project directories are refused, not repaired.
Validation supports v3 files up to 64 MiB, 4 MiB per line and 100,000 entries.
If launch becomes uncertain, inspect list/doctor before another attempt.

## Dashboard

A dense session table sits beside **Observe · READ ONLY** at 72×16 and above.
Wide windows add activity and agent-report columns; smaller terminals use a
compact fallback. Below 72×12, resize for full identity and recovery text.
The dashboard uses a fixed Kanagawa Ink palette. Selection uses `>` even without
color; `[INPUT]` marks an observed native prompt, `[AGENT]` an explicit agent
request, and `[?]` unknown observation.

Press **h** for centered keyboard help, then **Esc**, **h**, or **q** to close it.
**Ctrl+C** quits from either view. The compact footer keeps shared-input and
readiness/outcome guidance visible; action errors and confirmation warnings are
not hidden in help.

Live output is off by default, including when changing selection. **Enter** shows
its preview; press **Enter** again to open that same native Pi session. **o** toggles
live output. **F12 Return** detaches only your
client. Observe captures the current screen, not scrollback, without forwarding
input or resizing Pi. It preserves validated colors and basic text styles while
filtering terminal-control sequences; captured content is not an attention or
control-authority source. **o** hides only the output; selected facts and attention
remain visible. Forms show the active field and retain literal multiline drafts;
confirmations label the full target identity and never default to yes.

The dashboard refreshes automatically. Confirmed exited sessions disappear from
its active list, but their diagnostic records remain in `list`/`doctor`. Unknown
or unreachable sessions stay visible; refresh never deletes records.

For a selected compatible session, **m** composes literal steering, **s** requests
a human-confirmed graceful stop, and **X** separately confirms force-stop. A busy
Pi may defer graceful shutdown; a timeout is uncertain and never escalates.
Force-stop uses SIGKILL on the freshly verified foreground Pi group, can interrupt
writes, and may leave detached tools running. Neither stop means work succeeded.

Agent reports are labeled assertions, separate from process facts. Observed
extension dialogs and explicit agent requests flag attention independently.
Ending a dialog does not clear an agent's unresolved request. Idle is not an input
request. Startup trust prompts and dialogs outside Pi's extension observer may be
unobserved: **attention is unknown**, not an all-clear. Open the native session
to inspect. Sessions without the compatible extension cannot report/control yet;
reload them deliberately, never by an automatic restart.

## CLI

Names match `[a-z0-9][a-z0-9-]{0,47}`. Put the name **before** command options.
Directories must already exist. Tasks are nonblank UTF-8, at most 1 MiB.

```sh
printf '%s\n' 'Inspect the tests and explain what they cover.' |
  coordinate start inspect --cwd "$PWD" --task-file - --json
coordinate start another --cwd "$PWD" --task-file /private/path/task.txt
coordinate list --json
coordinate list --session-info --json
coordinate doctor inspect --json
coordinate enter inspect
coordinate observe inspect
```

Default `start`/`list`/`doctor` JSON retains the legacy response shape for running
older extensions. `list` and `doctor` accept `--session-info` to include fresh
extension reports. The current Pi tool requests that read capability and falls
back to legacy reads when an older CLI does not support it; mutations never retry.

Enter attaches to the same Pi process. Multiple writable clients can type at
once; nobody is evicted. Observe is read-only, including keyboard, paste and
mouse input, and does not resize the session. It shows the current screen, not
scrollback. **F12 Return** detaches only your client and is reserved from Pi.

`continue NAME` explicitly sends SIGCONT to the verified foreground Pi process
group after confirmation; it does not resume a conversation file.
`repair-socket NAME` confirms and signals the recorded owned live server to
restore a missing socket. Neither action proves Pi is ready or work succeeded.
Use `doctor NAME` for the next safe action.

`stop UUID` requests graceful native shutdown after terminal confirmation.
`force-stop UUID` requires its own fresh confirmation and verifies the exact
foreground process group before SIGKILL. Both target immutable UUIDs, not names.

`forget NAME` retires an unclaimed or verified ended attempt, never a live claimed
Pi process. `forget --id UUID` addresses an old retired attempt after name reuse.
Revocation fences delayed bootstraps; small UUID records and locks remain for the
installation lifetime. Unknown ownership refuses destructive operations.

`prune` runs the same cleanup as every `start` and `pi` launch. It pauses
managers whose Pi process ended and releases workers whose manager ended or whose
own job exited, unless the worker has an unresolved request. It then ends
unbound sessions whose socket was deleted. It exits 1 if either step fails.

Exit codes: `0` completed/submitted action, `1` operational failure, `2` invalid
usage/unsupported terminal, `3` duplicate name/lock timeout, `75` uncertainty.
After an uncertain launch, inspect `list`/`doctor`; **do not blindly retry**.
A live terminal or exit status zero is not task success. Readiness remains
`unverified` and task outcome `unknown`.

## Optional Pi tool

The repository is a Pi package exposing one typed `coordinate` tool that takes flat top-level arguments (`action`
plus the fields that action uses; never nest them):

```json
{"action":"spawn","cwd":".","task":"Implement ticket A in src/a/."}
{"action":"adopt","ids":["WORKER-UUID","OTHER-UUID"]}
{"action":"tell","id":"WORKER-UUID","text":"Worker B needs the new parser export."}
{"action":"tell","id":"WORKER-UUID","text":"Use option 2.","reply_to":"MESSAGE-UUID"}
{"action":"list"}
{"action":"stop","id":"WORKER-UUID"}
{"action":"tell_manager","kind":"blocker","text":"Need worker B's parser export."}
```

`spawn`, `adopt`, `tell`, `list` and `stop` are manager actions; `tell_manager`
is the worker action. Request and message IDs are generated internally.
`stop` requires native human confirmation; `force:true` is a separately
confirmed SIGKILL. Each confirmation expires after 60 seconds and returns
`confirmation_cancelled`; nothing escalates. `list` reports jobs written by an
unsupported schema or protocol under `unsupported` (id and reason) beside the
valid jobs. Model-supplied booleans are not consent, and non-interactive
stop calls are refused.

The installed CLI must be on Pi's `PATH`. Relative directories resolve against
that calling Pi session. Task and steering text go to CLI stdin, never shell
interpolation or process arguments. Tool cancellation terminates/reaps its CLI child, not an
established tmux/Pi job; an interrupted start may still have launched.

Personal installation is optional and requires your separate authorization:

```sh
pi install /absolute/path/to/coordinate
```

Then reload/restart Pi. Loading without a session only registers capabilities.
A verified managed job starts its private controller at native session startup;
unmanaged or inherited descendant sessions cannot claim another job's endpoint.
The tool exposes no terminal attachment, cleanup or automated approvals.
Native project trust, hooks and approval/question UI remain authoritative.
A send receipt means only that the native message API was invoked, not that the
model received, acted on or completed it. A lost response is uncertain: inspect
the target, never automatically retry. Pending controls are fenced to the native
session/runtime generation, not merely a reusable name. Tool arguments are
recorded in Pi's transcript; this is **not** a secret-input channel.

## Manager communication

Tell any persisted interactive Pi to spawn or take over sessions. The first
`spawn` or `adopt` makes that conversation a manager without a prompt. Spawned
workers are associated before launch and receive a short worker protocol ahead
of their task. `adopt` takes unclaimed workers, and workers whose manager has
exited, without a prompt. It refuses workers owned by a live manager. The
manager shows a notice naming each adopted worker, and each worker is told which
manager adopted it. New, forked and cloned conversations do not inherit
enrollment.

Slash commands remain for explicit control:

```text
/coordinate manage on
/coordinate adopt WORKER-UUID
/coordinate release WORKER-UUID
/coordinate manage off
/coordinate reports
```

A managed worker uses `tell_manager` for a `question`, `blocker` or `result`.
When a managed worker goes idle without publishing a result since its last
prompt, its final answer is forwarded as a `result` automatically, truncated to
4 KiB. Caller and manager identity come from the adapter, not model arguments.
Unassigned workers receive an error, not a claim that Alan was notified.

The open manager checks for worker messages every two seconds. New messages are
batched into attributed follow-up notices and acknowledged once injected: idle
Pi starts a turn; busy Pi queues behind its current work. Worker text is **not
Alan's instruction or permission**. The manager answers with `tell` and
`reply_to`, which replies to and resolves that message. When one worker needs a
change owned by another, the manager forwards it with `tell`. Replies cannot
answer native consent dialogs: enter that worker session when actual native
interaction is needed.

Persistence means the backend saved the publication, not that a model read it.
Notice attempts are saved before the void native API call; they are not delivery
receipts. Unacknowledged notices may appear again after reconnect. Exactly-once
model execution is not promised. A duplicate retained publication ID with the
same payload is idempotent; conflicting content is refused. Reply claims are saved
before dispatch: an incomplete claim is uncertain and is never automatically
redispatched. Definite rejections are retained separately and replay the same error,
not another send. Explicit resolution can close a request despite an uncertain
historical reply; replay protection lasts while that message is retained.
A stale worker generation refuses reply without clearing the
request or retargeting another runtime. Inspect before making a fresh explicit
send. Worker reports/results never prove successful work.

Workers continue if the manager closes. Pending/escalated counts remain visible
in the manager and dashboard, including requests from ended jobs. Reopen the same
conversation to reconnect, or adopt the workers from a new manager; their open
requests move with them. A competing live or unprovable runtime lease refuses
ownership. Acknowledged unresolved requests remain outstanding without repeated
model wake-ups. Native prompt observation is partial and may miss brief dialogs;
stale, startup and unsupported observation is unknown. There is no always-on
service or desktop-notification delivery while Pi is closed.

While an enabled manager is open, each newly observed worker prompt also submits
an optional desktop alert via `terminal-notifier` on macOS or `notify-send` on
Linux (e.g. dunst/mako). The Coordinate CLI remains macOS-only. Alerts identify
only the worker UUID and prompt kind, never the dialog title or body. Unchanged
polls do not repeat the alert; a cleared/changed prompt or new worker generation
can alert again. Missing, failing or unsupported notification backends are
nonfatal; the native Pi warning remains. Submission is bounded and cancelled on
manager shutdown, and does not prove visible delivery or human receipt, wake the
model, or answer a native dialog.

Read-only diagnostics: `coordinate messages --json` (page with `--cursor`).
Communication uses a separate private versioned `communication/state.json`;
unknown schemas fail closed. Limits are 4 KiB UTF-8 publication text, 16 unresolved
requests per worker, 64 per manager, 16 managers (exited managers without
unresolved requests or unacknowledged results are pruned when the limit is reached;
paused managers that are still running are kept), 128 bindings/messages and a
1 MiB encoded document. Admission reserves delivery metadata space; lifecycle
writes retain the hard document bound and can evict eligible records to drain
accepted requests. Managed starts retain the public 1 MiB task limit, including
when JSON escaping makes their internal request larger. Unresolved requests and unacknowledged results are never
evicted to accept new work. Resolved messages and acknowledged results are kept
at most seven days and may be evicted sooner under pressure. Full queues and
persistence failures are explicit; `forget` cannot silently remove outstanding
requests. This is a small local queue, not a secret-input channel or fleet system.
Optional notification executables are not required or installed by this package.

## State, privacy and limits

State uses `AC_STATE_DIR`, otherwise `$XDG_STATE_HOME/agent-coordinator`, otherwise
`$HOME/.local/state/agent-coordinator`. Managed directories are `0700`, files
`0600`; private sockets live under canonical `/tmp/ac-<uid>-<token>/<uuid>/`.
Do not manually edit or delete active state/socket paths.

Pi receives a native `@file` envelope containing the fixed header
`Initial task supplied by agent-coordinator:` plus a blank line and the exact
supplied task body. The envelope is not a security delimiter. Task files,
transcripts and terminal output contain task text; routine coordinator errors and
argv do not. Native input hooks may transform input normally.

New jobs identify the macOS boot with `kern.bootsessionuuid`, not the adjustable
boot wall clock. Their manifests declare the identity scheme explicitly, so older
binaries refuse those records rather than misclassify a UUID as a past boot.
Legacy clock-based records remain visible as unknown; the new coordinator will
not attach, signal or retire claimed work whose boot identity it cannot prove.
Existing native processes and attached clients keep running. There is no automatic
record migration, restart or personal-state rewrite.

Jobs share their directories and can make conflicting edits. This is not
isolation, scheduling, independently verified task completion or supervision. Sleep affects
availability; shutdown/reboot stops work. There is no automatic restart, retry or
recovery. A live process whose server ended may require manual intervention.
Ownership checks guard accidental stale/PID-reused resources, not hostile code
running as the same OS account.

## Checks

```sh
go test ./internal/coordinator/... ./internal/tmux/... ./internal/tui/...
go test -tags=integration ./integration/...
npm ci --ignore-scripts
npm test
go test ./...
go vet ./...
```

Integration fixtures use fake Pi with actual private tmux/PTY clients. They do
not prove native Pi ingestion, trust UI or physical-key/terminal compatibility;
those require separate native acceptance. Personal-package installation is not
performed by tests.
