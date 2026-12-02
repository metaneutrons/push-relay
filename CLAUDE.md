# push-relay

Generic multi-app push relay (APNs + FCM), Go, MIT. Companion of Tipsarr (`~/Documents/Dev/arrStack/tipsarr`). Plan and decisions live in the Obsidian vault: `Serveur/Dev/Tipsarr/plans/Tipsarr - Push Relay Plan.md`.

- Checks: `gofmt -l .`, `go vet ./...`, `go test -race ./...` (CI runs the same plus a Docker build).
- Never log or store device tokens or raw keys. Alert text comes from templates; the request's `title`/`body` replace it only for apps with `free_text: true`. Never log them.
- v0.3.0 fields (`level`, `sound`, `thread`, `collapse`, `ttl`) are `free_text` only; `image` needs the app's `image_domains` (or its own `POST /v1/media` upload). Absent fields must keep the v0.2.0 payload byte for byte: `regression_test.go` in `internal/apns` and `internal/fcm`.
- v0.4.0 open registration: public keys (`POST /v1/register`) never get free_text (`freeText()` in server.go). Schema changes go in `store.migrations` (PRAGMA user_version), never edit `schema`.
- `registration.rotation_needs_key` (off by default): rotating an active key needs it as Bearer, `store.ErrInstallInUse` → 409 `install_id_in_use`; revoked keys still free their installId.
- `relay check` validates a config before a restart.
- New event: add it to `internal/templates/<app>.yaml` (en required) and to the README list.
- Never deploy or add a reverse proxy route without the user's explicit go.
- v1.1.0 live updates (`event: "live"`, on unless the app sets `live_updates: false`): enum and numbers only, no text or presentation field (`validateLive`), own daily quota (`LiveToday`/`RecordLive`).
- Background pushes (`"background": true`, apps with `background: true`): no text or presentation field, the event must be a template, same quota as alerts. Absent, the alert payload stays byte for byte the same.

## Branches and release (same as Tipsarr)
- `master` is protected (PR only, owner bypass), `develop` is the integration branch (never deleted). Feature branches → PR to `develop`; `develop` → PR to `master`; tag `vX.Y.Z` on master.
- CI (`ci.yml`) on pushes to master/develop and every PR. Preview images (`preview.yml`, amd64 + arm64): `ghcr.io/rombond/push-relay:develop` and `:pr-<n>` (deleted when the PR closes). Release (`release.yml`) on tags: `:X.Y.Z`, `:X.Y`, `:latest`, multi-arch, SBOM + provenance, keyless cosign signature. Weekly `ghcr-cleanup.yml` drops untagged versions.
- Actions pinned by commit SHA and base images by digest; Dependabot moves them monthly.
- Never push to master, tag or deploy without the user's explicit go.

## This fork: Forgejo (metaneutrons)
- The repository lives on Forgejo: `origin` is `ssh://git@git.schmieder.eu:2222/fabian/push-relay.git`. GitHub `metaneutrons/push-relay` (remote `github`) is a **push mirror** of it: never push there and never change anything on GitHub by hand, the next mirror push overwrites it. Actions are switched off on the GitHub repository, so nothing is built or published there. The pull requests to Rombond/push-relay come from the mirrored branches `feat/*` and `fix/*`.
- Default branch `metaneutrons` integrates the feature branches. CI and release live in `.forgejo/workflows`. `.github/` is upstream's and stays as it is so that merges from upstream stay clean (Forgejo reads `.forgejo/workflows` when it exists).
- Images only in the registry of this Forgejo: `git.schmieder.eu/fabian/push-relay:X.Y.Z-mn.N`, built by the workflow Release from a tag `vX.Y.Z-mn.N` on `metaneutrons` (X.Y.Z = the upstream version it is based on). Running a release on picard is the manual workflow Deploy to picard; set-up and rollback are in `deploy/picard/README.md`. Still never tag or deploy without the user's explicit go.
- The server hook of this Forgejo requires Conventional Commits subjects for new commits in `fabian/*`. Upstream's history and the plain-sentence commits of the feature branches came in by migration, not by push, and stay as they are. Decision of the owner (2026-12-02): the hook is not changed; every new commit on `metaneutrons`, `ci/*` and own branches uses Conventional Commits. Feature branches meant for an upstream PR to Rombond/push-relay are rewritten to upstream's plain style only when such a PR is made (on the user's word), and that push goes to GitHub from a separate branch, since the hook would reject it here.
