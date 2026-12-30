# Board format (v2)

The on-disk format Flashheart reads and writes. Tickets stay plain markdown
with YAML frontmatter, readable in any editor; Flashheart owns the layout
(decision D15). Version 1, the column-folder layout, is not read; its
one-off conversion is retired (D55). Requirement ids refer to
`docs/SPEC.md`.

## Layout

```text
<root>/                                   default ~/reports/Kanban
├── .flashheart/
│   ├── config.yaml                       version: 2, settings, UI preferences (CFG-1, CFG-2)
│   ├── cache/cwd.json                    cwd → project/branch cache, validated by HEAD's mtime (agent-protocol §2)
│   ├── lock                              advisory root lock for choosing keys (KEY-5)
│   ├── retired.yaml                      keys of permanently deleted projects (KEY-5)
│   ├── merge.json                        journal of a project merge under way (FH-205); absent otherwise
│   ├── merged/<project>/                 files a merged project's folder held beside its tickets and workstreams (FH-222)
│   ├── hook-errors.log                   hook failures (HOOK-1), rotated at 1 MB
│   └── serve.log                         background serve diagnostics (LIFE-4), rotated at 1 MB
├── .archive/<project>/                   archived projects (PRJ-5), as they were
└── <project>/                            e.g. flashheart
    ├── project.yaml                      key, display name, repos, next id, image (PRJ-3, KEY-1)
    ├── image.png                         the project's badge image, 128×128 (FH-151), optional
    ├── workstreams/<slug>.md
    ├── tickets/
    │   └── FH-42-card-panel/             one folder per ticket: <id>-<slug>
    │       ├── FH-42-card-panel.md       the ticket, named after its folder
    │       ├── review.md                 review guide (REV-4), optional
    │       ├── activity.md               comments and history (STO-8), optional
    │       └── files/                    copied files (REV-1, REV-5)
    │           ├── index.yaml
    │           └── 20261005T1412-board-desktop.png
    ├── .archive/tickets/FH-7-old-idea/   archived tickets (EDIT-8)
    └── .flashheart/
        ├── lock                          advisory project lock (STO-3)
        ├── events/2026-10-05.jsonl       event log (STO-5)
        ├── inbox/<agent>--<session>.jsonl     answers, comments and change requests waiting for a session's next prompt (HOOK-5, D54)
        ├── answers/<agent>--<session>.jsonl   the inbox before D54, delivered and drained into inbox/
        └── activity/<agent>--<session>.json   tool activity hooks have not recorded yet (agent-protocol §3)
```

Rules:

- A project is a directory with a `tickets/` folder or a `project.yaml`
  (PRJ-1).
- A ticket is a folder `<id>-<slug>` in `tickets/` containing the ticket file
  `<id>-<slug>.md`, named after the folder so editor tabs and search results
  say which ticket they are. The frontmatter `id` is authoritative; a mismatch
  with the folder is a warning. If the folder was renamed by hand, a single
  `<id>-*.md` file in it is read with a warning. A folder with no ticket file,
  or more than one candidate, is ignored.
- Two tickets with the same id are both shown as *needs repair*.
- Directories starting with `.` are Flashheart's or archives; directories
  starting with `_` are not projects (`PRJ-1`), so a `_scratch/` left by an
  older version (before D33) is ignored and can be deleted. Unknown files and
  directories are ignored and preserved.

## Ticket ids (KEY)

- Every project has a **key**: 2 to 10 characters, an uppercase letter
  followed by uppercase letters or digits (`FH`, `NG`, `OPS2`), set as `key`
  in `project.yaml` and unique across the root. Without one, readers derive a
  default (the initials of a multi-word directory name, otherwise its first
  three letters, uppercased), warning only when the project already has
  tickets.
- A key is chosen before the first ticket and then fixed (`KEY-5`): by an
  agent (`set_project_key`, or `project_key` on its first `create_ticket`), in
  the UI, or, failing both, the derived default with a digit added when that
  key is taken (`NG`, `NG2`). Choosing a key takes the root lock
  (`<root>/.flashheart/lock`), checks it against every project's key, and
  writes `project.yaml` atomically; it is refused once the project has a
  ticket, live or archived.
- A ticket id is `<key>-<number>` (`FH-42`). Numbers start at 1, are assigned
  under the project lock from `next_id` in `project.yaml` (never lower than
  one past the highest existing, archived or retired number), and are never reused or
  renumbered.
- A project may also own ids under keys it used to have, listed as
  `former_keys` in `project.yaml` (FH-203, D91): a project merged into
  another leaves its tickets their ids. A ticket under a former key belongs
  to the project as fully as one under its key: no key-mismatch warning,
  and every tool, the board and the archive find it by id. New tickets are
  numbered under the current key only, and ids under a former key do not
  move `next_id`. A former key is as taken as a key: no other project may
  choose it, live, archived or deleted (a deleted project's former keys are
  retired with its key), and a project whose key or former key another
  project also lists warns on both.
- Ids are global across the root because keys, current and former, are
  unique, so references never need a project prefix.

## Ticket

`tickets/<id>-<slug>/<id>-<slug>.md`:

```markdown
---
id: FH-42
status: up-next          # backlog | up-next | in-progress | review | done | rejected
type: feature            # feature | test | bug | refactor | infra | docs | spike
priority: high           # high | medium | low
created: 2026-10-04
branch: feature/x        # empty until work starts
pr: https://github.com/o/r/pull/7   # empty until a pull request is open
workstream: board-ui
depends-on: [FH-12, NG-3]
depends-on-workstreams: []
tags: [ui]
session: claude:3321f965-…   # creating session (free text)
git-ref: cf98240
updated: 2026-10-05T14:12:09Z    # last write by Flashheart
---

# Title

## Description
## Acceptance Criteria
- [ ] criterion
## Test Plan            (feature)   /   ## Reproduction   (bug)
## Context
## Notes
## Handoff              (written by checkpoint)
```

### Frontmatter

| Field | Required | Notes |
|---|---|---|
| `id` | yes | `<key>-<number>`. Taken from the folder name, with a warning, when absent. |
| `status` | yes | The column, or `rejected` (shown in Done). Missing reads as `backlog` with a warning; an unknown value marks the ticket *needs repair* (shown in Backlog). |
| `type` | yes | `feature`, `test`, `bug`, `refactor`, `infra`, `docs`, `spike`. |
| `priority` | yes | `high`, `medium`, `low`. |
| `created` | yes | `YYYY-MM-DD`. Breaks ties in sorting. |
| `branch` | no | Used for provisional run links (`RUN-5`). |
| `pr` | no | The ticket's pull request, one line, usually its URL (FH-114, D43). Set by the agent that opens it, or edited on the board. The board links it only when it is an `http(s)` URL and never fetches it. New tickets carry it empty; a ticket without it reads as having none. |
| `workstream` | no | Slug of a workstream in this project. |
| `depends-on` | no | Ticket ids, in any project. |
| `depends-on-workstreams` | no | Workstream slugs in this project. |
| `tags` | no | Free text; `later-possibility` marks ideas (`VIEW-7`). |
| `rank` | no | Place in its column's manual order (`EDIT-9`); written by Flashheart. See below. |
| `session`, `git-ref`, `updated` | no | Free text / RFC 3339 UTC. |

The title is the first `#` heading. Unknown keys are preserved in place
(`STO-2`).

A ticket's plan is its Acceptance Criteria, ticked as they pass, and its
Handoff's next steps; there is no separate plan section, and agents' own
task lists are not recorded (D51).

### Columns

| `status` | Column | Meaning |
|---|---|---|
| `backlog` | Backlog | Captured; not yet chosen. |
| `up-next` | Up next | Picked and ready for implementation, in priority order. |
| `in-progress` | In progress | Being worked on. |
| `review` | Ready to review | Implemented; waiting for human review. |
| `done` | Done | Accepted. |
| `rejected` | Done | Closed without being accepted (FH-58). |

`rejected` is a Done state: the ticket sits in the Done column and counts as
done everywhere (blocking, workstream progress, the done limit, ordering),
but says *Rejected* wherever its status is shown. Like Done, only humans set
it: the MCP `move` refuses it. Moving a rejected ticket anywhere, Done
included, writes that status and so clears the rejection.

A move is a frontmatter edit of `status` under the lock, applied to the file
as it is then (`STO-3`); other edits from the UI and agents carry the content
hash they read. Every ticket write by Flashheart stamps `updated`, except
one that leaves the frontmatter unparseable, which is written as it is;
archiving stamps it too, which dates the archive. The folder never moves except to
`.archive/` and back, and is removed only by a permanent delete of an
archived ticket (`EDIT-8`): the delete removes the id from every
ticket's `depends-on` and the project's workstream `tickets:` lists, adds
it to `retired` in `project.yaml`, and removes the folder. It takes an id,
never a path, and refuses any symbolic link on the folder's path.

Its preview and its check share one reference scan: every live and
archived ticket file in every live project (not through a symbolic link),
read once and matched on its frontmatter `depends-on`, plus the project's
workstream files. The preview takes no lock. Its token covers the folder's
files and sizes and the path and content hash of every referring ticket and
listing workstream, so it changes when any of them changes and when a
ticket or workstream starts or stops referring to the id. The delete scans
without a lock first, refusing a stale token at once; then takes the root
lock and the locks of the project and of every project it rewrites (in name
order), scans once more and writes only if the token is unchanged. Under
the root lock it reads each ticket file but parses only its frontmatter
(the whole file only for a referring ticket), and rewrites only what the
preview showed. A project it does not lock can gain a reference after that
scan, as after the delete; it names a retired id, which counts as done.

### Multi-file writes

A write that changes several files (creating a ticket, joining or leaving
a workstream, creating a workstream, placing a ticket that ranks its
neighbours) reads and checks every file under the project lock first and
writes nothing if any check or edit fails. It then replaces each file
atomically, one at a time, in this order:

- creating a ticket: the ticket, then `project.yaml` (`next_id`, and the
  key when it is chosen), then its workstream's `tickets:` list;
- a ticket joining or leaving a workstream: the workstreams' lists, then
  the ticket's `workstream:` field;
- creating a workstream (an agent's `create_workstream` or the board's
  New workstream, which starts with none): its file, then the other lists
  giving up its initial tickets, then those tickets' fields;
- editing a workstream (an agent's `update_workstream`, FH-46): its file
  (fields and its own list), then the other lists giving up the tickets
  that join it, then the tickets' fields;
- renaming a workstream's slug (FH-158), with any edit above: its file
  under the new name, in its place in that order, then the other
  workstreams' `depends-on-workstreams`, then the live and archived
  tickets that name it, and last the removal of the old file, so a crash
  part-way leaves both files and never neither;
- placing a ticket: the neighbours it ranks, then the ticket;
- an agent rewriting a ticket's text (FH-69): the file keeping the
  replaced text and `files/index.yaml`, then the files above;
- any ticket write from the board or an agent: the files above, then the
  history entry in each changed ticket's `activity.md` (§Activity).

A crash between two of these leaves the files written so far. Each such
state is readable: a ticket number above `next_id` is never reused
(`next_id` is never lower than one past the highest existing number), a
field and lists that disagree show a warning until the next write puts
them back in step, a ranked neighbour keeps its place, a ticket write
whose history was not written is a change history does not mention, and
a rename cut short leaves the old workstream beside the new one, the
tickets not yet rewritten still naming the old slug.

### Order within a column

`rank` is a fractional index: base-62 digits (`0-9A-Za-z`), compared as
plain strings, never ending in `0`, at most 64 characters, so a new key
always fits between two others. Within a column, ranked tickets come first
in rank order; unranked tickets follow by priority (high, medium, low), then
`created`, then id. Ties fall back to the same order. An invalid `rank` is
ignored with a warning. *Done* ignores ranks and lists the most recently
modified first.

Placing a ticket (`POST /api/tickets/{id}/move` with `after`: the id it
should follow, or `""` for the top) takes the project lock, reads the column
as it is then and normally writes only that ticket's `rank` (and `status`).
Placed inside the unranked tail, the unranked tickets above it are ranked
first, in their current order, and tied ranks above it are spread out, so no
other ticket changes place. A ticket to follow that has left the column is
reported and the ticket keeps its rank. A move without `after` (the MCP
`move` tool, Shift with Left or Right, the panel's **Move to**) keeps the
rank. Archived tickets keep their `rank` and return to their place when
restored. Workstream `tickets:` order is separate and unaffected.

### References in text

Ticket ids written in markdown (`FH-42`) render as links to that ticket.
Relative links to a ticket file (`FH-42-card-panel.md` in the same folder,
`../FH-12-x/FH-12-x.md` for another) also open that ticket. Files are referenced relative to the ticket folder
(`files/20261005T1412-board.png`).

### Handoff section

Written only by `checkpoint` (or a human). Replaced as a whole each time; the
log keeps history. `Done` and `Next` are left out when empty; empty `Files`
and `Open questions` are written as the item `None` and read back as
empty (`board.RenderHandoff` and `board.ParseHandoff` round-trip). A
hand-written section without the `_Updated …_` line is read for its lists
alone.

Text Flashheart writes into any section (a handoff, a note, a ticket's
description or test plan, a workstream's goal) stays inside it: a level-1 or -2
heading outside code fences becomes level 3, and a code fence left open is
closed, so it cannot start or hide a section (FH-4). A ticket's
description, test plan (or reproduction) and context, and a workstream's goal,
are each limited to 16 KiB, written from the board or by an agent
(`board.MaxSectionText`, FH-81); longer text belongs in a linked document.

```markdown
## Handoff

_Updated 2026-10-04 14:12 UTC by claude:3f2a… (run) on feature/x._

**Done**
- Added failing test for label-only basis
**Next**
- Pass `false` for knownSpecification; run check-my-work spec
**Files**
- src/features/study/StudyPage.tsx
**Open questions**
- None
```

### Notes written by Flashheart

Answered questions and override reasons are appended to `## Notes` as dated
bullets, e.g. `- 2026-10-04 · Question from claude:3f2a… — "Use known
assessment objectives?" Answer (Robert): "Yes".` A blocked ticket started
from the board or claimed by an agent with `force` gets the same bullet
either way: `- 2026-10-04 · Started while blocked: <reason>` (FH-81). A
note written for an agent (its `append_notes` or checkpoint `note`, or a
claim taken from another session) names the agent's short run id first:
`- 2026-10-04 · claude:3f2a…: <text>`. Every one of these bullets comes
from `board.NoteLine` (FH-85).

### Section edits

A section edited in place on the ticket's page (FH-66,
`board.NewSectionChange`) replaces only the lines between its heading and
the next level-1 or -2 heading: one blank line, the text, and one blank
line before the next heading. Every other byte of the file stays as it
was, but the `updated:` stamp. Text equal to the section's own, ignoring
blank lines around it and trailing whitespace, writes nothing. A missing
template section is added in the template's place, above the template
sections that follow it (a ticket's own section above `## Notes` and
`## Handoff`). `## Handoff` and `## Notes` are never rewritten whole:
checkpoints write the one, and notes are appended.

An agent rewrites sections the same way through `update_ticket`'s
`sections` (FH-69, D75, `board.NewAgentSectionChange`), with two more
rules: `## Acceptance Criteria` is never rewritten whole, and a section
outside the template must already be in the ticket. Its `criteria`
operations (`board.NewCriteriaEdit`) change only the criteria section:
each top-level task item there owns its line and the lines up to the
next item (after the last, only its indented continuation), so a
reworded item keeps its bullet and box, a moved one all its lines, and
an added one is `- [ ] <text>` in the list's bullet; text before and
after the list is kept, and a placeholder such as `None.` gives way to
the first item. The old text of every section the rewrite changed is
kept in the ticket's `files/` as `<time>-<id>-earlier-text.md`
(`board.EarlierText`: a `# <id>: text replaced by <run> at <time>`
title, a line on restoring, then each section under its own `## `
heading as it was), listed in `files/index.yaml` with kind `other`, the
run, and a caption naming the sections, and staged before the ticket in
the same write. A dated note under the run says what changed and links
the file. A section only added keeps nothing.

A workstream's section edited on its page (FH-139,
`board.NewWorkstreamSectionChange`) is replaced the same way; a
workstream has no `updated:` stamp, so nothing else changes. Every one of
its sections may be rewritten, `## Notes` too, since nothing appends to
it. A missing template section goes above the template sections that
follow it (Goal, Scope, Success Criteria, Notes), and a workstream's own
section above `## Notes`. The write takes the project lock and the
content-hash precondition (STO-3), and records no event.

## Blocking

A ticket is **blocked** when any of these holds:

1. a `depends-on` ticket is not in `review` or `done`;
2. a `depends-on-workstreams` workstream has a ticket not in `review` or
   `done`;
3. a workstream that lists it has a `depends-on-workstreams` workstream with a
   ticket not in `review` or `done`.

A workstream's order never blocks (D26): its tickets are an epic's, worked on
in sequence or in parallel, and `depends-on` (one ticket or several) is the
only way to say one must wait for another.

Rule 3 is read from the files each time, so a workstream's own
`depends-on-workstreams` holds back every ticket it lists, a ticket that
joins later included. Flashheart's writes never make workstreams depend on
each other in a cycle (`a` on `b` and `b` on `a`, which would hold their
tickets back for good): creating or editing a workstream refuses a
dependency that leads back to it, naming the cycle (FH-46, D69). A cycle
made by hand is shown as the blocking it causes.

A workstream's `tickets:` list defines membership and display order; a ticket whose
`workstream:` field disagrees with the lists gets a warning. Flashheart's own
writes (ticket creation, the agent tools and the board's Edit tab) change
the field and the lists together, appending a joining ticket to the end of
its list. A reference to a
missing ticket or workstream (including a missing `workstream:`) is shown as a
warning and counts as blocking. Archived tickets count as done, and so do
permanently deleted ids (a project's `retired`) and every id of a deleted
project's key (`retired.yaml`), wherever a reference to them survives. A duplicated
id counts as done only when every copy does. Only tickets in `backlog`,
`up-next` and `in-progress` are shown as blocked.

## Workstream

`workstreams/<slug>.md`, where a slug is lower-case letters, digits, `.`,
`_` and `-`, starting with a letter or digit, at most 100 characters (the
same rule wherever a slug is given: a ticket's `workstream:`, MCP tools,
the UI):

```markdown
---
slug: board-ui
status: active            # informational; the UI derives status
priority: high
created: 2026-10-04
tickets:                  # ticket ids, in display order; order never blocks
  - FH-12
  - FH-13
depends-on-workstreams: []
tags: []
---

# Title
## Goal
## Scope
## Success Criteria
## Notes
```

A workstream's title is its H1, or its slug when it has none. A
project's workstream titles are unique, compared by their words in
lower case with every run of spaces as one (*Board UI* and *board  ui*
are the same title; D76). Every Flashheart write that creates a
workstream or changes its title refuses one another of the project's
workstreams has, and writes nothing. Workstreams that already share a
title (made earlier or by hand) still load as they are; an edit that
keeps a workstream's title is not checked, and retitling one parts them.

A title change (its H1) keeps the slug: the file name and every reference
to the workstream stay as they are (D69). A slug changes only by an
explicit rename (an agent's `update_workstream` with `rename_to`, or the
board's `PATCH /api/projects/<project>/workstreams/<slug>` with `slug`,
or with `slugFromTitle` from the workstream page's name edit, which takes
the slug New workstream makes from the new name; FH-158, D73, FH-167,
D78): one write under the project lock and the workstream file's
hash that moves the file to `workstreams/<new>.md`, sets its `slug:`, and
rewrites every reference to the old slug in the project: each ticket's
`workstream:` and every `depends-on-workstreams`, in its workstreams and
its live and archived tickets (§Multi-file writes). A new slug that is not
valid, or that a file in `workstreams/` already has, is refused and
nothing is written. A file whose frontmatter does not parse is left as it
is (the renamed workstream's own is refused); links and prose that
mention the old slug are text and are not rewritten. After the write,
the rename is made in `config.yaml`'s UI preferences too, best effort
(§config.yaml, FH-170).

The UI derives status (`completed` when every ticket is in review or done,
`blocked` when its own `depends-on-workstreams` are incomplete or every
unfinished ticket is blocked, otherwise `active`) and does not rewrite the
`status` field unless the user edits it. The next ticket is the first
unfinished one in order that is not blocked, else the first unfinished one.

## Review

`tickets/<folder>/review.md`, in the review template (Summary, Key Files, How
to Verify, Risks, PR Notes). Screenshots are referenced as
`![Board at desktop](files/20261004T1412-board-desktop.png)`.

## Activity

`tickets/<folder>/activity.md` holds the ticket's comments and its history,
one dated, typed entry each, oldest first (STO-8, D47). People comment on a
ticket; every ticket write by the board or an agent appends what it
changed. It sits beside the ticket so a comment never contends with an
agent rewriting `## Handoff`, and history outlives the event log's
retention: it lasts as long as the ticket, archived with it and removed
only by its permanent delete. Agents' notes stay in the ticket's
`## Notes`; handoffs are read from the ticket and the log, and agents'
questions about the ticket are kept in its history (FH-190, below).

A ticket without the file has no activity; existing tickets need no
migration. The file is created by its first entry:

```markdown
# Activity: FH-42

### 2026-10-13T09:10:53Z · history · Robert · 0a1b2c3d

- created: backlog

### 2026-10-13T09:12:00Z · comment · Robert · 4e5f6a7b

state: open
edited: 2026-10-13T09:20:00Z
quote: Acceptance Criteria 2

> Tickets keep their place
> after a reload.

They do not keep it in Done.

### 2026-10-14T08:02:11Z · history · claude:5b0c7e2a-1f3d-4c8e-9a61-2d7f0e4b9c13 · 2a3b4c5d

- moved: up-next → in-progress
- edited: branch
```

**Entries.** An entry starts at a heading line outside code fences of
exactly the form `### <time> · <kind> · <author> · <id>` (the separator is
a space, U+00B7 and a space) and runs to the next one; text before the
first entry is the file's title and is kept as written.

- `time` is when it was written, RFC 3339 in UTC to the second.
- `kind` is lower-case letters, digits and `-`: `comment` or `history`.
  An entry of another kind, or whose time does not parse, is kept as
  written and not shown, so a later version can add kinds.
- `author` is who wrote it: a person's name (`user_name` in `config.yaml`,
  or the computer account's name; RUN-8) for the board's writes, or the
  agent's full run id (agent-protocol §2), or `unknown` for an agent call
  with no run. It is one line, at most 300 characters, with `·` written as
  `-`. A name that is not a run id and not `unknown` is a person.
- `id` is 1 to 64 letters, digits, `_` or `-`; Flashheart writes eight
  random hex digits, not used in the file, so two copies of a synced board
  do not collide.

**Comments** are written by people on the board, never by agents (D47).
After the heading and a blank line come its attributes, one `key: value`
line each up to a blank line, always at least `state`:

- `state`: `open` (new), `change-requested`, `addressed` or `resolved`
  (REV-6, FH-126); another value reads as `open`. A person asks for a
  change (from any state, so an addressed or resolved request is
  reopened) and resolves a request; an agent only marks a change request
  addressed. A comment never goes back to `open`.
- `edited`: when it was last edited, RFC 3339 UTC; absent until then. The
  board shows the comment as edited.
- `sent-to`: the run id (agent-protocol §2) of the live session, or one
  of its subagents, the person also sent the comment to when posting it
  (**Tell a session now**, D47, FH-127); absent for a comment not sent.
- `delivered`: when that session was handed the comment, RFC 3339 UTC;
  absent until then. Once it is set the comment can no longer be edited
  or deleted: the session has read what it says. Without it, a comment whose run has
  ended (or left the run window) was not delivered, and the board says
  so.
- `quote`: where the quoted part of the ticket is from (one line, at most
  200 characters, such as `Acceptance Criteria 2`); present only with a
  quote, which follows as a blockquote (`> ` before each line).
- Other keys are kept, in place, when the comment is edited.

Then its text, markdown, at most 16 KiB (`board.MaxSectionText`); a quote
is at most 4 KiB. Text and quote pass the secret scrubber (SEC-3), and a
heading of level 1 to 3 in the text outside code fences becomes level 4
and a code fence left open is closed, so it cannot start or hide an entry
(FH-4). It is shown as markdown without raw HTML (SEC-4).

A person may **delete** a comment posted by mistake (FH-140): its entry
goes, heading to the next entry, with the blank lines that separated a
last entry from the one before it, so the file reads as if it had never
been appended. A comment that is `delivered`, or whose `state` is
`change-requested` or `addressed`, is not deleted (a request is resolved
first). The write's history names the comment by id, never its text.

**History** entries list what one write changed, one bullet each, and
never the ticket's text, except a question's (below):

| Bullet | Meaning |
|---|---|
| `- created: <status>` | the ticket was created in that column |
| `- moved: <from> → <to>` | its `status` changed (a column or `rejected`; `->` is read too) |
| `- edited: <names>` | frontmatter keys (`priority`, `pr`), `title`, sections (`description`, `acceptance-criteria`, `test-plan`, `reproduction`, `context`), `review`; `body` for other text, `frontmatter` for a key Flashheart would not name or frontmatter that does not parse |
| `- ticked: <items>`, `- unticked: <items>` | `criterion N` and `review step N`, numbered from 1, when only their boxes changed |
| `- archived`, `- restored` | archived or restored (EDIT-8) |
| `- change-requested: <comments>` | comments the person asked for as changes (a new one written as one too), as `comment <id>` (REV-6, FH-126) |
| `- addressed: <comments>` | change requests an agent marked addressed |
| `- resolved: <comments>`, `- reopened: <comments>` | change requests the person resolved, or asked for again after they were addressed or resolved |
| `- deleted: <comments>` | comments the person deleted (FH-140), as `comment <id>` |
| `- asked: question <id>` | an agent asked a question about the ticket (`ask_human`, FH-190); by the asking run, when it asked |
| `- answered: question <id>` | a person answered it on the board; by the person, when |
| `- answered-in-session: question <id>` | the user answered it in the session's own chat instead; by the asking run, at the prompt that answered it |
| `- session-ended: question <id>` | its session ended with it still open; by the asking run, when Flashheart saw it (it can still be answered on the board while the run is in the run window) |

A bullet of another form is kept and not shown. History is worked out
from the write itself, comparing the ticket (and, for a review step, its
`review.md`; for a comment's state, this file's comments) before and
after, so every write path is described alike (D58).
`updated` and `rank` are not history, and neither are `## Notes` and
`## Handoff`: a reorder within a column, a note or a checkpoint records
none. A write that changes nothing records nothing.

**Questions** are the one history that keeps text (FH-190, D89): the
decision a person made is what a later reader needs. The question's
`<id>` is its question id (agent-protocol §7); its text follows the
bullet on lines indented by two spaces, one `key: value` each, so none of
it can start a heading, an entry or a code fence. Unlike other history,
a question's changes are stated by the write that records them, not
worked out from the files:

```markdown
### 2026-10-22T13:00:00Z · history · claude:5b0c7e2a-1f3d-4c8e-9a61-2d7f0e4b9c13 · 1a2b3c4d

- asked: question q-ABCDEFGHIJKLMNOP
  kind: decision
  question: Use the known objectives?
  option: Yes
  option: No

### 2026-10-22T13:04:10Z · history · Robert · 5e6f7a8b

- answered: question q-ABCDEFGHIJKLMNOP
  kind: decision
  question: Use the known objectives?
  option: Yes
  option: No
  answer: Yes, and add a test
  answer: for the empty case.
```

`kind` is the question's kind; `question` its text, one line of at most
1,000 characters; `option` each choice offered, at most 10 of at most 200
characters; `answer` one line of the board's answer each (at most 1,000
characters in all, without blank lines at its ends). The outcome entries
repeat the question so each reads alone. Text passes the secret scrubber
(SEC-3) and is shown as plain text. Each change is written once per
question, whoever writes it: `ask_human` writes `asked`, the board's
answer writes `answered` in the same write as its `## Notes` bullet, and
`serve` writes the outcomes no write makes (`answered-in-session`,
`session-ended`) from the runs in its run window, filling in an `asked`
or `answered` a failed write or an older binary left out; such an entry
is dated when it happened, not when it was written, so the file is not
always in time order. An entry with no ticket change beside it is
appended under the project lock as the file is then. An outcome the run window no longer shows when
`serve` next runs is not recorded; the board then says no answer was
recorded. The board reads a question from its history and from the run
window and shows it once.

**Writes.** Every write is under the project lock and atomic (STO-3) and
never touches the ticket file. A history entry is staged in the same
write as the ticket change it describes, written after it (§Multi-file
writes); a history that cannot be staged fails the write, and an archive
or restore is moved back. A comment is appended to the file as it is under
the lock; an edit replaces only that comment's entry, its heading,
unknown attributes and following blank lines kept, and carries the hash of
the file the person read: a stale hash is a conflict and writes nothing.
An edit of a delivered comment is refused (`delivered`). A delete, like
an edit, carries the hash of the file the person read and removes only
that comment's entry; a delivered comment is refused (`delivered`), an
open or addressed change request too (`open_request`), and the history
entry is staged in the same write. Marking a comment
delivered is done by whoever delivers the session's inbox (agent-protocol
§4), never by a person; like a state change it rewrites that comment's
entry, merging with the file as it is under the lock, and writes nothing
when the comment was not sent to that run or is delivered already; it is
not history. A state change rewrites that comment's entry the same way but merges
with the file as it is under the lock, and a request for changes moves
the ticket and marks its comments in one write, with one history entry.
New entries follow a blank line, in the file's line endings (CRLF when its
first line ends so); every other byte, a byte-order mark included, is kept.
The file is limited to 1 MiB: a comment that would pass it is refused,
and history stops being recorded (the ticket's writes go on). Serve's own
copies of linked files (REV-5) record no history.

## Files and the files index

`tickets/<folder>/files/index.yaml`:

```yaml
- file: 20261004T1412-board-desktop.png
  caption: Board at 1440×900, dark theme
  kind: screenshot        # screenshot | log | other
  source: /Users/robert/src/flashheart/.playwright/board.png   # where it was copied from
  run: claude:3f2a…
  added: 2026-10-04T14:12:09Z
  sha256: 9b1c…
```

Stored names are `<UTC timestamp>-<sanitised original name>`. Files are always
copies (`REV-1`); agents' own files may be cleaned up at any time, so anything
a ticket or review refers to is copied in before it is recorded (`REV-5`).
Adding a file appends one entry and keeps the rest of the index as written,
keys Flashheart does not know and comments included; an index that is not a
list of files is reported and never replaced. A file added from its bytes
(not a local path) has no `source`. A file a person adds on the board
(`REV-7`) has the person in `run`, its original name as the caption, and
the extension of what its content is (`SEC-7`): a PNG sent as `notes.txt`
is stored as `<time>-notes.png`; a pasted screenshot is
`<time>-screenshot.png`. Adding a file does not change the ticket file
and records no history (the event log records it, `EDIT-10`). The one
exception is the text an agent's rewrite replaced (§Section edits),
added in the same write as the ticket it was replaced in, with no
`source`.

## project.yaml

```yaml
key: FH                   # ticket id prefix (KEY-1); unique; absent until chosen (KEY-5)
former_keys: [FHX]        # keys the project used to have; it owns their ids, new ids use key (FH-203); absent when none
next_id: 43               # next ticket number (KEY-2)
retired: [FH-7]           # permanently deleted ids, never reused (EDIT-8); absent until a delete
name: Flashheart          # display name; defaults to the directory name
repos:                    # main-checkout paths seen by hooks or added by a merge (PRJ-3, PRJ-7)
  - /Users/robert/src/flashheart
settings:                 # per-project overrides of global config
  enforce_handoff: false
  quiet_minutes: 10
image: image.png          # the project's badge image, a file in this folder (FH-151); absent until one is set
```

Flashheart edits only the fields it writes (`key`, `next_id`, `retired`,
`repos`, `image`, `former_keys`), adding a missing one at the end, and keeps every other
line, the file's line endings and a byte-order mark (`STO-2`). Every
reader treats problems alike: a file that does not parse contributes
nothing, and a field of the wrong type or an invalid key is ignored; the
board shows each as a project warning. A `former_keys` entry that is not a
valid key, repeats an earlier one or is the project's own key is ignored
the same way. A list may be written as a single
value. A list that cannot be read is never replaced: adopting a repository
or retiring an id is refused until it is repaired.

A repository belongs to the project named after it (or its collision
name) that lists it in `repos`; when neither does, to any other live
project that lists it, then any archived one (`store.ProjectFor`,
FH-210). Paths compare after lexical cleaning, so a trailing slash in a
hand-edited list still matches. This is how a merged project's
repositories reach the target. Copying linked files (`SEC-6`) uses the
names only (`store.NamedProject`), since a synced `repos` list can name
any path.

### The project image

`image` names the picture the board shows on the project's badge instead
of its key (FH-151, D82): a plain file name in the project folder (no
path), a PNG or JPEG. Set from the board, it is always `image.png`: the
upload is judged by its bytes (SEC-7; only JPEG and PNG are taken, at most
20 MB and 50 megapixels, checked from the header before any pixel is
decoded), cropped to its centre square, scaled to 128×128, turned upright
by its EXIF orientation, and written as a plain PNG (so nothing the source
carried besides pixels, EXIF location included, is kept). The file and the
field are written in one transaction under the project lock, the file
first; an earlier image under another name is removed after. Clearing
removes the field and the file it named. The original upload is never
stored.

A reader that finds the field but no such file, a value that is not a file
name, or a file that is not a PNG or JPEG by its bytes shows the key and a
project warning; nothing else breaks. The image is served only through the
authenticated API (`GET /api/projects/<project>/image`), as a ticket's
files are, with a version in the URL that changes with the file's bytes.

## config.yaml

```yaml
version: 2
auto_create_projects: true
quiet_minutes: 10
lease_minutes: 30         # a claim outlives its run's last activity this long
activity_seconds: 60      # at most one activity record per run this often (agent-protocol §3)
enforce_handoff: false    # HOOK-6; a project's settings.enforce_handoff overrides it
user_name: ""             # who answers agents' questions (RUN-8); empty: the computer account's name
event_retention_days: 90
done_column_limit: 20
attachments:
  max_bytes: 20971520
ui:
  theme: system           # system | light | dark
  density: normal         # compact | normal | detailed
  colour_by: type         # type | priority | age | none
  hidden_columns: []      # real columns left off the Board: backlog (FH-41); absent shows all
  editor: formatted       # formatted | markdown: how a section opens for editing (FH-16)
  project_names: list     # list | wave: how the rail shows full project names (FH-232)
  older_projects_after: 30d   # 7d | 14d | 30d | 90d | 365d: no changes for this long makes a project an older one (FH-234)
  scopes:                 # remembered view and filters, per project or "all"
    flashheart: {view: board, type: {include: [bug, spike]}, workstream: {exclude: [board-ui]}, state: blocked}   # view: board, agents, workstreams or table
  expanded_workstreams:   # finished workstreams shown expanded, per project (FH-68); absent: all collapsed
    flashheart: [foundation]
```

Each of a scope's `type`, `priority`, `workstream` and `age` (today, week or
older) filters lists the values shown only (`include`, any of them) and the
values hidden (`exclude`), at most 100 each. A bare value, the form before
FH-39, reads as one included value; `hide_later` is ignored. A scope's
`state` is one of `all`, `blocked`, `unblocked`, `repair`, `working` or
`rejected` (FH-59); empty means all. The
`virtual_columns` list of earlier versions
is ignored, and dropped when preferences are next saved.

`expanded_workstreams` lists at most 500 workstream slugs per project. The
Workstreams view drops a slug once its workstream is no longer finished or
no longer exists, so the choice lasts only while the workstream stays finished.

A workstream's rename (FH-170, D78) rewrites its old slug to the new one
in its project's scope (`workstream` include and exclude) and
`expanded_workstreams` list, under the root lock once the rename has
been written. It is best effort: a `config.yaml` that cannot be read as
settings or written is left as it is and the rename stands. The `all`
scope and other projects' choices are left, as their bare slugs may name
other projects' workstreams.

Flashheart rewrites only the `ui` keys when preferences change, keeping the
other settings, unknown keys and comments. A change from the board is saved
as the preferences it changed, applied to the file as it is when written
(FH-173, D80): one project's scope or expanded list is replaced without
touching the others, so a board tab that loaded before a rename does not
put the old slug back.

`config.yaml` is read through the root like every board file (SEC-2): a
symlink to a file inside the root is followed, but one that points outside
it is refused, as unreadable settings (`serve` does not start, hooks log the
error to `hook-errors.log` and record nothing, MCP tools fail, `doctor`
reports a problem). A file larger than 1 MiB is refused the same way.

A root without `config.yaml` is version 2. A `version` below 2 is
invalid settings (format 1 is no longer read, D55), and Flashheart refuses
to write to a root with a newer version than it understands.

## Event log

`<project>/.flashheart/events/YYYY-MM-DD.jsonl` (UTC date), one JSON object
per line, appended under the project lock by `flashheart hook` (and later
`mcp` and `serve`). Schema and event kinds:
`docs/dev/specs/agent-protocol.md` §3. Events name tickets by id. Readers skip
malformed lines and unknown kinds. Files older than `event_retention_days` are
deleted by `serve` at startup and daily, with the session inboxes (in
`inbox/` or the old `answers/`) last written on their days, after which
`serve` moves any inbox left in `answers/` into `inbox/`; at the same time `serve` deletes activity state no
hook has written for `stale_hours` (12), left by a session that never
reported its end (agent-protocol §3, §4; FH-82). The only other deletions are
permanent deletes the user confirms: of an archived ticket (`EDIT-8`), whose
events are left to this retention, and of an archived project (`PRJ-5`),
whose event log goes with its directory. A project merge (`PRJ-7`,
§Merging projects) rewrites the target's day files with the source's
events rather than deleting them.

## Archived projects

Archiving moves `<root>/<project>/` to `<root>/.archive/<project>/` under
the root lock and sets the directory's time, which dates the archive.
Restoring moves it back, refused while a live project has that name. An
archived project's ticket ids (live and archived inside it) count as done
for other projects' blocking, and its key stays taken. A permanent delete
checks its preview as a ticket's does (§Columns): the same reference scan,
for any of the project's ids, without a lock and again under the root lock
and the lock of each project it rewrites, in name order; its token also
covers the project's key and ticket ids. It removes other projects'
`depends-on` entries naming its tickets,
adds its key to `<root>/.flashheart/retired.yaml` (`keys: [AL]`), and
removes the directory. All of it is by project name, never a path, and a
symbolic link anywhere on the project's path is refused. A writer that was waiting for a
project's lock while it was archived finds it gone and writes nothing.

## Merging projects

A live project (the source) can be merged into another live project (the
target) so its tickets keep their ids (PRJ-7, FH-204, D92): the target
takes the source's key, and any former keys it had, as `former_keys`
(§Ticket ids).

The preview (`store.PlanProjectMerge`, shared by the board and the
command line) takes no lock and writes nothing. It lists the source's
live and then archived tickets that move, its workstreams with their
slugs in the target, the repositories and retired ids the target gains,
the keys the target owns afterwards, whether the target takes the
source's badge image, the source folder's other entries that are kept and
the folder they go to (step 10), and workstream titles both projects use. A
source workstream whose slug the target already has is renamed
`<source key in lower case>-<slug>`; when that is taken too (in either
project, or by an earlier rename) a number is added, `-2`, `-3` and so on,
skipping numbers that end in `0`, shortened to stay a valid slug.

It refuses, with a reason each, when the source is the target, either is
missing or archived, the target has no key of its own in `project.yaml`,
a live agent session works in the source or holds a claim on one of its
tickets (the caller folds the event log and passes the live sessions;
store does not read it: serve and the command line both use
`livesessions.For`, every live project's log over the run window in time
order, a run not Ended with its home project and the ticket its claim
holds within the lease, FH-207), or an id, live, archived or retired, would be in
the target twice. A refused preview has no token.

Its token fingerprints what the merge depends on: every file of the
source but its own `.flashheart/` folder (event log, inboxes, locks), by
path, size, modification time and, for markdown and YAML, content; and of
the target its `project.yaml`, its live and archived ticket folders'
names and its workstream files. Agents working on the target's tickets
therefore do not make a preview stale, while anything that changes what
moves or what clashes does. A merge given a token that no longer matches
is refused and writes nothing.

The merge (`store.MergeProject`, FH-205, D93) is never the permanent
delete: other projects' `depends-on` entries naming the source's tickets
are left as they are and resolve to the target. It plans again without a
lock and refuses a stale token at once, then takes the root lock and both
projects' locks in name order, plans again (asking the caller for live
sessions once more) and goes ahead only when that plan's token is the one
it was given. A symbolic link on either project's path, its `tickets/`,
`.archive/tickets/` or `workstreams/`, or as a source ticket folder or
workstream file, is refused before anything is written. It then writes
the journal `<root>/.flashheart/merge.json` and carries out these steps
in order, recording each in the journal once done:

1. `renames`: each clashing workstream is renamed inside the source, as
   a slug rename is (§Workstream): its file, then the source's
   workstreams and live and archived tickets that name it, then the old
   file's removal. No target file is rewritten.
2. `project`: the target's `project.yaml` gains the source's key and
   former keys in `former_keys`, its repositories in `repos` and its
   retired ids in `retired`, keeping every other line; so the moved ids
   resolve to the target from the first ticket moved, and agents in the
   source's repositories record in the target (§project.yaml).
3. `tickets`: each source ticket folder, live then archived, is renamed
   into the same place in the target, one at a time, so a ticket is in
   exactly one project at every moment. Its files (ticket, review,
   activity, files index and attachments) move with it untouched.
4. `workstreams`: each source workstream file moves to the target's
   `workstreams/`.
5. `preferences`: the source's UI preferences in `config.yaml` move to
   the target, renamed workstreams included, best effort as a rename's
   are (§config.yaml): its expanded finished workstreams join the
   target's, and its filter scope becomes the target's only when the
   target has none.
6. `events`: each of the source's event day files is merged into the
   target's file of that day (FH-206): both projects' events, each file's
   own order kept and the two interleaved by `ts`, the source's events
   recorded with the target's `project` (and a `claim`'s `home` that
   named the source, the target's). A line that cannot be read keeps its
   place after the line before it. The target's file is written whole
   and atomically, then the source's removed.
7. `activity`: each session's activity state moves to the target; a
   session with state in both keeps every run of either (for a run in
   both, the state with the later hook event) and the target's claim
   reminder, else the source's (hooks' format, `hooks.CombineActivity`).
8. `inboxes`: each session's inbox, in `inbox/` or the old `answers/`
   (the latter first), is appended to its inbox in the target's
   `inbox/`; a comment or change request on a source ticket names the
   target as its `project`, so the session's next prompt delivers it
   from there and marks it delivered on the ticket where it is now.
   Other projects' files are not rewritten (FH-211): an entry waiting
   in another project's inbox still names the source, and its delivery
   finds the ticket in the live project whose key or former key numbers
   its id (`store.TicketProject`); a `claim` in another project's log
   still names the source as its run's `home`, and `project.merged`
   moves every run homed in the source to the target as the log is
   folded.
9. `record`: the target's log gains `project.merged` (agent-protocol
   §3), the human's, at the journal's `started` time, naming the source
   and its key and never its tickets.
10. `files`: nothing the person put in the source folder is deleted
    (FH-222, D95). Its badge image moves to the target, named in the
    target's `project.yaml`, when the target has none that can be shown
    and no file of that name. Every other entry at the top of the folder,
    in `.archive/`, among the live or archived ticket folders or among the
    workstream files moves to the same place under
    `<root>/.flashheart/merged/<source>/` (`<source>-2` and so on when an
    earlier merge left one). The Finder's `.DS_Store` files are neither
    listed nor kept. Flashheart never reads or deletes the kept files.
11. `source`: the source folder is removed, refused while it still holds
    a ticket folder or workstream file. Its key is not retired: the
    target owns it.

The journal is removed last. It is JSON: `version` (1), `source`,
`target`, `sourceKey`, `started`, the `formerKeys`, `repos`, `retired`
workstream `renames` (old slug to new), badge `image` and `keptIn` folder
from the plan, and `done`, the
steps finished. Each step can run again with the same result: a rename
cut short (the new file written, the old one not yet removed) is finished
by removing the old file and rewriting the references left; a folder or
file already moved is not in the source any more. A history step that
wrote the target's file but did not remove the source's merges them
again leaving out every source line the target holds already (as many
times as it holds it), so nothing is carried twice and lines appended to
the source between the crash and the resume are carried too; a session's
activity state already moved whole is kept as it is, and `record` adds
its event only when the target's day file does not hold it yet. A merge cut short
anywhere is finished by `store.ResumeMerge`, which `serve` runs at
startup, before the board is read, and every merge runs first; while the
journal is there a preview refuses with the reason. A journal that cannot
be read, or that a newer version wrote, stops merges until the person
removes it. Between the crash and the resume the board reads both
projects as they are, each ticket in one of them, and no session's inbox
in either is taken (`store.ErrMergeUnfinished`, FH-211): the resume
carries the source's inboxes into the target again, and an entry taken
from the target in between would come back. Delivery there waits for the
resume, pending answers included; queueing goes on. Steps a later version
adds go before `source`; a journal that does not list one as done runs it
on resume, as a journal written before FH-206 runs the four history
steps. Every writer of the event log, inboxes and activity state holds
the project's lock, as the merge holds both projects', so none appends
while a history step reads and replaces a file; one that waited for the
source's lock finds the project gone afterwards and writes nothing.
`serve` reads every project's log again when a project disappears,
since the merge rewrites the target's day files instead of appending.
What is left of the source's `.flashheart/` folder (its lock, files
Flashheart does not know) goes with it.
