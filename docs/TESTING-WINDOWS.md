# Testing on Windows

The tests in this repository do not open a window, read a real registry or run a real agent CLI on Windows. Somebody has to try those on a PC. This page says what has been confirmed that way and how to check the rest.

## What has been confirmed

On Windows 11 x64 at 150% scaling:

| Area | Confirmed |
| --- | --- |
| Install | Works without administrator rights, adds a Start menu entry and opens the app |
| Window | Position is kept after hiding and after a restart; a second start hands over to the first |
| Tray | Hide, show, switch language, quit; no process is left after quitting |
| `.resident` files | A double-click opens the move-in page, also while LivingRoom is running and from a path with spaces and Chinese characters |
| Move in | The resident takes its place, its schedules are off, and its permission is Allow file edits even if the file suggests more |
| Approval | A command waits in the inbox, and the answer is recorded |
| Hidden for five minutes | 49 MiB of memory and 0.1% of one core for LivingRoom itself, without the system's WebView processes |
| Uninstall | Removes the program, the shortcut and the file association; residents and records stay |

## What has not

| Area | What to look for |
| --- | --- |
| A completed run | A resident delivers a file, the red dot appears, and the file is in the results folder |
| Codex from the Microsoft Store | It is found without changing `PATH`, and an approved command runs. Both failed in the test above and have been changed since |
| CLIs installed with npm | They start through a `.cmd` file; detection, sign-in and a run work |
| Schedule and new files | One run per time and per file, also after a restart |
| External action | One ticket per confirmation, see below |
| opencode download | On a PC without any agent CLI |
| SmartScreen | The warning on an installer downloaded with a browser, and the way past it |
| No WebView2 | The installer fetches it, or says what to do |
| 100% scaling | Text and lines are sharp, and nothing is cut off |
| User name with a space | Move in, run, open folder |

## Without a model

Quit LivingRoom, then start it with an empty data folder, so that your own residents stay out of it:

```powershell
$env:LIVINGROOM_HOME = "$env:TEMP\livingroom-test"
& "$env:LOCALAPPDATA\Programs\LivingRoom\LivingRoom.exe"
```

1. In a clone of this repository, run `go test ./internal/quiet ./internal/userpath`. On Windows this passes difficult arguments through the real `cmd.exe`.
2. Open a `.resident` file and click Change next to the engine. Every CLI on the PC is listed with its version. Hover over Engine to see which file will be run. For Codex from the Store it ends in `app\resources\codex.exe`; the file counts only if its header says that it is a console program.
3. Install or update a CLI while LivingRoom is open and click Rescan. The new version appears.
4. For a CLI that is signed out, click Sign in. A console opens with the login of that same file. Close it.
5. Quit from the tray. In Task Manager, no `LivingRoom.exe` and no CLI started by it is left.

## With a model

Use a model with a small price or a free one, and a scratch results folder.

1. Move in Scout and click Test run. Allow what it asks for. It ends with a delivered file. If it ends without one, the record reads "Finished without a result" and, if the engine could not start a command, says why.
2. Do the same once with LivingRoom started from a terminal inside the Codex desktop app. Approved commands run there as well.
3. Turn on a schedule a few minutes ahead, quit after the run and start again. There is still one run.
4. Run `go run ./cmd/faketickets`, move in Penny with the address it prints, turn on its first schedule, and put a file into the Meeting notes folder in its results folder. Confirm the ticket twice in quick succession. The ticket system shows one.

Report what you find as an issue, with the Windows version, the scaling and how the CLI was installed. Leave out user names, keys and the contents of a resident's folder.
