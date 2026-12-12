# Reading lists

## Why

You open the Library to see the novels you are caught up on and whether a new
chapter is out, then the ones you plan to read or are reading. MyAnimeList-style
lists put every novel on exactly one list, so each of those is one tab away.

What you decided: lists like MAL, with Caught up added; novels move between
lists automatically as you read, and you override when needed; each novel's list
is stored and kept up to date (approach B below).

## Lists

| List | How a novel gets there |
|---|---|
| Caught up | Automatic: no next chapter yet and the novel is ongoing on its site, or a check found a new chapter you have not translated yet (it keeps the "New chapter" badge) |
| Reading | Automatic: the last translated chapter links to a next chapter |
| Plan to read | Automatic: no chapter translated yet |
| Completed | Automatic: no next chapter and the site marks the novel completed |
| On hold | Only by your pick |
| Dropped | Only by your pick |

"No next chapter" is read through the novel's source, so 69shuba's link back to
the book page and twkan's end.html count as none, as the Caught up shelf does
today.

## Approaches

- **A. Work each novel's list out when the Library asks.** Only your picks are
  stored; nothing can drift. Not chosen.
- **B. Store each novel's list and update it when something changes.** Tabs are
  a plain database filter. Chosen by you. Its risk is a place that changes
  reading state without updating the list; the restart rule below limits that.

## Your picks

- The novel page gets a list picker with the six lists and "Automatic".
- *My call:* a pick stays until you translate a new chapter of that novel, which
  hands the novel back to automatic. Starting a Plan to read novel, or picking a
  dropped one back up, moves it to Reading without you touching the picker.

## Storage and updates

- A new table, `novel_lists` (novel id, list, whether you picked it, when it
  changed), created on start like `novel_checks`. The `novels` table is not
  touched.
- The automatic list is updated when a novel is added, a chapter is translated
  (which also clears a pick), a check runs, a novel refresh changes its site
  status, or a chapter is deleted. Deleting a novel deletes its row.
- *My call:* every start recomputes the automatic list of every novel without a
  pick. The first start fills the table for your existing library, and later
  ones correct anything a missed update or a source change left wrong.

## Library

- Tabs above the filters: All, Caught up, Reading, Plan to read, On hold,
  Dropped, Completed, each with its count. The tab is in the URL
  (`?list=reading`) like the other filters, and search, filters, sort and paging
  work inside it.
- *My call:* the Library still opens on All; Caught up is the first list tab.
- A "New chapter" badge shows on a novel's card wherever it appears. The Caught
  up tab also shows when each novel was last checked.
- The Caught up shelf becomes the Caught up tab, and `/shelves/caught_up` goes
  away.

## Not doing

- MAL's scores, ratings or per-list notes.
- Checking many novels at once (removed earlier to keep things simple).

## Left to the builder

- Exact API shapes: a list filter on `GET /novels`, list counts, setting a pick.
- Tab and picker styling within the existing design.
