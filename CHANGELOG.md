# Changelog

All notable changes are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.19.0] - 2026-12-28

### Added

- `agentyard slim` (macOS) lets a worktree share its unchanged tracked files with the main checkout
  through APFS clones, so they take no second copy on disk. `slim install` does it for every new
  worktree through a global git hook (git 2.54 or newer), `slim hook claude` for the ones Claude Code
  makes, and `slim run` for existing, idle ones.

## [0.18.1] - 2026-12-26

### Fixed

- A Claude Code session file with leftover bytes after its JSON object no longer marks every worktree
  as "in use (could not check)". The object is read and the leftover bytes are ignored.
- A pull request in a repository that requires no review was shown as "Awaiting review, approval not
  confirmed" although it could be merged. With passing checks and a clean merge it is now "Ready to
  merge". A requested review or requested changes still hold it back.

## [0.18.0] - 2026-11-17

### Added

- Back up non-artifact ignored worktree files, including `.env` and initialized submodules' files,
  under agentyard's data directory before removal, with a manifest, private permissions, size and
  disk-space guards, atomic copies and 30-day retention. Removal results, CLI output and autoclean
  audit logs report the backup path; dry runs report the count and size without copying.

### Changed

- Scheduled cleanup relies on Go's artifact classification and ignored-file backups instead of
  skipping worktrees containing `.env`, `.local/` or local databases. Nested build/cache output is
  excluded from backups, including `.local/bun-cache/`.

### Fixed

- Submodule commits reachable only from an origin tag no longer keep an otherwise merged worktree.
  Background scans refresh origin's branches and tags hourly; local-only commits still keep it.
- Scheduled cleanup keeps its due time across agent restarts instead of restarting the interval,
  and checks for overdue runs every minute after machine sleep. The startup delay still applies.

## [0.17.0] - 2026-11-12

### Added

- Opt-in scheduled worktree cleanup through Claude Code or Codex with only agentyard MCP tools, enforced idle time and dry-run plans, background-agent audit logging, and `agentyard autoclean run|log`.

## [0.16.6] - 2026-11-07

### Fixed

- A topic carried over from an earlier summary said "No sessions in this run" and offered no way to
  continue it. It now shows its last sessions, up to three, newest first, with the note each was given,
  its branch and PR, and the resume command. A session another tool started, such as a review, is
  named by its folder, since it has no prompt of its own. A topic whose sessions all moved to other
  topics says "No session left to resume".

## [0.16.5] - 2026-11-07

### Fixed

- The Summary page's project list, its project sections and the topics in each project are ordered
  by the live "active … ago" times, newest first, and reorder as those times move. The part of the
  page you are reading stays in place.

## [0.16.4] - 2026-11-07

### Fixed

- A project's and a topic's "active … ago" on the Summary page now follow their sessions as they
  run, instead of keeping the time of the last summary. The page updates them every minute, without
  summarizing again. A new session counts for its folder's project before any summary has seen it.
  What a summary says, and when a snoozed topic comes back, still go by the summary.

## [0.16.3] - 2026-11-07

### Fixed

- The Summary page kept its first "Synced" time and "… ago" labels until you reloaded it. It now
  updates them every minute, and when you come back to the tab, without summarizing again. The other
  tabs also keep their "… ago" labels current between reloads.

## [0.16.2] - 2026-11-07

### Changed

- **Snooze** and **Unsnooze** are now bordered buttons beside the topic's name, instead of faint text
  at the bottom of the card.

## [0.16.1] - 2026-11-07

### Fixed

- The compound topic call could take longer than the two minutes a summary call may run, and was cut
  off, leaving the window's new and changed sessions under Unsorted. It now gets five times as long.
- A summary call that fails is now logged with its reason, for the note and topic passes alike.

## [0.16.0] - 2026-11-07

### Changed

- Topics compound. A summary used to file each project's sessions in a call of its own and then brief
  topics in batches; now one call gets every open topic with its brief and every session since the
  last summary, and returns the whole updated topic list: which topics continue, which merge, which
  split, which sessions belong to each, and every brief, written on top of the previous one. A topic
  keeps its id when it continues or absorbs another, so snoozes hold. A very large window takes a
  few calls, each seeing the topics the last one left. The first summary after upgrading regroups the
  existing topics once, which merges duplicates earlier runs made. Anything the answer leaves out
  stays as it was.

## [0.15.0] - 2026-11-06

### Added

- Snooze a topic on the Summary page. It moves to a **Snoozed** tab and stays there until one of its
  sessions is active again, when it comes back by itself; **Unsnooze** brings it back sooner.
  Snoozes apply to the latest summary, never to saved runs, and `get_summary` omits snoozed topics
  and counts them in `snoozedTopics`. Only this Mac can snooze, with the page's token.

### Changed

- The list of projects puts "active 10 minutes ago" on its own line.

## [0.14.0] - 2026-11-06

### Added

- Topics can span repositories. Classifying a session now offers the topics of every project, so a
  session in one repository joins work another started (an infrastructure change for a feature
  tracked from an application repository) instead of opening a duplicate topic. The topic shows once,
  under the project it started in, with "also in" naming the other projects, and its brief is
  written from all of its sessions.
- The list of projects says when each was last active, such as "10 minutes ago", and is ordered by
  it.

### Changed

- Topics say "last active 10 minutes ago" instead of counting whole days ("0 days").

## [0.13.0] - 2026-11-06

### Added

- Summary projects get a name. The first summary that sees a project asks the model for a short,
  readable name ("AI Adoption Onboarding" instead of `~/Documents/Claude/Projects/AI Adoption
  Onboarding task`), saves it and keeps it, so it never changes between runs; the project's path
  still shows beside it and its topics stay where they are. A second checkout of the same repository
  is told apart by its owner folder. If naming fails the path shows, and the next run tries again.
  `get_summary` returns the name and filters by name or path.

## [0.12.1] - 2026-11-06

### Fixed

- Sessions are dated by their last message, not by their transcript file. Claude Code keeps writing
  bookkeeping lines (titles, costs, its bridge state) to idle transcripts, so a session untouched for
  days could look active now: it showed up in the last 24 hours of a summary and near the top of
  Sessions with a wrong "Last active". Summaries no longer re-summarize a session when only those
  lines change. Sessions are read again once after upgrading.

## [0.12.0] - 2026-11-06

### Changed

- **Every summary topic has a brief.** A topic is one piece of work and can span many sessions. Its
  brief is written from all of them: what the work is about, where it stands, what is waiting on you
  and what comes next, in plain words, with PR numbers, finding codes and plan units explained. The
  one-line topic status, which often said little more than a PR number, is gone. Topics saved by an
  earlier version get a brief on the next run. `get_summary` in `agentyard mcp` returns the briefs.
- **No more "Other" project.** Headless runs in scratch folders, such as cross-model review peers and
  an app's `claude -p` jobs, are left out and counted, because the session that started them reports
  on them. A folder outside any repository is its own project, and a removed Orca workspace keeps its
  repository's name.
- **A list of projects to jump between.** Beside the summary sits a list of its projects, with each
  one's topic count and how many sessions wait on you or are blocked, and it marks the project you are
  reading. On a phone it is a **Jump to project** menu. Topics open to show their sessions, so a long
  summary is a short page. The run's details say how many headless runs were left out.

## [0.11.1] - 2026-11-06

### Fixed

- A session whose summary leaves out some of its sub-agents keeps its own note; only the missing
  sub-agents show as not summarized. Before, one omission cost the whole session its note, which
  made sessions with many sub-agents come back not summarized run after run.
- `summarize` in `agentyard mcp` waits up to 50 seconds, under the minute many MCP clients allow a
  tool call; a longer run answers that it is still running and `get_summary` shows it in progress.

## [0.11.0] - 2026-11-06

### Added

- **Session summaries, off by default.** A Summary page says where each Claude Code and Codex session
  got to, what it is waiting on you for or blocked on, and what comes next. A summary runs every
  morning (07:00 by default, after wake if the Mac was asleep) and **Summarize** runs one for the last
  24 hours. Work is grouped by repository (worktrees count as their repository), then topic, then
  session, newest first, with how long ago each session was touched, its branch and PR, sub-agents and
  Copy resume. Topics carry over with how long they have been open, stay visible 7 days after their
  last activity and leave after 14. Every run is saved, failed ones included, and reopens from a dated
  picker; a failed run shows the previous good summary under its error.
- One provider writes the summaries, Claude (`haiku`) or Codex (`gpt-6-luna`), through your own CLI
  login, and it never switches to the other. Each run sends clipped transcript excerpts to that
  provider's company. The CLI runs in an empty folder with its tools, MCP servers and session
  persistence off, the prompt on stdin, and its answer is checked against a schema. Nothing runs and
  no model is called while summaries are off. State is kept private in
  `~/Library/Application Support/agentyard/summary`.
- `agentyard install` asks once whether to turn summaries on, naming the company that would receive
  excerpts; `--yes` keeps the previous choice or leaves them off. New flags: `--summary
  off|auto|claude|codex`, `--summary-at HH:MM` and `--summary-model` on `install`, and `-summary`,
  `-summary-at` and `-summary-model` on `serve`.
- MCP tools `list_summaries` and `get_summary` (read saved runs, no model call) and `summarize` (starts
  a last-24-hours run and sends excerpts to your provider).
- `POST /api/summary` starts a run and answers this Mac only; a browser request needs the page token
  and its own `Origin`. `GET /api/summary/status` and the Summary page follow the Sessions tab's
  rule (this Mac, unless `--sessions-lan`).
- `brew uninstall --zap` also removes the saved summaries.

## [0.10.0] - 2026-10-12

### Added

- **In use.** A worktree that would be Safe to delete is In use while a process has its working
  folder inside it (a shell, a dev server, Codex, Claude Desktop) or while it sits in a live Claude
  Code session's scratchpad. The reason names the process or session and says what the verdict is
  otherwise. Worktrees with other verdicts show an in-use chip. Folders are compared by identity on
  disk, so case, symlinks and `lsof`'s escaped names cannot hide a process.
- `agentyard remove [-dry-run] PATH...`: the re-checked removal from the command line.
- The MCP server warns in every tool result, and refuses `remove_worktrees`, when it is older than
  what is installed: its executable changed, the `agentyard` on PATH leads elsewhere, or the agent
  runs another version. Reconnect it after an upgrade.

### Changed

- The dashboard's copyable commands are `agentyard remove <path>`, which re-checks when it runs,
  instead of `git worktree remove`; every Safe to delete worktree now has one.
- Reclaimability is a field of the verdict table rather than its first two positions.
- Snapshots carry the agent's version.

### Fixed

- A worktree in use by a live session or process was shown as Safe to delete and could be removed.
- A failed check is never read as "nothing uses it": the scan holds every worktree back as In use,
  with the reason, and removal refuses. Removal checks again after re-reading HEAD and after keeping
  a copy, then compares the files with that copy once more, and drops the copy when it refuses.
- A worktree git calls prunable while its folder is still there is Keep, not Prunable.
- Untracked files are seen even when `status.showUntrackedFiles` is `no`, by the scan and by git's
  own check during removal.
- A worktree with a tracked file that goes through a clean filter (other than Git LFS's) is Keep: the
  filter decides what git sees, so bytes it drops are on disk only.
- A change staged after a removal kept its copy, and before git ran, refuses the removal.
- Live sessions are read from the installed agent's Claude Code folder as well as this process's, so
  an MCP server or a copied command started elsewhere sees the same scratchpads.
- A Prunable worktree whose folder came back before the removal ran is refused instead of removed.

## [0.9.0] - 2026-10-11

### Added

- Merge train in the Pull requests tab: ranked Close, Merge, Rebase, Fix, Review, Decide and Waiting
  lanes, one next step per PR, open/idle ages, stale notices and linked worktrees.
- Read-only MCP tools `merge_train` and `get_pr`, with snapshot source and age, lane counts, local
  evidence, PR descriptions and changed files, and an offline detail notice.
- Background PR validation on the head and base commits GitHub reports: ahead/behind, conflicting
  files, overlap with base changes, and proof that a clean merge adds nothing to the base. The merge
  runs in a throwaway repository with no config or attributes of the clone's or yours; anything that
  could still fake the proof (a shallow cut in between, several merge bases, merge or filter
  attributes in the commits) rules it out. Results are cached and saved with PR snapshots.
- Demo examples for every lane, including superseded changes, stale review with overlap and a fork PR.

### Changed

- PR snapshots include head SHA, base branch, update time and fork status. Dashboard and MCP share
  lane logic and the worktree join; `sync_worktrees` refreshes PRs after the worktree scan.
- MCP instructions describe the merge train workflow. agentyard never changes GitHub; close candidates
  must be read and confirmed, branches stay intact, and merges must respect branch protection.

## [0.8.0] - 2026-10-11

### Added

- Remove all safe: a button under the Safe-to-delete figure opens the remove dialog for every visible
  Safe to delete and Prunable worktree, across repositories, and follows the search and filters.
- Results from `POST /api/remove` and `remove_worktrees` carry `submodules`, the number of initialized
  submodules a removal deletes with the worktree; the dialog says so.

### Changed

- A worktree with submodules is no longer Keep just for having them. Every submodule checkout (found
  from the index's gitlinks, inactive ones included) is checked like a worktree: uncommitted or
  untracked files, assume-unchanged or skip-worktree files, another checkout in its ignored folders.
  Every submodule repository removal would delete (under the worktree's git dir, nested and
  deinitialized ones included, and wherever a checkout's `.git` leads: an embedded folder, a gitfile, a symlink) is
  checked for a stash, worktrees of its own, and commits in HEAD, a branch, a tag or a reflog that no
  branch of its origin has; a removal's fresh scan fetches origin's branches first. Any of those keeps the worktree, with the reason; otherwise its verdict is the one it would
  have without them.
- Such a worktree is removed with `--force`, which git requires for submodules, only by the checked
  removal: the dashboard's Remove or `remove_worktrees`. It gets no copyable command. Just before git
  deletes it, after any copy is kept, it must still be clean, with no file git status cannot see and
  its submodules unchanged (none newly initialized, no new work), and no new ignored file; otherwise
  it is refused.
- A new file inside an already ignored folder (other than build and dependency output) now changes a
  dry run's plan, so the removal refuses a worktree that gained one. Submodules' ignored files
  are listed with the worktree's own.

### Fixed

- A gone worktree whose registration still holds submodule repositories with commits on no remote is
  Keep, not Prunable: pruning it would delete them.

## [0.7.0] - 2026-10-11

### Added

- Remove worktrees from the dashboard. Reclaimable rows get a Remove button and each repository's
  cleanup panel a Remove all. Either opens a confirm dialog that first runs a dry run and lists what
  will go, what will not (with the reason), the ignored files that go with the folder (`.env` and the
  like), and for a dirty worktree the uncommitted files discarded, where they already are, and the
  ref that keeps a copy. Confirming removes; the result lists each outcome and the space freed.
  `agentyard demo` simulates removals from its own data and touches nothing.
- `POST /api/remove`, the endpoint behind it. It takes `{"paths": [...], "dry_run": bool}` (at most
  50 paths) and answers with the same per-path outcomes and totals as `remove_worktrees`, through the
  same code: one fresh scan per repository, only Safe to delete and Prunable, HEAD and content
  re-checked just before each `git worktree remove`. After a removal it starts a rescan and hides the
  removed rows until that lands.
- Dry runs return a `plan` per worktree. Passed back in `plans`, it makes the removal refuse a worktree
  that changed since (a new ignored file such as `.env`, other changes, another verdict). The dashboard
  always sends it; `remove_worktrees` takes it too.
- Results say what a removal discards: `modified` and `untracked` counts with the `contentRef` that has
  them, the ignored files, and, for a checked removal, the `backup` ref holding a copy.
- Rows that only the checked removal may delete (a dirty worktree, a detached HEAD whose commits exist
  nowhere else) are listed in the cleanup panel without a copy-ready command, with a note saying why.

### Changed

- Keep is decided by content, not by commit hash: a worktree whose uncommitted files and local commits
  are already on a remote ref by content (rebased, squash-merged, pushed later, ported) is no longer
  Keep. It is Safe to delete only when they are in the default branch itself; on another branch or a
  PR head it is Not merged.
- The comparison fails closed, to Keep: on a submodule or nested repository among the changes, on a
  changed path with a clean/smudge `filter` or a custom `merge` driver (so dirty files tracked by Git
  LFS stay Keep), on a staged version the disk no longer has, on a file mode the remote never had, on
  more than 1000 changed paths, and on more than 5000 untracked files or 64 MB of them (they would be
  hashed on every scan).
- A worktree is also Keep when it holds an initialized submodule, a file on disk marked
  assume-unchanged or skip-worktree (git status cannot see its edits), or a nested repository anywhere
  in its ignored folders, including under `node_modules/` or `vendor/` and with a differently cased
  `.GIT`.
- **The HTTP server is no longer read-only**, as 0.6.0 promised it would stay. `POST /api/remove` is its
  one write, and exactly this is allowed, from where:
  - only a client on this Mac (loopback or one of its own interface addresses; never the LAN, even with
    `-sessions-lan`), on top of the existing private-address and `Host` checks;
  - only with an `Origin` naming the dashboard's own host (a missing `Origin` is refused);
  - only with the random per-process token (`X-Agentyard-Token`) that the page embeds, and only in pages
    served to this Mac; it changes each time agentyard starts;
  - only for `application/json` and a body of at most 64 KB; unknown fields are refused;
  - requests are handled one at a time. Other devices on the LAN get no Remove button and no token.
- `--force` is now used, only for a dirty worktree whose every change a fresh scan has just proven to be
  in the default branch by content (git refuses such a worktree without it). 0.6.0 and the commits
  before this release never forced. It runs only inside the checked removal: the content proof is
  re-run on a snapshot of the worktree, that snapshot (HEAD plus every uncommitted and untracked,
  non-ignored file) is kept under `refs/agentyard/removed/<time>-<name>-<id>`, and the files and HEAD are
  read once more just before git deletes them. The same copy is kept for a detached HEAD whose commits
  are on no branch, tag or remote. A lock still stops it, since `--force` is passed once. Restore with
  `git worktree add <folder> <ref> && git -C <folder> reset HEAD~1`; delete with `git update-ref -d`.
  Clean worktrees, and Prunable ones, are removed without `--force`.
- Copy-ready commands never contain `--force`. Dirty worktrees and such detached HEADs get none, since
  a copied command would skip every check; they go only through the dashboard's Remove or
  `remove_worktrees`.
- A removal's fresh scan fetches once instead of retrying for about 40 seconds, and if that fetch fails,
  removals that rely on remote refs are refused (clean merged worktrees still go): stale remote-tracking
  refs cannot prove anything.
- Paths must be passed exactly as listed: one with `..`, `//` or a trailing `/` is refused.
- Removed rows stay hidden from every scan that began before the removal, through one shared owner for
  the dashboard and `agentyard mcp`.
- The README, SECURITY.md and the MCP server's instructions no longer say removal never forces or that the
  server is read-only.

### Fixed

- The removal dialog keeps keyboard focus while it removes, labels each Remove button with the full
  path, and shows the server's freed totals instead of adding them up itself.

### Security notes

- Every response now sends `X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors 'none'`,
  so no other page can frame the dashboard and disguise its Remove button.
- Removal is a write to your repositories from a web page. The guards above (this Mac only, `Origin`,
  token, JSON, `Host` check) are what stand between another web page or device and your worktrees.
- Known limits, stated in the README and SECURITY.md:
  - A file saved in the last milliseconds between the final re-read and git's delete is lost; the copy
    under `refs/agentyard/removed/` cannot hold it.
  - Ignored files (`.env`, local databases) are never in the copy. A new file inside an already-ignored
    folder does not change a dry run's plan.
  - A removal request has no deadline: a slow fetch or a huge worktree can keep it open for minutes,
    and the page's request cannot be cancelled.

## [0.6.0] - 2026-10-10

### Added

- `agentyard mcp`: a Model Context Protocol server over stdio, so Claude Code, Codex or any MCP client
  can query worktrees and clean up. Tools: `worktree_summary`, `list_worktrees` (verdict, repository,
  text, inactivity and size filters, explicit truncation), `get_worktree`, `remove_worktrees` and
  `sync_worktrees`. Answers come from the background agent, or its disk cache, and always state their
  source and age; `-demo` serves synthetic data.
- `remove_worktrees` re-scans each repository at call time and removes only worktrees that are still
  Safe to delete or Prunable, one path at a time with `git worktree remove` (never `--force`), with a
  `dry_run` mode and a per-path outcome that lists the ignored files removal deletes. HEAD is re-read
  just before each removal. Branches are never deleted, and the HTTP server stays read-only.

### Changed

- A worktree holding another checkout in its ignored folders, or a gone worktree whose detached HEAD
  has commits on no branch, tag or remote, or a folder that cannot be read, is now Keep instead of
  Safe to delete or Prunable: removing it would lose that work.
- The copy-ready command for a Prunable worktree is now `git worktree remove <path>`, which drops only
  that registration, instead of `git worktree prune`, which drops every stale one.
- Safe to delete reasons name the ignored files (`.env` and the like) that removal would delete.

## [0.5.0] - 2026-10-08

### Added

- Pull request History with Timeline and Ledger views, shared search/repository/event filters,
  local calendar-day groups, collapsible daily totals, direct GitHub links and lifecycle details.
- Remembered History view preference. Open remains the default PR inbox.
- Cached 30-day history of authored PRs opened or merged, including older PRs merged recently.
  Sync errors retain the last good data, and capped search results are explicitly marked partial.
- Synthetic history fixtures and screenshots of both views in light, dark and phone layouts.

## [0.4.1] - 2026-10-08

### Added

- Compact added/deleted line counts on pull request cards, with a second metadata line on narrow layouts.

## [0.4.0] - 2026-10-08

### Added

- PR status shortcuts and an optional searchable repository overview with counts that open the
  matching PRs. Failing checks remain discoverable on draft PRs.
- Previous/next reader controls and left/right keyboard navigation through filtered results,
  including collapsed repositories, with position and active status shown in the reader.

### Changed

- Ready to merge now requires explicit approval, successful checks and confirmed clean mergeability.
  Missing evidence is shown as awaiting review, checks unconfirmed, or mergeability unknown.
- The README leads with a browser-framed Pull requests appshot in dark and light themes.

### Fixed

- Repository hover rows share the PR rows' rounded corners, with space around their dividers.

## [0.3.0] - 2026-10-08

### Added

- Pull request reading panel with descriptions, changed files, review and check details, branches,
  and linked local worktrees. Details load on selection, with shared requests, caching, and retry.
- Searchable organization and repository picker, with PR totals and attention counts.
- Direct GitHub links from every pull request row and the reading panel.

### Changed

- Replaced the wide pull request table with a repository overview and a separate sticky reader.
  The list follows normal page scrolling; phones open the reader with a Back to pull requests action.
- Compact `organization / repository` headings show counts and latest commit time, including when
  collapsed. Organizations and repositories follow the selected activity or name sort.
- Repository previews show two pull requests with a Show more action; search and filters show all
  matching results. Repository expansion and the selected PR are remembered for the browser session.
- Consolidated PR status controls into a dropdown alongside search, filters, and sorting.
- Refreshed the README, design notes, and light, dark, and phone PR screenshots using synthetic data.

### Fixed

- Long check lists no longer stretch pull request rows; details are available in the reader.
- Aligned repository metadata and pull request actions, with wrapping for long titles and paths.
- Dividers stay clear of rounded selected, hovered, and keyboard-focused rows.

## [0.2.0] - 2026-10-07

### Added

- Interactive storage treemap with proportional worktree and repository views, verdict colors,
  and details that link to the corresponding worktree.
- Shared multi-select filters with searchable options, contextual counts, removable selections,
  and browser-session persistence across Worktrees, Pull requests, and Sessions.
- Sorting by recent or oldest activity and name, plus largest-first sorting for worktrees and sessions.
- Claude and Codex agent marks, icon-only agent quick views, and colored session-source labels.

### Changed

- More compact navigation, page headers, summaries, and tables in both light and dark themes.
- Pull request status quick views and combined organization/repository filters.
- Mobile filter panels with scrollable options and compact pull request cards.
- Updated README, design documentation, and nine desktop/mobile screenshots using synthetic data.

### Fixed

- Charts, totals, cleanup commands, and rows now follow the same filter selection.
- Mobile filter panels stay within the viewport; sticky table borders render continuously.
- Improved light-theme label contrast and wrapping of pull request diff counts.

## [0.1.0] - 2026-10-07

First public release.

### Added

- Worktrees view: every git worktree under a root folder, fetched and classified as Safe to delete,
  Prunable, Not merged, Open PR or Keep, grouped by repository and folder, sorted by last activity, with
  ready-to-copy `git worktree remove` commands. It never deletes anything itself.
- Pull requests view: every open PR you authored with the one thing that blocks it (conflicts, failing
  checks by name, changes requested, awaiting review, ready to merge, in merge queue), check and review
  state, and the local worktree that has the branch. Org filter chips are remembered per browser.
- Sessions view: Claude Code and Codex sessions with title, last prompt, folder, branch and linked PR,
  the latest messages, and a **Copy resume** command. Loopback-only unless `-sessions-lan` is set.
- **Sync now** button for an immediate rescan and PR poll.
- `agentyard install`: preflight checks, a printed plan, then a consented macOS LaunchAgent that runs at
  login. `--dry-run`, `--lan`, `--yes`, `uninstall`, `status` and `open` subcommands.
- `agentyard demo`: the full UI on synthetic data in two seconds, with no git, gh or network.
- Optional LAN mode at `http://<name>.local` via dns-sd, restricted to private addresses.
- Security: the page is unauthenticated, so it refuses public client addresses and unknown `Host`
  headers (DNS rebinding), checks `Origin` on Sync, and keeps Sessions on this Mac by default.
- JSON endpoints `/api.json` and `/api/prs.json`; `serve -once` prints one scan and exits.
- Single zero-dependency Go binary (around 20 MB RAM); Homebrew cask, release archives for macOS and
  Linux, and `scripts/install.sh`.

[Unreleased]: https://github.com/MilosMosovsky/agentyard/compare/v0.19.0...HEAD
[0.19.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.18.1...v0.19.0
[0.15.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.12.1...v0.13.0
[0.12.1]: https://github.com/MilosMosovsky/agentyard/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.11.1...v0.12.0
[0.11.1]: https://github.com/MilosMosovsky/agentyard/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/MilosMosovsky/agentyard/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.6.0
[0.5.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.5.0
[0.4.1]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.4.1
[0.4.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.4.0
[0.3.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.3.0
[0.2.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.2.0
[0.1.0]: https://github.com/MilosMosovsky/agentyard/releases/tag/v0.1.0
