# push-relay on picard

The relay of the metaneutrons apps (first the PostAIngang Apple apps), reached at `https://push.metaneutrons.cc`. It holds the
APNs key; the servers that use it only hold a key of their own for the relay. This directory is what the Forgejo
workflows run; the relay itself is the code of this repository.

| File | Use |
|---|---|
| `compose.yaml` | The compose project `push-relay` (relay and Cloudflare tunnel). `PUSH_RELAY_IMAGE` is replaced by the workflow |
| `check_subnet.py` | Guard for the pinned subnet (static in CI, live against picard before a deploy) |
| `relay.yaml` | The relay configuration, no secret in it |
| `aidesk` catalog pin in `relay.yaml` | The PostAIngang-owned message keys and translations |

## Where things are

Forgejo `fabian/push-relay` is the repository. GitHub `metaneutrons/push-relay` is a push mirror of it (SSH deploy key,
Actions switched off there), and the home of the pull requests to Rombond/push-relay. **Images exist only in the
registry of this Forgejo**, `git.schmieder.eu/fabian/push-relay`; nothing is ever pushed to GitHub.

On picard, `/volume1/docker/push-relay` (owner `fabian:admin`):

```
config/relay.yaml            from deploy/picard/relay.yaml
config/catalogs/postaingang-v1-76903acd.json   prior pinned PostAIngang catalog
config/catalogs/postaingang-v2-59eff2d8.json   Android-enabled catalog
secrets/apns/AuthKey_6X3W27J39K.p8   the APNs key (mode 600), from fnox AIDESK_APNS_PRIVATE_KEY
secrets/fcm/postaingang.json               dedicated FCM sender credentials (mode 600), from fnox POSTAINGANG_FCM_RELAY_CREDENTIALS
data/                        relay.db (SQLite: the keys of the servers, quotas)
.env                         CLOUDFLARE_TUNNEL_TOKEN (mode 600)
```

Stage the catalog with `relay stage-catalog -app aidesk -config <deployment-config>` on a host with Git before copying the verified file into the mounted config directory. Set `localization_catalog.file` and each `compatible_localization_catalogs[].file` to absolute staging paths when running locally. Keep the configured repository, commit, path and SHA-256 identical. Run `relay check` against the final mounted configuration before starting the new relay. Activate this config with the PostAIngang backend and Apple app that use the same pin.

## Release

A release is a tag `vX.Y.Z-mn.N` on the `metaneutrons` branch: X.Y.Z is the upstream version it is based on, N counts
our builds of it.

```sh
git switch metaneutrons && git pull
git tag v1.1.0-mn.1 && git push origin v1.1.0-mn.1
```

The workflow **Release** builds the image and pushes `git.schmieder.eu/fabian/push-relay:1.1.0-mn.1`. It only releases
commits that are on `metaneutrons`.

## Run a release on picard (manual)

Actions, **Deploy to picard**, Run workflow, version `1.1.0-mn.1`. The workflow replaces the project `push-relay`
with that image (pinned by digest), then checks that the container runs exactly that digest and that
`https://push.metaneutrons.cc/healthz` answers. A passed check moves the registry tag `picard-verified` to it; a failed
check puts the last `picard-verified` back and leaves the run red.

**Rollback**: run the workflow again with the previous version.

Repository secrets used: `REGISTRY_TOKEN` (registry push token of `fabian`), `UGOS_USER` and `UGOS_PASSWORD` (the NAS
account, as for the Continuum workflow).

## Set up once (done 2026-12-02)

Done by hand with a go from the owner; the facts are in the infrastructure repository (`services/push-relay.md`):

1. Folders and files on picard as above.
2. Cloudflare tunnel `push-relay` with the ingress `push.metaneutrons.cc` to `http://relay:8080`, restricted to
   `^/(v1/(push(/batch)?|register)|healthz)$` (add paths when a feature needs them; never route `/metrics`), proxied CNAME `push`,
   token in `.env` as `CLOUDFLARE_TUNNEL_TOKEN`.
3. Network pinned to `10.200.4.0/24`; `check_subnet.py` refuses a subnet outside `10.200.0.0/16` in CI and one that
   another Docker network on picard uses before every deploy.
4. Project created with the image of `v1.1.0-mn.1`: `ugos-cli --host 192.168.2.5 docker project-create --file <compose with the digest> push-relay`,
   then `project-start` twice (the first start leaves the containers in `Created`). After that the workflow updates it.
5. For installations with a manually provisioned key: `docker exec push-relay-relay-1 /relay keys add -app aidesk -name "<server>" -config /config/relay.yaml`
   (shown once, keep it in fnox).

## Hosted PostAIngang service

The optional hosted relay is free of charge and provided without support or an SLA. An PostAIngang owner activates it in the server administration. The server registers a random installation identifier via `POST /v1/register` and stores its own bearer key. Manually issued keys remain valid.

Public keys allow 200 pushes per UTC day and expire after 90 days of inactivity. Re-registration with an active installation identifier requires its current key. Registration address hashes expire after one day. The Cloudflare tunnel forwards the registration and push routes and the health check. Apply the versioned relay configuration to the mounted config file before opening the registration route on the tunnel. To suspend new registrations, use the relay registration kill switch. Existing keys continue to work.

## Verified

On 2026-12-02 the workflow "Deploy to picard" ran once with `1.1.0-mn.1` (the version that was already running): it checked the subnet against the live Docker networks, updated the project, found the container on the release digest and `https://push.metaneutrons.cc/healthz` at 200, and moved the registry tag `picard-verified`. A deployment of a different version and the rollback path (a failed check puts `picard-verified` back) have not been exercised.

The PostAIngang app keeps the existing relay application key `aidesk` and APNs topic `cc.metaneutrons.aidesk`. For a rolling upgrade, stage the new catalog and retain the prior source in `compatible_localization_catalogs`. The relay accepts only explicit version-and-digest pins, allowing already deployed backends to keep delivering notifications during the upgrade.
