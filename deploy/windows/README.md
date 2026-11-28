# Windows (Scoop, winget, Windows service)

Scoop and winget install the release binary as the `lootarr` command. `lootarr service
install` then registers it with the Service Control Manager: it starts at boot, restarts
after a crash and runs as its own virtual account (`NT SERVICE\lootarr`), which has no
password, cannot log on and may only write its data directory.

**Prerequisites**: Windows 10/11 or Windows Server 2019+ (x64 or arm64) with Scoop or winget;
an administrator shell for the service commands.

```powershell
# machine-wide, so the service account can read the binary
scoop install -g https://raw.githubusercontent.com/jrand0m/lootarr/master/deploy/windows/scoop/lootarr.json
# or
winget install --scope machine jrand0m.lootarr     # once the manifest is in the community repository
# or, from a checkout
winget install --scope machine --manifest deploy\windows\winget

lootarr service install       # in an administrator shell
lootarr service start
```

Open http://localhost:8090.

| Command | What it does |
|---|---|
| `lootarr service install [--account=…] [config args]` | registers the service (automatic, delayed start; restart on failure), the event log source and the data directory's access rights |
| `lootarr service start` / `stop` | starts or stops it and waits until it is running or stopped |
| `lootarr service status` | prints the state; exit code 0 running, 3 not running, 4 not installed |
| `lootarr service uninstall` | stops and removes the service; data is kept |

**Configuration**: without arguments the service runs on its defaults with the data
directory `%ProgramData%\lootarr\data`. To use a config file, generate it with
`lootarr config defaults --format=yaml > C:\ProgramData\lootarr\lootarr.yml`, set
`data.dir` in it and install with
`lootarr service install --configFile=C:\ProgramData\lootarr\lootarr.yml`. Arguments given to
`install` are used on every start. Secrets go in as `${env:NAME}` references; set them for
the service only with
`Set-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Services\lootarr -Name Environment -Type MultiString -Value 'TMDB_API_KEY=…'`.

**Account**: `--account=` takes another account that needs no password, e.g.
`"NT AUTHORITY\LocalService"`. The account gets modify rights on `%ProgramData%\lootarr`
and on an explicit `--data.dir`; grant it access to your media folders yourself
(`icacls D:\media /grant "NT SERVICE\lootarr:(OI)(CI)M"`).

**Logs**: the Windows event log (Application, source `lootarr`) and `lootarr.log` in the
data directory (moved to `lootarr.log.1` past 10 MiB at start).

**Data**: `%ProgramData%\lootarr\data`.

**Upgrade**: `scoop update -g lootarr` or `winget upgrade jrand0m.lootarr`, then
`Restart-Service lootarr`.

**Backup**: `lootarr service stop`, copy `%ProgramData%\lootarr`, `lootarr service start`.

**Without admin rights**: [`lootarr-task.ps1`](lootarr-task.ps1) registers a scheduled task
for your user instead, starting `lootarr` at logon with data in `%LOCALAPPDATA%\lootarr`
(`powershell -ExecutionPolicy Bypass -File lootarr-task.ps1`). A per-user `scoop install` or
`winget install` is enough for it.
