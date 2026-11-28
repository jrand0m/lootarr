# Unraid

[`lootarr.xml`](lootarr.xml) is a Docker template for Unraid's Docker page (and the
Community Applications format). It runs lootarr as `nobody:users` (99:100), the owner of
Unraid shares, with a read-only root filesystem, tmpfs `/tmp`, no capabilities and a
memory limit.

**Prerequisites**: Unraid 6.12+ with Docker enabled; a data share holding downloads and
library (for example `/mnt/user/data/media`).

```sh
mkdir -p /mnt/user/appdata/lootarr && chown 99:100 /mnt/user/appdata/lootarr
wget -O /boot/config/plugins/dockerMan/templates-user/my-lootarr.xml \
  https://raw.githubusercontent.com/jrand0m/lootarr/master/deploy/unraid/lootarr.xml
```

Then **Docker → Add Container → Template: lootarr**, check the media path, **Apply**, and
open the WebUI. Mount the media share at `/media` in your download client too, so imports
are hardlinks.

**Data**: `/mnt/user/appdata/lootarr`.

**Upgrade**: edit the container and change the tag in **Repository**, then **Apply**.

**Backup**: stop the container and copy `/mnt/user/appdata/lootarr` (or include it in the
appdata backup plugin).
