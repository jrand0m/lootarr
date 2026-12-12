# Torrents: the archive, removal after import and the cleanup

lootarr remembers every torrent it sees in a download client and lets a torrent leave the client once
the client is done with it. Library files are never deleted. This page describes what happens, the
settings and the safety rules.

The download client needs the **archive** capability: it reports each torrent's magnet, where a
finished torrent stands in seeding and when it finished, and it can export the `.torrent` file.
qBittorrent has it (export needs qBittorrent 4.5 or later; older versions keep the magnet only).
Clients without it show "Torrent lifecycle: not supported" on their settings page and are left
alone.

## The archive

Every 15 minutes (and right after a download finishes) lootarr lists every torrent of each
supported client, whatever its category, and keeps a record of it: the magnet, the trackers (their
addresses only, never a passkey), the name, size, category, file list, when lootarr first and last
saw it, and the download it belongs to when lootarr grabbed it. The first sync stores the whole
client at once; the `.torrent` files follow at up to 100 a sync, so a re-added torrent starts
without waiting for peers to send its metadata.

A record stays after its torrent leaves the client and after its download ends; only **Forget**
removes it. A private torrent's magnet and `.torrent` file are encrypted with the instance's secret
key; the web UI shows its magnet to you, while assistants and the chat bot point you to the web UI.

Activity › Torrents › Archive lists the records with filters, copies a magnet and re-adds a release
to its client (**Re-download**). The queue detail of a download copies its magnet too.

## Removal after import

A download leaves its client within one sync when:

- every download of that torrent is imported, and
- the client has stopped the torrent (it reached the client's share limit, or you stopped it), or
  the torrent has waited in the client's seeding queue for longer than the client's seeding-time
  limit since it finished (it never got a seeding slot).

A download lootarr gave up on (failed, or its import failed and the release was blocklisted) leaves
its client too, with its unfinished files.

lootarr leaves a torrent alone while it is still seeding, while any download of it is on hold or
not fully imported, when its media kind is in shadow or disabled mode, when its category is a
keep-seeding category, and when automatic removal is off for the client. A torrent lootarr did not
grab is never removed automatically: only the cleanup removes it, after you confirm.

Each removal is written to the download's history with its reason and the number of files deleted
and kept, shown on the download's card in the chat bot and logged.

## Which files go

Before any file is deleted, lootarr compares each file of the torrent with the library:

- **Same file**: the library uses this very file (a hardlinked import, or a client that saves into
  the library). The file stays and only the torrent leaves the client.
- **Separate copy**: the library holds another file with the same content (a copied import). The
  torrent's file is deleted with the torrent.
- **Only copy**: the library has no copy. The torrent stays.

Files lootarr does not import (`.nfo`, samples, artwork, extra subtitles) are deleted with the
torrent. Nothing under a root folder is ever deleted, and a library file is never deleted.

Copies are compared by size first, then by sampled blocks, then in full. Comparisons read at most
64 MiB per second and 32 GiB per sync; a torrent whose comparison did not fit shows "checking" and
finishes in a later sync. Results are kept until either file changes.

When some files stay, lootarr removes the torrent from the client without its files and deletes the
separate copies itself. It writes what it will delete to its database first, so a restart in the
middle finishes the same removal.

A Remove with "delete files" on a download that was imported deletes every file of its torrent
except the files the library uses.

## The cleanup

Activity › Torrents › Cleanup (or `/cleanup` in the chat bot) groups what a client holds today:

- **Imported and stopped**: lootarr's imported downloads that the client has stopped, or that
  waited in the seeding queue past the limit.
- **Given up**: lootarr's downloads that failed, that lootarr removed while the client kept the
  torrent, or whose items were since imported from a later download.
- **Stuck, not grabbed**: torrents lootarr did not grab that are stalled, have an error or missing
  files, or still wait for metadata. Removing them deletes their unfinished files.
- **Finished, not grabbed**: finished torrents lootarr did not grab. Only those whose content is in
  the library can go; the others are listed as "only copy" and stay.

Each group shows its count, size and how many can go. Removing a group asks you to confirm the
number you saw; when the client changed in between, lootarr shows the new number and asks again.
Missing magnets are stored first, and the result lists each torrent.

## Repeat downloads

A finished torrent can repeat an episode, album or movie the library already has: its import is
skipped because the release is no upgrade, or an older app grabbed it into the same category. Such
a repeat leaves the client with its files at the next sync when all of these hold:

- it is finished, in a category of lootarr's media kinds (`movies`, `tv`, `music` by default), and
  not in a keep-seeding category such as `lan`;
- every download lootarr linked to it had its import skipped, or lootarr did not grab it and its
  name names exactly one library item (a season pack: every episode it names);
- for each item, the library file is inside the item's quality profile and the profile would not
  take this release as an upgrade: its quality is not allowed (a 4K copy at a 1080p profile), it
  is larger than the profile's size limit, the cutoff is met or it is simply not better;
- its seeding is done: a tracker rule under `seedRules` is met (time or ratio), or, without a
  rule, a private torrent's client has stopped it; public torrents need no wait.

Files the library uses (hardlinked or the same path) and files another torrent in the client also
uses stay; only the torrent leaves. A torrent whose name matches no item or several stays and is
listed as needing a library item; one whose library file is outside its profile stays too, since
replacing that file is a separate decision. Each removal is in the item's history and the log with
the reason. Activity › Torrents › Repeats (and `GET /api/v1/torrents/redundant?client=`) lists what
the rule would do now without removing anything, also when it is switched off.



When the hourly file check finds an imported library file missing, lootarr offers to download its
release again from the stored magnet: in Activity › Torrents › Offers, as a notification and as a
chat message with **Re-download** and **Dismiss**. Nothing is downloaded until you accept.

## Settings

`automation.torrentLifecycle` (applied without a restart):

| Setting | Default | Meaning |
|---|---|---|
| `interval` | `15m` | how often the lifecycle sync runs; at least `5m` |
| `compareRate` | `64MiB` | file comparison read rate per second |
| `compareBudget` | `32GiB` | bytes compared per sync at most; `0` turns content comparison off |
| `exportsPerRun` | `100` | `.torrent` exports per sync at most |
| `clients.<key>.autoRemove` | `true` | remove imported, stopped torrents and given-up ones on their own |
| `clients.<key>.keepSeeding` | `[lan, lootarr-share]` | categories lootarr never removes on its own; `lootarr-share` is always kept |
| `clients.<key>.removeRedundant` | `true` | remove finished repeat downloads the library already holds as well as its profile wants |
| `seedRules` | `[]` | per tracker host, the seeding time and/or ratio a repeat must reach before it leaves, for example `{tracker: tracker.example.org, time: 72h, ratio: 1}` |
| `clients.<key>.seedQueueLimit` | `client` | when a torrent waiting for a seeding slot counts as stopped: `client` (the client's seeding-time limit), `off` (only a real stop), or a duration of at least `1h` |

The full reference is in [`configuration.md`](configuration.md).
