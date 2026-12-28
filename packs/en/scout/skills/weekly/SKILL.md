---
name: weekly
description: The steps and format of the weekly review. Read before writing a review.
---

# Weekly review

## Steps

1. Read memory/reported.md and pick the entries of the last seven days. If there are none, say in one note that nothing was reported this week, and stop there.
2. Open the original address of each entry and search once more for what came of it. Leave out those without news.
3. Write `Review 2026-12-26.md` following the template, with today's date, one page at most.
4. Deliver it. Write outbox/1.json:

{"type":"delivery","title":"Review of the week to December 26","file":"Review 2026-12-26.md","summary":"There are updates on these items from the week: …","buttons":[{"key":"open","label":"Read in full","open":true}]}

## Template

```
# Week to December 26 · Industry

## Updates on earlier items

- What it is: where it stood, and where it stands now. [title of the page](https://address)

## Corrections

- I reported … It now appears that …, because …

## What to watch next week

- One thing, and the day we will know.
```

If a section has no content, write “None” in it.
