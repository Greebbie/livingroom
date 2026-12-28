# Working on LivingRoom

LivingRoom is for the person who *receives* an agent and does not write code. Before adding something, ask whether that person would notice it missing. Features for people who build agents belong in the tools they build with.

For anything larger than a fix, open an issue first. [docs/DESIGN.md](docs/DESIGN.md) describes how it works ([Chinese](docs/DESIGN.zh-CN.md); a change goes into both), [docs/DECISIONS.md](docs/DECISIONS.md) gives the reasons, and [docs/API.md](docs/API.md) covers the HTTP API. Issues and pull requests are welcome in either language.

## Where things are

| Folder | What it holds |
| --- | --- |
| `cmd/livingroom` | The core without a window, and the `pack` command that makes `.resident` files |
| `cmd/faketickets` | A made-up ticket system for trying out Penny on your own computer |
| `internal/` | The core: residents, schedule, runs, inbox, external actions |
| `ui/` | The pages. `ui/fixtures/` has sample data for tests and pictures and is not shipped |
| `desktop/` | The window, tray and installers, a Go module of its own |
| `packs/` | The two example residents, in English and Chinese |
| `tools/page` | Tests the pages and takes the pictures, in a headless Chrome |
| `scripts/` | `build-*.sh` build the installers and example residents, `shots.sh` takes the pictures of the READMEs, `smoke-windows.ps1` tries the Windows installer in CI |

## Build and run

You need Go 1.25 or later. The desktop app is a module of its own and needs 1.26, which Go fetches by itself.

```sh
LIVINGROOM_HOME=/tmp/livingroom go run ./cmd/livingroom serve   # the core, in your browser
scripts/build-macos.sh                                          # the app; needs the Xcode command line tools
scripts/build-windows.sh                                        # the installer; needs makensis, also on a Mac
```

`LIVINGROOM_HOME` keeps you away from your own residents. Open the address `serve` prints.

Finished work still goes to `Documents/LivingRoom/<name>` unless you choose another results folder when you move a resident in.

To work on the pages alone, run `go run ./tools/page serve`. It shows them with sample data from `ui/fixtures/`, without a core. `/fixtures/residents.html` shows every animal in every pose.

## Test

```sh
go vet ./... && go test ./...
GOOS=windows GOARCH=amd64 go build ./...
(cd desktop && go vet . && go test ./...)
go run ./tools/page test        # clicks through the pages; needs Chrome
```

No test talks to a real model. What has to be tried on a Windows PC is in [docs/TESTING-WINDOWS.md](docs/TESTING-WINDOWS.md). If you changed how something looks, run `scripts/shots.sh` too: it takes the pictures in the README again (Chrome and ffmpeg).

## Rules that matter

- **It stays light.** The program under 25 MB, 40 MB of memory at rest, the pages under 300 KB with no dependencies and no build step. A new dependency in the core needs a very good reason.
- **Vermilion means "waiting for you"** and nothing else. No red buttons, links or errors.
- **The files are the truth.** A resident is a folder. What can be a file there does not go into the database, and an edit made elsewhere counts.
- **An external action happens once, after a person said yes.** The invariants are in section 6 of DESIGN.md. A change near them comes with a test.
- **Plain, written language.** Write for somebody who has never opened a terminal. Concise and professional in both languages: noun labels, verb buttons, sentence case, one thing per sentence, no slang. The interface has no "I"; only residents do. Keep the vocabulary of section 2 in DESIGN.md. The Chinese sentence in the source is the key; its English goes into `internal/lang/en.go` or `ui/js/en.js`. A test fails if either is missing. Leave out a line that only repeats its label or button.

## Adding another agent CLI

If it speaks the [Agent Client Protocol](https://agentclientprotocol.com), it is one definition in `internal/executor/agents.go`. Grok is a short one to copy.

1. Write a function that returns an `acpAgent`: `name`, `title`, `bin` if the program is called something else, `args`, the oldest version that works in `min`. `setup` adds what depends on the resident, such as a model or a key.
2. Add a row to `launches` in `internal/executor/policy.go`: how it is started for each of the four permission modes, and who decides. Use a mode of its own only where that means exactly the same; otherwise the host answers.
3. Add it to `All` in `executor.go`, in the order in which it should be offered, and its login command to `signIn` in `internal/host/detect.go`.
4. If the CLI can say whether it is logged in, let `about` ask it. Never read its credential files.
5. Test it with the stand-in agent, as `internal/executor/acp_test.go` does for the others. Then try the real one and write in the comment which version you tried.

Without ACP it needs a driver of its own; `codex.go` is an example.
