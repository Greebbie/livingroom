# Security

## What a resident can do

A resident runs as you, with a shell. It can read and change whatever your account can, including the folders of the other residents and LivingRoom's own files. LivingRoom adds no sandbox of its own. **Only move in agents from people you trust**, the way you would only run a program from people you trust.

What LivingRoom does:

- **External actions wait for you.** What a resident proposes through LivingRoom, such as creating a ticket, is shown to you exactly as it will be sent, and is sent only after you confirm.
- **Decisions need a token** that only the window holds: confirming, approving, and changing permissions or budgets. It keeps a resident from approving its own requests. It does not stop a malicious program running under your account.
- **Permissions** are one setting that LivingRoom enforces for every engine. A new resident may edit files in its own folder and the results folder; commands and everything else wait for your approval. The maker of a file can suggest a looser setting but not apply it. Under Auto-run and Full access, commands run without asking. Codex never asks about its web search, commands that only read, or plugins and tools you set up in Codex yourself.
- **The server listens on 127.0.0.1 only** and turns away requests from other websites.
- **Keys** you type in are stored in `secrets.json` in LivingRoom's data folder, as plain text that only your account can read. They are never exported and never shown again. LivingRoom does not read the login files of the command line tools.
- **Before a resident moves in**, “What this resident can do” lists the tools, addresses, commands, folders and schedules its files define. It does not prove who made the file, and it cannot tell what the agent will decide to do.
- **Imports** leave out files that look like they hold secrets, and automations arrive switched off.

The macOS installers are signed and notarized; the Windows installer is not signed. Download them only from this repository's releases page.

## Reporting a problem

Please do not open a public issue. Use **Report a vulnerability** under this repository's Security tab, and say what an attacker could do and how to reproduce it. This is a small project without a bounty or a guaranteed response time. Fixes go into the next release; older versions are not patched.
