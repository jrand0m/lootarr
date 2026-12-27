# Library: recycle area and unmapped files

Two Library screens look after the files around your items: **Recycle area** keeps the files lootarr
moved aside, and **Unmapped files** lists the media files in your root folders that belong to no item.

## Recycle area

When an upgrade replaces a file, or you delete an item and keep its files, lootarr moves the old file
into a hidden recycle folder inside the same root folder (`.lootarr-recycle`), where it waits until it is purged.
Library › Recycle area lists those files with:

- **Reason**: replaced by an upgrade, item deleted, replaced by a restore, or replaced by an adopted file.
- **Size**, when it was recycled, and the item it belonged to.
- **Expires**: when the automatic purge removes it, seven days after it was recycled. While the purge
  rule (`automation.rules.recyclepurge.mode`) is in dry-run or off, every file reads "Kept" and stays until
  you purge it.
- **Availability**: available, root folder unavailable (the list keeps the file and waits for the
  folder), or already gone.

**Restore** moves a file back to where it was and makes it its item's current file again, with the
quality it had. It works at any time while the file is in the recycle area. When another file sits in
its place, or the item has another current file, lootarr asks first and then moves that file to the
recycle area, so you can restore it in turn (the toast offers Undo for exactly that). When the item is
gone, the file goes back to its folder and shows up under Unmapped files. Files of a media kind in
shadow or disabled mode are left as they are.

**Purge** deletes the selected files now, after a confirm that states how many files and how much
space. A purge cannot be undone. Each restore and purge writes a log line and an entry in Activity ›
History.

## Unmapped files

A scan looks through every reachable root folder for media files no item holds: videos in movie and TV
root folders (samples left out), audio files in music root folders. Book root folders are scanned once
books can be matched. The scan reads folder listings and file sizes only; it never opens a file. It
passes over hidden entries and the recycle folder, NAS and system clutter, partial downloads, extras
folders (extras, featurettes, trailers and the like), and the folders of downloads that are still
being written. A root folder that cannot be reached keeps its files on the list and is shown as
unavailable.

The scan runs every 12 hours and when you press **Scan now**. Set how often with `import.scanInterval`
(for example `6h`); `0` turns the schedule off, and Scan now still works. An unchanged library scans
quickly and writes nothing but its report, which shows in History as "Root folders scanned" with the
counts.

### Suggestions

For every file lootarr suggests up to three targets from the file and folder names alone:

- **High**: title, year and folder agree, or the episode or track numbers match inside the item's own folder.
- **Medium**: likely, such as a year one off, several items with the same title, or a whole album in one file.
- **Low**: only the item's folder matches.
- **No match**: nothing fits; pick an item yourself.

"Change" opens a search over your library to pick another target. A target that would replace an
item's current file says so.

### Adopt and ignore

**Adopt** links the selected files to their targets where they lie: nothing is moved or renamed, and
no notification is sent. When an item already has a file, lootarr asks first and then moves that file
to the recycle area. Bulk actions run in batches of 100 with one progress bar and one summary. A kind in
shadow mode reads "Would adopt" and changes nothing.

**Ignore** hides files from the list and from later scans; "Stop ignoring" under the Ignored view lists
them again. Each adoption and each ignore writes a log line and an entry in History.

## When storage is away

Libraries often live on a network share or an external disk. When a root folder, a folder your
download client saves to, or the peer staging folder is unmounted, reports errors or stops answering,
lootarr waits for it:

- **Downloads** that need the folder are paused in the client. When only one kind's folders are away,
  only that kind's downloads pause; a shared download folder pauses all of them.
- **Imports, scans, file checks, deletions, automatic searches and grabs** for the affected kinds wait.
  Nothing is marked missing or failed because its storage is away.
- **System status** names the folder and the reason, and you get one notification.

Once the folder has been back for two minutes, lootarr resumes the downloads it paused and carries on.
Downloads you paused yourself stay paused. A folder that keeps coming and going is given longer to
settle, up to half an hour. All of this survives a restart.

An empty folder counts as away when lootarr has files on record there. If you emptied it on purpose,
put an empty file named `.lootarr-here` into it. A download folder with nothing on record that becomes
an empty folder on the same disk looks like any empty folder; mount storage so that a missing disk is a
missing mount, or keep a file in it.

`import.waitForStorage: false` turns the waiting off.
