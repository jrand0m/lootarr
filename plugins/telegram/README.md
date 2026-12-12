# Telegram

A chat-bot module: talk to lootarr from Telegram. lootarr fetches the bot's
messages by long polling the Bot API (no inbound port, works behind NAT),
answers only accounts you allow, and keeps going through bad connections:
it backs off with jitter, shows the bot as offline in health, remembers which
messages it handled so nothing runs twice after a restart, and queues replies
until they can be sent.

## Commands

| Command | What it does |
| --- | --- |
| `/start`, `/help` | the command list |
| `/search TEXT` | find movies, series and music; results come as a numbered list, eight a page: each line has the kind, 🏠 when lootarr has it, the name and year, the rating, genres and directors or creators, and a link to check it (IMDb, TMDB or MusicBrainz); the buttons are the numbers, four to a row |
| `/movie TEXT`, `/tv TEXT` (`/series`), `/music TEXT` | the same for one kind |
| `/remove TEXT` | pick a library item, then confirm: keep files, delete files or cancel (the buttons work once, for two minutes) |
| `/status` | what the download clients hold, in every category: a summary of marks and counts with the total speeds, then up to ten torrents (active first), one line each; an **ℹ️ handle** button per download of lootarr's opens its card; Refresh updates the message |
| `/info HANDLE` | one download's card (see below); text instead of a handle lists the matching downloads to pick from |
| `/pause HANDLE`, `/resume HANDLE` | pause or resume one of lootarr's downloads; text lists the matching ones, nothing lists them all |
| `/health` | integrations that are not OK, root folder problems and media kinds not active |
| `/prioritise HANDLE` (`/priority`, `/prio`) | prioritise the download at once; with text or nothing, the prioritised downloads, then lootarr's unfinished torrents (filtered by the text, five a page) to open |
| `/cleanup` | clear the download client's backlog group by group (see below); `/cleanup CLIENT` for another client |
| `/pair CODE` | pair your account with a one-time code from lootarr |
| `/unpair` | stop using the bot from this account |

## Downloads

Every download reads as one line, the fixed-width parts first so a list
reads as a table:

```
🟢 📺 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02 · 15h 10m · 6 kB/s
```

its status, its kind, a five-step progress bar, its handle (a short code, or
`····` for a torrent lootarr did not grab), its name, the time left and the
speed. Time left shows the two largest units with hours and minutes in two
digits (`2w 01m`, `09h 05m`, `<1m`). The handle is what `/info`, `/pause`,
`/resume` and `/prioritise` take. `/help` lists what every mark means.

A download's card shows its line, the release name, quality, size and how
much is done, the client and queue position, seeders and peers, speeds and
time left, the ratio once finished, when it was added and last active, and
notes (prioritised, on hold, a client lootarr cannot reach). Its buttons:
**Pause** or **Resume**, **Prioritise** (or the priority's own buttons),
**Remove** (keep or delete the data; the buttons work for two minutes) and
**‹ Back** to where you opened it. The card carries the download's poster or
cover when there is one.

lootarr keeps every torrent's magnet. While the archive has it, the card shows
**🧲 Magnet**, which answers with the magnet as one message to copy; a private
torrent's magnet stays in the web UI. Once a download has left its client, the
card says where it went, why, and how many files stayed in the library and how
many were deleted, and shows **Re-download** while a re-download offer for it
is open.

## Cleanup

`/cleanup` sums up the torrents of the download client that can go, in four
groups: imported and stopped, given up, stuck and not grabbed by lootarr, and
finished and not grabbed by lootarr. Each group shows its count, size, how
many can go and why the others stay (only copy in the library, still being
checked); torrents in a keep-seeding category or on hold are left alone.
**Details** lists a group's torrents ten a page. **Remove** asks first, naming
how many torrents go; the confirmation works once, for two minutes. Library
files always stay, and magnets are kept. When the group changed in between,
nothing is removed: the answer shows the new counts and asks again. The
result says how many were removed, kept and failed, and why.

## Re-download offers

When a library file goes missing, lootarr offers to download its release again
from the stored magnet. Every allowed account gets the question with
**Re-download** and **Dismiss**; one answer closes it, and the reply names the
new download's handle.

Lists page with **« Previous** and **Next »**; **‹ Back** goes one level up.

## Browsing

Opening a result turns the message into its own view with its picture, its
name, and one line of year · type · how much there is (`2010 · Album · 11 tracks`):

- a movie with its rating, runtime, genres and overview, **Download** and **↗**
  (the page to check it);
- a series with its seasons (six a page) and **Download all**; a season shows
  when it aired, its episodes and rating, **Download season** and
  **Episodes ›**, where you tick episodes (☐/☑, All, None) and download the
  ones you chose;
- an artist with its albums (studio albums first, then EPs, singles and the
  rest; six a page) and **Download all**; an album shows its cover, year,
  genres, MusicBrainz rating and track count, and **Download album**.

**‹ Back** goes one level up, to the result list without searching again.
Download adds the item when it is new, wanting exactly what you chose, or
wants that part of an item lootarr already has, and starts a search. A new
item asks for its quality profile first when its kind has more than one.
Ratings are TMDB's community average (movies, series, seasons) and the
MusicBrainz community rating (albums). Pictures come from lootarr's artwork
cache and are uploaded with the message; when one cannot be read, the view
arrives as text with the same buttons. Picking single songs is not possible:
lootarr downloads whole albums. When lootarr cannot reach what a command needs (metadata
providers for a search, indexers for the search after adding, a download
client), the answer says so and what happens next.

## While it works

Every command and button press is acknowledged before lootarr starts on
it: a pressed button stops spinning and the chat shows the bot typing.
When the answer takes longer than a second, a command gets a ⏳ message
that the answer then replaces, and a pressed message's buttons turn into
one ⏳ until the result replaces them; typing is shown again every few
seconds. Work stopped after a minute, or that fails, ends in a ❌ line, and
a pressed message gets its own buttons back. With character-art marks the
same states use ◷ and ✗.

## Prioritised downloads

Prioritising a torrent puts it on top of its download client's queue and
keeps it there (at most three at once by default, `automation.priority.max`).
lootarr watches it every minute; when it has no connected seeders for 10
minutes (unless a fresh tracker scrape shows some), or still downloads under
2 KiB/s after 20 minutes (40 for a magnet still fetching its metadata), it
climbs one rung and tells the chat that prioritised it:

1. it searches once for a copy at the same quality or better with more
   seeders and grabs it beside the old one; both race, the first one imported
   stays and the other is removed;
2. starved again, it asks whether to take a lower quality, with a button per
   quality found and its seeders, Keep waiting, Other releases and Stop (one
   press uses the question up; it stays valid for 24 hours);
3. starved again, or when you ask, it lists the other releases it found, five
   a page, with Grab buttons; a release lootarr set aside asks you first, and
   Wider releases adds season packs for an episode. A list nobody picks from
   for 7 days ends the priority.

Searches stay polite: one per item per 30 minutes and six an hour; a search
whose indexers are all unreachable is queued for 30 minutes and you are told.
The priority ends when the download is imported, stopped, removed or fails,
or when its item is removed or no longer monitored.

## Set it up

1. Create a bot with BotFather and keep its token.
2. Install the module (catalogue, or copy `telegram-<version>.wasm` into the
   plugins folder).
3. Configure an instance under `chatbots`, with the token taken from the
   environment. Config file:

   ```yaml
   chatbots:
     telegram:
       type: telegram
       token: ${env:TELEGRAM_BOT_TOKEN}
       allowedUsers: [123456789]   # optional: these ids need no pairing
   ```

   or environment variables only (when lootarr runs without a config file):

   ```sh
   LOOTARR_CHATBOTS_TELEGRAM_TYPE=telegram
   LOOTARR_CHATBOTS_TELEGRAM_TOKEN=<token>
   ```

4. Pair: open the module page in Settings › Plugins & integrations ›
   Installed modules › Telegram and press **Pair a phone**. Send the code it
   shows to your bot as `/pair CODE` within ten minutes. A fresh bot with no
   users also writes a code to lootarr's log at start.

## Settings

| Key | Type | Default | Notes |
| --- | --- | --- | --- |
| `token` | secret | — | required; give it as `${env:…}`, never as plain text in a file |
| `apiUrl` | URL | `https://api.telegram.org` | for a self-hosted Bot API server |
| `allowedUsers` | list of ids | — | allowed without pairing |
| `pollSeconds` | 1–25 | 25 | how long one request waits for messages |
| `commandsPerMinute` | 1–120 | 20 | commands and button presses per account and minute (bursts of up to ten) |
| `notifyGrab`, `notifyImport`, `notifyFailed`, `notifyHealth` | bool | false | send a message to every allowed account when a release is grabbed, something is imported, a download fails, or an integration stops working |
| `marks` | `emoji` or `text` | `emoji` | **Message marks**: the symbols every message uses; `text` is character art (▼ ▲ ■◧□ …) for clients without colour emoji |

Buttons: **Check the bot** (asks Telegram who the bot is), **Pair a phone**,
**Forget paired users** (accounts in `allowedUsers` stay allowed).

## Permissions

Network: `api.telegram.org` and the host of `apiUrl`. Secret: `token`. The
token is never logged or shown: lootarr masks it in every message it shows
from the module and leaves request URLs out of errors and health.
