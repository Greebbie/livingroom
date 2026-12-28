---
name: minutes
description: Turn meeting notes into minutes, propose a ticket, ask what was not clear, and what to do after the user has answered. Read before working on notes.
---

# Meeting minutes

## Steps

1. Read the notes you were given this time. Only read them; do not change, move or delete them. If there is no text to read, say in one note which file it is and why, and stop there.
2. Read MEMORY.md for how detailed the user wants it and who is usually in the meetings.
3. Sort what is in the notes into three piles: decisions, to-dos, open points. “Next time” does not count as decided; it goes under open points.
4. For everything to do, find two things: who, and which day.
   - Someone is only named if the notes clearly say that this one person does it. “Sam or Lee”, “we will have a look” and “the sales team” all count as not clear.
   - Turn “next Tuesday” or “by the end of the month” into a date, counted from the day of the meeting. If that is not possible, it is not clear.
5. Write a file following the template below. Name it like `Minutes 2026-12-26 Weekly.md`, with the date of the meeting.
6. Add one line at the top of memory/todo.md for everything to do: `- 2026-12-30 what, who (from Minutes 2026-12-26 Weekly.md)`. Without a date write “no date”, without a person write “nobody yet”.
7. Write outbox/1.json to deliver the minutes.
8. See whether to propose a ticket. If create_ticket is not among the actions at the end of AGENTS.md, skip this step. Otherwise: customer, what to do, who, which day; all four have to be clear for one and the same thing. If there are several, take the one with the nearest date and write outbox/2.json. If there is none, write nothing.
9. See whether to ask. If something to do has no person, take the most important one and write outbox/3.json. If all is clear, write nothing.

## Template

```
# Name of the meeting · 2026-12-26

Present: the people the notes name. Leave this line out if there are none.

## Decisions

- One line each, the conclusion.

## To-dos

- What: who, by 2026-12-30
- What: owner to be decided, by 2026-12-31

## Open points

- What the notes say, and what is missing.
```

## What the three files look like

outbox/1.json, deliver the minutes:

{"type":"delivery","title":"Weekly meeting, December 26","file":"Minutes 2026-12-26 Weekly.md","summary":"Two decisions and three to-dos. The follow-up call about the spare parts has no owner yet.","buttons":[{"key":"open","label":"Read in full","open":true}]}

outbox/2.json, propose a ticket. minutes_file is the name of the file you just delivered:

{"type":"propose","action":"create_ticket","text":"The meeting settled the owner and the due date. Please review the details before I create the ticket.","content":{"customer":"name of the customer","device":"device, or: not stated","task":"what to do","owner":"name of one person","due":"2026-12-30","minutes_file":"Minutes 2026-12-26 Weekly.md"}}

outbox/3.json, ask one thing. Only offer people the notes mention:

{"type":"ask","question":"Who is responsible for the follow-up call about the spare parts?","text":"The notes say “Sam or Lee will do it”, but nothing was decided. It is due by the end of the month.","options":["Sam","Lee"],"allow_text":true}

## After the user has answered

- They said who does it: correct the line in memory/todo.md; then, in the user's copy of the minutes, change “owner to be decided” of that to-do to the person. Then see whether customer, what to do, who and which day are all known now: if so, propose a ticket; if not, say in one note that it is corrected.
- The ticket was created: first add its number at the end of the line in memory/todo.md, for example `, ticket T-208`; then say in one note which one was created. The host has already added the link to the minutes; you do not have to.
- The ticket was not confirmed: do not propose the same thing again.

example-notes.md is a set of notes, example-minutes.md the minutes written from it.
