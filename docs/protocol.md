# mesg message format, version 1

This is what a mesg message is, the bytes its author and its home node sign, and how anyone can check a channel's history. The Go reference is the `protocol` package, and the browser signer is `resources/js/lib/signer.ts`. Where this page and the code disagree, the golden files in `protocol/testdata/` decide.

## A message

A message is a JSON object with these fields, in this order on the wire:

| Field | Type | Set by | Signed by | Meaning |
|---|---|---|---|---|
| `v` | integer | author | author, node | Format version. Always `1`. |
| `msgid` | string | node | node | Unique, opaque id. 1 to 128 bytes, no spaces, no leading `:`. Never sort by it. |
| `channel` | string | author | author, node | Channel name, e.g. `#test` or `#go@mesg.sh`. 1 to 200 bytes, no spaces or control characters. |
| `account` | string | node | node | The author's GitHub login when the node accepted the message. Not signed by the author, because logins can be renamed. |
| `uid` | integer | author | author, node | The author's numeric GitHub id. This is the identity. |
| `time` | integer | node | node | Unix milliseconds from the home node's clock. Strictly increasing within a channel. |
| `client_time` | integer | author | author, node | Unix milliseconds from the author's clock. |
| `nonce` | string | author | author, node | 16 random bytes, base64url without padding. Single use per author. |
| `reply` | string | author | author, node | The msgid this message answers or acts on, or `""`. |
| `kind` | string | author | author, node | `msg`, `me`, `topic`, `pin`, `redact` or `react`. |
| `body` | string | author | author, node | UTF-8 text, up to 4096 bytes. |
| `sig` | string | author | node | The author's signature (below). |
| `seq` | integer | node | node | Position in the channel, starting at 1, with no gaps. |
| `nsig` | string | node | | The home node's signature (below). |

Rules by kind:

- `msg` and `me` need a body.
- `topic` sets the channel topic to its body and can't have a `reply`.
- `pin` and `redact` need a `reply`.
- `react` needs a `reply` and a body (the reaction).

## Encoding

Both signatures cover bytes built with SSH's wire encoding (RFC 4251), never JSON or an IRC line:

- **string:** a big-endian `uint32` length, then the bytes
- **uint32 / uint64:** big-endian

### What the author signs

```
string  "mesg.msg"
uint32  v
string  channel
uint64  uid
uint64  client_time
string  nonce (the 16 raw bytes)
string  kind
string  reply
string  body
```

### What the home node signs

```
string  "mesg.node"
string  msgid
uint64  seq
uint64  time
string  account
string  the author's signed bytes, exactly as above
string  sig (the raw SSHSIG blob, base64-decoded)
```

The intent strings at the front stop a signature over one kind of payload passing as another. Because the node signs the author's bytes and signature, a good `nsig` means the home node accepted exactly that message, from a key it had approved for that `uid`, at that position.

## Signatures

Both `sig` and `nsig` are [OpenSSH SSHSIG](https://github.com/openssh/openssh-portable/blob/master/PROTOCOL.sshsig) signatures, sent as the standard base64 of the binary blob (the body of the PEM block `ssh-keygen -Y sign` writes, without the armour and line breaks). Each is at most 1024 characters.

| | Namespace | Hash | Key types |
|---|---|---|---|
| `sig` | `mesg-v1` | sha512 | `ssh-ed25519`, `ecdsa-sha2-nistp256` |
| `nsig` | `mesg-node-v1` | sha512 | `ssh-ed25519`, `ecdsa-sha2-nistp256` |

The signing key is inside the SSHSIG, so a message has no separate key field. That means any tool can check a signature, including `ssh-keygen`:

```sh
ssh-keygen -Y verify -f allowed_signers -I node -n mesg-node-v1 -s nsig.pem < node-bytes
```

## What the home node checks before accepting a message

In this order (`protocol.Guard.Accept`), on every surface: web, terminal, CI and, later, the IRC gateway.

1. The message is well formed (the rules above).
2. `client_time` is within 300 seconds of the node's clock.
3. `sig` is a valid signature over the author's bytes.
4. The signing key is approved for `uid` on this node and hasn't been revoked.
5. The nonce hasn't been used by this `uid` in the last 11 minutes. Spending it comes last, so a forged message can't use up a real nonce.

The node then assigns `msgid`, `account`, `time` (bumped by 1 ms if it would tie the previous message) and `seq`, and signs `nsig`.

## History

A channel's history is JSON Lines: one message per line, in `seq` order. Anyone holding it and the home node's public key can check it with `mesg-verify`:

```sh
go run ./cmd/mesg-verify -node node.pub history.jsonl   # or a URL, or - for stdin
```

It checks that:

- every line is a well-formed v1 message with no unknown fields
- every `sig` verifies
- every `nsig` verifies with the home node's key
- every message is in the same channel
- each `seq` is exactly one more than the one before
- each `time` is later than the one before
- no `msgid` appears twice

It exits 0 if all of that holds, 1 if anything is wrong (listing every problem), and 2 on bad usage. It can't tell whether an author key really belongs to a `uid`, because only the home node knows that. The `nsig` is the node's word that it checked, and the report lists each uid's key fingerprints so a person can compare them.

`protocol/testdata/history-v1.jsonl`, signed by the key in `protocol/testdata/node-v1.pub`, is a known-good example to test other implementations against.

## Live connection

A signed-in browser opens `GET /ws?channel=%23test&after=SEQ` (same origin only). Frames are JSON text, one object each, with its type in `t`.

The server sends:

| `t` | Fields | When |
|---|---|---|
| `welcome` | `channel`, `head` (last seq), `history` (messages after `after`, or the latest 100), `here`, `you`, `node_key` | First, once |
| `msg` | `m`: a message as stored, with `seq` and `nsig` | Every accepted message, including your own |
| `here` | `here`: `[{uid, account}]`, one per person | Someone arrives or leaves |
| `error` | `nonce`, `error` | Your message with that nonce was refused |

The client sends one kind of frame, `{"t": "post", "m": {...}}`, where `m` is the message's author fields plus `sig`.

Nothing is skipped between `welcome` and the live frames. If the socket closes (including with 1001 when the client falls too far behind or the node restarts), reconnect with backoff and `after` set to the last `seq` seen.

The node's key is also served at `GET /.well-known/mesg-node`, and a signed-in user can download a channel's full history from `GET /c/{name}/history` (JSON Lines).

## Not in v1 yet

- **Removing content.** A `redact` message is signed and permanent. Deleting the original's body (for erasure) would break its signature, so v1 history can't yet show a removed message as anything but a gap.
- **Linked nodes** (P2): certificates for author keys, and relaying.
