# Logs and backups

lootarr keeps its own log and its own backups inside the data folder, so a single folder is all
you need to look after. Both have a page in the web UI under System.

## Logs

Every line lootarr logs goes to three places:

- the console (stderr), as JSON lines, as before;
- `<data>/logs/lootarr.log`, a file that starts over at `log.fileSize` (10 MiB) and keeps
  `log.files` files in all (3: `lootarr.log`, `lootarr.log.1`, `lootarr.log.2`); `log.files: 0`
  writes no file;
- memory: the newest `log.recentLines` lines (10,000, and at most 4 MiB), which System › Logs reads.

System › Logs shows those recent lines and filters them by level, module and text. The filters
live in the address, so a link such as `#/system/logs?level=warn&module=queue` opens the same view.
While the page is open new lines arrive live; Pause holds the view (Space toggles it) and counts what
came in meanwhile. "Download log file" saves the current `lootarr.log`. When nobody has the page
open, lootarr does no extra work for the live view.

If the log file cannot be written (a full disk, a read-only folder), lootarr keeps running and
logging to the console, and System › Health shows the log file entry as failing.

## Backups

A backup is one file in `<data>/backups`:

```
lootarr-20261208T031500Z-scheduled.tar.gz
├── manifest.json   what wrote it, when, the schema version and the database checksum
├── lootarr.db      a consistent copy of the database
└── secret.key      the key that encrypts stored passwords and API keys
```

Its name says when it was written (UTC) and why:

| Kind | Written by | Removed by |
|---|---|---|
| Scheduled | the schedule | retention, beyond the newest `data.backups.keep` |
| Manual | Back up now, or `lootarr backup` | you |
| Before restore | a restore, holding the data it replaced | you |
| Before migration | a schema upgrade (a single `.db` file) | you |

The schedule is set in the configuration and applied at start:

- `data.backups.interval` (default `168h`, once a week); `0` turns scheduled backups off;
- `data.backups.keep` (default `4`) scheduled backups are kept; older scheduled ones are removed
  after each new one.

System › Backups lists every archive newest first, with its kind, size and the lootarr version that
wrote it, and shows the schedule. From there you can back up now, download, delete, or restore an
archive. A backup needs free space of about the database size; when there is too little, nothing is
written and System › Health says how much is free.

### Keep archives safe

An archive holds the secret key, so anyone who has the file can read every password and API key
lootarr stores. Treat archives exactly like the data folder. Downloading one from the web UI needs a
signed-in session or the API key; devices let in by `auth.mode: local` alone cannot download them.

Archives stay on the same disk as the data. For a copy that survives the disk, copy
`<data>/backups` somewhere else with the tool you already use.

## Restore

From the web UI: pick an archive in System › Backups and choose **Restore on next start**, then
restart lootarr. At the next start, before anything else opens the database, lootarr:

1. checks the archive (checksum, key and database);
2. writes the current data to a **Before restore** archive;
3. puts the archive's database and key in place and starts on them, upgrading the schema if the
   archive is older.

A restore that cannot be applied (a damaged archive, one from a newer lootarr) leaves the current
data untouched; lootarr starts as usual and System › Backups names the archive and the reason. A
pending restore can be cancelled until the restart. Every outcome is in History, and System › About
shows the last restore.

From the command line, with lootarr stopped:

```bash
lootarr backup                                   # write a manual archive; works beside a running server
lootarr restore <data>/backups/lootarr-20261208T031500Z-scheduled.tar.gz   # restore at once
```

`lootarr restore` takes an archive from anywhere and refuses to run while lootarr is running on the
same data folder; use Restore on next start in the web UI then.
