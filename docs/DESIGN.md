# The design of LivingRoom

[简体中文](DESIGN.zh-CN.md)

This document describes the product as it is now. The reasons are in [DECISIONS.md](DECISIONS.md); the interface between page and core is in [API.md](API.md). The rules for the pictures in section 2 and the invariants in section 6 are hard: to change one, first write the reason into `DECISIONS.md`. The Chinese version says the same; a change goes into both.

## 1. Who it is for

Orca, Claude Code and OpenClaw are workbenches for people who **build** agents. LivingRoom is for the person who **receives** one. They do not write code, do not open a terminal and cannot read a log, and should not have to.

So the first question about any change is whether the person who receives the agent would use it. What follows from that:

- **Small, and a double-click is enough.** One installer, nothing else to install first.
- **Status at a glance: who is working, who is waiting for you.** Users do not go through logs. Trust comes from what can be seen.
- **One decision only: yes or no.** What happens after a yes is up to the program, not the model.
- **A resident is a plain folder.** It comes from a workbench and has to be able to go back.

LivingRoom does five things. It lets a resident move in, wakes it on schedule, has an agent CLI already on the computer do the work, puts results, questions and requests into the inbox, and performs what the user confirmed once and verifies it.

It has no agent loop of its own, no plugin marketplace, no multi-agent orchestration, no workflow canvas, no team dashboard, no chat channels, no voice and no themes.

### What it consists of

```
desktop/     window, tray, notifications, folder picker, opening a .resident. A Wails shell, a Go module of its own
   │         the core runs in this process
internal/    the core: residents, schedule, runs, inbox, external actions. Go; the only dependencies are pure-Go SQLite and golang.org/x/sys
   │         http://127.0.0.1, JSON and SSE
ui/          the room and the sheets. Plain HTML, CSS and JS, no build step, no dependencies
cmd/livingroom   the same core without a window, for development and tests
```

Page and core share only the interface in `docs/API.md`. Page and shell share only one file, `ui/js/shell.js`.

The data is in `~/Library/Application Support/LivingRoom` on macOS and `%APPDATA%\LivingRoom` on Windows. `LIVINGROOM_HOME` moves it elsewhere:

```
livingroom.db     what happened: messages, runs, confirmations, spending
secrets.json      keys, mode 0600, never part of an export
settings.json     settings of the app itself
residents/<name>/   the home of each resident, see section 3
```

## 2. The room

The aim is calm: a wall, a window, a shelf, a few small animals and nothing more. Everything in the room either belongs to a resident or leads somewhere.

### 2.1 The window

- 576 wide. The room is 168 high, like a sill at the edge of the desktop; the tray menu offers a tall room of 324.
- Opening something unfolds a sheet of 436 below. Between room and sheet runs a 3 px skirting board in ink.
- **The door** is for moving in. **The mailbox** is the inbox; its flag goes up when something is unread. **The window** is a clock whose sky follows local time: dawn from 5:00, day from 8:00, dusk from 17:00, night from 19:30. At night the wall turns purple-gray and a resident who is writing has a lamp on the desk.
- Residents sit on the shelf in the order in which they moved in. Up to four sit apart; from five on each takes 90 px and the shelf scrolls sideways, while door, window and mailbox stay. A room holds up to 24.
- The roster is at the top left: small heads, names and roles, with the same marks as in the room. It folds into a tab that shows only the number.

### 2.2 What residents look like

- 18 small animals with a hand-drawn feel, all SVG drawn by code. Lines vary in weight and tremble slightly, and no animal is quite symmetrical.
- A look is a short piece of data: species, coat, pattern, accessory, hat, something held, and a seed. The same data always draws the same animal, and two of a species can be told apart.
- No two in a room share both species and main color, and no species repeats before all have been used.

### 2.3 Status is a pose and a red dot

It comes from the real records of runs and messages. The first row that applies counts:

| What is the case | What is shown |
| --- | --- |
| There is an unread message | turned towards you, a solid red dot above the head |
| Read, but a decision is still open; or waiting for approval | facing you, a hollow red ring above the head |
| Working | side on, writing, reading or at a calendar, depending on the current step |
| Resting | asleep on a cushion |
| Anything else | sitting, until the next run |

Failures, interruptions and runs that end without the expected result have no picture of their own: they are messages and follow the first two rows. When the current step is not known, it says "Working" and invents no progress.

**Vermilion has one meaning: something is waiting for you.** It is used for the dot, the ring, the flag on the mailbox and the dot on the tray icon. Buttons, links, errors and focus rings are never red.

### 2.4 Motion

- A working resident changes picture at most 12 times a second, without tweening. The others are still; every few seconds one of them blinks. When nobody works, no timer loop runs.
- When the window is hidden, or the system asks for reduced motion, everything stops.

### 2.5 Colors

This set is fixed; no new colors. Coats and accessories are in `COAT` in `ui/js/animals.js` and in `pen.js`.

| Name | Value | Used for |
| --- | --- | --- |
| ink | `#221c2b` | outlines, text, primary buttons |
| paper / paper-2 | `#f4ecdc` / `#e8dcc4` | sheets, secondary areas on a card |
| line | `#cdbfa6` | hairlines |
| slate | `#6f7689` | secondary text |
| vermilion | `#e2513a` | attention only |
| wall | `#e6d7bd` `#d9b79a` `#4a4260` | the wall by day, dusk and night |
| wood | `#c99564` / `#8c5b3a` | door, shelf, window frame |
| moss | `#5d8a6e` / `#3f6652` | plants, the dot of something in progress |
| lamp | `#f5c86a` | lamp, sun, moon |
| sky | `#bfe0e6` `#9fd0e8` `#f2a97a` `#1f2547` | dawn, day, dusk, night |

### 2.6 Sheets

- A resident has two tabs: **Chat** and **Settings**. Chat is one timeline with messages, results, confirmation cards and runs. Settings is one list, a row per item, edited in place.
- Hand drawing is for the room, the roster and the heads only. Everything to be read is in the system font, body size 12, with tabular figures.
- No rounded corners, no gradients. A card has a 1 px line and at most three buttons, the primary one first. An approval has the same three for every engine, and one quiet line below them that changes the setting.
- An external action is a table of items and contents, with five square dots below for the stage it has reached, then a line with the outcome and a number to click.
- Text is for people without a technical background: written, concise, one thing per sentence, no slang, no exclamation marks, no emoji and no developers' terms. The interface is neutral and never says "I"; only a resident's own messages do. Labels are nouns, buttons are verbs, and short labels have no full stop. The vocabulary is fixed: Resident, Move in, Move out, Results, Schedule, Persona, External actions, Engine, Budget, Plan usage, Inbox, Needs attention. The permission modes are Ask every time, Allow file edits, Auto-run and Full access.
- The interface is in Chinese and English. The Chinese in the source is the key; the English is in `internal/lang/en.go` and `ui/js/en.js`. A missing sentence fails a test.

## 3. A resident is a folder

Its layout is the one other agent tools use. Claude Code, Codex and opencode find the persona and the skills as soon as they are started in it:

```
SOUL.md                 who it is and how it works
MEMORY.md               what it remembers, one fact per line, newest first
memory/                 longer notes; journal/ is a log written by LivingRoom
skills/<name>/SKILL.md    how to do one kind of task
automations.json        when it wakes up, and what for
tools.json              MCP servers it can use, without the values of keys
actions/*.json          external actions it can propose, see section 6
outbox/                 where it puts things for LivingRoom to collect
deliveries/             results it has delivered
resident.json           name, model and look, written by LivingRoom
AGENTS.md, CLAUDE.md, GEMINI.md        read by the CLI, rewritten before every run
.claude/skills, .agents/skills         point to skills/
```

- **The files decide.** An edit made in any editor is read when the app comes to the front or before the resident's next run. Every row of the interface that has a file behind it can open that file.
- Residents can change these files too, including their own persona. LivingRoom rewrites only those it generates. It takes no snapshots and restores nothing.
- A file that cannot be read changes nothing: what was last understood stays in force, and the row says why.
- The database holds only what files cannot: what happened, and whether today's run is done.

### When it wakes up

An entry in the schedule is a time or a folder, together with something to do.

- **A time** is a five-field cron expression; the interface offers the common ones to choose from. If the computer was asleep, the run is made up for or skipped, as the entry says, and the user is told either way.
- **A folder** wakes the resident once for each new file. A file counts as complete when it has not changed for 10 seconds. Files that were there when the schedule was turned on do not count.
- At most two residents work at the same time; the others queue.

## 4. Moving in, moving out

There are five sources. All of them end in the home of section 3:

| Source | What is read |
| --- | --- |
| New | a name and a one-sentence purpose |
| A `.resident` file | a home packed as a zip |
| Orca | persona, memory, skills and schedule of a bot on this computer. Read-only |
| OpenClaw | a workspace folder, or a `CLAW.md` template package |
| Any folder | Markdown it recognizes goes where it belongs, the rest into `memory/`; the skills and the `.mcp.json` of a Claude Code or Codex project are read as well |

- First comes a table: ready, needs reconnection, not included. Nothing is written to disk before "Move in" is clicked.
- Schedules always arrive switched off. Keys and sign-ins are never imported, and files that look like keys stay where they are.
- The move-in screen has a folded row, "What it can do". It lists everything the files define: the MCP servers and commands that would be started, the addresses each external action connects to, the schedule and the folders it watches. A `.resident` file carries no signature of its maker, and the screen says that the maker is not verified.
- A `.resident` can bring a few blanks to fill in when moving in. The answers go into `MEMORY.md`.
- An export is a `.resident`, or a folder that Orca can read directly. Neither holds keys, chats or results; memory is left out unless selected.

Two residents come with the program: Scout writes a daily industry brief, and Penny turns meeting notes into minutes and tickets. Their sources are in `packs/en/`, and in `packs/zh/` in Chinese, where they are called 小研 and 小秘.

## 5. Executors and permissions

An executor, called "engine" in the interface, is the CLI that does the thinking. LivingRoom starts it in the resident's home with the CLI's own sign-in, and reads no credentials. If it is not signed in, the desktop app opens a terminal that already runs the CLI's own login command; in a browser the command is shown with a copy button.

| Executor | How it is driven |
| --- | --- |
| Claude Code | `claude -p`, stream-json, approvals over stdin and stdout |
| Codex | `codex app-server`, JSON-RPC |
| opencode, Antigravity (formerly Gemini CLI), Grok | ACP (Agent Client Protocol), each a definition in `internal/executor/agents.go`. The old Gemini CLI is one too, listed only where it is installed |

- If the computer has none, opencode can be downloaded into the data folder: from GitHub first, and from the Chinese mirror npmmirror.com if that fails or is too slow. An archive the user already has works too. Version and checksums are fixed in `internal/getcli`; what does not match is not installed. The system path is not touched.
- A resident uses the sign-in of the computer or a "connection", which is an address and a key. A new address needs its key entered again; the old key is never sent to it.

### How a resident talks to the host

Through files only, because every agent can write a file. It writes JSON into `outbox/`, of four types: a result (`delivery`), a message (`note`), a question (`ask`) and a proposed external action (`propose`). `AGENTS.md` explains them, with a complete example of each. If one is wrong, the resident is told why in the same conversation and gets one chance to correct it.

Once the user has answered, a new run continues the work, with the original question and the answer.

### Permissions

- There is one setting with four modes, and the host enforces it. They mean the same with every executor:

  | Mode | Passes | Waits in the inbox |
  |---|---|---|
  | Ask every time | searching, reading in its own folders, writing to `outbox/` | every other file edit, every command, everything else |
  | Allow file edits | also edits in the resident's folder and the results folder | commands, other places, settings files of an engine, everything else |
  | Auto-run | edits and commands | what the engine's own safety review holds back, where it has one, and unclear requests |
  | Full access | everything, without a sandbox | nothing |

- `internal/executor/policy.go` holds the table of how each CLI is started per mode, and the one function that decides. A mode of the CLI is used only where it means exactly this. Otherwise the CLI is started so that it asks, and the host answers by kind and path. A request whose kind or path is not clear waits.
- What a CLI does without asking, the host cannot hold back. In Codex this is true in every mode of its web search (which runs at the provider), of commands it knows to only read, and of plugins and MCP servers the user set up in Codex.
- **A new resident starts with Allow file edits.** The default is the same for every executor. A command on a schedule waits for approval in the same way when nobody is there.
- The maker can suggest a mode with `suggested_permission` in `resident.json`. A suggestion stricter than the default is adopted. A looser one stands next to the default on the move-in screen, with the reason from `suggested_permission_reason`; the default stays selected until the user chooses. An exported resident suggests the mode it had. In the API, moving in with Auto-run or Full access needs the token.
- When the executor wants approval, a message appears in the inbox and the run waits. The answers are Allow once, an allowance for this run and Deny. Below them is one line that switches the resident to Auto-run and answers what is waiting. The allowance lasts until the run ends and its button names what it covers: all commands, all web pages, all edits in its own folders, one tool, or one file elsewhere; for anything unclear, only the identical request. What was denied is not asked again in the same run. A request the setting does not cover is never approved by itself.
- **A resident runs as the user, with a shell.** LivingRoom adds no isolation. A resident can read whatever the system account can, including the folders of other residents.
- So every endpoint that decides for the user needs a token: confirming, declining, retrying, approving, moving in with a looser permission, and changing permissions, budgets, tools and actions. The shell hands the token directly to the page. It does not travel over HTTP, is not written to a file and is not in the environment of a resident's process. It keeps a resident from approving its own requests. It cannot stop a malicious program under the same account.

## 6. External actions: confirmed once, performed once

This is the part of the product that must not go wrong. A resident can only propose the content. Confirming, submitting and verifying are done by fixed code in the host, without the model.

An action is defined in `actions/*.json`. `submit`, `verify` and the followups can each be an HTTP request or a command:

```json
{
  "name": "create_ticket",
  "title": "Create ticket",
  "preview": ["customer", "task", "owner", "due"],
  "submit": { "http": { "method": "POST", "url": "{{conn.base}}/tickets", "body": "…" } },
  "verify": { "http": { "method": "GET", "url": "{{conn.base}}/tickets?op={{op_id}}" } },
  "followups": [{ "name": "link_minutes", "title": "Add the ticket link to the minutes", "file_append": { "…": "…" } }]
}
```

`packs/en/penny/actions/create_ticket.json` is a complete example.

```
proposed → confirmed → submitting → verifying → succeeded
   └ declined               └──────────┴→ failed, needs_human
```

The invariants, which tests refer to by number:

1. **A confirmation counts once.** Repeated clicks, two windows or a resent request submit once; later calls return the state it is in.
2. **What was shown is what is submitted.** The content is frozen and hashed when it is proposed. If the hash does not match, nothing is sent.
3. **When the outcome is unclear, verify first.** `submitting` is written to disk before the request goes out. After a timeout, a lost connection or a killed process, the next step is always to verify. Only when several checks in a row clearly answer "there is no such entry" may it be submitted again. What cannot be verified becomes `needs_human` and goes to the user.
4. **Numbers come from reading back.** A number or link that is shown comes from the verification, never from the model or a guess.
5. **Followups count separately.** If the ticket exists and the minutes were not updated, that is what it says, and a retry repeats only that step.
6. **A restart is not hidden.** Runs that were in progress are marked as interrupted, explained in the inbox and not quietly repeated. An action that was being submitted goes on to verification.
7. **Read is not the same as handled.** They are two fields. A request that has been read stays under "Needs attention".
8. **One moment, one run.** One time of an entry in the schedule, or one new file, takes one slot, also across restarts and clock changes. A time that the clock skips runs at the first minute after the gap, and a time that comes twice runs the first time.
9. **Residents not mixing is a convention, not a guarantee.** The host passes nothing from one to another, but cannot keep a program with a shell from reading, see section 5.
10. **What is packed is clean.** No keys, messages or results, and no memory unless it was selected.

The tests for 1 and 3 run against a made-up ticket system that fails on purpose (`internal/faketickets`): 50 confirmations at once, and 20 times no reply after the ticket was created. Each ends with exactly one ticket.

## 7. Budget

- Each resident can have a monthly limit in US dollars. At 80 percent there is one reminder. At the limit no new run starts, the current one finishes, and a message offers to raise the limit now or wait for next month.
- The amount the executor reports counts only with a key and the vendor's own service. Everything else is estimated from usage and unit prices and marked "about", including sign-ins with a subscription.
- Prices come from the connection first, then from the built-in list in `internal/host/prices.go`. Without either, a run is not counted, and the number of such runs is shown. No account is ever queried.
- Plan usage is something else and only repeats what the executor says. Codex is asked when the settings open and after each run; Claude Code reports it only during a run, hence "as of". What is not reported is not filled in, and executors that report nothing show nothing. Usage belongs to a sign-in, not to a resident, so residents with the same sign-in show the same.

## 8. Light

It is open all day, and users have no reason to put up with something that takes up room.

| Item | Limit |
| --- | --- |
| Each installer and the program inside | 25 MB, no bundled runtime |
| Memory at rest | 40 MB in the "Memory" column of macOS Activity Monitor, without the system's WebView processes and the CLIs at work |
| Files of the interface | 300 KB, no dependencies, no build step |
| When idle | only an occasional blink |
| Direct dependencies of the core | two: pure-Go SQLite and golang.org/x/sys |

The dependencies of the shell are in `desktop/go.mod` and stay out of the core. Sample data for the interface is in `ui/fixtures/` and is not compiled into the program.
