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
| `/search TEXT` | find movies, series and music; results come as buttons, five a page |
| `/movie TEXT`, `/tv TEXT` (`/series`), `/music TEXT` | the same for one kind |
| `/remove TEXT` | pick a library item, then confirm: keep files, delete files or cancel (the buttons work once, for two minutes) |
| `/status` | what the download clients hold, in every category: a summary line, then up to ten torrents (active first) with progress, speed, ETA and state; lootarr's own are marked with their media kind; Refresh updates the message |
| `/health` | integrations that are not OK, root folder problems and media kinds not active |
| `/pair CODE` | pair your account with a one-time code from lootarr |
| `/unpair` | stop using the bot from this account |

Picking a search result adds it; when the kind has more than one quality
profile, the bot asks which one first. A result already in lootarr shows its
status instead. When lootarr cannot reach what a command needs (metadata
providers for a search, indexers for the search after adding, a download
client), the answer says so and what happens next.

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

Buttons: **Check the bot** (asks Telegram who the bot is), **Pair a phone**,
**Forget paired users** (accounts in `allowedUsers` stay allowed).

## Permissions

Network: `api.telegram.org` and the host of `apiUrl`. Secret: `token`. The
token is never logged or shown: lootarr masks it in every message it shows
from the module and leaves request URLs out of errors and health.
