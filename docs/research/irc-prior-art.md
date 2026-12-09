# IRC and IRCv3 prior art for mesg

**Summary.** IRCv3 already has a ratified, ordinary way to do most of what mesg's draft protocol does: `msgid`, `time` (server-time), `account`, `+reply`, `echo-message`, `labeled-response`, `batch`, standard replies, SASL and WebSocket transport. The history and sync features mesg depends on (`chathistory`, `read-marker`, `multiline`, `message-redaction`, `channel-rename`, `+draft/react`) are still work-in-progress drafts. Ergo, the Go reference server, implements them and is the model to copy. No IRCv3 spec, draft or PR covers signed messages or message integrity. Signatures fit comfortably in the tag budget, though: an Ed25519 SSHSIG plus a node signature uses roughly 350 bytes of the 4094-byte allowance. The real limits are the 512-byte body and the fact that a plain IRC client has no device key. Ergo deliberately has no server linking, and classic IRC linking is a list of the problems mesg's "one home node per channel" rule avoids. That rule is well supported. The changes to the plan: rename the draft JSON fields to match IRCv3 (`msgid`, `time`, `account`, `reply`). Make node-assigned `time` strictly increasing per channel, because `read-marker` and `chathistory` cursors use timestamps. Also decide now how gateway-originated (unsigned) messages are marked.

## Sources

All accessed 2026-12-09. The IRCv3 spec text was read from the `ircv3-specifications` repo at commit `9ff58d1` (3 Aug 2026), which is the source for ircv3.net. Ergo was read at commit `4e28185` (7 Dec 2026, latest release 2.19.1).

- IRCv3 index and statuses: https://ircv3.net/irc/
- Spec sources: https://github.com/ircv3/ircv3-specifications
- Message tags: https://ircv3.net/specs/extensions/message-tags
- server-time: https://ircv3.net/specs/extensions/server-time
- Message IDs: https://ircv3.net/specs/extensions/message-ids
- account-tag: https://ircv3.net/specs/extensions/account-tag · account-notify: https://ircv3.net/specs/extensions/account-notify
- echo-message: https://ircv3.net/specs/extensions/echo-message
- labeled-response: https://ircv3.net/specs/extensions/labeled-response
- batch: https://ircv3.net/specs/extensions/batch
- chathistory: https://ircv3.net/specs/extensions/chathistory
- read-marker: https://ircv3.net/specs/extensions/read-marker
- multiline: https://ircv3.net/specs/extensions/multiline
- message-redaction: https://ircv3.net/specs/extensions/message-redaction
- channel-rename: https://ircv3.net/specs/extensions/channel-rename
- standard-replies: https://ircv3.net/specs/extensions/standard-replies
- SASL 3.1 / 3.2: https://ircv3.net/specs/extensions/sasl-3.1 · https://ircv3.net/specs/extensions/sasl-3.2
- WebSocket: https://ircv3.net/specs/extensions/websocket
- Client tags: https://ircv3.net/specs/client-tags/reply · https://ircv3.net/specs/client-tags/react · https://ircv3.net/specs/client-tags/typing
- Open IRCv3 PRs: IRCV3BEARER https://github.com/ircv3/ircv3-specifications/pull/545 · draft/authtoken https://github.com/ircv3/ircv3-specifications/pull/602 · draft/persistence https://github.com/ircv3/ircv3-specifications/pull/503 · message editing https://github.com/ircv3/ircv3-specifications/pull/425
- Modern IRC: https://modern.ircdocs.horse/ · CTCP: https://modern.ircdocs.horse/ctcp
- Ergo repo: https://github.com/ergochat/ergo · Manual: https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md · `default.yaml`: https://github.com/ergochat/ergo/blob/stable/default.yaml · Changelog: https://github.com/ergochat/ergo/blob/stable/CHANGELOG.md
- Ergo issues: clustering https://github.com/ergochat/ergo/issues/1532 · HA without S2S https://github.com/ergochat/ergo/issues/343
- irc-go library: https://github.com/ergochat/irc-go · irctest: https://github.com/progval/irctest
- RFC 2810 (architecture): https://www.rfc-editor.org/rfc/rfc2810 · RFC 2811 (channel management): https://www.rfc-editor.org/rfc/rfc2811 · RFC 1459: https://www.rfc-editor.org/rfc/rfc1459
- TS6 protocol (charybdis): https://github.com/charybdis-ircd/charybdis/blob/release/4/doc/technical/ts6-protocol.txt
- SSHSIG format: https://github.com/openssh/openssh-portable/blob/master/PROTOCOL.sshsig

## Findings

### 1. Message tags and whether signatures fit

- **Syntax.** `@key=value;key2=value2 :prefix COMMAND params`. A key is `[+][vendor/]name`, where name is letters, digits and hyphens. Values are UTF-8 and may not contain NUL, CR, LF, `;` or space. An empty value means the same as no value. Each key may appear only once (last wins). ([message-tags § Format](https://ircv3.net/specs/extensions/message-tags))
- **Escaping.** `;`→`\:`, space→`\s`, `\`→`\\`, CR→`\r`, LF→`\n`. Invalid escapes drop the backslash. ([message-tags § Escaping](https://ircv3.net/specs/extensions/message-tags))
- **Client-only tags (`+`).** The server MUST relay them unchanged on PRIVMSG, NOTICE and TAGMSG and treat them as untrusted. Tags not in the IRCv3 registry MUST use a vendor prefix (for example `+mesg.sh/sig`). Tags without `+` MUST be stripped by the server before relaying, unless a spec defines how the server processes them. `TAGMSG` carries tags with no body. `CLIENTTAGDENY` (ISUPPORT) lists blocked client tags. ([message-tags § Client-only tags, § Security](https://ircv3.net/specs/extensions/message-tags))
- **Size limits.** The whole tag section may be up to 8191 bytes. Client-sent tag data is capped at 4094 bytes, and server-added tag data has its own separate 4094-byte cap. Over-long lines get `417 ERR_INPUTTOOLONG` and are never truncated. The non-tag part of the line stays at **512 bytes**, including CRLF. Server tags must come before client tags. ([message-tags § Size limit](https://ircv3.net/specs/extensions/message-tags), [Modern IRC](https://modern.ircdocs.horse/)) Ergo's `irc-go` hard-codes `MaxlenTags = 8191` and `MaxlenClientTagData = 4094` ([irc-go ircmsg](https://github.com/ergochat/irc-go)).
- **Do signatures fit?** Yes. An SSHSIG blob contains `"SSHSIG"`, a version, the public key, the namespace, a reserved field, the hash algorithm and the signature ([PROTOCOL.sshsig](https://github.com/openssh/openssh-portable/blob/master/PROTOCOL.sshsig)).
  - For Ed25519 that is about 170 bytes plus the namespace, so about 240 base64 characters, which matches the spec's 4-line example.
  - An Ed25519 node signature is 88 base64 characters.
  - Add `msgid`, `time` and `account`, and the total is about 450 bytes, well under 4094.
  - Standard base64 has no characters that need escaping. Strip the armour header, footer and newlines.
  - RSA-4096 SSH keys produce an SSHSIG of roughly 1.5 KB of base64. That still fits, but GitHub users with RSA keys will use a third of the client budget.
  - SSHSIG already embeds the public key, so a separate `key` field duplicates it.
- **The real constraint is the body, not the tags.** A mesg message longer than about 400 bytes of text needs a `draft/multiline` batch (see §3). The signature covers the whole body, so it has to go on the batch, not on each line.
- **Signed messages in IRCv3.** There is none. No spec in the repo mentions signatures or integrity. A search of the repo's issues and PRs found nothing, apart from an old closed "message metadata ... encryption type" issue (#113) and "Public key pinning" (#243, about TLS). ([ircv3-specifications](https://github.com/ircv3/ircv3-specifications)) mesg would be first, so its tags must be vendor-prefixed (`mesg.sh/…`).

### 2. The basic ratified extensions

All of these are released: they carry no work-in-progress label on [ircv3.net/irc](https://ircv3.net/irc/).

| Extension | What it gives |
|---|---|
| `server-time` | Tag `time=YYYY-MM-DDThh:mm:ss.sssZ` (UTC, millisecond precision). The client treats it as the time the message happened. Servers that send it on everything SHOULD also offer `echo-message`. ([spec](https://ircv3.net/specs/extensions/server-time)) |
| `msgid` | Server-chosen ID that is unique across the whole network for all time. It must not start with `:` or contain spaces, CR or LF. It is opaque and case-sensitive, it is reused when history is replayed, and clients must not use it for ordering. The spec suggests a UUID, or a server-ID-prefixed counter. ([spec](https://ircv3.net/specs/extensions/message-ids)) |
| `account-tag` | Tag `account=<services account>` on every command a logged-in user sends. It is omitted if the user is not logged in. ([spec](https://ircv3.net/specs/extensions/account-tag)) |
| `account-notify` | An `ACCOUNT <name>` or `ACCOUNT *` message when a user in a shared channel logs in or out. `*` can never be an account name. ([spec](https://ircv3.net/specs/extensions/account-notify)) |
| `echo-message` | The server sends the sender's own PRIVMSG, NOTICE or TAGMSG back in its final, possibly modified, form. This is how a client learns its own `msgid`, and how a bouncer fans the message out to the user's other clients. ([spec](https://ircv3.net/specs/extensions/echo-message)) |
| `labeled-response` | The client attaches `label=<≤64 bytes>`. The server echoes the label on exactly one logical response: a `labeled-response` batch for a multi-line reply, or `ACK` when there is nothing else to send. This lets a client match a pending message to its echo, and lets a bouncer route the reply to the right client. ([spec](https://ircv3.net/specs/extensions/labeled-response)) |
| `batch` | `BATCH +ref type params…` … `BATCH -ref`. Messages inside carry the `batch=ref` tag. Batches can nest. It is used by chathistory, multiline, labeled-response and netsplit/netjoin. ([spec](https://ircv3.net/specs/extensions/batch)) |
| `standard-replies` | `FAIL/WARN/NOTE <command> <CODE> [context…] :description`, with codes taken from the registry, in place of new numerics. ([spec](https://ircv3.net/specs/extensions/standard-replies)) |

### 3. History, sync and rich-message features (mostly drafts)

- **`chathistory` (work in progress; capability `draft/chathistory`).** The `chathistory` *batch type* is ratified. ([spec](https://ircv3.net/specs/extensions/chathistory))
  - The command takes the forms `CHATHISTORY LATEST|BEFORE|AFTER|AROUND <target> <ref> <limit>`, `BETWEEN <target> <ref> <ref> <limit>` and `TARGETS <ts> <ts> <limit>`. LATEST also accepts `*`.
  - A reference is `timestamp=…` or `msgid=…`. ISUPPORT `MSGREFTYPES` advertises which kinds the server supports, and `CHATHISTORY=<max>` gives the maximum page size.
  - Bounds are exclusive. Responses come in a `chathistory` batch, and `draft/chathistory-end` marks the last page. With `draft/event-playback` negotiated, the server also replays JOIN, PART, TOPIC and so on.
  - Servers SHOULD give a deterministic order that is consistent across a connection, even when timestamps are equal. The spec says outright that linked IRC networks have no global order. mesg's per-channel `seq` gives a true total order, which is better than the spec asks for.
  - Mapping to HEAD: on reconnect, the client asks for `LATEST <chan> msgid=<HEAD>` (or `AFTER`). Infinite scroll is `BEFORE <oldest msgid>`.
  - `TARGETS` has a known open problem with long lists ([issue #604](https://github.com/ircv3/ircv3-specifications/issues/604)). Ratification is tracked in [#437](https://github.com/ircv3/ircv3-specifications/issues/437).
- **`read-marker` (work in progress; capability `draft/read-marker`).**
  - `MARKREAD <target> [timestamp=…]`. The marker only ever moves forward: if a client sends an older value, the server replies with the stored one.
  - The server sends the marker after JOIN (before `RPL_ENDOFNAMES`) and to all of the user's clients whenever it changes. It is private to the user.
  - **It is keyed by timestamp only, not by msgid.** ([spec](https://ircv3.net/specs/extensions/read-marker))
  - mesg's HEAD maps directly onto it, provided every message in a channel has a unique, strictly increasing `time`.
- **`multiline` (work in progress; `draft/multiline`).**
  - A batch of PRIVMSG lines. `draft/multiline-concat` joins a line to the previous one without a newline. The capability advertises `max-bytes` and `max-lines`.
  - Clients that do not support it receive the separate lines, with batch-level tags such as `msgid` and `account` on the first line. ([spec](https://ircv3.net/specs/extensions/multiline))
  - Ergo's defaults are `max-bytes: 4096` and `max-lines: 100` ([default.yaml](https://github.com/ergochat/ergo/blob/stable/default.yaml)).
- **`+reply` (ratified)** is `+reply=<msgid>` and is supposed to be used together with echo-message ([spec](https://ircv3.net/specs/client-tags/reply)). **`+draft/react` and `+draft/unreact` (draft)** carry any value, MUST be used together with `+reply`, and may be sent on an empty TAGMSG ([spec](https://ircv3.net/specs/client-tags/react)). **`+typing` (ratified)** takes `active`, `paused` or `done` on a TAGMSG, sent at most once every 3 seconds, and expires after 6 or 30 seconds ([spec](https://ircv3.net/specs/client-tags/typing)). Editing is still an open PR ([#425](https://github.com/ircv3/ircv3-specifications/pull/425)).
- **`message-redaction` (work in progress; `draft/message-redaction`).** `REDACT <target> <msgid> [reason]`. The spec says it is cosmetic and gives no security guarantee. Chathistory either drops the redacted message or sends a `REDACT` after it, optionally with the content replaced by a placeholder. ([spec](https://ircv3.net/specs/extensions/message-redaction))
- **`channel-rename` (work in progress; `draft/channel-rename`).** `RENAME <old> <new> [reason]` keeps all channel state, and `FAIL JOIN CHANNEL_RENAMED` redirects anyone joining the old name. ([spec](https://ircv3.net/specs/extensions/channel-rename))
- **SASL (ratified 3.1/3.2).** `AUTHENTICATE <mech>`, then base64 in 400-byte chunks. `sasl=PLAIN,EXTERNAL,…` in `CAP LS` lists the mechanisms. 3.2 adds reauthentication and `cap-notify`. ([3.1](https://ircv3.net/specs/extensions/sasl-3.1), [3.2](https://ircv3.net/specs/extensions/sasl-3.2))
  - There is no ratified token mechanism.
  - The `IRCV3BEARER` mechanism is an open PR ([#545](https://github.com/ircv3/ircv3-specifications/pull/545)), and `draft/authtoken` is too ([#602](https://github.com/ircv3/ircv3-specifications/pull/602)).
  - Ergo implements PLAIN, EXTERNAL, SCRAM-SHA-256, OAUTHBEARER and IRCV3BEARER ([irc/accounts.go](https://github.com/ergochat/ergo/blob/stable/irc/accounts.go)). It accepts OAuth2 tokens via introspection and JWTs signed with HMAC, RSA or EdDSA ([default.yaml `oauth2`, `jwt-auth`](https://github.com/ergochat/ergo/blob/stable/default.yaml)).
- **WebSocket (ratified).** Subprotocols `text.ircv3.net` and `binary.ircv3.net`. Servers MUST support both. Each frame is one IRC line with no CRLF, so the limit is 510 bytes for the non-tag part. ([spec](https://ircv3.net/specs/extensions/websocket))
- **`draft/persistence`** is an open PR ([#503](https://github.com/ircv3/ircv3-specifications/pull/503)) that standardises always-on or bouncer status (`PERSISTENCE` command). Ergo implements it ([CHANGELOG](https://github.com/ergochat/ergo/blob/stable/CHANGELOG.md)).

### 4. Ergo

- **What it is.** An ircd written in Go that is ircd, services (NickServ/ChanServ) and bouncer in one binary. It is the IRCv3 reference implementation, configured with a reloadable YAML file. **MIT licence.** ([MANUAL § Project Basics](https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md), [LICENSE](https://github.com/ergochat/ergo/blob/stable/LICENSE))
- **History.**
  - An in-memory ring buffer per target, capped by size and by time window ([irc/history/history.go](https://github.com/ergochat/ergo/blob/stable/irc/history/history.go)).
  - Optional persistent history in **SQLite, MySQL or PostgreSQL**. The manual's older "History" paragraph mentions only MySQL, but the "Persistent history" section lists all three. SQLite tops out at about 1K writes per second. ([MANUAL § Persistent history](https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md))
  - Replay options, from best supported down: chathistory; ZNC playback emulation; per-device "device ID" replay of exactly what that device missed (`alice@phone` in the SASL username); `autoreplay-missed`; `/HISTORY`; and a fixed number of lines on join.
- **msgids.** 128 random bits encoded as 26-character base32 (`utils.GenerateSecretToken`) ([irc/utils/crypto.go](https://github.com/ergochat/ergo/blob/stable/irc/utils/crypto.go)).
- **Accounts and nicks.**
  - The default is "nick equals account": only the account owner can use the nick, a logged-in user must use it, and an unregistered nick is never released.
  - There are also lenient and no-reservation modes and a SASL-only mode.
  - External authentication can go through an `auth-script`, OAuth2 or JWT. ([MANUAL § Account/Nick Modes, § External authentication](https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md))
- **Bouncer.**
  - `accounts.multiclient` lets several connections share one nick.
  - `always-on` (opt-in, opt-out or mandatory) keeps the user present in channels with no connection at all.
  - `draft/read-marker` syncs read state across clients.
  - Always-on clients' channel modes are persisted. ([MANUAL § Multiclient](https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md), [CHANGELOG](https://github.com/ergochat/ergo/blob/stable/CHANGELOG.md))
- **Linking.** **Not supported, on purpose.** Ergo aims to "scale up" rather than "scale out": about 10k clients and 2k per channel on one instance. High availability comes from Kubernetes with a shared volume. Clustering is "planned but not scheduled" ([#1532](https://github.com/ergochat/ergo/issues/1532), still open). Services are built in "since we don't support federation". ([MANUAL § Scalability, § Working with other software](https://github.com/ergochat/ergo/blob/stable/docs/MANUAL.md))
- **What is reusable.**
  - **Library code:** `github.com/ergochat/irc-go` (ISC licence), which has the `ircmsg` parser and serialiser with tag escaping and the length limits built in, plus `ircreader` and `ircfmt`. This is the right base for the mesg gateway.
  - **Test suite:** [irctest](https://github.com/progval/irctest) (MIT) is a conformance suite for RFC, Modern IRC and IRCv3 behaviour that Ergo runs in CI ([DEVELOPING.md](https://github.com/ergochat/ergo/blob/stable/DEVELOPING.md)). The gateway can be tested against it.
  - **Ideas only:** the Ergo server itself (`irc` package). It is one large stateful package, not a library. Borrow its device-ID replay, always-on semantics and capability set.

### 5. Classic server linking and "one home node per channel"

- RFC 2810 describes IRC as a **spanning tree** in which every server must know every client and channel. It names scaling, "each link … an obvious and quite serious point of failure", and congestion-driven reconnect storms as unsolved problems. ([RFC 2810 §6](https://www.rfc-editor.org/rfc/rfc2810))
- **Netsplits** produce duplicate channels and op takeovers. RFC 2811 adds "channel delay" and `!` "safe channels" with server-generated IDs to work around name collisions, and admits that channel delay "has severe limitations" and that safe channel names are "not user friendly". ([RFC 2811 §3.2, §5.2, §6.1](https://www.rfc-editor.org/rfc/rfc2811))
- **TS** (timestamp) protocols settle conflicts by creation time: when a split rejoins, the older channel TS wins and the newer side's modes and ops are wiped ([TS6 § Channel TS rules](https://github.com/charybdis-ircd/charybdis/blob/release/4/doc/technical/ts6-protocol.txt)). Server-to-server protocols have since diverged (TS6, P10, InspIRCd) and are treated as an implementation detail. ([Modern IRC § Server-to-Server](https://modern.ircdocs.horse/))
- **Verdict: this confirms the choice.** A single authority per channel removes TS conflict resolution, split-time takeovers and name collisions. `#go@mesg.sh` is in effect a user-friendly "safe channel": the home node is the namespace. The cost is the one RFC 2810 names: the home node is a single point of failure for that channel. Ergo accepts the same cost and mitigates it operationally. mesg's signed messages help here, because any relay or mirror can hold a read-only, verifiable copy while the home node is down.
- `@` is legal inside a channel name. Only space, BELL (0x07) and comma are forbidden. ([Modern IRC § Channels](https://modern.ircdocs.horse/))

## Unknowns

- Whether popular clients (weechat, irssi, HexChat) display or mangle `#chan@host` names correctly. `@` is legal, but it is also a STATUSMSG prefix character at the start of a target. This needs a test.
- How mesg will handle messages from IRC-gateway users, who have no device key and so cannot produce an SSHSIG. The options are: unsigned and marked as such; signed by a gateway-held key per user (a weaker claim); or mesg-aware clients that send `+mesg.sh/sig` themselves.
- Whether IRCv3 would accept a signing spec. No prior discussion was found; the next step would be to ask in `#ircv3`.
- The status of chathistory, read-marker and react. They have been drafts for years and their syntax could still change before ratification. Ergo and the gamja/goguma/Kiwi clients are the de facto interop targets.
- Which GitHub key types mesg will see in practice. This matters only for the RSA tag-size cost.
- The exact canonical bytes to sign. IRC escaping, nick rewriting and multiline splitting all change the wire form, so the signature must cover mesg's canonical envelope, never an IRC line.

## What this means for mesg

| Feature | IRCv3 / Ergo approach | Adopt / Adapt / Skip | Why |
|---|---|---|---|
| msgid | Server-assigned, unique across the network, opaque, no spaces or leading `:` | **Adopt** | The home node assigns it. Use `<node>:<seq>`-style or a hash of the node-signed envelope; both are unique across federation for free. Clients may never sort by it, so keep `seq` for ordering. |
| server-time | `time` tag, UTC ms ISO 8601 | **Adopt** (format) / **Adapt** | The node sets `time` and forces it to be strictly increasing per channel (bump by 1 ms on a tie), so that timestamp-only `read-marker` and `chathistory` cursors are exact. The author's own clock stays inside the signed payload. |
| account-tag / account-notify | `account=<name>` on everything a user sends | **Adopt** | `account` = GitHub login (what IRC clients display), plus `mesg.sh/uid=<numeric id>` because logins can be renamed. |
| Message tags for signatures | Vendor tags; 4094-byte budgets for client and server tags | **Adapt** | Author SSHSIG goes in `+mesg.sh/sig` (client tag, so mesg-aware IRC clients can send it), and the node signature and `seq` go in server tags `mesg.sh/nsig` and `mesg.sh/seq`. About 450 bytes for Ed25519. Strip the SSHSIG armour. No spec exists, so mesg defines its own. |
| chathistory | LATEST/BEFORE/AFTER/AROUND/BETWEEN/TARGETS by msgid or timestamp, in batches | **Adopt** (gateway) / **Adapt** (native API) | The native API can page by `seq`. The gateway exposes the `draft/` command as-is, with `MSGREFTYPES=msgid,timestamp`. |
| read-marker | `MARKREAD target timestamp=…`, forward-only, synced to all of a user's clients | **Adopt** semantics | HEAD *is* the read marker. Store it as `seq` internally and emit the `time` of that `seq` at the gateway. Adopt the forward-only rule. |
| reply / react tags | `+reply=<msgid>` (ratified); `+draft/react`, `+draft/unreact` (draft) | **Adopt** | `parent` becomes `reply` and holds a msgid. Model reactions as a `react` kind carrying `reply`, sent as TAGMSG at the gateway. |
| Redaction | `REDACT target msgid [reason]`; history drops the message or adds a REDACT after it | **Adopt** | Add `kind: redact` with `reply=<msgid>`. Signed redactions are stronger than IRC's cosmetic ones, but say clearly that copies already relayed may remain. |
| echo-message | Server echoes the final form of your own message | **Adopt** | This is where the client gets back `msgid`, `seq` and the node signature. The built-in bouncer fans it out to the user's other sessions. |
| labeled-response | Client `label` (≤64 bytes) echoed on the response or `ACK` | **Adapt** | Use the author `nonce` as the label at the gateway, and as the correlation ID in the native API to match pending messages to their echo. |
| batch | `BATCH +ref type … -ref` | **Adopt** (gateway) | Required for chathistory, multiline and labeled-response. The native JSON API uses arrays instead. |
| multiline | `draft/multiline` batch, `max-bytes` and `max-lines` | **Adopt** (gateway) | mesg bodies will be longer than 512 bytes. The signature covers the whole body, so it goes on the batch or first line. Cap the body near Ergo's 4096 bytes. |
| Standard replies | `FAIL/WARN/NOTE cmd CODE … :text` | **Adopt** | Use the same CODE vocabulary in the native API errors, so the gateway is a direct mapping. |
| SASL | PLAIN/EXTERNAL ratified; bearer-token mechanisms are drafts (Ergo: OAUTHBEARER, IRCV3BEARER) | **Adapt** | The gateway uses SASL PLAIN with a mesg-issued app token (works in every client), plus OAUTHBEARER or IRCV3BEARER later. GitHub OAuth stays on the web side. |
| WebSocket transport | `text.ircv3.net` / `binary.ircv3.net` subprotocols | **Adopt** (optional endpoint) | It costs little once the gateway exists, and gamja or Kiwi could then connect directly. The native web client can still use JSON frames. |
| Always-on bouncer | Ergo `always-on`, device-ID replay, `draft/persistence` | **Adopt** semantics | Always-on is the default for mesg. Use per-device HEAD (as Ergo's device ID) plus a per-user read marker. Consider exposing `draft/persistence` at the gateway. |
| Server linking | Spanning tree, TS conflict resolution, netsplits; Ergo refuses linking | **Skip** | One home node per channel is confirmed. Federation relays signed messages and does not share channel state. |
| typing / channel-rename | `+typing`; `draft/channel-rename` | Adopt later | Cheap to add. `RENAME` matters because the home node is part of the name. |
| `/me`, `/topic` | CTCP `\x01ACTION …\x01` inside PRIVMSG; the `TOPIC` command | **Adapt** | Keep `kind`. The gateway translates `me` to CTCP ACTION and `topic` to TOPIC. `pin` has no IRC equivalent, so send it as a TAGMSG with a vendor tag. |

**Recommended draft JSON changes:**

```
{v, msgid, channel, account, uid, time, client_time, nonce, reply, kind, body, sig, seq, nsig}
```

- `author:"github:<id>"` becomes `account` (login) plus `uid` (numeric ID). The `github:` namespace can stay inside `uid` if other identity providers are expected.
- `ts` becomes `client_time` (signed by the author), and `time` is new (set and signed by the node, server-time format, strictly increasing per channel).
- `parent` becomes `reply`, holding a msgid.
- `msgid` is new, assigned by the node.
- `node_sig` becomes `nsig`, matching the tag `mesg.sh/nsig`.
- Drop `key`: SSHSIG already contains the public key. Keep a fingerprint only if lookup needs it.
- Add `redact` and `react` to `kind`.
- Use ISO 8601 ms UTC for every timestamp so the gateway passes them through unchanged.
