<p align="center"><img src="docs/images/mark.png" width="96" height="96" alt=""></p>

<h1 align="center">LivingRoom</h1>

<h3 align="center">Hand an agent to someone who doesn't code.</h3>

<p align="center">Send one <code>.resident</code> file, not a setup guide.<br>They double-click it and the agent moves onto their desktop: it runs on schedule,<br>delivers results and waits for their confirmation before any external action you defined.</p>

<p align="center">
  <a href="../../releases"><img src="docs/images/badge-version.svg" height="22" alt="version 0.2.1"></a>
  <a href="#current-status"><img src="docs/images/badge-platforms.svg" height="22" alt="runs on macOS; Windows is a preview"></a>
  <a href="LICENSE"><img src="docs/images/badge-license.svg" height="22" alt="MIT license"></a>
</p>

<p align="center"><a href="../../releases/latest">Download</a> · <a href="docs/MAKING-A-RESIDENT.md">Make a resident</a> · <a href="docs/DESIGN.md">How it works</a> · <a href="README.zh-CN.md">简体中文</a></p>

<p align="center"><img src="docs/images/handover.gif" width="720" alt="Four steps: someone double-clicks Penny.resident; a page shows what is included and they click Move in; the owl joins the others on the shelf, works, and turns around with a red ring; they check the ticket, click Create ticket, and its number comes back"></p>

**One file.** Send an agent the way you send a PDF. The receiver needs no terminal and no setup guide.

**8 MB, no lock-in.** It has no agent loop of its own: it runs yours with Claude Code, Codex or opencode on that computer. A resident is a plain folder you can take back out.

**Confirmed once, done once.** They see exactly what will be submitted; LivingRoom submits that, verifies it in the way you defined, and checks before any second attempt.

## Why this exists

Most agents never leave the laptop they were built on, because the person they were made for will not install a CLI or read a config file.

LivingRoom doesn't build agents. It runs yours on their desktop, with a CLI already on that computer. If there is none, it offers to download one.

**Why not scheduled tasks in Claude Code or Codex, or the Claude or ChatGPT desktop app?** For an agent you run yourself, they may be all you need. LivingRoom is for an agent somebody else will live with: it arrives as one file, runs on whichever supported engine they have, and shows its status and results outside a terminal.

## Who it is for

- **Freelancers, agencies and forward-deployed engineers**, handing an agent to a client. It reads new invoices; the client's accountant reviews each one and clicks "Book invoice".
- **A tech lead or IT person in a company**, handing agents to operations, sales, legal or HR. You set permissions and budget; the people who know the business approve or decline.
- **Consultants, law and accounting practices**, handing an agent to their clients. The folder and its history stay on the client's computer; what the agent reads goes to the model provider in use.
- **Anyone who sets up agents for people around them**, such as a trainer for students or a grown child for a parent.

LivingRoom is not designed for multi-agent pipelines, team web dashboards or hosted services with nothing to install.

## What they see

<p align="center"><img src="docs/images/movein.png" width="720" alt="Penny before moving in: what is included, what needs reconnection, and the Move in button"></p>

They review what is included and what it may do, fill in the blanks and move it in.

<p align="center"><img src="docs/images/settings.png" width="720" alt="The settings list: persona, model, permission, budget, plan usage, skills, memory and schedule"></p>

Permission, budget, skills and schedule in one list, with plain files underneath.

## Get started

1. Download the installer for [macOS or Windows](../../releases/latest), about 8 MB, and open it.
2. Double-click a `.resident` file, or click the door in the room and choose where your agent comes from.
3. Fill in the details and click Move in. Schedules are off until you turn them on.

**No resident yet?** Download `Scout.resident` from the [same page](../../releases/latest), double-click it, move Scout in and click Test run. Scout writes a one-page news brief on an industry you choose, and may ask before opening web pages. `Penny.resident` writes minutes from your meeting notes; creating tickets also needs a ticket system with an HTTP API.

<details>
<summary><b>What is in a resident's folder</b></summary>

The folder follows the layout other agent tools already use, plus a few plain JSON files:

```
Penny/
├─ SOUL.md               persona: who it is and how it works
├─ MEMORY.md             memory, one fact per line
├─ memory/               longer notes
├─ skills/<name>/SKILL.md   skill: how to do one kind of task
├─ automations.json      schedule: at a set time, or when a folder receives a new file
├─ tools.json            MCP servers it can use
├─ actions/              external actions, performed once confirmed
├─ deliveries/           delivered results
├─ outbox/               items for LivingRoom to deliver
├─ resident.json         name, model and avatar, written by LivingRoom
└─ AGENTS.md, CLAUDE.md, GEMINI.md   read by the CLI, regenerated before every run
```

Edit these files in any editor and LivingRoom picks up the changes. The database only records messages, runs and confirmations.

</details>

<details>
<summary><b>Import and export: Orca, OpenClaw and any folder</b></summary>

| Source | What is imported |
| --- | --- |
| New | A name and a one-sentence purpose |
| A `.resident` file | Persona, skills, schedules, tools and external actions, packed by the maker; memory only if the maker chose to include it |
| Orca | Persona, memory, skills and schedules of a bot on this computer. Read-only: nothing in Orca is changed |
| OpenClaw | A workspace folder or a template package |
| Any folder, such as a Claude Code or Codex project | Instructions, skills and MCP servers; other Markdown files become memory. Anything that looks like a key is not imported |

Every import first shows what is ready, what needs reconnection and what is not included. Keys and sign-in credentials are never imported.

To move a resident out, export a `.resident` file or a folder that Orca's "Import from another app" can read directly.

</details>

<details>
<summary><b>Engines: Claude Code, Codex, opencode, Antigravity, Grok</b></summary>

Residents run on an agent CLI installed on the computer. If none is found, LivingRoom offers to download opencode into its own folder (114 MB on a Mac, 131 MB on Windows), from GitHub or the npmmirror.com mirror. The file must match a checksum built into LivingRoom. opencode includes free models and needs no account; enter an API key to use your own.

The CLI keeps its own sign-in, and a button opens it if needed. LivingRoom never sees your credentials.

| CLI | Approvals reach the inbox | Notes |
| --- | --- | --- |
| Claude Code | Yes | Subscription sign-in, or any Anthropic-compatible endpoint with an API key |
| Codex | Yes | Subscription sign-in or an API key |
| opencode | Yes | Its free models, or any provider with an API key, such as DeepSeek |
| Antigravity (formerly Gemini CLI) | Yes | Its own sign-in only; API keys are not supported |
| Grok | Yes | Its own sign-in only; API keys are not supported |

Each resident has one permission setting, with the same four values for every engine: "Ask every time", "Allow file edits" (the default), "Auto-run" and "Full access". LivingRoom decides what may pass. Anything else appears in the inbox and the run waits until it is allowed or denied. Three things run in Codex without asking in any mode: its web search, commands that only read, and plugins or tools you set up in Codex yourself.

A monthly budget is optional. On a Claude or ChatGPT plan, Settings also shows plan usage.

What has not been tested:

- Grok starts, but has not completed a run. The legacy Gemini CLI, listed only where it is installed, has been tried against a mock only.
- The permission setting has been tested with real models on opencode and Codex. On Claude Code it has been tested with the real CLI but no real model, and not in Auto-run. On the other engines no run has been completed with it.

</details>

## Current status

This is an early release. The interface is in English and Chinese.

- macOS on Apple silicon is the tested platform. Windows is a preview: installing, moving in and approvals have been tried on one Windows 11 PC, but no resident has completed a run there yet ([what has been checked](docs/TESTING-WINDOWS.md)). The Intel Mac installer has not been tried either.
- The macOS installers are signed and notarized by Apple. The Windows installer is not signed, so Windows shows a warning the first time you run it.
- Residents run under your user account, without a sandbox of LivingRoom's own. By default they may edit files in their own folder and the results folder; a command or anything outside those folders waits for approval in the inbox. Commands that only read may run without asking in Codex. Under Auto-run or Full access, commands run without asking. A `.resident` file does not prove who made it: only move in agents from people you trust.
- System notifications on macOS are not confirmed to work yet. A red dot on the resident and the menu bar icon show what is new.

## Roadmap

- Residents signed by a maker you know
- Automatic updates
- System notifications confirmed on macOS
- A signed Windows installer
- A completed run on Windows, and a test on an Intel Mac

## Build from source

```sh
go test ./...                 # core
scripts/build-macos.sh        # .app, .dmg and the example residents
scripts/build-windows.sh      # installer, can also be built on macOS
```

Go 1.25 or later; the desktop app needs 1.26, which Go downloads automatically. See [docs/DESIGN.md](docs/DESIGN.md) for the architecture, [docs/RELEASE.md](docs/RELEASE.md) for releases and [CONTRIBUTING.md](CONTRIBUTING.md) before making changes.

## License

[MIT](LICENSE).
