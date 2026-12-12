# Federation

Federation connects several lootarr instances so they share what they want. An album added on one
instance becomes wanted on every instance that shares music with it. Each instance keeps its own
indexers, download clients, quality profiles, media server and storage, and downloads and imports
the item itself.

A typical layout has one instance per site. Site A and site B share movies and music, and site C
shares music only. Anything added on A reaches B and C (music) or B (movies). When A is offline,
an album added on C reaches B at once and reaches A when it returns.

Federation is off by default. The full list of settings with their defaults is in the
[configuration reference](configuration.md); this page explains how they fit together.

## Set up two instances

Both instances need an id, a name, and each other as a peer with the same token.

```yaml
# instance a
federation:
  enabled: true
  node: { id: a, name: "Site A" }
  peers:
    b:
      name: "Site B"
      url: https://lootarr-b.example.net
      token: ${env:LOOTARR_FEDERATION_B_TOKEN}
      kinds: [movie, music]

# instance b
federation:
  enabled: true
  node: { id: b, name: "Site B" }
  peers:
    a:
      name: "Site A"
      url: https://lootarr-a.example.net
      token: ${env:LOOTARR_FEDERATION_B_TOKEN}   # the same value as on instance a
      kinds: [movie, music]
```

- **Node.** `node.id` is a short name made of lower-case letters and digits that starts with a
  letter. It stays the same for the life of the instance. The first start stores it, and a different
  value later turns federation off and shows a health error that names the stored id. `node.name`
  appears in History and in the web UI.
- **Peers.** Each key under `peers` is the other instance's `node.id`. `url` is its address, and
  `kinds` lists what you share with it (`movie`, `tv`, `music`, `book`). A kind that is missing on
  either side stays out of the exchange.
- **Tokens.** The token is a secret that both instances use for each other. Give it as a secret
  reference (`${env:NAME}` or `${file:/run/secrets/name}`), and use a different token for every
  peer. `lootarr config export` writes it back as a reference.
- **Addresses.** Peers talk over https. An `http` address works for a peer on a loopback or private
  network when you set `insecureLan: true` on that peer. When `server.egressAllow` lists hosts, the
  peer's host belongs on that list.
- **Apply tags.** `federation.apply.music.tags` (and the same for `tv`) makes this instance apply
  only replicated items that carry one of the listed tags. An empty list applies every item. Movies
  have no tags.

Settings in a watched config file apply while lootarr runs. System > Federation shows each peer's
status, health, last sync, how many changes it lags behind, recent changes with their origin,
transfers and offers, and has buttons for "Sync now" and "Forget peer". The same numbers are
available to assistants through the read-only MCP tool `get_federation_status`.

## Membership modes

`federation.mode` decides how removals travel. Every instance in a federation uses the same mode;
instances in different modes pause syncing with each other and show a health error that names the
mismatch.

| Mode | What happens when you remove an item |
|---|---|
| `observed-remove` (default) | The removal replicates. The item becomes unwanted on every peer that had seen it. An add made at the same time on another instance wins, so the item stays wanted. |
| `grow-only` | Additions replicate. A removal stays on the instance where you made it, and the item remains wanted elsewhere. |

A replicated removal stops wanting and monitoring the item and cancels its pending downloads under
the usual unmonitor rules. It never deletes media files, and it never uses the "delete files"
option. Files that are already imported stay where they are.

Switching from `grow-only` to `observed-remove` shares removals made from then on. Removals made
earlier stay local.

## Download hints

When an instance imports an item that is shared, it publishes a hint for it. The hint holds the
release title, protocol, size, quality, info hash, guid, the indexer definition's identity and a
magnet link when the indexer is public. Hints travel with the item.

When a replicated item becomes wanted, the receiving instance waits up to `hintWait` (10 minutes
by default) for a hint before its first search, and then tries in this order:

1. The same indexer definition is configured here: fetch the release by guid or info hash through
   the local indexer and its own credentials.
2. The release is public: use the magnet link.
3. Search as usual.

Every hinted release still goes through the local decision engine and quality profile. A release
the profile rejects is skipped and the instance searches normally; History records why.

Hints never carry download URLs with credentials, passkeys, API keys, cookies or `.torrent` and
`.nzb` file contents. Indexer instances, their settings, download clients, quality profiles, root
folders, file paths, watched state and users stay on the instance that owns them.

First searches for replicated items are spread out at `searchesPerHour` (30 by default), so a large
library arriving at once stays within your indexers' limits.

## Getting files from a peer

A peer that holds an item can serve its imported files. The receiving instance fetches them into a
staging folder (`transfers.stagingDir`, `peer-downloads` inside the data folder by default),
checks size and checksum for every file, and imports them like any other download. Interrupted
transfers resume where they stopped. The serving instance never changes its own files, serves
only items of kinds shared with that peer, and limits concurrent uploads (`transfers.maxUploads`)
and total upload speed (`transfers.uploadLimit`).

Each peer has a `fallback` section:

| Setting | Default | Meaning |
|---|---|---|
| `stalled` | `automatic` | A download stalls (no seeders, no metadata) and the peer holds the item: fetch the files from the peer before the download is removed and searched for again. |
| `notFound` | `manual` | Searches keep finding nothing: show a "Get from peer" offer in System > Federation. |
| `held` | `automatic` | Wanted items the peer already holds are fetched from it (see Backfill); `off` leaves them to searches. |
| `afterMisses` | `3` | Searches without a result before a not-found offer appears. |
| `downloadLimit` | `0` | Most bytes per second for transfers from this peer; 0 means no limit. |
| `window` | empty | Local time span (`HH:MM-HH:MM`, may cross midnight) when transfers may run. |

`stalled` and `notFound` each take `off`, `automatic` or `manual`; `held` takes `off` or
`automatic`. A peer's files are offered only when they pass your own quality profile.

At most `transfers.maxDownloads` transfers from peers run at once (2 by default); the others wait
queued and start in the order they were added. A transfer starts only when the staging folder has
room for what it still needs plus a tenth of the item (at least 1 GiB); until then it waits queued,
its reason shown with the transfer, and keeps what it already fetched.

## Backfill

With `held: automatic`, every wanted unit (a monitored movie, episode or album without a file) of a
kind shared with the peer is listed once and asked of the peer in turn, while fewer than
`transfers.maxDownloads` transfers run. A unit the peer holds with files your profile accepts is
fetched from it; one it lacks is asked again after 6 hours; one whose transfer fails is left to
searches. The list is built when lootarr starts, when a kind is newly shared, when replicated items
arrive and every hour, so the existing library flows first and later gaps follow.

Adding a kind to a peer takes effect without a restart: your existing library of that kind is
shared at once, and both sides start backfilling it.

### Measuring a backfill

Each peer and kind that backfills has a start time: the first time it backfills, or when you press
Restart in System › Federation › Backfill (`POST /api/v1/federation/experiments` with
`{"peer": "<id>", "kind": "music"}`), which sets the clock to now and lists the missing items again.
`GET /api/v1/federation/experiments` and the Backfill panel report, per peer and kind:

| Field | Meaning |
|---|---|
| `startedAt` | When the measurement started. |
| `itemsTotal`, `itemsDone`, `itemsRemaining` | Units to fetch from the peer, imported since the start, still to come. |
| `itemsMissing`, `itemsFailed` | Units the peer lacks (or whose copy your profile refuses); transfers that failed. |
| `bytesTotal`, `bytesDone`, `bytesRemaining` | Data; done counts imported units and what running transfers fetched. |
| `estimated` | Some units were not asked for yet; their size is the average of the known ones. |
| `rate`, `hourRate` | Bytes per second since the start, and over the last hour (imported units). |
| `eta`, `finishedAt` | Expected finish at the current rate; when the last unit was imported. |

The numbers survive restarts.

## Outages

Every instance keeps working alone. Changes made while a peer is unreachable wait and are sent
when it returns. Peers that can reach each other pass changes along, so an album added on C
reaches A through B when C and A have no direct link. A returning instance catches up from whichever
peer it reaches first, and the result is the same on all instances whatever the order of arrival.

An unreachable peer lowers only its own health. It shows as failing once it has been unreachable for
`alertAfter` (1 hour by default). Nothing else slows down. Idle federation wakes up once per
`syncInterval` (5 minutes by default), where it compares state with each peer to catch anything a
push missed.

If an item's metadata provider is unreachable when it arrives, the item waits as pending and is
retried until the library can take it.

## Joining an existing library

`federation.bootstrap` controls what a newly connected instance receives:

- `all` (default): the instance takes every shared item. Its searches run at `searchesPerHour`.
- `new`: the instance takes only items added or changed after it joined.

Items that exist on an instance before federation is on become additions made by that instance. When
two instances both had an item, the federation holds one item.

## Import lists

An import list that runs on several instances can re-add an item that you removed on one of them,
because an add made at the same time as a removal wins. Run import lists on one instance and let
federation carry the items to the others.

## Forgetting a peer

In `observed-remove` mode every instance keeps removal records until every known peer has
acknowledged them. A peer that is gone for good holds that cleanup back, and System > Federation
lists such peers. "Forget peer" (or `POST /api/v1/federation/peers/<id>/forget`) removes the peer
from the bookkeeping so the records can be cleaned up. Remove the peer from the config as well.
