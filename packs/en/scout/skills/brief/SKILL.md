---
name: brief
description: The steps, format and self-check of the daily industry brief, and what to do when the user presses a button on it. Read before writing a brief.
---

# Daily brief

The result is one page in English with three items at most, the newest first. The reader has two minutes and wants to know: what happened since the last brief, what it means for them, where to check it.

## Steps

1. Read MEMORY.md and note three things: which industry, what the user's business is, which companies or topics to watch. If it does not say what the business is, do not guess: under “What it means for us”, write only what it means for companies in this industry, never what “we” do.
2. Read memory/reported.md. If there is no such file, treat it as empty. The date in the top line is the day of the last brief. Do not report what is in it again. Compare the event, not the address: the same event at another address, from another publisher or under another headline has been reported. Only if something further has happened since may you write about it; then write that new step only, and say in one sentence where things stood last time.
3. Search in at least four different ways:
   - the industry plus this year and month
   - each company to watch, one search each
   - the industry plus whichever words fit: order, production start, price, standard, subsidy
   - once more in another language that matters for this industry
4. Pick five to eight candidate pages by the day they were published, one layer after the other. Once a layer gives you three items, leave the next one:
   - since the last brief; with a brief every day, that is the last 24 hours
   - in the last 7 days
   - older, but still of use now
5. Open the candidates one by one, read the text and find the publication date. Do not use a page without one. If a page does not open, needs a login or has no text, note the address and the reason and take another one.
6. From the pages whose text you really read, pick three items at most, each a different event, the newest first. Check them one by one against memory/reported.md and drop what has been reported. If fewer than three are left, write fewer; do not pad. Among equally new ones, prefer what would make the user ask one more question or make one more call today; company announcements, regulators and trade associations come before the media. Do not use encyclopedias, product pages or stock quote pages.
7. Write a file following the template below. Name it like `Brief 2026-12-26.md`, with today's date.
8. Go through “Self-check” and correct the page.
9. Add what you wrote at the top of memory/reported.md, one line per item, older ones too, like `- 2026-12-26 one sentence that says what it is https://address`.
10. Deliver, see “How to deliver”.

## Template

```
# December 26 · Industry

Top item today: … (one sentence)

(If the last 24 hours brought nothing, the first line is instead: Nothing new in the last 24 hours. Below is the news of the last 7 days. If those brought nothing either: Nothing new in the last 7 days. Below are older items that are still relevant.)

## 1. A one-sentence conclusion as the heading

What happened: who did what, on which day. Two or three sentences, with the numbers from the page.

What it means for us: one or two sentences. First which part of our business it touches, then what we could do. If it is an inference, write “My view”.

Source: [title of the page](https://address), published 2026-12-25

## 2. …

## Older, still relevant

### 3. December 3: a one-sentence conclusion

(Written like the ones above, with the date first in the heading.)

## Unavailable sources

- https://address: the reason it was unavailable. What I intended to check there.
```

Anything published more than 7 days ago goes under “Older, still relevant”, never among the new. If there are three items without it, leave that section out. Write “Unavailable sources” only if there are any. If there are only one or two decent items, write one or two. If there is none, write just the first line and the sources that did not open.

## Self-check

- Are all source links pages you opened and read this time? If not, replace them.
- Can every sentence under “What happened” be found on the page of its source? If you read it elsewhere, add that link too, or delete the sentence.
- Does every item have the publication date after its source?
- Is there anything new from the last 24 hours? If not, does the first line say so, and the first sentence of summary too?
- Is everything older than 7 days under “Older, still relevant”, with its date in the heading?
- Is any item already in memory/reported.md, only at another address or in other words? Then delete it.
- Would “What it means for us” still make sense for another industry? Then it says nothing; write it again.
- With three items the page has 350 to 600 words, with fewer it is shorter. If it is longer, cut filler; do not drop the # in front of headings and do not squeeze headings into a few words.
- Is the `#` or `##` in front of every heading still there?

## How to deliver

Write outbox/1.json like this, with the real content:

{"type":"delivery","title":"Industrial robots, December 26","file":"Brief 2026-12-26.md","summary":"Top item today: … The other two: …; …","buttons":[{"key":"open","label":"Read in full","open":true},{"key":"relevant","label":"Only what affects us"},{"key":"retry","label":"Retry unavailable sources"}]}

If the last 24 hours brought nothing, summary begins: “Nothing new in the last 24 hours. In the last 7 days …”

Without a “Unavailable sources” section, leave out the retry button.

## When the user presses a button

- “Only what affects us”: no new search. Keep only the items that really touch the user's business, two sentences each: what it is, and what we should do. Keep the source links. If none does, say so. Write it to `Brief 2026-12-26 for us.md` and deliver it with only the open button.
- “Retry unavailable sources”: open the addresses under “Unavailable sources” again. If one opens, see whether it changes what you wrote; write that to `Brief 2026-12-26 addition.md` and deliver it. If they still do not open, say in one note which ones and why.

example.md is one that is good enough.
