---
name: weekly
description: Steps and format for the weekly review. Read before writing a review.
---

# Weekly review

## Steps

1. Read memory/reported.md and pick the entries of the last seven days. If there are none, say in one note that nothing was reported this week, and stop there.
2. Open the original address of each entry and search once more for further developments. Leave out those without any.
3. Write `Review 2026-12-26.md` following the template, with today's date, one page at most.
4. Deliver it. Write outbox/1.json:

{"type":"delivery","title":"Weekly review, December 26","file":"Review 2026-12-26.md","summary":"Updates on this week's briefs: …","buttons":[{"key":"open","label":"Read in full","open":true}]}

## Template

```
# Week to December 26 · Industry

## Updates on earlier items

- Item: previous status, and current status. [title of the page](https://address)

## Corrections

- I reported … It now appears that …, because …

## What to watch next week

- One thing, and the date a result is expected.
```

Write “None” for empty sections.
