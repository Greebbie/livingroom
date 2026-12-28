# LivingRoom HTTP API v1

Base: `http://127.0.0.1:4317`. Everything is JSON (UTF-8) unless stated.

## Conventions

- **Times** are RFC 3339 with the machine's local offset (`2026-12-27T08:00:00+08:00`), or `null`.
- **IDs** are opaque strings.
- **Every key shown is always present.** Lists are `[]`, never `null`. Objects/strings that can be absent are shown as `null` or `""`.
- **Errors**: non-2xx with `{"error":{"code":"conflict","message":"房间已满，最多入住 24 位居民。"}}`. `message` is in the language in use and can be shown as is. Codes: `bad_request` 400, `forbidden` 403, `no_token` 403, `not_found` 404, `conflict` 409, `too_large` 413, `internal` 500.
- **Same-origin only.** The server rejects (403) a `Host` that is not a loopback name, and any request with a foreign `Origin`. Same-origin `fetch` needs nothing special. No CORS. For UI development, run the Go server; do not serve the UI from another port.
- **Some calls need the window's token** in the header `X-LivingRoom-Token`; without it they answer 403 `no_token`. They are marked **token** below: everything that is the owner's own decision. See `POST /api/session`.
- **POST/PATCH bodies** need `Content-Type: application/json` (the upload endpoint is the exception). An empty body is accepted wherever all fields are optional.
- Residents write Markdown into bodies and deliveries. **Treat all text as untrusted**: insert it with `textContent`, never `innerHTML`.

## Shared shapes

### Resident (same object in `/api/state` and everywhere else)

```json
{
  "id": "r_8f2c1a90b3d4",
  "name": "小研",
  "role": "行业研究",
  "purpose": "我每天早上跟踪行业动态，选出三件要事，整理成一页简报。",
  "appearance": {
    "species": "bear", "coat": "cream", "pattern": "plain",
    "accessory": "scarf", "hat": "beret", "held": "", "seed": 125
  },
  "model": {
    "executor": "claude", "executor_title": "Claude Code", "model": "haiku", "effort": "",
    "connection_id": "", "connection_name": ""
  },
  "run": {
    "id": "u_1", "kind": "schedule", "name": "每日简报",
    "step": "正在查看第 3 个来源", "started_at": "2026-12-26T08:00:01+08:00"
  },
  "unread": 1,
  "pending": 0,
  "resting": false,
  "rest_until": null,
  "next": { "automation_id": "s_1", "name": "每日简报", "at": "2026-12-27T08:00:00+08:00" },
  "watching": "",
  "limit": ""
}
```

- `role`: a job title the resident came with, `""` if none; the roster then shortens `purpose`.
- `purpose`: first sentence of the first paragraph of `SOUL.md`, `""` if there is none.
- `model.connection_id: ""` means this machine's own login. `model.model: ""` means the CLI's default.
- `run`: `null` when nothing is running. `step` is what the CLI is really doing, or exactly `工作中` when unknown. Queued runs are not shown here.
- `unread`: messages with `read_at == null`. `pending`: messages that are **read but still need the user's decision**, and permission requests, read or not. While a request waits, `run.step` is `等待批准`.
- `resting: true` with `rest_until: null` means "until told otherwise".
- `next`: `null` if no automation is on, or resting without an end. It already accounts for rest, "skip today" and "postpone today".
- `watching`: the name of a folder whose new files are work for this resident, `""` if there is none.
- `limit`: a sentence, ready to be shown, when a limit of the subscription this resident works with is 90 % used or used up, otherwise `""`: `Codex 本周额度已达上限，周四 9:00 重置。`

Pose (DESIGN §2.3), first match wins: `unread > 0` → front, solid dot; `pending > 0` → front, hollow ring; `run != null` → side, working; `resting` → asleep on a cushion; else sitting.

`appearance` is drawn by `ui/js/animals.js`:

| key | values |
| --- | --- |
| `species` | `cat` `fox` `bear` `rabbit` `owl` `deer` `hedgehog` `frog` `penguin` `duck` `mouse` `sheep` `squirrel` `koala` `turtle` `seal` `elephant` `panda` |
| `coat` | three to five colour names per species, see `internal/pack/look.go` |
| `pattern` | `plain` `patch` `blaze` `freckles` |
| `accessory` | `""` or one of `scarf` `bandana` `glasses` `tie` `badge` `satchel` `bow`, as far as the species can wear it |
| `hat` | `""` or one of `beret` `beanie` `leaf` `flower` `cap` `straw`, likewise |
| `held` | `""` `mug` `book` `plant` `pencils` |
| `seed` | 0 to 1048575: the colours of what is worn, ears, build, the wobble of the line |

No two residents share `species` and `coat`, and no species comes back before all have been used. The core sees to it on move-in and on `/look`, so a file's own appearance is replaced when somebody here has it already.

### Message

```json
{
  "id": "m_1",
  "resident_id": "r_1",
  "resident_name": "小秘",
  "run_id": "u_1",
  "kind": "propose",
  "title": "创建工单",
  "body": "会议已确定负责人与截止日期。请确认以下内容，无误后我将创建工单。",
  "actions": [
    { "key": "confirm", "label": "确认创建", "style": "primary", "input": false, "open": false },
    { "key": "decline", "label": "不执行", "style": "secondary", "input": false, "open": false }
  ],
  "section": "waiting",
  "needs_you": true,
  "created_at": "2026-12-26T09:00:00+08:00",
  "read_at": null,
  "resolved_at": null,
  "resolution": "",
  "context_message_id": "",
  "delivery": null,
  "operation": { "...": "Operation, for kind=propose; otherwise null" }
}
```

| `kind` | meaning | typical actions |
| --- | --- | --- |
| `delivery` | a finished piece; `delivery` is a DeliveryBrief | up to 3 named by the resident; treat keys as opaque. One may have `open: true` |
| `note` | plain statement, including missed-automation notes; `title` is often `""` | none |
| `ask` | a question | `opt1`..`opt3`, and/or `answer` with `input: true` |
| `propose` | an external operation; render `operation` as the operation card | follows the operation state, see below |
| `permission` | the resident wants to do something its permission setting does not let pass; `title` says what kind of thing, `body` exactly what. The run waits. **token** | the same for every executor: `allow` (once), `always` (this kind of thing until the run ends; its label says which kind, such as `本次运行允许所有命令`), `deny`, and `auto`: allows it and changes the resident's setting to Auto-run. `auto` is left out if the setting is that already; show it as a line below the buttons |
| `budget` | the month's budget is used up. **token** | `raise` with `input: true` (the new cap in dollars), `wait` |
| `failure` | a run failed, was interrupted, or ended without the result it was meant to bring | `rerun`, `dismiss` |
| `user` | what the user said (chat). Always read; shown only on the resident page, never returned by `GET /api/messages` unless `resident` is given | none |

- `actions` is already ordered and capped at 3, except for `permission`. `style` is `primary` / `secondary` / `text`. `input: true` means show a text field and send `{"text": "..."}`. `open: true` (deliveries only) means the button just opens the delivery. When there is nothing to press, `actions` is `[]`.
- `section` is the mailbox section: `waiting` (待处理; also an operation in flight, so the card does not jump), `new` (新内容), `earlier` (更早).
- A permission request survives a restart of LivingRoom. The answer then opens a `continuation` run that takes up the CLI's own conversation. If the CLI ends by itself, the request is resolved with `已不再需要`.
- **Reading never resolves.** After `/read`, a message that needs a decision keeps `section: "waiting"`.
- `resolution`: what was decided or done, in words, once `resolved_at` is set.
- An operation that ends in `failed` / `needs_human`, or whose follow-up fails, turns its own message unread and `needs_you` again. There is no second message for it.

### Operation

```json
{
  "id": "o_1",
  "resident_id": "r_1",
  "message_id": "m_1",
  "name": "create_ticket",
  "title": "创建工单",
  "target": "http://127.0.0.1:9000",
  "state": "succeeded",
  "preview": [ { "key": "customer", "label": "客户", "value": "月亮齿轮厂" } ],
  "content_hash": "sha256:…",
  "reason": "",
  "result": { "id": "T-1042", "url": "http://127.0.0.1:9000/tickets/T-1042" },
  "followups": [
    { "name": "link_minutes", "title": "将工单链接添加到纪要", "state": "failed", "reason": "文件不存在：2026-12-26.md" }
  ],
  "summary": "工单已创建，编号 T-1042。纪要未更新。",
  "can_retry": true,
  "retry_label": "重试：将工单链接添加到纪要",
  "attempts": 1,
  "log": [ { "at": "2026-12-26T09:01:00+08:00", "state": "confirmed", "detail": "" } ],
  "created_at": "…", "confirmed_at": "…", "finished_at": "…"
}
```

- `state`: `proposed` `confirmed` `submitting` `verifying` `succeeded` `declined` `failed` `needs_human`.
- Five dots for the progress line: `proposed` 等待确认 → `confirmed` 已确认 → `submitting` 提交中 → `verifying` 核实中 → `succeeded` 已完成. For `failed` / `needs_human`, `log` tells how far it got.
- `preview` holds **every** submitted field; fields the action did not list are appended at the end.
- `result` is `null` until the external system has been read back. Never show a number from anywhere else. `result.url` may be `""`; when set it is always `http(s)`. `result.id` may be `""` only for an action that has no verify step.
- `followups[].state`: `pending` `running` `succeeded` `failed` `needs_human`.
- `summary` is one ready-made sentence for the result line (`""` while proposed).
- `reason` explains `failed` / `needs_human`.

### DeliveryBrief

```json
{ "id": "d_1", "resident_id": "r_1", "run_id": "u_1", "message_id": "m_2",
  "title": "12 月 26 日行业简报", "summary": "三件要事，其中两件与我们相关。", "file_name": "brief.md",
  "mime": "text/markdown", "size": 2314, "trial": false,
  "saved_to": "/Users/me/Documents/小研/brief.md", "created_at": "…" }
```

`saved_to` is the copy in the user's folder, `""` if no folder was chosen or the copy failed.

### Automation

```json
{ "id": "s_1", "resident_id": "r_1", "name": "每日简报", "prompt": "撰写今天的简报。",
  "cron": "0 8 * * *", "on": null, "timezone": "", "when_text": "每天 8:00", "missed": "catch_up", "enabled": true,
  "next_at": "2026-12-27T08:00:00+08:00",
  "today": { "status": "pending", "at": "2026-12-26T08:00:00+08:00" } }
```

- An automation has a time or a folder: either `cron`, or `"on": { "folder": "会议记录", "match": "*.md" }` with `cron: ""`. `folder` is absolute, starts with `~`, or is relative to the resident's home. `match` is a glob on the file name, `""` for every file.
- `cron`: five fields, minute hour day month weekday; lists, ranges, steps and `mon`/`jan` names. `timezone`: an IANA name, or `""` for whatever this machine is set to. A time that the clock skips runs at the first minute after the gap; one that comes twice runs once.
- `when_text`: words for the common shapes, otherwise `自定义时间` and the cron text; `“会议记录”有新文件时` for a folder.
- For a folder: every new file is one run, once it has not changed for 10 seconds; the run is told the path. A file is known by path, size and time, so it runs once, also across restarts. Files that were there before the automation was switched on are left alone. `next_at` is `null` and `missed` means nothing.
- `missed`: `catch_up` (several missed times are made up for once) | `skip`. Either way a note says so.
- `today.status`: `none` (nothing planned today), `pending`, `postponed`, `skipped` (by the user, or by a rest), `missed`, `budget` (not run, the budget was used up), `fired`. With several rounds a day it is about the next one. For a folder: `watching`, `no_folder` (it is not there), or `none` when switched off. `/today` works only for `pending` and `postponed`.

### Run

```json
{ "id": "u_1", "resident_id": "r_1", "kind": "schedule", "name": "每日简报",
  "status": "waiting", "step": "", "reason": "", "automation_id": "s_1", "slot": "2026-12-26 08:00",
  "created_at": "…", "started_at": "…", "ended_at": "…",
  "cost": { "usd": 0.0123, "estimated": false, "tokens_in": 5120, "tokens_out": 340, "tokens_cached": 4000 } }
```

- `cost`: `null` if the CLI said nothing. `estimated: true`: tokens times a price list, also with a subscription login; show it with 约. `false`: an amount the vendor really charges. `usd` is `null` when nobody knows the price of the model. `tokens_in` includes `tokens_cached`.
- `kind`: `trial` `schedule` `chat` `continuation` `rerun`. `name` is the automation's name, `""` for a chat.
- `status`: `queued` `running` `waiting` (ended, with something unanswered) `done` `empty` `failed` `interrupted`. `empty`: a `schedule`, a `trial` or the `rerun` of one ended without a delivery, a question, a proposal or a note of the resident's own. Notes LivingRoom writes, such as the one about an item that could not be delivered, do not count.
- `reason`: why it failed. On a run that delivered nothing: what the CLI said when its last command could not be started.

### Connection

```json
{ "id": "c_1", "name": "DeepSeek", "base_url": "https://api.deepseek.com/anthropic", "has_key": true, "used_by": 2,
  "prices": { "deepseek-flash": { "in": 0.15, "out": 0.6, "cached": 0.003 } } }
```

A model endpoint plus its key, usable by any number of residents. The key is never returned. `base_url: ""` means the vendor's own endpoint with this key. `prices` are dollars per million tokens as the owner typed them, by model; `"*"` is any other model. They come before the built-in list. Without `cached`, cached tokens cost the same as others.

---

## POST /api/session

`{ "code": "…" }` → `{ "token": "…" }`, or 403 `no_token`. A code works once. `livingroom serve` prints one in the address on the terminal, after `#k=`; the page takes it out of its address, trades it and keeps the token in memory only. In the desktop app the page gets the token from the shell, not over HTTP. A page without a token shows everything and can do everything that is not marked **token**.

## GET /api/state

```json
{
  "server_time": "2026-12-26T09:00:00+08:00",
  "version": "0.2.2",
  "language": "zh",
  "max_residents": 24,
  "mailbox": { "unread": 2, "waiting": 1 },
  "residents": [ "Resident, in move-in order" ]
}
```

`mailbox.waiting` counts everything that needs a decision, read or not. The flag goes up when `mailbox.unread > 0`. `language` is the one in use, `zh` or `en`: titles, notes and error messages come in it. What is in the mailbox stays in the language it was written in.

## GET /api/settings
## PATCH /api/settings

```json
{ "language": "", "in_use": "zh", "home": "/Users/me/Library/Application Support/LivingRoom", "version": "0.2.2" }
```

About the app, not about a resident. `PATCH { "language": "" | "zh" | "en" }` → the same shape; `""` follows the computer (Chinese for `zh-*`, English otherwise). It counts at once: a `state` with the new `language` goes to everybody.

## GET /api/events

`text/event-stream`. Three event types, plus a `: ping` comment every 25 s. `EventSource` reconnects by itself; the first event after every connect is a full `state`, so there is nothing to replay.

```
event: state
data: { …exactly the body of GET /api/state… }

event: change
data: {"type":"operation","id":"o_1","resident_id":"r_1"}

event: notice
data: {"kind":"needs_permission","resident_id":"r_1","message_id":"m_1","title":"小研 请求批准","body":"运行命令"}
```

- `notice` is for the desktop app, which shows it as a system notification. `kind`: `needs_permission` (anything new under 待处理), `task_complete`, `could_not_finish`. Kinds the owner switched off for that resident are not sent. A browser ignores it.

- `state` is sent on connect and after any change (coalesced to at most one per 100 ms).
- `change.type`: `resident` `run` `message` `operation` `delivery` `automation` `connection` `install` `settings` `allowance`. It carries no payload: refetch the object if it is on screen. Changes can be coalesced or dropped when a client is slow; `state` never goes stale.

## POST /api/reload

Body: none. The window came back to the front: look at the files of all homes again. → `{ "server_time": "…" }`

## GET /api/options

What the model editor and the move-in screen can offer.

```json
{
  "executors": [
    { "name": "claude", "title": "Claude Code", "program": "claude", "path": "/opt/homebrew/bin/claude", "available": true, "version": "2.1.354", "signed_in": "yes", "private": false,
      "note": "已登录", "sign_in": "", "free": "", "models": ["haiku", "sonnet", "opus", "fable"], "efforts": ["low", "medium", "high", "xhigh", "max"] }
  ],
  "looked": ["/usr/bin", "/opt/homebrew/bin"],
  "install": { "offered": true, "title": "opencode", "version": "2.6.7", "size": 113797936, "page": "https://github.com/…", "folder": "/…/tools/opencode", "state": "", "source": "", "done": 0, "message": "" },
  "connections": [ "Connection" ],
  "sources": [ { "kind": "orca", "available": true, "path": "" } ],
  "samples": [ { "id": "scout", "name": "小研", "role": "行业研究", "purpose": "…", "appearance": { "…": "as above" } } ],
  "documents": "/Users/me/Documents/LivingRoom",
  "modes": [ { "name": "accept-edits", "title": "自动改文件", "detail": "自动修改居民文件夹和成果位置，其他操作需等待确认" } ],
  "prices": { "claude-opus-5-6": { "in": 4, "out": 20, "cached": 0.2 } }
}
```

- The CLIs themselves are asked (`--version`, `auth status` and the like), never their files. The answers are kept for a minute; `?fresh=1` asks again, and on Windows also looks again for what is installed. This can take a second or two.
- `executors[].name`: `claude` `codex` `antigravity` `grok` `opencode`, and `gemini` only on a machine where that program is found: Antigravity took its place, is titled `Antigravity（原 Gemini CLI）` here, and stands for both. A resident whose `model.executor` is `gemini` keeps it when the program is gone; its runs then fail with a sentence that says what to switch to. `program` is the command that was looked for (`agy` for Antigravity), `path` the file that was found and will be run (`""` if none), `looked` the folders it was looked for in: the `PATH` of the owner's login shell and the usual places; on Windows also App Paths and the Codex app from the Microsoft Store.
- `available`: found on `PATH` (or our own copy of opencode, then `private` is `true`) and recent enough. `signed_in`: `yes`, `no`, or `""` if the CLI has no command that tells. `note` is that in one sentence. `sign_in`: what to type in a terminal to log in, `""` if there is no need. `free`: a model that works without a login, `""` if there is none.
- `install`: the one release of opencode LivingRoom can fetch into its own folder. `offered: false`: there is none for this kind of machine. `state`: `""`, `downloading`, `checking`, `ready`, `failed` (`message` says why), `stopped`. `source`: the site it comes from, `github.com` or `npmmirror.com`, `""` before there is one; `size` is that of the archive there.
- `models` are suggestions, from the CLI where it can list them; any name can be typed. `efforts: []` means this executor has no such setting.
- `modes`: the four values of the permission setting, in order: `ask`, `accept-edits`, `auto`, `full-access`. They are the same for every executor, and the host enforces them: an executor that has no such mode is started so that it asks, and the host answers. `detail` is what a value means. A resident moves in with `accept-edits`.
- `prices`: the built-in list estimates go by, dollars per million tokens.
- `samples`: the residents that come with LivingRoom, in the language in use.
- `sources[].kind`: `sample` `new` `resident` `orca` `openclaw` `folder`. Orca is `available: false` when its command is not on this machine; hide it then. `path` is a prefill (an OpenClaw workspace that exists).

## GET /api/install
## POST /api/install
## DELETE /api/install

`POST` (**token**) begins to download opencode, or goes on where it stopped. It comes from its maker's page on GitHub; if that cannot be reached, brings less than 64 KB in 8 seconds or stays slow, from the maker's npm package on npmmirror.com. The checksum of either archive is built in and checked before anything is unpacked. → 202. `DELETE` stops it.

`POST` (**token**) with an archive the owner already has installs that instead: `{ "path": "/…/opencode-darwin-arm64.zip" }`, or the file itself as `application/octet-stream`. It must be one of the same two archives, byte for byte; anything else is a `bad_request` that names them, and nothing changes. `conflict` while something is being installed. → 200, when it is done.

All → `{ "install": as in /api/options }`. Progress is announced as a `change` of type `install`. The program goes into `tools/opencode/` in the data folder and nowhere else; a CLI on `PATH` comes before it.

## GET /api/sources/orca

Runs `orca bot list --json` and nothing else. → `{ "bots": [ { "id": "…", "name": "…", "agent": "claude", "purpose": "…", "paused": false } ] }`

## POST /api/previews

Reads a source and applies nothing. Body is one of

- `{ "source": "sample", "id": "scout" }`
- `{ "source": "new", "name": "小记", "purpose": "每晚将当天的支出整理成表。" }`
- `{ "source": "orca", "id": "<bot id>" }`
- `{ "source": "openclaw" | "folder" | "resident", "path": "/absolute/folder/or/file" }`
- the raw bytes of a `.resident` or `.zip` (`Content-Type: application/octet-stream` or `application/zip`, or `multipart/form-data` with a field `file`), 20 MB at most. What is inside decides the source.

```json
{
  "token": "p_…",
  "expires_at": "…",
  "source": "resident",
  "name": "小研",
  "purpose": "…",
  "appearance": { "…": "as above" },
  "model": { "executor": "claude", "model": "", "effort": "" },
  "connection": { "name": "DeepSeek", "base_url": "https://…" },
  "rows": [ { "group": "ready", "kind": "", "what": "技能", "detail": "brief" } ],
  "abilities": [ { "what": "日程", "detail": "每日简报 · 每天 8:00" } ],
  "unverified": true,
  "suggested_permission": "",
  "suggested_permission_reason": "",
  "blanks": [ { "key": "industry", "label": "关注的行业", "hint": "尽量具体", "options": [], "default": "工业机器人", "required": true } ],
  "services": [ { "name": "tickets", "title": "工单系统", "base_url": "", "needs_key": true } ],
  "default_delivery_dir": "/Users/me/Documents/LivingRoom/小研"
}
```

- `rows[].group`: `ready` (comes over as is), `reconnect` (needs a key, a login or a look), `left` (stays behind). Show all of them, in this order. `kind` is `automation` for a schedule, `service` for one of `services` (same order), `connection` for `connection`, otherwise empty; `what` is only for reading. Local programs that a tool or an operation would run are spelled out in `detail`.
- `abilities`: what the files define: every MCP server or command of `tools.json`, every external action with each address it reaches and each command it runs, and every schedule with the folder it watches. In words, for reading; `[]` if there is nothing.
- `unverified`: `true` if it was made elsewhere. A `.resident` file carries no proof of who made it.
- `suggested_permission`: the mode the maker suggests, or `""`, and `suggested_permission_reason` in the maker's words, 80 characters at most. Show both; do not choose it for the user if it is `auto` or `full-access`. An export carries the mode the resident has at the time.
- `model`: what the source asks for if this machine has it, otherwise the executor here that is most ready to work: signed in first, then one with a free model.
- `connection`: `null` unless the file asks for a particular endpoint; its key has to be typed in.
- `blanks`: what the file wants to know about this customer. Answers become lines in `MEMORY.md`.
- The token works once, for 30 minutes. A move-in that fails validation does not use it up.

## POST /api/residents

```json
{
  "token": "p_…",
  "name": "小研",
  "model": { "executor": "claude", "model": "haiku", "effort": "", "connection_id": "" },
  "blanks": { "industry": "工业机器人" },
  "services": { "tickets": { "base_url": "http://127.0.0.1:9000", "api_key": "" } },
  "delivery_dir": "/Users/me/Documents/LivingRoom/小研",
  "permission": "accept-edits"
}
```

Everything but `token` is optional. `model` may carry `"connection": { "name": "", "base_url": "", "api_key": "" }` instead of `connection_id` to make a new one. `delivery_dir: ""` keeps results only inside LivingRoom; otherwise the folder is created and a test file is written and removed. Without a `permission` it is `accept-edits`, or `ask` if the maker suggests that. `auto` and `full-access` need the **token**. A `permission` the executor does not have becomes `ask`; one nobody has is a `400`. Every automation arrives switched off, and so does every tool. A service without a `base_url` is fine: the operations that need it cannot be proposed until it has one.

`201` → `{ "resident": Resident }`. `409` when the room is full.

## POST /api/folders/check

`{ "path": "/Users/me/Documents/小研" }` → `200 { "ok": true, "path": "<cleaned absolute path>", "message": "此文件夹可以写入。" }`. If it cannot be written: still `200`, with `ok: false` and the reason in `message`.

## GET /api/connections
## POST /api/connections
## PATCH /api/connections/:id
## DELETE /api/connections/:id

`GET` → `{ "connections": [Connection] }`. `POST` / `PATCH` take `{ "name", "base_url", "api_key", "prices" }` → `{ "connection": Connection }`. A key belongs to its address: changing `base_url` needs the key again. `DELETE` → `{ "ok": true }`, `409` while a resident uses it.

## GET /api/residents/:id

```json
{
  "resident": "Resident",
  "settings": {
    "home": "/…/residents/小研",
    "source": "resident",
    "moved_in_at": "…",
    "delivery_dir": "…",
    "skills": [ { "name": "brief", "description": "撰写每日简报。", "enabled": true, "problem": "" } ],
    "memory": { "facts": 3, "latest": "关注的行业：工业机器人", "files": [ { "path": "MEMORY.md", "size": 120 } ] },
    "automations": [ "Automation" ],
    "tools": [ { "name": "notion", "url": "https://…", "command": "", "args": [], "keys": [ { "name": "Authorization", "set": false } ], "enabled": false } ],
    "actions": [ { "name": "create_ticket", "title": "创建工单", "kind": "http", "service": "tickets", "commands": [], "definition": "{…}", "last": { "id": "o_1", "state": "succeeded", "summary": "工单已创建，编号 T-1042。", "at": "…" } } ],
    "services": [ { "name": "tickets", "title": "工单系统", "base_url": "…", "has_key": true } ],
    "permission": { "mode": "ask", "title": "每次询问", "detail": "…", "modes": [ "as in /api/options" ] },
    "budget": { "cap": 20, "used": 3.2, "estimated": false, "tokens_in": 91000, "tokens_out": 7400, "tokens_cached": 60000, "unpriced": 0, "resets_at": "2027-01-01T00:00:00+08:00", "timezone": "Local", "full": false },
    "allowance": { "title": "Codex", "as_of": "2026-12-26T09:00:00+08:00", "windows": [ { "minutes": 300, "used": 38, "resets_at": "2026-12-26T14:00:00+08:00", "reached": false } ] },
    "notifications": { "needs_permission": true, "task_complete": true, "could_not_finish": true },
    "problems": { "automations.json": "第 12 行附近格式有误：…" }
  },
  "runs": [ "Run, newest first, 30 at most" ],
  "deliveries": [ "DeliveryBrief, newest first, 50 at most" ],
  "messages": [ "Message, newest first, 50 at most, includes kind=user" ]
}
```

- `actions[].last` is `null` until one was proposed.
- `problems`: files that cannot be read, by path (`automations.json`, `tools.json`, `actions/<name>.json`), with the reason. What was read before stays in force, the file is left as it is, and the forms for it answer `409` until it can be read again. `skills[].problem`: why a CLI may not find that skill, `""` if it will.
- A tool that is `enabled` but has a key with `set: false` is not handed to a run.
- `budget`: this calendar month, estimates included; `unpriced` counts the runs whose model has no known price, which are not in `used`. It is the month in the zone of the resident's schedule. `cap: null` means none. `full: true`: nothing new starts, by hand (`409`) or by schedule, until the cap is raised or the month is over.
- `allowance`: how much of the subscription is used, for a resident that works with the login of its CLI (`connection_id: ""`). It belongs to the login, so everybody who works with it shows the same. `null` if nothing is known: only Codex and Claude Code say anything. `windows` are the limits, shortest first; a plan may have one or two. `minutes` is the length (300 is five hours, 10080 a week, 0 if the CLI does not say), `used` a percentage or `null` if the CLI gave none: show no bar then. `as_of` is when the CLI said so. A window that has started over since is left out.

## PATCH /api/residents/:id

Any of `name`, `delivery_dir`, `model` (as in move-in, replaces the whole model setting), `services` (`{ "tickets": { "base_url", "api_key" } }`; an empty key keeps the stored one while the address is unchanged). A new model applies from the next run. Also:

- `role`: 40 characters at most.
- `permission` (**token**): one of `modes`, for the next run and for what the current one still asks; requests that wait now and would pass under it are allowed at once.
- `budget` (**token**): dollars a month, `0` for no cap.
- `notifications`: any of the three switches.

→ `{ "resident": Resident }`

## POST /api/residents/:id/look

“更换形象”: another look, saved. Body: none. → `{ "resident": Resident }`

## POST /api/residents/:id/allowance

Body: none. Looks again how much of the subscription is used, for the settings page to call when it opens. → `{ "allowance": as in settings, or null }`. Codex is asked through its own `codex app-server` (`account/read`, `account/rateLimits/read`), at most once in 20 seconds; it is also asked after every run and listened to during one. Claude Code only tells during a run, so there this returns what the last run said. No login is read and no account service is called. Nothing is asked on a timer.

## GET /api/residents/:id/files?path=SOUL.md
## PUT /api/residents/:id/files

The files of the home the owner may read and edit as text: `SOUL.md`, `MEMORY.md`, `memory/**/*.md`, `skills/<name>/SKILL.md`, `automations.json`, `tools.json`, `actions/<name>.json`. `GET` → `{ "path": "SOUL.md", "text": "…", "version": "…" }`. `PUT { "path", "text", "version" }` → the same shape; `409` if the file has changed since `version` (`""` skips the check), `400` with the reason if the text would leave a file that cannot be read. `tools.json` and `actions/` need the **token**. An empty text removes a topic file.

The files are the truth. They can be changed in any editor: that is taken over by `POST /api/reload`, by opening the resident, before a run and every 15 seconds. In `automations.json` a new entry needs no `id`; it gets one. In `tools.json` a key is only a name (`"Authorization": "${Authorization}"`), its value is set with `PUT …/tools/:name`.

## POST /api/residents/:id/skills

Raw `.zip` bytes, or `{ "path": "/folder/or.zip" }`. One skill, or a folder of skills. Replaces skills of the same name. → `{ "added": ["brief"], "skipped": ["…"] }`

## PATCH /api/residents/:id/skills/:name
## DELETE /api/residents/:id/skills/:name

`PATCH { "enabled": false }`. Applies from the next run. → `{ "ok": true }`

## POST /api/residents/:id/automations
## PATCH /api/automations/:id
## DELETE /api/automations/:id

`{ "name", "prompt", "cron", "on", "timezone", "missed", "enabled" }`; `PATCH` takes any of them. Giving `on` drops the time and the other way round; a folder that is not there is made. → `{ "automation": Automation }`, `DELETE` → `{ "ok": true }`. Time spent switched off is not "missed".

## POST /api/automations/:id/today

`{ "action": "skip" }` or `{ "action": "postpone", "at": "10:30" }` (in the automation's time zone, later than now, today) → `{ "automation": Automation }`. `409` if there is nothing left to change today.

## PUT /api/residents/:id/tools/:name
## DELETE /api/residents/:id/tools/:name

`{ "url": "", "command": "npx", "args": ["-y", "x"], "keys": ["API_KEY"], "values": { "API_KEY": "…" }, "enabled": true }`. Exactly one of `url` and `command`. `keys` are header names for a `url`, environment variables for a `command`; an omitted value keeps the stored one as long as `url` or `command` and `args` stay the same. → `{ "ok": true }`

## POST /api/residents/:id/trial

Body optional: `{ "automation_id": "s_1" }` (default: the first one; without any, the resident introduces itself). → `202 { "run": Run }`. The result arrives as a message; `delivery.trial` is `true`. If a trial is already queued or running, that one is returned.

## POST /api/residents/:id/rest

`{ "until": "2026-12-27T08:00:00+08:00" }`, or `{}` for open-ended. A run already in progress finishes. Scheduled times inside the rest are skipped without a note. → `{ "resident": Resident }`

## POST /api/residents/:id/resume

→ `{ "resident": Resident }`

## POST /api/residents/:id/moveout

`{ "keep_deliveries": true }` → `{ "ok": true, "kept_path": "<folder or empty>" }`. Stops a running run. `409` while an operation is being submitted or verified. Copies in the user's own folder are never touched.

## POST /api/residents/:id/chat

`{ "text": "明天请重点关注减速器", "context_message_id": "m_2" }` (`context_message_id` optional) → `202 { "message": Message(kind=user), "run": Run }`. The reply arrives as a new message.

## GET /api/residents/:id/export

→ the `.resident` file, as an attachment. `?memory=1` includes `MEMORY.md` and `memory/` (never the journal). `?format=folder` gives the `<name>-export/` folder as a zip instead.

## POST /api/residents/:id/export

`{ "dir": "/Users/me/Documents", "memory": false }` writes `<name>-export/` there, never over an existing one. → `{ "path": "…/小研-export" }`. Orca's "import from another app" reads this folder.

## GET /api/messages

Query: `resident=<id>`, `status=waiting|unread|all` (default `all`), `limit` (default 100, max 200), `before=<message id>` for paging. Newest first. → `{ "messages": [Message], "mailbox": { "unread": 2, "waiting": 1 } }`

`status=waiting` returns what needs a decision, read or not.

## POST /api/messages/:id/read

→ `{ "message": Message }`. Idempotent; keeps the first `read_at`.

## POST /api/messages/:id/actions/:key

**token** for `propose`, `permission` and `budget`. Body `{ "text": "…" }` only for actions with `input: true`. → `{ "message": Message, "run": Run | null, "delivery_id": "" }`. `message.operation` is up to date. Also marks the message read. Pressing again (any key) once the message is decided changes nothing and returns the current state with 200. Unknown key: 404.

An action with `open: true` starts no run and decides nothing: the message is marked read, keeps its buttons, `run` is `null`, and `delivery_id` is the delivery to show. In every other case `delivery_id` is `""`.

Keys for `propose`: `confirm`, `decline` while proposed; `retry`, `handled` (“自行处理”) once it failed. `confirm`, `decline` and `retry` are the same as the operation endpoints below.

## GET /api/operations/:id
## POST /api/operations/:id/confirm
## POST /api/operations/:id/decline
## POST /api/operations/:id/retry

The three `POST`s need the **token**. All → `200 { "operation": Operation }`. All are safe to repeat; a call that no longer applies returns the current state unchanged. `confirm` returns right after recording the decision; progress arrives over SSE. `retry` repeats only the part that failed, and always verifies before it would submit again. `409` only when a retry is impossible because the action has no way to verify.

## GET /api/deliveries/:id

→ `{ "delivery": DeliveryBrief, "content": "# …", "raw_url": "/api/deliveries/d_1/raw" }`. `content` is `null` for non-text files or files over 1 MB.

## GET /api/deliveries/:id/raw

The file itself, always as a download (`Content-Disposition: attachment`).
