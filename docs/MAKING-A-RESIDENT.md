# Making a resident

[简体中文](MAKING-A-RESIDENT.zh-CN.md)

This guide is for people who build an agent and hand it to someone else. A resident is a folder of plain files. The guide builds a complete one, Ledger, who reads new invoices and asks for confirmation before booking them. Every example is covered by an automated test.

## The folder

```
ledger/
├─ SOUL.md                    persona: who it is, how it works, what it never does
├─ skills/invoice/SKILL.md    skill: how to do one kind of task
├─ resident.json              name, and what the recipient fills in
├─ automations.json           schedule: when it runs
├─ actions/book_invoice.json  external action, performed once confirmed
└─ tools.json                 MCP servers, if needed
```

Only `SOUL.md` is required; leave out anything you do not need. The first line of `SOUL.md` is the name, and the next paragraph is the introduction shown to the recipient.

```md SOUL.md
# Ledger

I read the invoices in your folder, list the payments due and prepare each booking for you to confirm.

## Never

- I never guess an amount. If it is unclear, I ask.
```

```md skills/invoice/SKILL.md
---
name: invoice
description: Reads one invoice, writes a short summary and proposes the booking.
---

1. Read the file named in the task.
2. Write the supplier, amount and due date to invoice.md and deliver it.
3. If all three are clear, propose book_invoice. Otherwise, ask.
```

`resident.json` contains the name and the **blanks**: details the recipient fills in once, when the resident moves in. Each answer becomes a line in `MEMORY.md`. If no model is specified, the resident uses one available on the recipient's computer.

A new resident may edit files in its own folder and the results folder, whichever engine it runs on; a command waits for approval in the inbox, also when it runs on a schedule. If yours needs more, add `"suggested_permission": "auto"` (Auto-run) or `"full-access"`, and the reason in `"suggested_permission_reason"`, up to 80 characters: "opens many web pages". The recipient sees your suggestion and the reason next to the default and chooses; it is never applied by itself. A resident you export suggests the permission it has at that moment.

```json resident.json
{
  "id": "ledger",
  "name": "Ledger",
  "role": "Bookkeeper",
  "services": [{ "name": "books", "title": "Accounting", "base_url": "", "needs_key": true }],
  "blanks": [
    { "key": "company", "label": "Company name", "hint": "As shown on invoices", "required": true },
    { "key": "tone", "label": "Level of detail", "options": ["Brief", "Full"], "default": "Brief" }
  ]
}
```

## Schedule

A schedule runs at a set time (`cron`: minute, hour, day, month, weekday) or when a folder receives a new file (`on`). Each entry uses one or the other. A folder without a full path is created inside the results folder, where the recipient can find it. Schedules are off by default; the recipient turns them on.

```json automations.json
[
  {
    "id": "invoices",
    "name": "New invoice",
    "prompt": "A new invoice has arrived. Read skills/invoice/SKILL.md and follow the steps.",
    "on": { "folder": "Invoices", "match": "*.pdf" }
  },
  {
    "id": "monday",
    "name": "Due this week",
    "prompt": "List the payments due this week and deliver the list as due.md.",
    "cron": "0 8 * * 1",
    "missed": "catch_up"
  }
]
```

If the computer is off at that time, `catch_up` runs the task later and `skip` skips it.

## What it delivers

The recipient never sees the agent's command-line output. Instead, the agent writes one JSON file per item to `outbox/`, and LivingRoom presents it. There are four types of item. You do not need to explain them to the agent: LivingRoom adds these instructions to every resident.

A result. Write the file first, then add:

```json outbox/1.json
{ "type": "delivery", "title": "Invoice from Northwind", "file": "invoice.md", "summary": "$480, due on Friday." }
```

A question, with up to three answers to choose from:

```json outbox/2.json
{ "type": "ask", "question": "Should this invoice be booked to the workshop or the office?", "options": ["Workshop", "Office"], "allow_text": true }
```

An external action, which waits for confirmation:

```json outbox/3.json
{ "type": "propose", "action": "book_invoice", "text": "The supplier, amount and due date are clear. Please confirm the booking.", "content": { "supplier": "Northwind", "amount": "480.00", "due": "2026-12-30" } }
```

A short message:

```json outbox/4.json
{ "type": "note", "text": "There were no new invoices this week." }
```

## External actions

The file name is the name of the action. LivingRoom submits it, not the agent, and only after the recipient has reviewed the `preview` and confirmed. `op_id` is unique to every proposal: include it when submitting, and have `verify` look it up. After a dropped connection, LivingRoom can then check whether the booking exists instead of creating a duplicate.

```json actions/book_invoice.json
{
  "name": "book_invoice",
  "title": "Book invoice",
  "service": "books",
  "confirm_label": "Book invoice",
  "decline_label": "Not now",
  "done": "Invoice booked: {{result.id}}",
  "fields": {
    "supplier": { "label": "Supplier", "required": true },
    "amount": { "label": "Amount", "required": true, "hint": "For example, 480.00" },
    "due": { "label": "Due date", "required": true, "hint": "For example, 2026-12-30" }
  },
  "preview": ["supplier", "amount", "due"],
  "submit": {
    "http": {
      "method": "POST",
      "url": "{{conn.base}}/bookings",
      "headers": { "Authorization": "Bearer {{conn.key}}" },
      "body": { "reference": "{{op_id}}", "supplier": "{{supplier}}", "amount": "{{amount}}", "due": "{{due}}" }
    }
  },
  "verify": {
    "http": {
      "method": "GET",
      "url": "{{conn.base}}/bookings?reference={{op_id}}",
      "headers": { "Authorization": "Bearer {{conn.key}}" }
    },
    "result": { "items": "bookings", "id": "id", "url": "url", "match": { "reference": "{{op_id}}" } }
  }
}
```

Never put a key in any of these files. `{{conn.key}}` stands for the key the recipient enters, and it can only be used in a header.

## Two residents working together

One resident's results can trigger another: have the second resident watch the first one's results folder. The recipient sees that location under Results folder. The default is `Documents/LivingRoom/<name>`.

```json automations.json (the second resident)
[
  {
    "name": "To-dos from a brief",
    "prompt": "A new brief has arrived. Extract three to-dos, write them to todos.md and deliver the file.",
    "on": { "folder": "~/Documents/LivingRoom/Scout", "match": "*.md" }
  }
]
```

Each file triggers one run. A file that changes later counts as new. Files that were there before the schedule was turned on are ignored. Do not let two residents watch each other's folders, or they will run in an endless loop.

Only `pack build` keeps a full path. Exporting from the app keeps just the last folder name, because the rest is meaningless on another computer. The recipient then chooses the folder again under Schedule.

## Pack it

```sh
livingroom pack check ledger                   # list what is included and what is not
livingroom pack build ledger ledger.resident   # create the file to send
```

Build the command in this repository with `go build ./cmd/livingroom`. If you would rather not build it, move the folder in from the Folder tab, test it, then use Export / move out in its settings. Memory is included only if you choose to include it. Keys are never included.

The recipient double-clicks the file. They see what is included and, under "What this resident can do", every command, address, folder and schedule in your files, along with a note that the maker is not verified. Tell them to expect the file. They then fill in the blanks, the URL and key of each external system, and the results folder. If the computer has no agent CLI, LivingRoom offers to download one. Finally, they click Move in and turn on the schedules they need.
