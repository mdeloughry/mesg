# Laravel Go: primary-source research for mesg

Laravel Go is a real, first-party, MIT-licensed, full-stack Go framework. It is at **v0.3.0** (8 December 2026), requires **Go 1.27+** and has shipped breaking changes in two of its four releases in its first week. Most of the secondary coverage checks out: routing, sessions, auth, models, Postgres, queues with dispatch-after-commit, workflows, Inertia with SSR, GitHub social login, feature flags, OpenTelemetry and good test fakes. **The big contradiction for mesg is the bundled Go Reverb server. The docs say it is for local development only: it runs as one process, keeps its state in memory and has no Redis or multi-server scaling. The only production WebSocket option the docs name is managed Reverb on Laravel Cloud.** Laravel's broadcasting also has no API for writing straight to sockets. It publishes to channels over Reverb's HTTP API, through the queue by default. GitHub login asks for `read:user` and `user:email` by default, which is already read-only. There is no official Docker guidance, and neither repo has public issues enabled.

## Sources

All accessed 2026-12-09.

Official site, docs and blog:
- Blog, "Introducing Laravel Go" (Taylor Otwell, 2 Dec 2026): https://laravel.com/blog/introducing-laravel-for-go
- Product page and FAQ: https://laravel.com/go
- Docs index (0.x): https://laravel.com/go/docs. Raw Markdown is at `https://laravel.com/go/docs/0.x/<page>.md`, and the same files ship in the module under `docs/`.
- Docs pages: [installation](https://laravel.com/go/docs/installation), [upgrading](https://laravel.com/go/docs/upgrading), [development](https://laravel.com/go/docs/development), [deployment](https://laravel.com/go/docs/deployment), [websockets](https://laravel.com/go/docs/websockets), [broadcasting](https://laravel.com/go/docs/broadcasting), [social-login](https://laravel.com/go/docs/social-login), [database](https://laravel.com/go/docs/database), [migrations](https://laravel.com/go/docs/migrations), [models](https://laravel.com/go/docs/models), [queues](https://laravel.com/go/docs/queues), [scheduling](https://laravel.com/go/docs/scheduling), [testing](https://laravel.com/go/docs/testing), [middleware](https://laravel.com/go/docs/middleware#trusting-proxies), [handlers](https://laravel.com/go/docs/handlers#standard-handlers), [responses](https://laravel.com/go/docs/responses#event-streams)
- Laravel Cloud WebSockets: https://laravel.com/cloud/docs/resources/websockets
- Laravel PHP Reverb scaling (for comparison): https://laravel.com/docs/13.x/reverb#scaling

GitHub and the Go module proxy:
- Starter app repo: https://github.com/laravel/go (releases: https://github.com/laravel/go/releases)
- Framework module repo (`go.laravel.com`): https://github.com/laravel/go-framework
- Upgrade log, with every breaking change: https://github.com/laravel/go-framework/blob/0.x/docs/upgrade.md
- Module versions: https://proxy.golang.org/go.laravel.com/@v/list and https://proxy.golang.org/go.laravel.com/@latest
- Source files cited below, at tag v0.3.0: `go.mod`, `LICENSE.md`, `auth/social/providers.go`, `auth/social/social.go`, `internal/reverb/server.go`, `queue/database.go`, `web/kernel.go`

Secondary sources, used only to find the primary ones:
- https://alternativeto.net/news/2026/12/one-day-after-rust-laravel-expands-beyond-php-with-first-beta-of-laravel-go/
- https://pasqualepillitteri.it/en/news/38603/laravel-go-framework-go-language-beta

## Findings

### 1. Version, requirements, licence, repo, install

- **Latest version:** v0.3.0 of `go.laravel.com`, tagged 2026-12-08 19:37 UTC ([proxy @latest](https://proxy.golang.org/go.laravel.com/@latest), [release](https://github.com/laravel/go/releases/tag/v0.3.0)).
  - Earlier tags: v0.1.0 (2026-12-02), v0.1.1 and v0.1.2 (2026-12-03), and v0.2.0 (2026-12-04) ([proxy list](https://proxy.golang.org/go.laravel.com/@v/list)).
  - The starter's `go.mod` requires `go.laravel.com v0.3.0` ([laravel/go go.mod](https://github.com/laravel/go/blob/0.x/go.mod)).
- **Beta date:** the blog post is dated 2 December 2026 ([blog](https://laravel.com/blog/introducing-laravel-for-go)). It calls Laravel Rust "yesterday's release" and links to [introducing-laravel-for-rust](https://laravel.com/blog/introducing-laravel-for-rust).
- **Go version:** 1.27 or later ([installation](https://laravel.com/go/docs/installation#creating-an-application)). The framework's `go.mod` declares `go 1.27` ([go.mod](https://github.com/laravel/go-framework/blob/v0.3.0/go.mod)).
- **Other tools:** Node.js LTS and Git ([installation](https://laravel.com/go/docs/installation#creating-an-application)).
- **Licence:** MIT ([FAQ](https://laravel.com/go), [LICENSE.md](https://github.com/laravel/go-framework/blob/v0.3.0/LICENSE.md)). The copyright holder is Laravel Holdings Inc.
- **Repos:**
  - [laravel/go](https://github.com/laravel/go) is the application starter. Its releases are published here.
  - [laravel/go-framework](https://github.com/laravel/go-framework) is the framework module. `go.laravel.com` resolves to it through its `go-import` meta tag, and the [README](https://github.com/laravel/go-framework) points app builders to laravel/go.
  - The default branch of both is `0.x`.
- **Install:** run `curl -fsSL https://laravel.com/install.sh | sh` to get the new Laravel CLI. Then run `laravel new example-app` and pick Go, or pass `--go` to skip the question ([installation](https://laravel.com/go/docs/installation#installing-the-laravel-cli)). Herd and the old Composer installer also provide a `laravel` binary, so there can be `PATH` clashes (same page).
- **New app defaults:**
  - PostgreSQL (`DATABASE_URL=postgres://postgres@127.0.0.1/laravel`), plus Inertia, React, TypeScript, Tailwind and Vite Plus ([installation](https://laravel.com/go/docs/installation#databases-and-migrations)).
  - The app's Go module is always named `app` (same page).

### 2. Reverb (Go) and broadcasting

**Running it:**
- Run `laravel reverb:start`, which accepts `--host`, `--port`, `--path` and `--debug` ([websockets](https://laravel.com/go/docs/websockets#running-the-server)).
- By default it binds `0.0.0.0:8080` (`REVERB_SERVER_HOST` and `REVERB_SERVER_PORT`) and needs `REVERB_APP_ID`, `REVERB_APP_KEY` and `REVERB_APP_SECRET` (same page).
- It can serve TLS directly with `REVERB_SERVER_TLS_CERT` and `REVERB_SERVER_TLS_KEY`. Other settings cover allowed origins, ping and activity timeouts, maximum message size (default 10,000 bytes), maximum connections, opt-in rate limiting and multiple apps (same page).
- To publish, set `BROADCAST_CONNECTION=reverb`. The starter's `.env.example` sets `log` ([broadcasting](https://laravel.com/go/docs/broadcasting#configuration), [.env.example](https://github.com/laravel/go/blob/0.x/.env.example)).

**Development only:**
- The docs say: "This server is for local development … It runs in a single process, keeps all connections and channel state in memory, and does not scale across multiple servers. In production, use managed Reverb on Laravel Cloud" ([websockets#production](https://laravel.com/go/docs/websockets#production)).
- The source comment agrees: "The server keeps its connections and channels in memory, in one process" ([internal/reverb/server.go](https://github.com/laravel/go-framework/blob/v0.3.0/internal/reverb/server.go)).
- The server lives in `internal/`, so application code cannot import or embed it.

**Scaling:**
- The Go docs describe no Redis or other multi-server option.
- PHP Laravel Reverb does scale horizontally through Redis pub/sub (`REVERB_SCALING_ENABLED`) ([PHP Reverb docs](https://laravel.com/docs/13.x/reverb#scaling)), and managed Reverb on Cloud handles scaling ([Cloud WebSockets](https://laravel.com/cloud/docs/resources/websockets)).
- Pointing the Go app at a self-hosted PHP Reverb or another Pusher-compatible server should work, because the app publishes through Reverb's signed HTTP API ([websockets](https://laravel.com/go/docs/websockets#the-pusher-protocol)). This is my inference: no Laravel Go doc mentions it.

**Channel types and authorisation:**
- The types are public, `private-*`, `presence-*`, cache channels (`cache-*`) and client events (`client-*`) ([websockets](https://laravel.com/go/docs/websockets#the-pusher-protocol)).
- Channels are registered in `routes/channels.go` with `channel.Private(pattern, func(r *web.Request, user *models.User) (bool, error))`.
- Presence channels return a `*broadcast.Member` with `ID` and `Info`, or `nil` to deny.
- Guests are refused with a 403 before the callback runs. The endpoint is `POST /broadcasting/auth`, and channels that are not registered cannot be subscribed to ([broadcasting#authorizing-subscriptions](https://laravel.com/go/docs/broadcasting#authorizing-subscriptions)).
- `channel.PrivateRequest` and `channel.PresenceRequest` are for authorisation without a user model, such as a signed token (same page).
- Laravel signs the authorisation with `REVERB_APP_SECRET`. Reverb never touches the database or sessions ([websockets](https://laravel.com/go/docs/websockets#the-pusher-protocol)).
- With the `log` or `discard` connections, every private or presence subscription gets a 403 ([broadcasting#configuration](https://laravel.com/go/docs/broadcasting#configuration)).
- Channel names may contain only letters, digits and `_ - = @ , . ;`, and `{param}` matches one dot-separated segment ([broadcasting#channels](https://laravel.com/go/docs/broadcasting#channels)).

**Broadcasting from app code:**
- Add a `BroadcastOn() []broadcast.Channel` method to any event and dispatch it with `event.Dispatch`. The payload is the event's JSON encoding. Optional methods are `BroadcastWith`, `BroadcastAs`, `BroadcastWhen` and `BroadcastNow` ([broadcasting](https://laravel.com/go/docs/broadcasting#broadcasting-events)).
- One-off messages without an event type use `broadcast.Send` (queued) or `broadcast.SendNow` ([broadcasting#one-off-broadcasts](https://laravel.com/go/docs/broadcasting#one-off-broadcasts)).
- `broadcast.ToOthers(r)` (from the `X-Socket-ID` header) or `broadcast.ExceptSocket` leave one socket out ([dispatch options](https://laravel.com/go/docs/broadcasting#dispatch-options)).
- **There is no API to send directly to a socket.** The docs say that "rather than passing messages directly between individual sockets, the protocol organizes connections around named channels" ([websockets](https://laravel.com/go/docs/websockets#the-pusher-protocol)).
- **Delivery goes through the queue by default**, so a worker has to be running. Inside a transaction, the broadcast waits for the commit ([broadcasting#delivery-and-transactions](https://laravel.com/go/docs/broadcasting#delivery-and-transactions)).

**Client side:**
- Reverb speaks the Pusher protocol, so Laravel Echo, `pusher-js` and any other Pusher-compatible client can connect. Install `@laravel/echo-react laravel-echo pusher-js` ([broadcasting#installing-echo](https://laravel.com/go/docs/broadcasting#installing-echo)).
- Call `configureEcho({ broadcaster: 'reverb', namespace: false })`. The hooks are `useEcho`, `useEchoPublic`, `useEchoPresence`, `whisper` and `listenForWhisper`, and `useConnectionStatus` (same page).
- Inertia "live props" can refresh a prop when an event is broadcast ([blog](https://laravel.com/blog/introducing-laravel-for-go)).
- Client events (`whisper`) travel browser to browser through Reverb without reaching the app. `REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM` can be `members` (the default), `all` or `none` ([websockets#client-events](https://laravel.com/go/docs/websockets#client-events)).

**Alternatives that stay inside the app:**
- `web.StreamEvents` serves server-sent events ([responses#event-streams](https://laravel.com/go/docs/responses#event-streams)).
- `route.Handle` mounts any standard `http.Handler` ([handlers#standard-handlers](https://laravel.com/go/docs/handlers#standard-handlers)).
- The framework's response writer implements `Unwrap()` so that `http.ResponseController` can "hijack" the connection ([web/kernel.go](https://github.com/laravel/go-framework/blob/v0.3.0/web/kernel.go)). A third-party WebSocket library mounted with `route.Handle` should therefore work. This is my inference from the source and is not documented or tested.

### 3. Social login with GitHub

- **API:** the `go.laravel.com/auth/social` package is built in, with Google, GitHub, Microsoft and custom OAuth2 providers ([social-login](https://laravel.com/go/docs/social-login)).
  - The routes are `/auth/{provider}/redirect` → `social.Redirect`, and `/auth/{provider}/callback` → `social.User`, followed by `auth.Login`.
  - Configure it with `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`, and optionally `GITHUB_REDIRECT_URI` and `GITHUB_URL` for GitHub Enterprise Server (same page).
  - The docs describe a GitHub **OAuth App**, not a GitHub App (same page, "GitHub" section).
- **Scopes:**
  - The GitHub defaults are `read:user` and `user:email` ([providers.go](https://github.com/laravel/go-framework/blob/v0.3.0/auth/social/providers.go)).
  - `social.RedirectWith(r, social.GitHub, social.Options{Scopes: ...})` adds scopes to the defaults. It cannot remove them ([social-login#access-scopes…](https://laravel.com/go/docs/social-login#access-scopes-and-optional-parameters), [social.go](https://github.com/laravel/go-framework/blob/v0.3.0/auth/social/social.go)).
  - The flow uses PKCE (S256) and checks state against the session (social.go).
- **Read-only login:** works out of the box. Do not call `RedirectWith` with extra scopes.
- **GitHub user ID:** `profile.ID` is the numeric GitHub `id` as a string, documented as never changing. `profile.Nickname` is the `login` and `profile.Avatar` is `avatar_url` ([social-login#retrieving-user-details](https://laravel.com/go/docs/social-login#retrieving-user-details), [providers.go](https://github.com/laravel/go-framework/blob/v0.3.0/auth/social/providers.go)).
  - The docs say to look users up by `provider` plus `provider_id`, never by email.
  - They add the nullable columns `provider` and `provider_id`, with a unique index on the pair, and make `password` nullable (same page).
- **Email:** the verified-email check calls `/user/emails`. The docs' example handler refuses to create a user when no verified email comes back (same page).
- **Testing:** `client.FakeSocial` and `FakeSocialDenied` ([social-login#testing](https://laravel.com/go/docs/social-login#testing)).

### 4. Database

- **Drivers:** `db/postgres` (built on pgx v5, per [go.mod](https://github.com/laravel/go-framework/blob/v0.3.0/go.mod)), `db/mysql` (MySQL and MariaDB) and `db/sqlite` (pure Go, no cgo). Postgres is the default ([database#drivers](https://laravel.com/go/docs/database#drivers)).
- **Read replicas:** supported through `DB_WRITE_URL` and the replica settings. "Sticky" reads, where a request reads from the primary after it writes, are on by default from v0.2.0 ([database](https://laravel.com/go/docs/database#read-and-write-connections), [upgrade.md](https://github.com/laravel/go-framework/blob/0.x/docs/upgrade.md)).
- **Models:** models are plain structs, queried with generic builders such as `model.Query[models.Post]()...Get(ctx)`, `model.Find` and `model.FromRoute` ([models](https://laravel.com/go/docs/models)).
  - Relationships are declared with `model` struct tags.
  - There is no lazy loading: you eager-load with `With`.
  - Column and relation names are checked when the query is built, and a bad name panics in tests ([blog](https://laravel.com/blog/introducing-laravel-for-go)).
- **Migrations:** migrations are Go functions in `database/migrations/` that you register in `migrations.All` and that compile into the binary ([migrations](https://laravel.com/go/docs/migrations)).
  - They run in a transaction on Postgres and SQLite ([blog](https://laravel.com/blog/introducing-laravel-for-go)).
  - `./app migrate --force` takes a database lock, so running it from two places at once is safe ([deployment#running-migrations](https://laravel.com/go/docs/deployment#running-migrations)).
  - The starter's agent skill describes migrations as "forward-only" ([development](https://laravel.com/go/docs/development#project-instructions-and-skills)). A rollback PR ([laravel/go#88](https://github.com/laravel/go/pull/88)) was closed.
- **Transactions:** `db.Transaction(ctx, fn)` threads the transaction through `context.Context`. Nesting creates savepoints, and `TransactionWithAttempts` retries on deadlock ([database#transactions](https://laravel.com/go/docs/database#transactions)).
  - `db.Outside(ctx)` runs a query outside the current transaction.
  - A goroutine that queries after the transaction ends gets `db.ErrTransactionEnded`.
- **Dispatch after commit exists, and it is the default:**
  - `queue.Dispatch` (and bulk dispatch, chains and batches) inside a transaction pushes only after the outermost commit, and drops the job on rollback ([queues#jobs-and-database-transactions](https://laravel.com/go/docs/queues#jobs-and-database-transactions)).
  - Events and broadcasts behave the same way ([broadcasting#delivery-and-transactions](https://laravel.com/go/docs/broadcasting#delivery-and-transactions)).
  - `db.AfterCommit` holds any other work until the commit. If that work fails after the commit, the error is reported as `*db.AfterCommitError`, not returned ([database#after-commit-work](https://laravel.com/go/docs/database#after-commit-work)).

### 5. Queues and scheduling

- **Drivers:** `database`, `redis`, `sqs`, `cloud`, `sync` and `discard` ([queues#drivers](https://laravel.com/go/docs/queues#drivers)). The starter defaults to `QUEUE_CONNECTION=database`, with sessions and cache also stored in the database ([.env.example](https://github.com/laravel/go/blob/0.x/.env.example)).
- **Database driver on Postgres:** workers claim jobs with `FOR UPDATE SKIP LOCKED` and `UPDATE … RETURNING`, so competing workers never take the same job ([queue/database.go](https://github.com/laravel/go-framework/blob/v0.3.0/queue/database.go)).
- **Jobs:** a job is a struct with `Handle(ctx) error`. Options cover retries and backoff, timeouts, job middleware, chains, batches, debounced jobs and the `failed_jobs` table ([queues](https://laravel.com/go/docs/queues)).
- **Workers:** run `laravel queue:work` (or `./app queue:work` against the built binary). Flags are `--queue=high,default`, `--concurrency=N` (one goroutine per job), `--sleep`, `--max-jobs`, `--max-time` and `--stop-when-empty` ([queues#running-the-worker](https://laravel.com/go/docs/queues#running-the-worker)).
  - SIGTERM drains jobs already in progress.
  - Run `queue:restart` on deploy ([deployment](https://laravel.com/go/docs/deployment#queue-workers-and-the-scheduler)).
- **Scheduling:** run `schedule:run` from cron every minute, or `schedule:work` locally. Times are in UTC ([scheduling](https://laravel.com/go/docs/scheduling)).
  - `WithoutOverlapping` and `OnOneRunner` need a cache store that every process shares, such as `database`.
  - Sub-minute tasks are supported.
- **Workflows:** durable workflows run on the same queue workers ([workflows](https://laravel.com/go/docs/workflows)).
- **In-process alternatives:** `r.Background` and "ticks" run work without a queue ([blog](https://laravel.com/blog/introducing-laravel-for-go), [tasks](https://laravel.com/go/docs/tasks)).

### 6. Testing helpers

- **HTTP tests:** `tests.New(t)` builds an isolated app (with its own services, clock, sessions and config) and you send requests through the full HTTP stack without starting a server. `t.Parallel()` is safe ([testing](https://laravel.com/go/docs/testing)).
  - Assertions cover status, redirects, JSON, Inertia, validation, head metadata, `ActingAs` and `NewBrowser` (a second cookie jar for a second visitor) (same page).
- **Database refresh:** `laraveltest.RefreshDatabase` gives each test package a numbered copy of the database (`laravel_test_1` and so on), built from your migrations ([testing#testing-the-database](https://laravel.com/go/docs/testing#testing-the-database)).
  - Each test runs in a transaction that rolls back when it ends.
  - `SeedOnce` is available.
  - On Postgres, the database user needs permission to create databases.
- **Fakes:** `broadcasttest`, `eventtest`, `httpclienttest`, `mailtest`, `notificationtest`, `processtest`, `queuetest`, `slacktest` and `smstest`, plus `laraveltest.FakeDisk`, `feature.Fake` and time travel ([testing#fakes](https://laravel.com/go/docs/testing#fakes)).
  - The broadcast fake records channels and payloads (`AssertBroadcasted`, `Named(...)`).
  - If you also fake the queue, install the broadcast fake too ([broadcasting#testing](https://laravel.com/go/docs/broadcasting#testing)).
- **Queue in tests:** tests use the `sync` driver by default ([queues#drivers](https://laravel.com/go/docs/queues#drivers)).

### 7. Deployment

- **Build output:** "Your application compiles to a single binary, with your migrations, seeders, and views built in" (`npm run build && go build -o app .`). However, `public/` (built assets) and `storage/` must sit next to the binary, and so must `bootstrap/ssr/` plus a Node process if you use SSR ([deployment](https://laravel.com/go/docs/deployment#what-goes-on-the-server), [installation#running-in-production](https://laravel.com/go/docs/installation#running-in-production)).
- **Docker:** there is no official Dockerfile or Docker guide. The starter repo has none ([laravel/go tree](https://github.com/laravel/go)) and the docs only mention containers in passing ([deployment](https://laravel.com/go/docs/deployment#running-the-server)). A PR to "Start Docker Compose services before serving" was closed ([go-framework#261](https://github.com/laravel/go-framework/pull/261)).
- **Multiple architectures (amd64 and arm64):** the only guidance is cross-compiling with `GOOS`/`GOARCH` ([deployment#building-for-production](https://laravel.com/go/docs/deployment#building-for-production)).
  - The Postgres (pgx) and SQLite drivers are pure Go, which suggests `CGO_ENABLED=0` multi-arch builds are straightforward. This is my inference, not documented.
  - The IANA time zone database is embedded in the binary ([time](https://laravel.com/go/docs/time)).
- **Config and env:** settings come from `.env` or the host environment, and the host wins when both set a variable ([deployment#environment-configuration](https://laravel.com/go/docs/deployment#environment-configuration)).
  - The minimum is `APP_ENV`, `APP_DEBUG=false`, `APP_KEY`, `APP_URL` and `DATABASE_URL`.
  - Generate the key with `./app key:generate --show`.
  - In a container, set `SERVER_HOST=0.0.0.0`, because the default is `127.0.0.1:8000`.
  - The health check is at `/up`.
  - Shutdown is graceful, with `SERVER_SHUTDOWN_TIMEOUT` defaulting to 20 seconds.
  - `SERVER_MAX_CONNECTIONS` defaults to 8,192 (same page).
- **Reverse proxy (Traefik/Coolify):** trust the proxy with `m.Proxies = []string{...}` in `bootstrap/app.go`, or with `"*"` ([middleware#trusting-proxies](https://laravel.com/go/docs/middleware#trusting-proxies)).
  - From v0.2.0, `"*"` (or `TRUSTED_PROXIES="*"`) trusts only the proxy that connects directly to the app ([upgrade.md](https://github.com/laravel/go-framework/blob/0.x/docs/upgrade.md)). That suits a single Traefik hop.
  - Behind a CDN plus Traefik, list both networks.
  - Reverb supports `REVERB_SERVER_PATH` "when a reverse proxy forwards a subpath to Reverb" ([websockets#server-address](https://laravel.com/go/docs/websockets#server-address)).
  - There is no Coolify- or Traefik-specific documentation.

### 8. Gaps, open issues, stability

- **Stability promise:** "Laravel for Go is currently in beta. Releases before 1.0 may include breaking changes to APIs and configuration" ([installation](https://laravel.com/go/docs/installation), [upgrading](https://laravel.com/go/docs/upgrading)).
  - The secondary claim that it will be declared stable "after six to eight weeks of feedback" appears **only in secondary coverage**. I could not find it in any primary source.
- **How often breaking changes land:** 5 tags in 7 days. Two minor releases broke APIs ([upgrade.md](https://github.com/laravel/go-framework/blob/0.x/docs/upgrade.md)):
  - **v0.2.0 (Dec 4):** channel-auth callbacks changed signature (`channel.Private` and `channel.Presence` now receive a typed `*User`), `auth.Ability` gained `ctx`, and the cache, storage, `db.Writer` and redis APIs were renamed.
  - **v0.3.0 (Dec 8):** user types must implement `auth.Authenticatable`, CSRF mismatches return 403 instead of 419, and maintenance mode was removed.
  - The framework repo has about 556 PRs since it was created on 2026-11-10 (`gh pr list`, [go-framework PRs](https://github.com/laravel/go-framework/pulls)).
- **Issues:** GitHub Issues are **disabled** on both [laravel/go](https://github.com/laravel/go) and [laravel/go-framework](https://github.com/laravel/go-framework), so there is no public issue tracker to check. Open PRs that matter for mesg:
  - [#395](https://github.com/laravel/go-framework/pull/395): give each `auth.Session` guard its own session keys.
  - [#363](https://github.com/laravel/go-framework/pull/363): allow "remember me" logins shorter than 400 days.
  - [#371](https://github.com/laravel/go-framework/pull/371): pass the ID token to custom social providers.
  - [#228](https://github.com/laravel/go-framework/pull/228): warn about session `Init` settings behind a transaction pooler such as PgBouncer.
  - [#588](https://github.com/laravel/go-framework/pull/588): `auth.Throttle` for login rate limiting.
  - No open PR touches Reverb or WebSockets.
- **Gaps against Laravel PHP that I found in the docs** (there is no official gap list):
  - The Go Reverb is dev-only, with no Redis scaling ([websockets#production](https://laravel.com/go/docs/websockets#production)).
  - The only broadcast connections are `reverb`, `log` and `discard`. There are no Pusher or Ably drivers ([broadcasting#configuration](https://laravel.com/go/docs/broadcasting#configuration)).
  - There is no maintenance mode from v0.3.0.
  - Databases are limited to Postgres, MySQL, MariaDB and SQLite. A SQL Server PR was closed ([#567](https://github.com/laravel/go-framework/pull/567)).
  - Migrations appear to be forward-only.
  - There is no Boost or MCP server (see 9).
  - There is no official Docker image.

### 9. Guidance for AI coding agents

- **What a new app includes:** `AGENTS.md`, a `CLAUDE.md` that imports `@AGENTS.md`, and eight Agent Skills under `.agents/skills/`. The skills are writing-laravel-go-apps, database-and-models, validation-and-input, auth-and-authorization, queues-and-workflows, testing-laravel-go-apps, inertia-frontend and upgrading-laravel-go ([development#project-instructions-and-skills](https://laravel.com/go/docs/development#project-instructions-and-skills), [starter tree](https://github.com/laravel/go/tree/0.x/.agents/skills)).
- **Docs on disk:** the module bundles Markdown docs that match its exact version, and `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh` prints their path ([development#version-matched-framework-documentation](https://laravel.com/go/docs/development#version-matched-framework-documentation)).
- **Upgrades:** these are designed to be run by an agent, which follows the `upgrading-laravel-go` skill and the bundled `docs/upgrade.md` ([upgrading](https://laravel.com/go/docs/upgrading)).
- **Claude Code does not load the skills automatically:**
  - Claude Code loads project skills from `.claude/skills/`, not `.agents/skills/`, so it sees the starter's skills only through `AGENTS.md`.
  - A PR that added a `.claude/skills` symlink was **closed without merging** ([laravel/go#99](https://github.com/laravel/go/pull/99)).
  - An open PR points agents at the `laravel` CLI ([laravel/go#100](https://github.com/laravel/go/pull/100)).
- **No Boost or MCP:** none of the Laravel Go docs mention Boost or an MCP server (I searched every bundled doc). Laravel Boost is documented only for PHP ([Boost docs](https://laravel.com/docs/boost)).

## Unknowns / couldn't verify

- The "stable after 6–8 weeks" timeline, which appears only in secondary sources.
- Whether `reverb:start` holds up in production at small scale. The docs only say it is not meant for that.
- Whether the Go app works against self-hosted PHP Reverb or Soketi. It should, because they share the Pusher HTTP API, but this is undocumented.
- Whether a third-party WebSocket library mounted with `route.Handle` works through all the middleware. The source supports hijacking, but I have not tested it.
- Whether Inertia SSR adds a runtime Node dependency to containers. The docs imply it does (`node bootstrap/ssr/app.js`), but I have not checked container specifics.
- The price and limits of Laravel Cloud managed Reverb (see [Cloud pricing](https://cloud.laravel.com/docs/pricing.md#laravel-reverb)). I did not check.
- Known bugs. With issues disabled there is no public bug list. PRs are the only signal.

## What this means for mesg

1. **Pin `go.laravel.com v0.3.0` exactly**, and upgrade deliberately with the bundled `docs/upgrade.md` and the `upgrading-laravel-go` skill. Expect breaking changes about weekly. Channel auth and the user/auth interfaces have already changed once each.
2. **Production WebSockets is the main risk.** Laravel's own server is dev-only, and the only supported production option is Laravel Cloud, which rules out Coolify. For self-hosting, pick one of these:
   - (a) Run `./app reverb:start` as its own Coolify service. This means one node, all state in memory and no official support, which may be acceptable for a for-fun app.
   - (b) Self-host PHP Laravel Reverb or Soketi as the Pusher-compatible endpoint. This is untested with Laravel Go.
   - (c) Skip Reverb and serve the sockets yourself (see point 3).

   Decide this before building UI on Echo.
3. **The "one goroutine per channel on its home node" design does not fit Laravel broadcasting as-is.** Broadcasts are fire-and-forget HTTP publishes to a separate Reverb process, queued by default, with no socket-level API.
   - If you keep Reverb, the flow is: the browser POSTs a signed message to the app; the channel's goroutine checks the Ed25519 signature, orders it, persists it and calls `broadcast.SendNow`; and browsers receive it on `private-room.{id}`.
   - Use `SendNow` or `BroadcastNow` rather than the default queued delivery, which adds worker latency to every chat line.
   - Because the home node must own ordering and federation, consider serving sockets or SSE from the Go process itself: `route.Handle` with a WebSocket library, or `web.StreamEvents` for downstream plus POST for upstream. That avoids a second server and the dev-only caveat. Prototype this early.
4. **If you use Reverb, model channel membership with private and presence channels.**
   - Register `channel.Private("room.{room}", …)` and `channel.Presence("room.{room}", …)` in `routes/channels.go`, and have them check a membership row.
   - Return `broadcast.Member{ID: githubID, Info: {login, avatar}}` for presence.
   - Map IRC names like `#go` to the allowed character set (`room.go`).
   - Set `REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM=none`, or limit whispers to typing indicators, because client events bypass the app and therefore your signing and ordering.
5. **GitHub login:**
   - Use `social.Redirect(r, social.GitHub)` with no extra scopes. The defaults (`read:user user:email`) are already read-only.
   - Key users on `provider` plus `provider_id` (the GitHub numeric ID).
   - Adapt the docs' handler if you don't want to require a verified email.
   - Register a GitHub **OAuth App**.
6. **Queues: use Postgres, not Redis.** The `database` driver is the default, claims jobs with `SKIP LOCKED` on Postgres, and gives dispatch-after-commit for jobs, events and broadcasts for free. Use the `database` cache store for scheduler locks. You don't need Redis for anything in the beta.
7. **Deployment on Coolify:**
   - Write your own multi-stage Dockerfile. Use Node to run `npm run build`, then `CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build`, then a slim runtime image containing `app`, `public/` and a `storage/` mounted from a volume.
   - Build it multi-arch with buildx.
   - Set `SERVER_HOST=0.0.0.0` and point the health check at `/up`.
   - Trust only Traefik's network, or `"*"` for a single hop.
   - Run `./app migrate --force` as a pre-deploy step.
   - Run separate processes for `./app queue:work` and for the scheduler (cron `schedule:run`).
   - Skip Inertia SSR to avoid a Node runtime.
8. **For AI-assisted work:**
   - Keep the starter's `AGENTS.md` and `.agents/skills/`.
   - Symlink `.claude/skills` → `.agents/skills` yourself so Claude Code loads them, since the upstream PR was closed.
   - Tell the agent to read the bundled docs (`docs-path.sh`) rather than rely on its training data. The API is days old and changing.
