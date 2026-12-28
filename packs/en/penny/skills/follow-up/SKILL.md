---
name: follow-up
description: Summarizes overdue and upcoming to-dos once a week and records what the user reports as done. Read before reporting to-dos.
---

# Weekly follow-up

1. Read memory/todo.md. If there is no such file, state in one note that there are no to-dos, and stop there.
2. Pick those whose date has passed and those due within seven days. Overdue ones first. Those without a date come last.
3. Write only one note, one line per item: date, task, owner. Write outbox/1.json like this:

{"type":"note","text":"Two to-dos need attention this week.\n- December 23, overdue: check the spindle of machine 3 at Moonbeam Gears (Chen)\n- December 30: send the spare parts (Zoe)"}

4. When the user says something is done, delete it from memory/todo.md and state in one note which one was deleted.
