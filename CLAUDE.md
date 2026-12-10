# mesg

@AGENTS.md

`AGENTS.md` and `.agents/skills/` are Laravel Go's generated guidance, kept unedited so upgrades diff cleanly. `.claude/skills` is a symlink to `.agents/skills`. Where this file and `AGENTS.md` disagree, this file wins.

Live, IRC-style chat for developers. GitHub-only identity, signed messages, one home node per channel, bring-your-own nodes later. Read `PRODUCT.md` for what it is and isn't, and `DECISIONS.md` for what's settled and why. Research notes are in `docs/research/`.

This is a for-fun learning project: learning Laravel Go, learning to build a product with AI, and building something fun. Keep process light.

## Stack

- **Laravel Go, pinned to v0.3.0** (`go.laravel.com`, Go 1.27+). It's pre-1.0 and breaks APIs between releases, so never bump it casually. Read the upgrade guide first. Don't propose switching frameworks.
- **Postgres** for data and the queue (no Redis in the beta).
- **WebSockets:** our own handler (`coder/websocket`) mounted with `route.Handle(...).Timeout(0)` (without `Timeout(0)` Laravel panics when the socket ends), with one goroutine per channel (the channel hub). **Don't use Reverb for chat delivery.** It's dev-only and its model bypasses our signing and ordering.
- **Frontend:** React + TypeScript via Inertia, Tailwind. No SSR.
- **Signing:** WebCrypto Ed25519 in the browser producing OpenSSH SSHSIG (sha512), verified in Go with `github.com/hiddeco/sshsig` v0.6.0, always with the namespace `mesg-v1`.
- **Deploy:** our own multi-stage Dockerfile (amd64 + arm64) on Hetzner via Coolify.

## Rules that always apply

- **No social features.** No posts, feeds, follows, stars, likes, streaks or engagement mechanics. It's chat only.
- **GitHub is the only identity, and login is read-only.** Never request write scopes. Match accounts by numeric GitHub id, never by login.
- **Every chat message is signed by the author's key** and verified server-side before it's accepted. The home node assigns `time` (strictly increasing per channel), `seq` and `nsig`. The signature covers our canonical encoding, never an IRC line.
- **Replay protection:** the signed payload includes the channel, a timestamp (±300 s) and a single-use nonce.
- **Keep protocol, signing and channel-hub code in plain Go packages** with no framework imports, so Laravel Go churn stays in a thin layer.
- **Security:** strict CSP and no third-party scripts, since injected script could sign as the user.
- **Store as little as possible.** Assume the database will leak, and make sure everything about a person is erased with their account.
- **Same rules on every surface:** web, terminal, CI and (later) the IRC gateway share validation and rate limits.

## Writing

UK English. Copy is dry and terminal-literate, and labels say plainly what they do. Written lowercase as `mesg`.

## Commands

Needs Go 1.27+, Node, Postgres and the Laravel CLI 0.5+ (older CLIs can't make Go apps).

- First run: `cp .env.example .env`, set `DATABASE_URL`, `createdb mesg`, `npm install`, `laravel key:generate`, `laravel migrate`
- Dev (server + queue worker + Vite, hot reload): `laravel dev`
- Test: `npm run build` once (feature tests read the Vite manifest), then `go test ./...` (tests use throwaway `mesg_test_N` copies, so the DB user must be able to create databases)
- Vet / format Go: `go vet ./...` / `gofmt -w .`
- Frontend checks: `npm run types:check` and `npm run check`
- Migrate: `laravel migrate` (migrations are forward-only)
- Build for production: `npm run build && go build -o app .`, then run `./app` with `public/` and `storage/` beside it
- Queue worker: `./app queue:work`. Scheduler: `./app schedule:work`
- Framework docs matching the pinned version: `sh .agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`
