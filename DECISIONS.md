# Decisions

A running log of what we decided and why. Newest at the bottom. Change a decision by adding a new entry that replaces the old one, not by editing history.

## 2026-12-08 · Build on ideas from /dev/null, not its code

/dev/null (github.com/dev-null-sh/dev-null.sh, MIT) solved GitHub-only identity and SSH-signed posting well. We lift the patterns (signed payloads with namespace, timestamp ±300s and single-use nonce; keys re-checked against GitHub; device keys approved in the browser; a GitHub Action that posts) rather than fork a large Laravel PHP social-network codebase.

## 2026-12-08 · Web-first, not SSH-first

The main client is a web app (installable PWA). SSH is used for the terminal script and CI only. Browsers can't use `~/.ssh` keys, so each browser gets its own key.

## 2026-12-08 · Laravel Go (beta)

The stack is Laravel Go. This is a deliberate experiment in learning the framework, so it isn't up for debate. Chosen over Laravel Rust because it ships a Reverb WebSocket server in Go, goroutines suit many open connections, and it's faster to iterate in. Pin exact versions while it's pre-1.0, and keep protocol, signing and channel-hub code in plain Go packages so framework churn stays in a thin layer.

## 2026-12-08 · Keep running costs near zero

Beta runs as one Docker stack on the existing Hetzner + Coolify server. Cloudflare free plan in front, R2 for images, free tiers for monitoring. Not Laravel Cloud (a WebSocket server never sleeps, so scale-to-zero doesn't help) and no desktop app for now (still needs a server, adds signing and build costs; maybe Wails later).

## 2026-12-08 · Bring-your-own nodes, one home node per channel

Like IRC, anyone can run a node. Unlike IRC, each channel lives on exactly one home node that assigns its order (`seq`) and signs it, and other nodes subscribe and relay. No shared network state means no netsplits. Phases: one node (P1), invite-only linking (P2), open federation (P3).

## 2026-12-08 · Read-only GitHub login; node-vouched keys; optional GitHub-verified badge

Login asks GitHub for read-only access, the same as /dev/null. No `write:ssh_signing_key`. Browser keys are approved by the home node. Once nodes link, the home node signs a certificate for each key, and linked nodes trust it as far as they trust that node. Users can opt into a "verified on GitHub" badge by adding the key to GitHub themselves, after which any node can verify them independently.

## 2026-12-08 · Live IRC-style chat only, no social layer

No posts/commits, feeds, follows, stars or hashtag bridge. Also not a Q&A/support tool. The product is channels, DMs, commands, a bouncer, and later an IRC gateway and federation.

## 2026-12-09 · Name: mesg (mesg.sh)

After the Unix `mesg` command. Short, chat-themed tech wordplay, and the `.sh` domain appeared free at the time (whois). To do: register the domain and run a UK/EU trademark search.

## 2026-12-09 · Compliance check before going public

It's a for-fun project but will be public eventually. Before the public beta: Online Safety Act duties (risk assessment, reporting, terms, named contact), UK GDPR (privacy notice, retention, export, deletion), minimum age.

## 2026-12-09 · Pin Laravel Go v0.3.0

`go.laravel.com` v0.3.0 (2026-12-08), Go 1.27+. Two of the first four releases broke APIs and GitHub Issues are off, so upgrade deliberately and read the upgrade guide each time. See `docs/research/laravel-go.md`.

## 2026-12-09 · Own the WebSockets; don't use Reverb in production

Laravel Go's Reverb server is documented as local-development only (single process, in-memory, no scaling), and the only supported production option is Laravel Cloud. Its model also doesn't fit ours: no sending to a specific socket, broadcasts queued by default, and client events that bypass the app (and so our signing and ordering). Instead, mount a Go WebSocket library on a route with `route.Handle` (the framework's response writer supports hijacking), and let each channel-hub goroutine own ordering, signing and fan-out. Laravel Go still does routing, GitHub login, Postgres, queues and tests. **First P0 check:** confirm a hijacked WebSocket works through the middleware stack. Fallback: `web.StreamEvents` (SSE) down plus POST up.

## 2026-12-09 · Postgres for everything in the beta

Postgres is the default, the database queue claims jobs with `SKIP LOCKED`, and jobs/broadcasts dispatched in a transaction wait for commit (`db.AfterCommit` too). No Redis until there's a reason.

## 2026-12-09 · Deployment: our own multi-stage Dockerfile, no SSR

No official Docker guidance. Build assets with Node, then `CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build`. Ship the binary with `public/` and `storage/` (a volume) beside it, for amd64 and arm64. Run the queue worker and scheduler as separate processes. Skip Inertia SSR: a chat app doesn't need it.

## 2026-12-09 · Browser signing: Ed25519, SSHSIG with sha512, our own signer

WebCrypto Ed25519 works without flags in Chrome/Edge 137+, Firefox 129+ (desktop and Android) and Safari 17+ (macOS and iOS). The browser builds an OpenSSH SSHSIG (sha512, the `ssh-keygen` default) in about 40 lines with a non-extractable key; tested against `ssh-keygen -Y verify` and `hiddeco/sshsig`. Write our own signer (`@peculiar/ssh` likely fails with non-extractable keys). Ed25519 only in the browser for v1. The Go verifier also accepts `ecdsa-sha2-nistp256` so P-256 can be a fallback later. See `docs/research/browser-signing.md`.

## 2026-12-09 · One Go verifier: hiddeco/sshsig, always with our namespace

`x/crypto/ssh` still has no SSHSIG support (golang/go#68197 accepted but not landed). Use `github.com/hiddeco/sshsig` v0.6.0 (Apache-2.0). Its `Verify` accepts an empty namespace, so always pass `mesg-v1`. Browser, terminal and CI signatures all go through this one verifier.

## 2026-12-09 · Our own approved-key registry; replay protection like /dev/null

mesg keeps its own registry of approved keys (browser devices and CI keys) with fingerprints and revocation. GitHub's key lists are only used to check keys a user put on their own account. The signed payload includes the channel, a timestamp (±300 s) and a single-use nonce. CI posts use a dedicated key on the poster's own GitHub account, not a repo deploy key, because deploy keys don't appear in a user's public key list.

## 2026-12-09 · Expect browser keys to be lost; make re-approval cheap *(replaced below by silent key enrolment)*

Safari wipes script-written storage (IndexedDB included) after 7 days of Safari use without interaction with the site. Home Screen web apps are exempt, and private windows lose keys at the end of the session. So approving a new browser must be a quick, routine step, old keys stay revocable by fingerprint, and the UI nudges people to install the PWA.

## 2026-12-09 · Strict CSP, no third-party scripts

A non-extractable key doesn't stop injected script from calling `sign`. So an XSS bug would let an attacker post as the user. A strict Content Security Policy and no third-party JavaScript are part of the security design, not an extra.

## 2026-12-09 · Message format v1 follows IRCv3 names

Fields: `{v, msgid, channel, account, uid, time, client_time, nonce, reply, kind, body, sig, seq, nsig}`. `account` is the GitHub login and `uid` the numeric GitHub id (logins can be renamed). The client sends `client_time`, and the home node assigns `time`, `seq` and `nsig`. No separate `key` field: the SSHSIG contains the public key. `kind` is msg | me | topic | pin | redact | react. The signature covers mesg's own canonical encoding, never an IRC line. See `docs/research/irc-prior-art.md`.

## 2026-12-09 · Every message in a channel gets a unique, increasing `time`

IRCv3's read marker and history paging work by timestamp, so the home node bumps `time` by 1 ms on a tie. `seq` stays the internal cursor. This keeps HEAD and history exact through the IRC gateway.

## 2026-12-09 · Borrow from Ergo and IRCv3; don't build on Ergo

Ergo (one Go binary that's an IRC server, services and bouncer, MIT) deliberately has no server linking, so it's a model, not a base. Copy its always-on clients and per-device replay for our bouncer. For the P2 gateway: `ergochat/irc-go` (ISC) for parsing, `irctest` (MIT) for conformance, our own vendor tags (`+mesg.sh/sig`, `mesg.sh/nsig`, `mesg.sh/seq`), and draft multiline for long messages (IRC bodies are 512 bytes).

## 2026-12-09 · Silent key enrolment in the browser (replaces "make re-approval cheap")

/dev/null's website never uses device keys: it's GitHub login plus a session cookie. Device approval only exists for apps outside the browser. We keep browser keys but make them invisible:

- **On login** the browser creates its key and the node approves it straight away, because the request carries the logged-in session. No prompt, no fingerprint check.
- **When the key disappears** (Safari's 7-day wipe, cleared storage), the browser makes a new one and the node approves it with the existing session. The HTTP-only, server-set session cookie survives the wipe that clears IndexedDB.
- **If the session has expired too**, it's a normal GitHub sign-in, and the new key is enrolled silently.
- **Visible fingerprint approval** only for clients that aren't the logged-in browser (a future terminal client), like /dev/null's app flow.
- **Settings → Devices** lists keys with browser and last use, and lets you revoke them. No alerts or emails.

Trade-off accepted: a silently enrolled key is only as strong as the session, the same risk as /dev/null's website. Signatures still stop relaying nodes forging or editing messages. Independent proof comes from the opt-in "verified on GitHub" badge and from SSH-signed terminal/CI posts. Alternative considered: no browser signing, with the home node signing for web users. It was rejected because author signatures are a core feature of the build and the groundwork for the badge.

## 2026-12-09 · Scaffold: keep Laravel's agent guidance unedited

Made with `laravel new app --go` (Laravel CLI 0.5.2; 0.3.0 can't create Go apps). `AGENTS.md` and `.agents/skills/` stay exactly as generated, our `CLAUDE.md` imports `AGENTS.md` and overrides it where they disagree, and `.claude/skills` is a symlink to `.agents/skills`. Upgrades then show up as a plain diff of Laravel's files. The Go module keeps the starter's name, `app`, to match the docs and skills.

## 2026-12-09 · Spike #1: our own WebSockets work through Laravel Go's middleware

Confirmed, so no SSE fallback. `github.com/coder/websocket` v1.8.16 mounted with `route.Handle("GET /ws", ...).Timeout(0)` upgrades through the full web stack (cookies, session, CSRF, `auth.Session`, Inertia), and `models.CurrentUser` works on connect. Checked with feature tests on a real listener, and by hand with a real session cookie, directly and behind nginx (read timeout 60 s), idle for 70 s. Coolify's Traefik wasn't tested (pulling the image was blocked), so check it when the Dockerfile (#10) is deployed.

- **Always `Timeout(0)` on socket routes.** Without it the socket still lives past 30 s, but when it ends Laravel flushes the hijacked connection and panics in `web.(*state).finish` (v0.3.0). `net/http` recovers it, but it's a framework bug worth reporting upstream.
- **Origin check:** `websocket.Accept` refuses an `Origin` that doesn't match `Host` (403), which stops cross-site socket hijacking. Keep it on and make sure the proxy passes `Host` through.
- **Keepalive:** the server pings every 30 s, which keeps sockets open through proxy idle timeouts (Cloudflare's is 100 s).
- **Shutdown drops sockets.** On SIGTERM the server exits within a second and clients get `EOF`, with no close frame, because `http.Server.Shutdown` doesn't track hijacked connections. Clients must reconnect with backoff and resume from their last `seq`. Later the hub should close sockets with 1001 (going away) on shutdown.
- **Testing:** the in-process test client can't hijack, so socket tests run the app on `httptest.NewServer` and log users in with `auth.WithUser` after the web middleware, the same way `ActingAs` does.

## 2026-12-09 · Author signatures: what's signed, how it's encoded, and the order of checks

The `protocol` package (plain Go, no framework imports) holds this. Golden vectors are in `protocol/testdata/canonical-v1.json`, and the browser signer (#2) must produce the same bytes.

- **The author signs** `v, channel, uid, client_time, nonce, kind, reply, body`. `account` (the GitHub login) travels with the message but isn't signed, because logins can be renamed. `uid` is signed, so a signature can't be re-attributed to another account. `msgid`, `time`, `seq` and `nsig` are added by the home node.
- **Canonical bytes** use SSH wire encoding: strings are a big-endian uint32 length and then the bytes, integers are big-endian (`v` uint32, `uid` and `client_time` uint64). The bytes start with the intent string `mesg.msg`, so a message signature can't pass as any other payload in the `mesg-v1` namespace. The browser signer already has this `str()` helper. `client_time` is Unix milliseconds (`Date.now()`), and the nonce is 16 random bytes (base64url in JSON).
- **Signatures on the wire** are the standard base64 of the SSHSIG blob (the body of `ssh-keygen -Y sign`'s PEM block), up to 1 KiB. Only sha512, only `ssh-ed25519` and `ecdsa-sha2-nistp256`. RSA and hardware (`sk-`) keys are refused for now.
- **One entry point, `Guard.Accept`,** checks in this order: well formed, clock (±300 s), signature, key approved for that uid, then spends the nonce (kept for 11 minutes, keyed by uid). The nonce goes last, so a forged message can't burn a real one. Every surface (web, terminal, CI, gateway) calls it.
- **Limits:** body up to 4096 bytes of UTF-8, channel up to 200 bytes with no spaces or control characters. `msg`, `me` and `react` need a body. `pin`, `redact` and `react` need a `reply`. `topic` can't have one.

## 2026-12-09 · Content Security Policy with a per-request nonce

`security.ContentSecurityPolicy` is global middleware, so every response gets a fresh nonce through `vite.WithCSPNonce`. The framework's Vite tags and error pages carry it. Production policy:

`default-src 'self'; script-src 'nonce-…' 'strict-dynamic'; style-src 'self' 'nonce-…'; img-src 'self' data: https://avatars.githubusercontent.com; font-src 'self'; connect-src 'self'; form-action 'self' https://github.com; frame-ancestors 'none'; base-uri 'none'; object-src 'none'`

- `form-action` allows github.com because Chrome applies it to redirects, and the GitHub login (#4) redirects there.
- With `APP_ENV=local` only, the policy also allows the Vite dev server (`localhost:*`) and inline styles. Browsers ignore `'unsafe-inline'` when a nonce is present, so the dev `style-src` has no nonce.
- Fonts are self-hosted (Geist and Geist Mono via `@fontsource-variable`), with no `fonts.bunny.net`.
- Inertia's progress bar is off, because it injects an inline `<style>`.
- Checked in headless Chromium (Playwright's Chrome for Testing) under both the production and dev policies: no violations, the page renders, Geist loads, and a same-origin WebSocket is allowed.

## 2026-12-09 · Node signatures and a standalone verifier

The full spec is `docs/protocol.md`.

- **`nsig` is an SSHSIG** (sha512) in its own namespace, `mesg-node-v1`, so an author signature can't pass as a node signature or the other way round. It covers `mesg.node`, `msgid`, `seq`, `time`, `account`, the author's signed bytes and the author's raw SSHSIG. So the node vouches for exactly what the author signed, and for the `account` it saw, without the author signing a renamable login.
- **No hash chain.** Contiguous `seq` under `nsig` already shows missing or reordered messages. A chain wouldn't stop the home node rewriting its own history either.
- **History is JSON Lines in `seq` order.** `cmd/mesg-verify` imports only the `protocol` package and needs only the node's public key. It can't check that an author key belongs to a uid (only the home node knows), so it lists each uid's fingerprints.
- **Third parties need nothing of ours:** a test checks `ssh-keygen -Y verify` accepts an `nsig`.
- **Open:** erasing a message's body breaks its signatures, so removal shows up as a gap. Decide how to mark removed messages before the compliance check (#12).

## 2026-12-09 · The channel hub

`hub` is plain Go: one goroutine per channel, started on first use. The live frames are in `docs/protocol.md`.

- **Checks run outside the hub.** `Guard.Accept` (signature, key, clock, nonce) runs on the poster's goroutine. The hub goroutine only orders, signs, saves and fans out, so slow crypto never stalls a channel. A message saves even if its poster disconnects mid-way, since its nonce is already spent.
- **Save, then fan out.** If the save fails, `seq` isn't used and the hub rereads the head next time. `time` is `max(now, last + 1 ms)`.
- **Scrollback is read inside the hub goroutine,** so nothing falls between a joiner's history and its live events.
- **Slow members are dropped, not waited for.** Each has a queue of 256 events. When it's full the member is removed and its socket closes with 1001, and the client resumes with `after=seq`. Closing the hubs closes every socket the same way, which is the 1001-on-shutdown from spike #1. Laravel Go v0.3.0 has no shutdown hook for services, though, so `Hubs.Close` isn't called on SIGTERM yet.
- **Postgres backs up the guard:** `(channel, seq)` is the primary key, and `(uid, nonce)` is unique, because the in-memory nonce list forgets on restart. Messages reference `users.github_id` with `ON DELETE CASCADE`, so deleting an account erases its messages (and leaves gaps in history; see the node signatures entry).
- **The node key** is an OpenSSH Ed25519 key at `MESG_NODE_KEY`, made with mode 0600 on first use. Back it up: history signed by a lost key can't be verified. Tests use a throwaway key.
- **Until #4 and #6:** `users` has `github_id` and `login` but nothing fills them, and no key is approved (`noKeys`). So the socket refuses everyone (403) until login lands, and every post is refused until enrolment lands. The hub is tested with Go clients standing in for browsers.
- **Not yet:** per-user rate limits (they belong in the hub, so every surface shares them).

## 2026-12-10 · GitHub login stores only id, login and name

- **The users table is GitHub-shaped:** `github_id` (unique, the identity), `login` and `name`, both mirrored on every sign-in, plus `remember_token`. Email, password and verification columns are gone. Nothing uses them, and data we don't hold can't leak.
- **The avatar isn't stored.** GitHub serves it by id (`avatars.githubusercontent.com/u/{id}`), which CSP already allows.
- **Scopes are Laravel Go's GitHub defaults,** `read:user user:email`, both read-only. `social.RedirectWith` can only add scopes, so `user:email` stays even though mesg never reads or stores the email. A test fails if the scope list changes.
- **Matched by id only.** A returning user is found by `github_id`. If someone else later takes a renamed user's old login, they get a new account, not the old one (tested).
- **Guests go straight to GitHub:** the redirect route is named `login`, so `auth.Authenticate` sends them there, and they land back on the page they wanted (default `/c/test`). Sign-ins use remember-me, so a session outlives Safari's 7-day IndexedDB wipe and key re-enrolment stays silent.
- **Feature tests need `npm run build` first,** because Inertia pages are looked up in the Vite manifest. Remember this for CI.

## Open questions

- **IRC-client users can't sign.** weechat/irssi users have no device key. Options: mark their messages unsigned, have the gateway sign with a per-user key it holds, or require mesg-aware clients. Decide in P2.
- **How IRC clients display `#chan@host`.** It's a legal channel name, but it hasn't been checked in weechat, irssi or HexChat yet.
- **Real-browser check:** Chrome 158 and Safari 27 on macOS pass everything (`docs/research/browser-signing.md`). Firefox is still to run, and so is iOS Safari, which needs HTTPS (#10). The local-only `/_spike/signer` page stays until both are done.
