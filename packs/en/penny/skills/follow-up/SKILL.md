---
name: follow-up
description: Report once a week which to-dos are due or nearly due, and record what the user says is done. Read before reporting to-dos.
---

# Weekly follow-up

1. Read memory/todo.md. If there is no such file, say in one note that there are no to-dos, and stop there.
2. Pick those whose date has passed and those due within seven days. Overdue ones first. Those without a date come last.
3. Write only one note, one line per item: which day, what, who. Write outbox/1.json like this:

{"type":"note","text":"Two to-dos need attention this week.\n- December 23, overdue: check the spindle of machine 3 at Moonbeam Gears (Chen)\n- December 30: send the spare parts (Zoe)"}

4. When the user says something is done, delete it from memory/todo.md and say in one note which one you deleted.
