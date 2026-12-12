# Settings in the web UI

Settings in the web UI shows what lootarr runs and where each value comes from. Download
clients, notifications, media servers and metadata providers can be added and changed right
there; the config file keeps the last word.

## Sections

| Section | What it holds | Editable in the web UI |
| --- | --- | --- |
| Download clients | Clients lootarr sends grabs to, with their version, free space and categories; pause, resume, speed limits and alternative speed | yes |
| Connections | Notifications (with the events each receives and a test message), media servers and chat bots | notifications and media servers; chat bots are set in the config file |
| Metadata | Where titles, artwork and ids come from | yes |
| Import & naming | Folder and file templates per media kind with live examples, and how imports place files | read-only: set in the config file |
| Configuration | The config source, its last apply and the export | — |

## The config file wins

An object the config defines (file, arguments or environment variables) is locked in the web UI
and shows where to change it. An object added in the web UI is stored in the database next to the
library and runs like a configured one.

When the config later defines the same key, the config entry runs and the copy saved in the
web UI waits, marked as shadowed. Remove the entry from the config and the saved copy runs
again.

## Adding and changing

Every change is checked and tested before it is saved. A failing test offers "Save anyway": the
object is kept and shows as failing until it connects. Disabled objects are checked and saved
without a test.

Secrets (passwords, API keys, tokens, notification service URLs) are write-only: the web UI
shows which ones are set and never their values. Leave a secret empty to keep the stored one.
References such as `${env:NAME}` and `${file:/path}` work in the config file only.

A download client that still has downloads in progress stays until they finish; disable it to
stop new grabs right away.

Each change is recorded in History with the changed field names.

## Moving a setup into a config file

Settings › Configuration exports the whole running configuration as YAML or environment
variables, including objects added in the web UI (indexers too). Their secrets appear as
`${env:LOOTARR_SECRET_<SECTION>_<KEY>_<FIELD>}` references, listed at the top of the export.
Set those variables, point lootarr at the file and the configured objects take over from the
saved copies. `lootarr config export` on the command line exports the config only.

## REST API

All routes are under `/api/v1` and need a session or the API key. Sections are
`downloadClients`, `notifications`, `mediaServers`, `metadata` and `chatbots` (read-only).

| Method and path | Does |
| --- | --- |
| `GET /integrations?section=<s>` | Config and web UI objects of a section (all sections without `section`) |
| `GET /integrations/{section}/{key}` | One object |
| `POST /integrations/{section}` | Adds an object: `{key, plugin, name?, enabled?, settings, saveAnyway?}` |
| `PUT /integrations/{section}/{key}` | Changes an object added in the web UI; absent fields and empty secrets keep their value |
| `DELETE /integrations/{section}/{key}` | Deletes an object added in the web UI |
| `POST /integrations/{section}/test` | Tests a draft without saving it |
| `POST /integrations/{section}/{key}/test` | Tests a saved object and records its health |
| `GET /config/status` | The config source, ignored variables and arguments, warnings and the last apply |
| `GET /naming/examples` | Naming templates, examples per media kind and the import facts |

Refusals use the shared error shape: `invalid` (with `fields`), `test_failed` (with `test`),
`exists`, `managed` (set by the config), `in_use` (with `downloads`), `not_editable` and
`not_found`. `GET /config/export` now includes the objects added in the web UI, and
`GET /downloaders` reports the client version in `stats.version`.

Events: `integration.changed` for each change made in the web UI; `config.applied` and
`config.apply_failed` for each config apply, at start and on every file change.
