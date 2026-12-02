# push-relay on picard

The relay of the metaneutrons apps (first the aidesk Apple apps), reached at `https://push.metaneutrons.cc`. It holds the
APNs key; the servers that use it only hold a key of their own for the relay. This directory is what the Forgejo
workflows run; the relay itself is the code of this repository.

| File | Use |
|---|---|
| `compose.yaml` | The compose project `push-relay` (relay and Cloudflare tunnel). `PUSH_RELAY_IMAGE` is replaced by the workflow |
| `check_subnet.py` | Guard for the pinned subnet (static in CI, live against picard before a deploy) |
| `relay.yaml` | The relay configuration, no secret in it |
| `templates/aidesk.yaml` | The events aidesk sends |

## Where things are

Forgejo `fabian/push-relay` is the repository. GitHub `metaneutrons/push-relay` is a push mirror of it (SSH deploy key,
Actions switched off there), and the home of the pull requests to Rombond/push-relay. **Images exist only in the
registry of this Forgejo**, `git.schmieder.eu/fabian/push-relay`; nothing is ever pushed to GitHub.

On picard, `/volume1/docker/push-relay` (owner `fabian:admin`):

```
config/relay.yaml            from deploy/picard/relay.yaml
config/templates/aidesk.yaml from deploy/picard/templates/aidesk.yaml
secrets/apns/AuthKey_6X3W27J39K.p8   the APNs key (mode 600), from fnox AIDESK_APNS_PRIVATE_KEY
data/                        relay.db (SQLite: the keys of the servers, quotas)
.env                         CLOUDFLARE_TUNNEL_TOKEN (mode 600)
```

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

## Set up once (not done yet)

Needs a go from the owner: it creates the public name and a tunnel route.

1. Folders and files on picard as above (`chown -R 1000:10`; config and key readable by that user).
2. Cloudflare: a tunnel `push-relay` with the ingress `push.metaneutrons.cc` to `http://relay:8080`, **restricted to the
   paths of the API** (`^/(v1|m)/` plus `/healthz`; never route `/metrics`), a proxied CNAME for the name, the token into
   `.env` as `CLOUDFLARE_TUNNEL_TOKEN`.
3. The network is pinned to `10.200.4.0/24` (inside `10.200.0.0/16`, which no CCR2004 network uses). Record it in the
   infrastructure `NAMING.md` when the project is created. `check_subnet.py` refuses a subnet outside the range in CI and
   a subnet that another Docker network on picard already uses before every deploy.
4. Create the project once with an image that a release produced: replace `PUSH_RELAY_IMAGE` in `compose.yaml` and run
   `ugos-cli --host 192.168.2.5 docker project-create --file <that file> push-relay`. After that the workflow updates it.
5. `relay check` inside the container, then a key for a server:
   `docker exec push-relay-relay-1 /relay keys add -app aidesk -name "aidesk picard"`.
6. Point the aidesk server at it: `PUSH_RELAY_URL=https://push.metaneutrons.cc`, `PUSH_RELAY_KEY=<that key>`, and remove
   `APNS_PRIVATE_KEY` from its environment.

## Not verified

The workflows were checked with `actionlint` and their steps run on the Forgejo runners, but a deployment to picard has
not been run: the project does not exist yet.
