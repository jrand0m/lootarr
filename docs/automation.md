# Automation rules

lootarr tidies up on its own with a few small rules. Each rule finds candidates, records what it
found and, when it is live, acts on them. **Activity › Automation** shows every rule, every run and
every action, explains each one and undoes the ones that can be undone.

## The rules

| Rule | What it does | When it runs | Undo |
|---|---|---|---|
| `upgradereplace` | Moves the file an upgrade replaced to the recycle area | when an upgrade replaces a library file | yes |
| `itemdelete` | Moves the files of a deleted item to the recycle area | when an item is deleted with its files | yes |
| `recyclepurge` | Deletes recycled files older than 7 days | daily (job `rules.recyclepurge`) | no |
| `deadrelease` | Gives up a torrent proven to have no seeders: removes it, blocklists the release and searches again | hourly (job `queue.deadrelease`) | no |
| `peerfallback` | Removes a dead download once a copy fetched from a peer is imported | when a copy from a peer is imported | no |

Each run sorts what it finds: **acted** (done, in live mode), **would act** (what live mode would
do, in dry run), **deferred** (left for the next run because this run reached the rule's cap) and
**ambiguous** (left alone because the state changed before acting).

## Modes and where they come from

Every rule has a mode: **Off** never runs it, **Dry run** records what it would do and changes
nothing, **Live** acts. The mode a rule uses comes from the first of:

1. **Managed by config**: `automation.rules.<id>.mode` in the config file, a command-line argument
   or an environment variable. The screen shows the lock and where it is set; change it there.
2. **Set here**: a mode picked on Activity › Automation or Settings › Automation. It is kept in
   the database and survives restarts. **Back to default** clears it.
3. **Set by migration**: a mode a migration from another tool set for every rule.
4. **Default**: the rule's own default.

Switching a rule to live asks first and says what the rule does, how many candidates it acts on
per run and whether its actions can be undone. A new mode applies from the next run; a run in
progress finishes in the mode it started with. Every change is written to the log
(`rule mode changed`).

## Run now

A rule run by a job (`recyclepurge`, `deadrelease`) has **Run now** while it is in dry run or
live and its job is not paused in System › Tasks. The run joins one already running, and its result
appears on the screen as soon as it finishes. Rules that run on an event have nothing to run on
their own; the screen names the event instead.

## Actions, evidence and undo

The **Actions** tab lists every candidate every run recorded, newest first, filtered by rule, what
was found, status and time (the filters are part of the address, so a filtered view can be
bookmarked). Opening an action shows why: the thresholds it crossed (for `deadrelease`: trials,
hours without progress and seeders), everything else the rule observed, what it did, and links to
the download, the item and the run.

An action of a reversible rule can be undone for **30 days** after it acted, from the row, the
evidence or the `u` key. When an undo is not possible the screen says why: the action did nothing,
it was already undone, the rule's actions cannot be undone, the 30-day window closed, the rule is
no longer available, or the state changed since (for example a file already exists where the
recycled file would go back). Undos are recorded in history with who undid them.

## Settings › Automation

Settings › Automation lists the rules with their modes, each linking to what it did, and the
effective `automation.*` settings with a lock where the config sets them. Thresholds and limits are
changed in the config; see [`configuration.md`](configuration.md).

## Log

Every run logs `rule run` (rule, mode, run and counts), every live action `rule acted` or
`rule action failed`, every undo `rule undone`, and every Run now `rule run requested`.
