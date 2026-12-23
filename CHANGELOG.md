# Changelog

Changes by release. What a project or its clients see differently, with how to keep the old behaviour, is in [docs/upgrades.md](docs/upgrades.md#behaviour-changes); manual steps of an upgrade are there too. Releases before v0.11.0 are described only there.

## v0.17.0

Upgrade with `platformgo upgrade v0.17.0`. Backward compatible: only additions to the API; a table without the new fields is drawn as before.

### Added

- `modules/admin`: `Table.Sort` (`admin.TableSort`) turns the headers of the columns that have a key into links with the direction arrow and `aria-sort`; a click on the active column reverses the direction. The project sorts the rows and builds the addresses.
- `modules/admin`: `Table.Filters` draws a second row of the table head with the project's own cells (inputs, selects).
- `modules/admin`: `admin.Pager` - the line "Back / Page N of M / Forward" under a table; the texts can be set by the project.

### Changed

- `modules/admin`: the scrollbar of the side menu is thin and dark, like the menu (it was the light system one).

## v0.16.0

Upgrade with `platformgo upgrade v0.16.0`. Backward compatible: only additions to the API. The panel gets a new look by default and the menu order changes, see docs/upgrades.md.

### Added

- `modules/admin`: a new default look of the panel (dark menu, cards, tables inside panels, status pills, buttons); the dark scheme stays and `Theme` still changes the colours. Old classes (`row`, `muted`, `banner`, `secret`, `cards`/`card`) keep working.
- `modules/admin`: `Page.Group`, `Page.Icon` and `Page.Count` (`admin.Counter`, `admin.CountFunc`) put a page in a menu group, give it an icon of the built-in set (`admin.Icons`, `admin.Icon`) and a counter badge. An unknown icon panics on start.
- `modules/admin`: ready page blocks - `Header` with `RenderHeader`, `Stats`, `Panel` with `Tab` and `Search`, `Table`, `Person`, `Status` with tones, `Fields`, `Button`, `Grid`.
- `modules/admin`: `admin.AddOverview` / `Registry.AddOverview` with `admin.Block` put the project's own blocks on the overview.
- `modules/admin`: `Theme.Logo` and `Theme.LogoColor` for the logo tile in the menu.

### Changed

- `modules/admin`: the accounts page shows avatars, status pills, the last sign in, tabs by role (`?role=`) and a search (`?q=`); forms and addresses are the same. The sign in page has the new look.
- `modules/admin`: the menu is ordered Overview, project pages (groups in order of first registration), then the System group.

## v0.15.0

Upgrade with `platformgo upgrade v0.15.0`. Backward compatible: `admin.Role` gets a field, nothing else of the API changes.

### Added

- `modules/admin`: `admin.Role.ManageAccounts` (and `RoleInfo.ManageAccounts`) opens `/users` and the Accounts menu item to a role of the project without `admin`. Such an account adds and edits accounts, but the server refuses giving `admin` and changing, disabling or deleting an account that has `admin`; it cannot take the right to manage accounts from itself. `/settings` and `/audit` stay admin only; the admin checkbox and the forms of admin accounts are not shown to it.

## v0.14.1

Upgrade with `platformgo upgrade v0.14.1`. Documentation only: v0.14.0 is not fully backward compatible, as its entry said.

### Fixed

- `docs/upgrades.md`: the manual step of v0.14.0 — `admin.Config` and `admin.Module` are no longer comparable, since `Config` holds the registered roles. The API check of the v0.14.0 tag failed without it.

## v0.14.0

Upgrade with `platformgo upgrade v0.14.0`. One incompatible change: `admin.Config` and `admin.Module` are no longer comparable (manual step in docs/upgrades.md). One behaviour changes, see docs/upgrades.md: the server accepts only known roles.

### Added

- `modules/admin`: `admin.AddRole` / `Registry.AddRole` and `admin.Role` describe a role of the project; `/users` picks roles with checkboxes (with the description and the pages of each role) when an account is added or edited, instead of a comma separated text field.
- `adminx`: `Auth.UpdateAccount` replaces the logins and the roles of an account in one write.

### Changed

- `modules/admin`: an unknown role in `/users/create` or `/users/update` is an error and the account does not change; you cannot take `admin` from your own account.

## v0.13.0

Backward compatible: no API of `kit` changes incompatibly. Upgrade with `platformgo upgrade v0.13.0`. The admin schema gets a second step (`phone`, `username`, `deleted_at`, partial unique indexes), which the previous release still reads; old email accounts keep signing in.

### Added

- `adminx`: an account has an email, a phone and a username, any of them but at least one, each unique among live accounts - `User.Phone`, `User.Username`, `User.Name()`, `Auth.CreateAccount` with `NewAccount`, `Auth.UpdateLogins`, `ErrNoLogin`, `ErrLoginTaken`, the optional `LoginRepo` (`ByLogin`), `NormalizePhone`, `NormalizeUsername`, `ParseLogin`. `CreateUser` and `Login` keep their signatures; `Login` takes any of the three.
- `modules/admin`: the sign-in form has one "Login" field (the old `email` form field still works); `/users` shows and edits email, phone and username (`POST /users/update`); `ADMIN_BOOTSTRAP_USERNAME` and `ADMIN_BOOTSTRAP_PHONE` (`Config.BootstrapUsername`, `Config.BootstrapPhone`) beside `ADMIN_BOOTSTRAP_EMAIL`.

### Changed

- `modules/admin`: deleting an account is soft (`deleted_at`, the account is also disabled); the audit log, the header and the logs name an account by `User.Name()` (username, else email, else phone) instead of the email.

## v0.12.2

Backward compatible: no API of `kit` changes incompatibly. Two defaults change, listed under Changed: the REST server of `api` closes keep-alive connections idle for 2 minutes, and the ops server bounds whole requests. The new REST timeouts are off by default, except the header timeout the server always had. Upgrade with `platformgo upgrade v0.12.2`; nothing to do in a project.

### Added

- `api`: the timeouts of the REST server — `API_HTTP_READ_HEADER_TIMEOUT` (`Config.HTTPReadHeaderTimeout`, 10s), `API_HTTP_READ_TIMEOUT` (`Config.HTTPReadTimeout`, none), `API_HTTP_WRITE_TIMEOUT` (`Config.HTTPWriteTimeout`, none) and `API_HTTP_IDLE_TIMEOUT` (`Config.HTTPIdleTimeout`, 2m), with the constants `api.DefaultHTTPReadHeaderTimeout` and `api.DefaultHTTPIdleTimeout`. taply ran with 5s, 30s and 60s. See [HTTP server timeouts](docs/modules.md#http-server-timeouts).
  Why these defaults: the header timeout stays 10s and cannot be turned off — zero in the environment is refused, zero or less in a `Config` means 10s — since without it one slow client per connection holds the server (slowloris). The read timeout stays off because it covers the body, and an upload of up to `API_MAX_RECV_MB` over a slow link may take long; the header timeout already bounds what a client can hold without sending anything. The write timeout stays off because it runs from the end of the headers to the end of the answer: a server-streaming method behind the gateway, a download through `api.HandleHTTP` or a long call would be cut in the middle of its answer, and the platform cannot know whether a project has them. The timeouts are those of the server, set anew for every request of a connection, so a preflight after a call on a keep-alive connection — the 204 of `API_CORS_PREFLIGHT_NO_CONTENT` included — gets them in full and keeps the connection; a middleware could not do this, since preflights are answered outside the project's middleware.

### Changed

- `api`: a keep-alive connection of the REST server idle for 2 minutes is closed (`API_HTTP_IDLE_TIMEOUT`). Before, with no read timeout, `http.Server` never closed it, so idle connections held file descriptors until the client went away. Clients reopen a closed idle connection on the next request. The old behaviour: `Config.HTTPIdleTimeout` negative. See [behaviour changes](docs/upgrades.md#v0113).
- Ops server (`/health`, `/metrics`): on top of the 5s header timeout, 10s to read a request, 30s to answer it, 2 minutes for an idle connection. Health checks answer within 3s and a scrape within these limits.

## v0.12.1

Backward compatible: one addition to `kit`. Upgrade with `platformgo upgrade v0.12.1`; nothing to do in a project.

### Added

- `kit/i18nx`: `TxClient.GetBatchAll` — the translations of several entities read in a transaction, as `Client.GetBatchAll` does outside one.

## v0.12.0

Backward compatible: only additions to `kit`, nothing existing changes. Upgrade with `platformgo upgrade v0.12.0`; nothing to do in a project.

### Added

- `kit/ptrx`: pointer helpers — `ValueOr`, `Prefer`, `Equal`, `NonZero`.
- `kit/convx`: `MapSlice`, `MapSliceWithError`.
- `kit/pgdb`: `RunAsync` and `AsyncCommit` — a transaction committed with `synchronous_commit = off`, for writes that may be lost on a crash of the database (counters, logs) in exchange for a faster commit.
- `kit/stringsx`: `Apply` — normalizes string fields of a proto message by the field option `(platform.strings.v1.string_rules)` (trim, collapse spaces, case, NFC, strip control characters, clear an empty field), map values included; plug it in with `api.Normalize(app, stringsx.Apply)`. The option is in `kit/stringsx/proto/platform/strings/v1/strings.proto` (extension 50002), generated code in `kit/stringsx/stringspb`.
- `kit/i18nx`: `NewWith` with the options `WithDefaultLocale` and `WithLocales`, `Default`, `AllLanguages`, `GetLanguageInfo`, `Migrate`, `ValidateProtoFields`. `New` is unchanged.

## v0.11.2

Backward compatible: no API of `kit` changes incompatibly. One default changes, listed under Changed: the start check of `s3` and `postgres` is retried for 15 seconds instead of being made once; `S3_STARTUP_TIMEOUT=0` and `DATABASE_STARTUP_TIMEOUT=0` give the old behaviour back. Upgrade with `platformgo upgrade v0.11.2`; nothing to do in a project, but see Fixed for a `.env` that still sets `RIVER_QUEUES=default=10`.

### Added

- `s3`: `S3_OPTIONAL` (`Config.Optional`) — start without the storage: one check, a warning in the log, `/health` reports s3 as degraded with 200 while it is unreachable, file operations return the storage's errors. Off by default. See [the s3 module](docs/modules.md#the-s3-module).
- `s3`: `S3_STARTUP_TIMEOUT` (`Config.StartupTimeout`) and `postgres`: `DATABASE_STARTUP_TIMEOUT` (`Config.StartupTimeout`) — how long the start retries a storage or a database that does not answer.
- `platform`: `platform.Degraded` and `platform.IsDegraded` — a health check failure of a part the instance can work without; `/health` answers 200 with `"status": "degraded"` unless another check fails.

### Changed

- `s3`, `postgres`: the start check is retried for 15 seconds by default — each attempt as long as before (5s for the storage, `DATABASE_CONNECT_TIMEOUT` for the database), pauses from 250ms to 2s, a warning for each failed attempt — instead of one attempt and exit. A replica rolled out while MinIO or Postgres restarts now waits for it rather than exiting and being restarted, as one did on the dev stand of taply. A refusal of the service itself (wrong keys, a wrong password, no such database, a malformed URL) is not retried and stops the start at once, as before.
  Why retries by default and not the old behaviour byte for byte: the old check turned a few seconds of a restarting dependency into a crash and a restart of the service, which is what the fix is for; with retries a misconfiguration still fails at once, and a dependency that stays down still stops the start, within the same order of time (15–20s instead of 5s) — well inside the start budget of compose and Kubernetes probes, since `/health` is not served until the modules are up anyway. The storage is not made optional by default: a service that needs its files should not run without them unnoticed. The old behaviour: `S3_STARTUP_TIMEOUT=0`, `DATABASE_STARTUP_TIMEOUT=0`; a `Config` built by hand rather than by `Load` keeps it as well. See [behaviour changes](docs/upgrades.md#v0112).

### Fixed

- Generator: `.env.example` has `RIVER_QUEUES=` empty, with a comment on the order, instead of `RIVER_QUEUES=default=10`. A value there won over `riverx.QueuesFrom`, and `make run` reads `.env.example` when there is no `.env`, so a project sizing its queues from its settings ran `default=10`. The upgrade regenerates `.env.example`; a `.env` or a deploy environment copied from an older example still sets `RIVER_QUEUES=default=10` and still wins — empty or remove it there. The order of the sources is in [queue sizes](docs/modules.md#queue-sizes).

## v0.11.1

Backward compatible: one new option, off by default; without it the platform behaves as v0.11.0 byte for byte. One fix raises a dependency. Upgrade with `platformgo upgrade v0.11.1`; nothing to do in a project.

### Added

- `i18n`: `i18n.WithExternalErrors()` and `(*i18nx.Client).TranslateExternal` — translate the failures of external providers (`EXTERNAL_TIMEOUT`, `EXTERNAL_UNAVAILABLE` under a code other than `Unavailable`) when the dictionary has an entry for their text, as taply translates `zebra: external service timeout` for the guest at a tablet; the code and the `ErrorInfo` stay. See [messages of external providers](docs/modules.md#external-provider-messages).

### Fixed

- `golang.org/x/net` v0.62.0, which fixes GO-2026-6860 (`html.Parse`); with v0.61.0 the upgrade left a project's `govulncheck` red. Projects get this minimum version with the upgrade.

## v0.11.0

Backward compatible: no API of `kit` changes incompatibly, and every new behaviour is an option, off by default. Two defaults change, listed under Changed: the capital of one routing error text no client sees today, and the Go toolchain. The fix of idempotency changes what a late repeat gets, listed under Fixed. Upgrade with `platformgo upgrade v0.11.0`; nothing to do in a project.

### Added

- `rbac`: any casbin model and policy store. `WithModel` (role inheritance, domains, matchers of the project's own), `WithAdapter` (any casbin adapter, Postgres for one) with `Enforcer.Reload` and `WithReloadEvery` to take a new policy without a restart, safe while calls are checked; `WithFunction` for functions of the matcher; `WithRequest` and `ErrUnauthenticated` for how a call becomes the requests to enforce; `WithPublic` for public methods of another request; `Configure` to give the options from the `main.go` of a generated project; `Enforcer.Check`, `Enforcer.Casbin` (the `*casbin.SyncedEnforcer`) and `NewEnforcerWith`; the metric `rbac_policy_reloads_total{result}` with an adapter. See [the rbac module](docs/modules.md#any-casbin-model).
- `postgres`: the local database of `docker-compose.yml` and the `DATABASE_URL` of `.env.example` are an option, `compose` — image, database, user, password, port, data folder, server arguments, an init script, or no service at all. See [the local database](docs/modules.md#the-local-database).
- `postgres`: the folder of the jet query builder is an option, `jet.out`; `internal/db/jetgen` by default.
- `api`: `api.IdempotencyMessages` — texts of the errors about a missing, too long or unprintable `Idempotency-Key` of the project's own (taply's: `Idempotency-Key is required in header`, `Idempotency-Key is too long`).
- `api`: `API_CORS_PREFLIGHT_NO_CONTENT` (`Config.CORSPreflightNoContent`) — an `OPTIONS` request the CORS policy does not answer gets 204 without CORS headers, as in taply, instead of the gateway's 404 or 405.
- `api`: `api.MaxRecvSize(app, bytes)` — the request size limit from code, over `API_MAX_RECV_MB`.
- `i18n`: `i18n.WithErrorPhase(api.Phase)` and `i18n.Configure` — translate error messages only from a chosen phase, `api.PhaseAfterValidate` as in taply, so refusals of authentication, guards and validation keep their text.

### Changed

- `api`: the routing error that is neither 400, 404 nor 405 says `Unexpected routing error`, with a capital, as grpc-gateway and taply do; grpc-gateway does not produce such a status today.
- The platform builds with Go toolchain go1.27.3, which fixes vulnerabilities of the standard library in go1.27.1, and `golang.org/x/tools` v0.52.0 with the `golang.org/x` modules it needs; projects get these minimum versions with the upgrade.

### Fixed

- `api`: an idempotency outcome past its retention is no longer replayed while its record waits for the hourly cleanup; the repeat runs the call again, a racing repeat answers `Aborted` while it runs.
- docs: the example `rbac/policy.csv` had comments after its rules, which broke the start.
