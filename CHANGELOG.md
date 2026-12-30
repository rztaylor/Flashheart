# Changelog

All notable changes to this project are documented here. The project follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Added

- **A thinner sidebar for many projects** (FH-230, FH-232, D99, D100). It
  is 48px wide instead of 64px and shows 22 projects in an 800px window
  instead of 13. Each project without an image has its own colour. Pointing
  at the sidebar, or moving to it with the keyboard, slides it out as a list
  with every project's full name; typing filters it. A wave of the names
  around the mouse can be chosen instead: *Project names* in the Settings
  menu. Projects with no changes for a month move to an Older projects
  pop-out at the foot, which shows when something inside needs you; active
  projects that do not fit the window go into a second one. This replaces
  the browser tooltip, whose ticket counts are in the All projects Overview.
- **Choose when a quiet project moves to Older projects** (FH-234, D101):
  after 7 days, 14 days, 1 month, 3 months or 1 year, under *Older projects*
  in the Settings menu. It is 1 month until you choose.
- The flashheart skill is a short guide with detailed pages (FH-189,
  D98). The guide says what Flashheart is for, the rules, the session
  loop and which page to read before each kind of task; pages on writing
  tickets and handoffs, finishing and the review, questions and comments,
  and workstreams are read when needed, so new guidance no longer means
  cutting other lines, and the wording shortened for FH-187 is back. Codex
  now gets the same skill, in `~/.agents/skills/flashheart` (a Flashheart
  skill copied there by hand is taken over), instead of the whole text in
  its global `AGENTS.md`. Both agents' global instructions file
  (`~/.claude/CLAUDE.md`, Codex's `AGENTS.md`) gets a short marked section
  saying Flashheart tracks the work and to use the skill; setup adds it,
  through a dotfiles symlink if there is one, the session start keeps it
  current and uninstall removes it, leaving your text untouched. `doctor`
  reports each missing or out-of-date skill file and section. Existing
  installs update at their next session start; run `flashheart setup
  claude` once to add the `CLAUDE.md` section (protocol version
  unchanged).

- **A project can own tickets numbered under a key it used to have.**
  List the old keys as `former_keys` in the project's `project.yaml`:
  its tickets keep their ids, show no key warning, and open, move,
  archive, restore and take attachments as usual, from the board and
  from agents. New tickets use the current key, and no other project can
  take a former key. This is the groundwork for merging one project into
  another (FH-203).

- **See what merging one project into another would do.** A preview
  lists the tickets (live and archived) and workstreams that would move,
  workstreams renamed because the other project already has their name,
  the repositories added and the keys the project keeps, and says why a
  merge cannot be made, such as an agent still working in the project.
  The merge goes ahead only if nothing it showed has changed since
  (FH-204).
- **Merge one project into another, keeping its ticket ids.** Every
  ticket, live and archived, moves with its history, comments, review
  and attachments; workstreams move too, renamed where the other project
  already has the name. The project keeps the merged project's key, so
  its tickets keep their ids and dependencies on them from other projects
  still work. A merge cut short by a crash finishes the next time
  Flashheart serves the board (FH-205). The board and command line
  controls follow.
- **A merge keeps the merged project's history and waiting answers.**
  Its activity history joins the other project's in time order, and
  answers and comments an agent session had not picked up yet reach it
  with its next prompt from the project it joined. The merge itself is
  recorded in the project's history (FH-206).
- **Merge a project into another from the board.** *Merge project into…*
  in the menu behind the cog, or its row in All projects' archive, asks which
  project to merge it into, shows the preview or why the merge cannot be
  made, and merges on confirm, then opens the project it joined. If the
  board changed after the preview, the dialog shows the new preview
  instead of merging (FH-207).
- **Merge projects from the command line.** `flashheart merge <source>
  <target>` prints the same preview as the board and asks before it
  merges; `--dry-run` only shows the preview, and `--yes` merges without
  asking, for scripts. Name each project by its folder or its key. When
  the merge cannot be made, or there is no terminal to ask in and no
  `--yes`, it says why and exits 1 without changing anything (FH-208).
- **A merge deletes none of your own files.** The merged project's badge
  picture goes to the project it joined if that has none. Notes and any
  other files you put in its folder are kept in `.flashheart/merged` in
  the board folder, and the preview lists them (FH-222).

### Changed

- **Workstream maps are easier to follow.** Rows are ordered so that
  tracks cross as little as possible and stay short, where they used to
  follow ticket order; chains with nothing to do with each other get rows
  of their own. A 30-ticket map that had 34 crossings now has 7 (FH-228).
- **The cog opens a menu.** It has Theme (System, Light, Dark), *Merge
  project into…*, *Archive project…* and *About Flashheart*, which shows
  the version, build, agent protocol and board root. Merge and archive act
  on the project you are viewing, or ask which on All projects. *Archive
  project…* is no longer in a project's Archive view (FH-223).
- **Building Flashheart now needs Go 1.27.5 or later.** The release
  binaries are built with it too.

### Fixed

- **Choosing a project's image no longer makes the project look active.**
  Only changes to its tickets and workstreams do, so an old project stays in
  Older projects when you change its image or settings (FH-233).
- **The board opens in Safari.** It used to say "Authentication required",
  because Safari drops the cookie that signs the browser in to a local
  address. Singleserve 0.2.3 gives such browsers a fallback cookie; other
  browsers keep the stricter one (FH-231).
- **Quitting no longer sometimes takes five seconds.** The board waited for
  connections the browser had opened but never used (FH-231).
- **Agents in a merged project's repository record work in the project
  it joined.** After a merge, the next session in the merged project's
  repository used to start a new, empty project with the old name; its
  activity, claims and new tickets now go to the project it was merged
  into. Any repository listed in a project's settings is found the same
  way (FH-210).
- **Comments queued in other projects follow a merged project.** A
  comment on one of a merged project's tickets that was waiting for a
  session homed in another project now reaches it and shows as delivered
  on the ticket where it is now, and a session that worked in the merged
  project shows the project it joined. While a merge cut short by a crash
  is unfinished, its two projects' waiting answers and comments are held
  until it is finished, so none is shown twice (FH-211).
- **Workstream tracks no longer look joined where they only cross.**
  Tracks to different tickets used to share one line between columns, so
  a ticket could look as if it waited for everything beside its real
  dependency. Each track now has its own lane, tracks meet only at a
  ticket they share, and a track passing across another is drawn as a
  bridge. A link that a longer chain of tickets already implies is no
  longer drawn. Track is never dotted any more: a ticket on hold shows
  the no-entry sign instead (FH-200). A ticket that feeds several tickets
  stacked in the next column, or several that feed one, now branches
  off or merges onto a single trunk instead of a ladder of parallel
  lines (FH-201).

## [0.5.0] - 2026-10-24

The first published release. Flashheart is a local kanban board for
projects built with AI coding agents: one `flashheart` binary that serves
the board in your browser, and the MCP server and hook handler that
Claude Code and Codex sessions use to record what they are doing, so you
can see every project at once and a lost session can pick up where it
left off. Everything runs on your computer; nothing is sent anywhere.

Prebuilt archives for macOS (Apple silicon and Intel) and Linux (x86-64
and ARM) are attached, with a `SHA256SUMS` file. Install and setup are in
the
[README](https://github.com/rztaylor/Flashheart#set-up-in-four-steps).

### Added

- **A board of markdown files.** Each project is a folder in your board
  root (`~/reports/Kanban` by default), and each ticket a folder holding
  its markdown file, its review and its attachments, with its column in
  the frontmatter (`docs/dev/specs/board-format.md`). Obsidian or any
  editor can edit them; the board picks up a change within a second.
  Writes are atomic, locked per project and refused over a newer version,
  with a side-by-side conflict dialog when a save loses a race.
- **The board in your browser.** `flashheart` opens a private,
  authenticated board on a loopback address and returns the terminal.
  Views: an Overview of what needs your decision, what is ready for
  review, what is at risk and what is in progress, for one project or all
  of them; a Board in three densities with filters, a Needs you filter,
  drag-and-drop and keyboard moves with Undo; Workstreams drawn as railway
  lines of dependent tickets; and a sortable Table. Light and dark themes
  meet WCAG 2.2 AA; the board can be driven by keyboard and has a phone
  layout.
- **Tickets you can work on.** Every ticket has a full page that edits in
  place, with a formatted markdown editor, pasted screenshots and dropped
  files, acceptance criteria to tick, the agent's handoff and review with
  its evidence, comments, change requests in review, and a lasting
  history of who changed what. A comment can be sent straight to the
  session working on the ticket. Projects and tickets can be archived,
  restored or, after a check of what refers to them, deleted; a project
  can show its own image instead of its key.
- **Claude Code and Codex on the board.** `flashheart setup claude` and
  `flashheart setup codex` show the hooks, MCP server and instructions
  they would add as a diff and apply them only when you say yes;
  `--uninstall` removes only Flashheart's entries. Hooks then record each
  session, its subagents, turns, edited files, permission prompts and
  questions, and tell a new session about its ticket's handoff. Hooks
  never store prompts, commands or tool inputs and outputs, scrub likely
  secrets, finish quickly and fail open: Flashheart failing never breaks
  an agent session. A Codex session without hooks still gets a run of its
  own through the MCP server.
- **MCP tools for agents** (agent protocol 2): find work
  (`board_context`, `list_tickets`, `get_ticket`), hold it (`claim`,
  `release`), record progress (`checkpoint`, `update_ticket`, `move`,
  `write_review`, `attach`), file and group work (`create_ticket`,
  `create_workstream`, `update_workstream`, `set_project_key`) and ask
  you (`ask_human`). Agents never move a ticket to Done. The skill
  installed by setup tells agents when to use each, and asks for tickets
  and handoffs a person can read; it updates itself after an upgrade.
- **Questions and answers.** An agent's question shows as Needs you on
  its ticket and in the Overview; answer it there and the answer reaches
  the session with its next prompt, or at once through `flashheart await`
  when the session waits for it. A question answered in the session's own
  chat leaves Needs you, and the ticket's history keeps the question and
  what became of it.
- **Handoffs.** A checkpoint rewrites the ticket's handoff (what is done,
  what is next, in plain words). A project can opt in to handoff
  enforcement (`enforce_handoff`): a session that tries to stop with
  edits since its last checkpoint is asked, once, to checkpoint first.
  A session that edits files without a ticket is asked once to claim or
  create one.
- **`flashheart doctor`** checks the board root, both agents' hooks, MCP
  registration, skill or instructions, Codex hook trust and recent hook
  errors, with the fix for each, and changes nothing.
- A copy-paste prompt that moves a project's existing to-do lists,
  roadmaps and plans onto the board, with your approval
  (`docs/user/migrating.md`).
- Release archives built and published by GitHub Actions from this
  changelog; `flashheart version` prints the version, commit, build time
  and agent protocol version.

### Compatibility

- Boards stay readable across releases (D88): every later release reads
  the boards this one writes, without a manual step. Commands, flags,
  the HTTP API and the UI may still change before 1.0.
- The agent protocol is version 2. A later release that changes it in a
  way that is not additive raises the version and its notes say to run
  `setup` again.
- Hook adapters are built against payloads recorded from Claude Code
  2.1.288 and 2.1.291 and from Codex 0.160.0 (CLI and the ChatGPT desktop
  app). Flashheart is developed on its own board with Claude Code up to
  2.1.300; later agent releases are expected to work but are not
  recorded.

### Known limits

- macOS binaries are not signed or notarised. Installing with the
  README's `curl` command avoids Gatekeeper's prompt; an archive
  downloaded with a browser needs its quarantine attribute cleared.
- No Windows build and no Homebrew tap yet.
- Codex skips a hook until you trust it with `/hooks`; `doctor` names the
  hooks that need trusting after setup changes them.
- Question outcomes are recorded while the board is running: one that
  happens while it is closed for more than two days is not recovered.
