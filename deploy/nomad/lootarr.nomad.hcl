# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# lootarr on HashiCorp Nomad with the Docker driver: nomad job run lootarr.nomad.hcl
# Needs a host volume "lootarr-data" (writable by uid 65532) and "media" on the client:
#   client { host_volume "lootarr-data" { path = "/opt/lootarr" }  host_volume "media" { path = "/srv/media" } }
job "lootarr" {
  type = "service"

  group "lootarr" {
    count = 1

    network {
      port "http" {
        static = 8090
        to     = 8090
      }
    }

    volume "data" {
      type      = "host"
      source    = "lootarr-data"
      read_only = false
    }

    volume "media" {
      type      = "host"
      source    = "media"
      read_only = false # true for shadow mode
    }

    service {
      name     = "lootarr"
      port     = "http"
      provider = "nomad"

      check {
        type     = "http"
        path     = "/api/v1/health"
        interval = "30s"
        timeout  = "5s"
      }
    }

    restart {
      attempts = 3
      interval = "5m"
      delay    = "10s"
      mode     = "delay"
    }

    task "lootarr" {
      driver = "docker"
      user   = "65532:65532"

      config {
        image           = "ghcr.io/jrand0m/lootarr:v0.16.1"
        ports           = ["http"]
        args            = ["--configFile=/local/lootarr.yml"]
        readonly_rootfs = true
        cap_drop        = ["ALL"]
        security_opt    = ["no-new-privileges"]

        mount {
          type   = "tmpfs"
          target = "/tmp"
          tmpfs_options {
            size = 67108864
          }
        }
      }

      env {
        GOMEMLIMIT = "96MiB"
      }

      volume_mount {
        volume      = "data"
        destination = "/data"
      }

      volume_mount {
        volume      = "media"
        destination = "/media"
      }

      # Generated from `lootarr config defaults --format=yaml`. Secrets: ${env:NAME} with
      # NAME from a Nomad Variable rendered into env by a second template block.
      template {
        destination = "local/lootarr.yml"
        data        = <<-EOF
          version: 1
          server:
            address: ":8090"
          data:
            dir: /data
          log:
            level: info
          auth:
            mode: password
          mediaKinds:
            tv: { mode: active }
            movie: { mode: active }
            music: { mode: active }
            book: { mode: disabled }
        EOF
      }

      resources {
        cpu        = 200
        memory     = 64
        memory_max = 256
      }
    }
  }
}
