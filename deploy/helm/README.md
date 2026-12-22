# Helm

The `lootarr` chart runs one pod under the `restricted` Pod Security Standard: uid/gid
65532, read-only root filesystem, in-memory `/tmp`, all capabilities dropped,
`RuntimeDefault` seccomp, no service-account token. The chart version follows the app
version (chart `0.16.1` runs `v0.16.1`).

**Prerequisites**: Kubernetes 1.25+, Helm 3.8+, a default StorageClass (or an existing
claim for `/data`).

```sh
helm install lootarr oci://ghcr.io/jrand0m/charts/lootarr --version 0.16.1 \
  --namespace lootarr --create-namespace -f my-values.yaml
# from a checkout:
helm install lootarr deploy/helm/lootarr --namespace lootarr --create-namespace
```

`kubectl -n lootarr port-forward svc/lootarr 8090` and open http://localhost:8090.

## Values

| Key | Default | Purpose |
|---|---|---|
| `image.repository` / `tag` / `digest` | `ghcr.io/jrand0m/lootarr` / appVersion / — | image, optionally pinned by digest |
| `resources` | requests 64Mi, limit 256Mi | memory sizing; `goMemLimit` (192MiB) tracks the limit |
| `persistence.*` | 1Gi PVC | `/data`; `existingClaim` reuses a claim; the PVC is kept on uninstall |
| `media[]` | none | media volumes: `name`, `mountPath`, `readOnly`, any `volume` source |
| `config` | defaults | rendered to a ConfigMap at `/etc/lootarr/lootarr.yml` (generated from `lootarr config defaults --format=yaml`); `existingConfigMap` instead |
| `envFromSecrets[]`, `extraEnv[]` | none | Secrets exposed as env for `${env:NAME}` references in `config` |
| `service.*` | ClusterIP 8090 | |
| `ingress.*` | off | Ingress |
| `httpRoute.*` | off | Gateway API HTTPRoute |
| `podSecurityContext`, `securityContext` | restricted | |
| `probes.*` | `GET /api/v1/health/live` (startup, liveness), `GET /api/v1/health` (readiness) | lootarr answers while it backs up and migrates its database: alive, not ready |
| `serviceMonitor.*` | off | Prometheus Operator ServiceMonitor |

Secrets never go in values. Create them, then reference them:

```sh
kubectl -n lootarr create secret generic lootarr-secrets --from-literal=TMDB_API_KEY=…
```

```yaml
envFromSecrets: [lootarr-secrets]
config:
  metadata:
    tmdb: { type: tmdb, apiKey: "${env:TMDB_API_KEY}" }
```

Shadow mode: mount media with `readOnly: true` and set `config.mediaKinds.<kind>.mode: shadow`.

**Data**: the PVC `<release>-lootarr-data` (or your `existingClaim`).

**Upgrade**: `helm upgrade lootarr oci://ghcr.io/jrand0m/charts/lootarr --version X.Y.Z
--reuse-values`. The pod is replaced (strategy `Recreate`); migrations run on start.
`helm test lootarr` probes the health endpoint.

**Backup**: scale to zero, copy the volume, scale back:

```sh
kubectl -n lootarr scale deploy/lootarr --replicas=0
# snapshot the PVC (VolumeSnapshot) or copy it from a helper pod, then:
kubectl -n lootarr scale deploy/lootarr --replicas=1
```
