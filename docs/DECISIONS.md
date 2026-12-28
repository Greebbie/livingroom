# Decisions

Why LivingRoom is built the way it is, by topic. [DESIGN.md](DESIGN.md) describes the product as it is now and takes precedence where the two differ. When you change something listed here, change its entry too.

## Residents and files

- **The files are the source of truth.** The database holds the last version that could be read, plus what a file cannot hold. A file that cannot be read changes nothing, and the form for it is locked until it is fixed, so that saving does not overwrite a half-finished edit.
- **No snapshots, no restoring.** A resident can edit its own rules. It has a shell, so a check on its files would only look like protection. The real gates are the confirmation of external actions and the token for permissions and budgets.
- **`AGENTS.md` contains the persona and the newest memory in full** (60 lines or 12 KB). Not every model opens `SOUL.md` when told to.
- **A resident's folder keeps its name when the resident is renamed.** Schedules of other residents may point to it.
- **A skill is turned off by moving it to `.skills-off/`.** Every CLI then stops seeing it, without a setting of its own.
- **"Open file" opens only `.md` and `.json` inside a resident's folder.** Residents write there too, and opening a program would run it.
- **A key is bound to its URL.** After the URL changes, the key has to be entered again and is never sent to the new address. Actions that were proposed before do not use the new key.

## Schedule and new files

- **Folders are polled every 5 seconds.** File system notifications differ by system, fail on network drives and would add a dependency.
- **A file counts as complete after 10 seconds without a change**, and a file that changes again after its run only after 2 minutes. Editors that save on their own would otherwise trigger it again and again.
- **More than 10 new files at once start nothing.** That is usually an old folder being moved in; the resident asks which ones are needed.
- **A missed schedule is made up for once**, however many runs were missed.

## Results

- **Results are collected when the run ends, not while it works.** A resident that finds its file gone writes it again, and the user gets it twice. Questions and proposals are collected at once.
- **Reading `outbox/` forgives what does not change the meaning**: code fences, trailing commas, line breaks inside strings, common aliases. What still cannot be read goes back to the resident once, with the reason.
- **`AGENTS.md` has a complete example for each type of message.** Small models copy an example more reliably than they follow a description.

- **A run that delivers nothing is not "done".** A CLI ends its turn normally when a model gives up. For the schedule, a new file or a test run, the record says "Finished without a result" and the user is asked to look. A message the resident sends itself, such as "no new invoices this week", is a result; what LivingRoom writes about the run is not. A chat may end in words.

## External actions

- **Verification looks four times, at 0, 2, 7 and 17 seconds, before it accepts that an entry is missing.** With a single look, a system that is slow to list a new ticket would end up with two.
- **If the other system reports success and the entry cannot be found, a person decides.** Submitting again could create a duplicate.
- **A clear refusal (such as 400, 401, 403, 404 or 422) counts as failed without verification.** The outcome is not in doubt. A retry still verifies first.

## Permissions

- **One setting, enforced by the host.** The CLIs offer different modes, and the same name means different things. `internal/executor/policy.go` has one table and one function; a request whose kind or path is unclear waits.
- **A mode of the CLI is used only where it means exactly the same.**

  | Engine | Ask every time, Allow file edits | Auto-run | Full access |
  |---|---|---|---|
  | Claude Code | `manual`, the host answers | `auto`, its own review | `bypassPermissions` |
  | Codex | `untrusted` and a read-only sandbox, the host answers | `on-request`, `workspace-write`, `auto_review` | `never`, `danger-full-access` |
  | Antigravity | `default`, the host answers | `auto`, its own review | `--dangerously-skip-permissions` |
  | opencode | rules that ask, the host answers | rules that ask, the host allows | rules that allow |
  | Grok | the host answers | the host allows | `--always-approve` |
  | Gemini CLI (legacy) | the host answers | the host allows | the host allows |

- **The default is Allow file edits.** Whoever receives an agent did not build it and should not hand over a shell without knowing.
- **Codex runs with `untrusted`, not `on-request`.** With `on-request` the model decides whether to ask, and commands inside the sandbox never ask.
- **Claude Code and opencode get explicit rules to ask.** The user's own settings may already allow a tool, and it would then run without a request.
- **Settings files of an engine in the resident's folder wait under Allow file edits.** Dot-files and `opencode.json` can loosen the engine's own permissions.
- **Three answers for every engine.** The options a CLI brings are not shown: opencode's "Always allow", for one, stays in force for good.
- **An allowance for this run covers a kind of request, and its button says which**: all commands, all web pages, all edits in its own folders, one tool, or one file elsewhere. Anything unclear covers only the identical request. A kind has to be wide enough that nobody is asked twenty times in one run, which is what the button is for. A refusal is remembered for the run as well, because some models repeat a refused edit, and a later allowance for the kind does not undo it.
- **A permanent grant is never given to an engine.** It would outlive the run, and the setting here could not take it back. The CLIs we have looked at always offer "once" as well. If one offers only a permanent grant, the request is refused without asking, and the run says so.
- **Writing to the outbox never waits**, also when an engine's own check hesitates. It is how a resident speaks, and LivingRoom checks what is in it.
- **A path that is not certain waits**: one with `..` in it, a drive letter without a folder, `~`, a patch or a list that cannot be read. A link followed by `..` leads somewhere else than it looks.
- **What Codex never asks about**: its web search, which runs at the provider; commands it knows to only read; plugins and MCP servers the user set up in Codex. `apps._default.default_tools_approval_mode=prompt` is set, but plugin tools have run without asking.
- **A run waiting for approval has no time limit and does not count towards the two that work at once.** After a restart the request stays, and the answer continues the same conversation where the CLI supports that.
- **The token protects the API, not the computer.** A resident runs under the same account. Only a system sandbox could stop a determined program, and it would also take away most of what residents are for.
- **A stored key stops an export wherever it turns up.** One shorter than 8 characters counts only if it has 5 or more, with letters and digits, and stands as a word of its own. Anything less is found in ordinary text too, and would refuse exports for the word "test".
- **A request header of an action cannot hold a key itself**, only `{{conn.key}}`: a pack is passed on.

## Budget and plan usage

- **An amount reported by the CLI counts only with a key and the vendor's own service.** Everything else is estimated from tokens and prices and marked "about".
- **Plan usage is only what the CLI itself reports.** Asking the vendor would mean reading sign-in credentials.

## Engines

- **Detection runs only the CLI's own commands** (`--version`, sign-in status, list of models) and never reads credential files.
- **`PATH` is completed at startup** from the login shell and the usual install folders. An app opened from the Finder has a minimal `PATH` and finds no CLI.
- **On Windows, the registry fills in what `PATH` lacks.** That is App Paths and the Codex app from the Microsoft Store, whose CLI is `app\resources\codex.exe`. `app\Codex.exe` is the desktop app. A program from either place counts only if its header says it is for the console: desktop apps share names with CLIs, and asking one for its version would open it. Nothing is searched recursively and nothing is written.
- **Batch files get a command line of their own.** npm installs CLIs as `.cmd` files, and `cmd.exe` reads quotes, `&` and `%` differently from other programs. `internal/quiet` quotes for it and refuses line breaks. Prompts never travel on a command line.
- **Marks of an enclosing agent session are not passed on.** Codex on Windows starts no command if it inherits those of its desktop app.
- **Antigravity and Gemini CLI are one entry.** Google replaced one with the other. The old one is listed only where it is installed, and residents are not switched on their own: the two may use different accounts.
- **The opencode download is pinned to one version and one checksum per archive.** The GitHub archive and the npmmirror.com archive contain the same program but are packed differently, so each has its own checksum. A new version needs both archives downloaded and compared. If a checksum does not match, nothing is installed and the other source is not tried.

## Languages

- **The Chinese sentence in the source is the key for the English one.** The code shows what the user reads, and a test fails when a translation is missing or unused.
- **One language per process.** This is a local app for one person. Messages already in the inbox are not translated again.

## Interface

- **A room holds 24 residents**, as many as the roster can scroll through comfortably. Two work at the same time.
- **Residents who are not working do not move**, apart from a blink. The room stays open all day and should use no power while nothing happens.
- **What has to be filled in stands in the row that mentions it**, and the engine is one line unless something is wrong. Whoever opens a file sees only what they have to decide.
- **The pictures in the README come from the real page** with made-up data and a stopped clock (`scripts/shots.sh`), so that they can be repeated. `tools/page` speaks to Chrome directly and needs no Node.

## Desktop app

- **Wails v3** has the tray, the frameless window, file associations, single instance and start at login, and its Windows part is pure Go and can be built on a Mac. Its CLI and bindings are not used.
- **The shell is a Go module of its own.** Wails needs Go 1.26 and many dependencies; the core stays with two.
- **The page uses `http://127.0.0.1`, not the custom protocol of Wails.** That protocol cannot stream on Windows, and the event stream would break.
- **Page and shell talk through native WebView messages.** Over HTTP, any program on the computer could open a file dialog.
- **One disk image per Mac architecture.** A universal one would exceed the 25 MB limit.
- **`modernc.org/sqlite` stays at v1.59.0.** Later versions need Go 1.26.
