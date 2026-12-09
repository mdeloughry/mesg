# Browser signing with WebCrypto and SSHSIG

**Researched:** 2026-12-09 · **Question:** can a browser, a terminal (`ssh-keygen -Y sign`) and CI all produce OpenSSH SSHSIG signatures that one Go verifier checks?

## Summary

Yes. WebCrypto Ed25519 ships unflagged in every major engine: Chrome/Edge 137+, Firefox 129+ (desktop and Android) and Safari 17+ (macOS and iOS). A non-extractable Ed25519 `CryptoKey` can be stored in IndexedDB and still sign. SSHSIG is a small, fixed binary layout: the browser hashes the message, signs the `"SSHSIG"` preimage with `crypto.subtle.sign`, and wraps the result in the blob. I built a signer of about 40 lines that uses only `crypto.subtle`. Its Ed25519 and P-256 output, made with non-extractable keys, verified with OpenSSH 10.3 `ssh-keygen -Y verify` and with Go's `github.com/hiddeco/sshsig` v0.6.0. Both rejected a wrong namespace. `golang.org/x/crypto` still has no SSHSIG package: the proposal is accepted but not implemented. The main risks for mesg are storage loss (Safari deletes script-written storage after 7 days of use with no interaction) and XSS (a non-extractable key does not stop injected script from calling `sign`).

## Sources (all accessed 2026-12-09)

- [S1] OpenSSH `PROTOCOL.sshsig` rev 1.5, 2026/10/10: https://github.com/openssh/openssh-portable/blob/master/PROTOCOL.sshsig
- [S2] W3C Web Cryptography editor's draft, 22 Oct 2026 (§13 CryptoKey, §25 Ed25519, ECDSA sign): https://w3c.github.io/webcrypto/
- [S3] MDN browser-compat-data, `api/SubtleCrypto.json`: https://github.com/mdn/browser-compat-data/blob/main/api/SubtleCrypto.json (and https://caniuse.com/mdn-api_subtlecrypto_sign_ed25519)
- [S4] Chrome 137 release notes, Ed25519 in Web Cryptography: https://developer.chrome.com/release-notes/137 · ChromeStatus: https://chromestatus.com/feature/4913922408710144
- [S5] Firefox 129 for developers (MDN): https://developer.mozilla.org/en-US/docs/Mozilla/Firefox/Releases/129 · https://bugzil.la/1804788
- [S6] WebKit features in Safari 17.0: https://webkit.org/blog/14445/webkit-features-in-safari-17-0/
- [S7] MDN structured clone algorithm (supported types): https://developer.mozilla.org/en-US/docs/Web/API/Web_Workers_API/Structured_clone_algorithm
- [S8] MDN storage quotas and eviction criteria: https://developer.mozilla.org/en-US/docs/Web/API/Storage_API/Storage_quotas_and_eviction_criteria
- [S9] WebKit, Full third-party cookie blocking and more (7-day cap): https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/
- [S10] WebKit, Updates to storage policy: https://webkit.org/blog/14403/updates-to-storage-policy/
- [S11] Firefox IndexedDB in private browsing: https://bugzilla.mozilla.org/show_bug.cgi?id=1639542 · Firefox 140 beta notes: https://www.firefox.com/firefox/140.0beta/releasenotes/
- [S12] `golang.org/x/crypto/ssh` v0.60.0 (2026-12-04): https://pkg.go.dev/golang.org/x/crypto/ssh · source tree: https://github.com/golang/crypto/tree/master/ssh
- [S13] Go issue #68197, "x/crypto/ssh: add SSHSIG support": https://github.com/golang/go/issues/68197
- [S14] `github.com/hiddeco/sshsig` v0.6.0 (2026-12-05, Apache-2.0): https://pkg.go.dev/github.com/hiddeco/sshsig
- [S15] RFC 5656 (ECDSA in SSH), §3.1 and §3.1.2: https://www.rfc-editor.org/rfc/rfc5656 · RFC 8709 (Ed25519 in SSH): https://www.rfc-editor.org/rfc/rfc8709
- [S16] `@peculiar/ssh` 3.0.0 (npm, 2026-10-16, MIT): https://www.npmjs.com/package/@peculiar/ssh · `sshsig` 0.3.1 (npm, verify only): https://www.npmjs.com/package/sshsig
- [S17] `ssh-keygen(1)` from OpenSSH 10.3p1 (local man page, `-Y sign -O hashalg`): https://man.openbsd.org/ssh-keygen
- [S18] /dev/null source: `app/Services/SshSignatures.php` and `apps/mobile/ios/App/App/DeviceKey.swift` on branch `production`: https://github.com/dev-null-sh/dev-null.sh
- [S19] GitHub REST API, user SSH keys: https://docs.github.com/en/rest/users/keys · deploy keys: https://docs.github.com/en/rest/deploy-keys/deploy-keys
- [S20] Local experiment (Node 26.8.1 WebCrypto, OpenSSH 10.3p1, Go 1.27.2, x/crypto v0.60.0, hiddeco/sshsig v0.6.0), described under Q3 and Q4.

## Findings

### 1. WebCrypto Ed25519 support

- **The spec.** Ed25519 is §25 and X25519 is §26 of the W3C WebCrypto editor's draft [S2], which is the Secure Curves work merged into the main spec. Ed25519 public keys can be imported and exported as `raw`, `spki` or `jwk`. Private keys use `pkcs8` or `jwk` [S2 §25.3.4–25.3.5].
- **Chrome and Edge 137+ (desktop and Android).** Shipped by default in Chrome 137, which went stable in May 2025 [S4]. Edge and Chrome Android mirror Chrome [S3]. Earlier versions had it only behind a flag [S4 ChromeStatus].
- **Firefox 129+ (desktop and Android).** Shipped in Firefox 129, released 6 August 2024. It covers `sign`, `verify`, `generateKey`, `importKey` and `exportKey` [S5]. Firefox Android mirrors desktop [S3].
- **Safari 17+ (macOS and iOS).** Release note: "Support for Ed25519 cryptography" [S6]. iOS mirrors macOS [S3].
  - **Quirk:** Safari makes *randomised* Ed25519 signatures (draft-irtf-cfrg-det-sigs-with-noise), not the deterministic signatures of RFC 8032 [S3, `sign.ed25519` note]. Verifiers are unaffected. Tests should not compare signature bytes across browsers.
- **Flags.** None are needed in any current stable release [S3].
- **Key export.** `generateKey` returns a public key that is always extractable, even when you pass `extractable: false`. My experiment confirmed this in Node [S20]. So `exportKey('raw', publicKey)` returns the 32-byte key that the SSH wire format needs.
- **X25519.** Available in Chrome 133+, Firefox 130+ and Safari 17+ [S3]. It is only relevant if mesg later adds end-to-end encryption. It plays no part in signing.

### 2. Persisting a non-extractable CryptoKey

- **IndexedDB storage works.** `CryptoKey` is a structured-cloneable type [S7]. When it is serialised, its type, `[[extractable]]` flag, algorithm, usages and key handle are preserved [S2 §13.5]. A non-extractable private key therefore goes into IndexedDB and comes back still usable for `sign` but not exportable.
- **Default storage is "best-effort".** Data is kept until quota pressure or the user clears it [S8].
- **`navigator.storage.persist()`** behaves differently per browser:
  - Firefox shows a permission prompt.
  - Chrome, Edge and Safari decide without prompting, based on how the user has interacted with the site [S8].
  - WebKit says it grants the request based on heuristics "like whether the website is opened as a Home Screen Web App". Even persistent origins only "might be excluded from eviction" [S10].
- **Safari's 7-day cap.** When cross-site tracking prevention is on (the default), Safari deletes all script-written storage, IndexedDB included, for any origin the user has not interacted with in the last 7 days of Safari use [S8, S9].
  - Home Screen web apps keep their own day counter, and WebKit says they should not lose first-party data [S9].
  - I found no WebKit statement that `persist()` exempts a site from the 7-day rule.
  - Consequence: a Safari user who doesn't open mesg for a week of browsing loses the key and must approve a new one.
- **Private browsing.** Data is "usually deleted when the private browsing mode ends" [S8].
  - Firefox shipped IndexedDB in private browsing on top of encrypted storage, tracked in bug 1639542. The release that turned it on by default is unclear from primary sources [S11].
  - Expect a throwaway key for each private session. Treat it as a short-lived device that needs approval each time, or refuse it.

### 3. The SSHSIG format

The blob [S1 §2]:

```
byte[6]  "SSHSIG"
uint32   0x01
string   publickey        // SSH wire format (RFC 4253 / 5656 / 8709)
string   namespace        // MUST NOT be empty
string   reserved         // ""
string   hash_algorithm   // "sha256" | "sha512"
string   signature        // SSH signature: string algo, string sig-bytes
```

The data that is signed [S1 §3]:

```
byte[6] "SSHSIG" ‖ string namespace ‖ string reserved ‖ string hash_algorithm ‖ string H(message)
```

- **Armour.** `-----BEGIN SSH SIGNATURE-----`, then the base64 of the blob, wrapped at 76 characters, then `-----END SSH SIGNATURE-----` [S1 §1].
  - Although §2 says "encoded as a string", the blob is base64-encoded directly with no length prefix. The spec's own example begins `U1NIU0lH`, which is the base64 of `SSHSIG`.
- **Which hash to use.** `ssh-keygen` defaults to `sha512` and can be told to use `sha256` with `-O hashalg=sha256` [S17]. The Go team plans to sign with sha512 and accept both on verification [S13]. Use `sha512` everywhere.
- **Key encodings:**
  - Ed25519: `string "ssh-ed25519", string key[32]`.
  - Ed25519 signature: `string "ssh-ed25519", string sig[64]` [S15 RFC 8709].
- **Feasible in the browser? Yes.** I built the blob with `crypto.subtle` only. Signatures from a non-extractable Ed25519 key and a non-extractable P-256 key both verified with `ssh-keygen -Y verify -n mesg-chat`, and both failed with a different namespace [S20].
- **Prior art.** /dev/null's iOS app already builds Ed25519 SSHSIG by hand in about 40 lines of Swift, using sha512 [S18].
- **JS libraries:**
  - **`@peculiar/ssh` 3.0.0** creates SSHSIG (`SSH.sign(..., {format: "ssh-signature", namespace})`) [S16]. Its `SshPrivateKey.getPublicKey()` gets the public key by `exportKey("jwk", …)` on the key object it holds. From reading the source, that will probably throw on a non-extractable private key. I did not run it. It also defaults the namespace to `"file"`.
  - **`sshsig` 0.3.1** (npm) only verifies, and was last released in 2024 [S16].
  - **Verdict:** write the roughly 40 lines yourself (sketch below). No dependency is needed.

### 4. Go verification

- **No SSHSIG in `golang.org/x/crypto/ssh` v0.60.0.** The package tree has `agent`, `knownhosts` and others, but no `sshsig` [S12].
  - Proposal #68197 was accepted on 15 August 2025. It sits on the Backlog milestone, and its CL (659715) has not landed [S13].
- **x/crypto/ssh still covers the building blocks** [S12]:
  - `ssh.ParsePublicKey` and `ssh.ParseAuthorizedKey`.
  - `PublicKey.Verify(data, *ssh.Signature)` for `ssh-ed25519` and `ecdsa-sha2-nistp256`.
  - `ssh.FingerprintSHA256`.
- **`github.com/hiddeco/sshsig` v0.6.0** (Apache-2.0, released 2026-12-05, actively maintained) [S14]:
  - API: `Unarmor`, `ParseSignature`, `Sign`, and `Verify(m io.Reader, sig, pub ssh.PublicKey, h HashAlgorithm, namespace string)`.
  - Rejects a namespace mismatch (`ErrNamespaceMismatch`) and NUL bytes.
  - **Caveat:** `Verify` *accepts an empty namespace*, which only matches signatures made with an empty namespace. Always pass mesg's constant.
  - In my test it verified both browser-made signatures (Ed25519 and P-256) and rejected the wrong namespace [S20].
- **Without the library**, verification is about 60 lines over x/crypto/ssh:
  1. Unarmour and parse the blob.
  2. Check the magic bytes, `version == 1`, the namespace, and that the hash is in {sha256, sha512}.
  3. Rebuild the signed data.
  4. Call `pub.Verify(signedData, sig)`.
- **Go standard library.** `crypto/ed25519` is in the standard library, but SSH-format parsing still needs x/crypto/ssh.

### 5. Fallback: ECDSA P-256

- **Support.** ECDSA P-256 has been in WebCrypto in every major browser for years [S16 compat table; S3]. Since Ed25519 is now universal too, P-256 is only needed for stale browsers, such as Safari before 17 on devices stuck on iOS 16.
- **SSH public key** [S15 RFC 5656 §3.1]: `string "ecdsa-sha2-nistp256", string "nistp256", string Q`. `Q` is the 65-byte uncompressed point, which is exactly what `exportKey('raw')` returns.
- **Signature.**
  - Hash with SHA-256, as nistp256 requires.
  - WebCrypto returns raw `r‖s`, 32 bytes each [S2 ECDSA sign].
  - SSH wants `string "ecdsa-sha2-nistp256", string (mpint r ‖ mpint s)` [S15 §3.1.2].
  - To convert each half: strip leading zeros, then add a `0x00` byte if the top bit is set.
- **Result.** I tested this and it verifies in both `ssh-keygen` and Go [S20]. SSHSIG has no special rules for ECDSA. Its only key-specific rule bans `ssh-rsa`/SHA-1 [S1].

### 6. Security notes

- **What `extractable: false` does and doesn't protect.**
  - It stops script from exporting the private key [S2 §13.4].
  - XSS on the mesg origin can still call `crypto.subtle.sign` with the stored key, and read it from IndexedDB to do so, for as long as the page is open.
  - So the browser key proves "this browser profile, on this origin". It does not prove "this human". The real defences are a strict CSP or Trusted Types and no third-party script.
- **Sharing a key moves it for good.** Once a `CryptoKey` is posted to another origin, the sender cannot take it back [S2 §6.2].
- **Replay.** Reuse /dev/null's model [S18]:
  - Sign a canonical payload that includes `ts` (unix seconds) and a 128-bit `nonce`.
  - Reject anything more than ±300 s from server time.
  - Spend the nonce in a cache for 2 × skew + 60 s (`Cache::add`).
  - Also include the room/channel and the intent in the payload, so a signature cannot be replayed into a different room.
  - Give each signer type its own namespace if their payloads differ.
- **Key registry.**
  - /dev/null looks up key owners through GitHub's public `GET /users/{u}/keys`, which lists only a user's *verified account* keys [S18, S19].
  - **CI deploy keys are attached to a repository, not to a user account,** so they won't show up there [S19].
  - mesg therefore needs its own registry: approved browser keys plus CI keys that a user registers on their home node, keyed by SSH SHA256 fingerprint.
- **Rotation and revocation.**
  - Store a fingerprint, device label, `approved_at`, `last_used_at` and `revoked_at` for each key.
  - Revoking a key deletes it from the registry. Signatures are short-lived (±300 s), so revocation takes effect almost at once.
  - Rotation means approving a new key. A browser that lost its IndexedDB simply goes through approval again.
  - Re-sync GitHub account keys periodically, as /dev/null does every few minutes, so keys removed from GitHub stop working [S18].

## Support matrix (stable releases, no flags)

| Browser | Ed25519 sign/generate | Since | P-256 ECDSA | Notes |
|---|---|---|---|---|
| Chrome desktop / Android | Yes | 137 (May 2025) | Yes | Behind a flag before 137 [S3, S4] |
| Edge | Yes | 137 | Yes | Mirrors Chrome [S3] |
| Firefox desktop / Android | Yes | 129 (Aug 2024) | Yes | [S3, S5] |
| Safari macOS | Yes | 17 (Sep 2023) | Yes | Randomised Ed25519 signatures [S3, S6] |
| Safari iOS (and all iOS browsers on WebKit) | Yes | iOS 17 | Yes | 7-day storage cap; Home Screen apps exempt [S9] |

## Browser sketch (tested, Ed25519 and P-256)

```ts
const te = new TextEncoder();
const u32 = (n: number) => new Uint8Array([n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255]);
const cat = (...a: Uint8Array[]) => { const o = new Uint8Array(a.reduce((s, x) => s + x.length, 0)); let i = 0; for (const x of a) { o.set(x, i); i += x.length; } return o; };
const str = (b: Uint8Array | string) => { const v = typeof b === 'string' ? te.encode(b) : b; return cat(u32(v.length), v); };
const mpint = (b: Uint8Array) => { let i = 0; while (i < b.length - 1 && b[i] === 0) i++; b = b.slice(i); return str(b[0] & 0x80 ? cat(new Uint8Array([0]), b) : b); };
const b64 = (b: Uint8Array) => btoa(String.fromCharCode(...b));

async function sshPublicKey(pub: CryptoKey) {
  const raw = new Uint8Array(await crypto.subtle.exportKey('raw', pub)); // public keys are always extractable
  return pub.algorithm.name === 'Ed25519'
    ? cat(str('ssh-ed25519'), str(raw))
    : cat(str('ecdsa-sha2-nistp256'), str('nistp256'), str(raw)); // raw = 0x04‖X‖Y
}

export async function sshsig(priv: CryptoKey, pub: CryptoKey, message: Uint8Array, namespace: string) {
  const ed = priv.algorithm.name === 'Ed25519';
  const h = new Uint8Array(await crypto.subtle.digest('SHA-512', message));
  const toSign = cat(te.encode('SSHSIG'), str(namespace), str(''), str('sha512'), str(h));
  const raw = new Uint8Array(await crypto.subtle.sign(ed ? 'Ed25519' : { name: 'ECDSA', hash: 'SHA-256' }, priv, toSign));
  const sig = ed
    ? cat(str('ssh-ed25519'), str(raw))
    : cat(str('ecdsa-sha2-nistp256'), str(cat(mpint(raw.slice(0, 32)), mpint(raw.slice(32)))));
  const blob = cat(te.encode('SSHSIG'), u32(1), str(await sshPublicKey(pub)), str(namespace), str(''), str('sha512'), str(sig));
  return `-----BEGIN SSH SIGNATURE-----\n${b64(blob).match(/.{1,76}/g)!.join('\n')}\n-----END SSH SIGNATURE-----\n`;
}

// Setup: const kp = await crypto.subtle.generateKey('Ed25519', false, ['sign', 'verify']);
// then store kp in IndexedDB as-is (structured clone).
```

In Go, verify with `sshsig.Unarmor` followed by `sshsig.Verify(bytes.NewReader(msg), sig, pub, sshsig.HashSHA512, "mesg-chat")`. If you want to accept sha256 as well, check `sig.HashAlgorithm` against an allow-list and pass that in.

## Real-browser results (2026-12-09)

The signer now lives in `resources/js/lib/signer.ts`. A local-only page (`/_spike/signer`, in `handlers/spike` and `resources/js/pages/spike/Signer.tsx`) runs this check. For each of Ed25519 and P-256, the page:

- makes a non-extractable key pair and stores it in IndexedDB
- checks that `exportKey('pkcs8')` is refused
- checks its canonical bytes against `protocol/testdata/canonical-v1.json`
- signs the four golden messages plus one live message, and has the server check each signature with `protocol.Guard` and with `ssh-keygen -Y verify` (OpenSSH 10.3p1)

Reloading the page shows whether the stored key survives and still signs.

| Browser | Ed25519 | P-256 | Key reused after reload | Export refused |
|---|---|---|---|---|
| Chrome 158, macOS | 5/5 guard, 5/5 ssh-keygen | 5/5, 5/5 | Yes | Yes |
| Safari 27.0.1, macOS | 5/5, 5/5 | 5/5, 5/5 | Yes | Yes |
| Firefox, macOS | not yet run | | | |
| Safari, iOS | not yet run: needs HTTPS, since a LAN IP over http isn't a secure context. Check when deployed (#10) | | | |

All golden vectors matched byte for byte in both browsers. Before the browsers, the same `signer.ts` was run in Node 26 against the server, with the same results.

## Unknowns / couldn't verify

- **Real browsers:** Chrome and Safari on macOS now pass (see above). Firefox and iOS Safari are still to run.
- **Safari 7-day cap vs `persist()`.** No WebKit primary source says whether a granted `persist()` exempts a site from the 7-day cap.
- **IndexedDB `CryptoKey` survival across browser updates and profile sync.** I know of no primary source on this. Keys should be treated as device-bound and never synced.
- **Firefox private browsing.** The release in which IndexedDB was turned on by default could not be pinned down [S11].
- **`@peculiar/ssh` with non-extractable keys.** The likely failure comes from reading its source, not from running it.
- **GitHub deploy-key listing.** Whether `GET /repos/{o}/{r}/keys` needs authentication is not stated on the page I read [S19]. It doesn't matter if mesg keeps its own registry.

## What this means for mesg

**Recommendation:**

- **Ed25519 is the only browser algorithm.**
  - It is unflagged in every engine mesg cares about (Chrome/Edge 137, Firefox 129, Safari 17).
  - It matches the default `ssh-keygen -t ed25519` keys and /dev/null's device keys.
  - Use `generateKey('Ed25519', false, ['sign','verify'])`, store the `CryptoKeyPair` in IndexedDB, and call `navigator.storage.persist()`.
- **Keep P-256 out of v1.** It works in practice (tested), and the verifier accepts `ecdsa-sha2-nistp256` anyway because terminal users may hold such keys. But the only browsers that need it are pre-2023 Safari, which isn't worth a second browser code path. Add it later behind feature detection (`generateKey` throws `NotSupportedError`) if telemetry shows demand.
- **One Go verifier, as planned.**
  - Use `github.com/hiddeco/sshsig` with x/crypto/ssh. Move to x/crypto once #68197 lands.
  - Fixed, non-empty namespace, for example `mesg-chat`.
  - sha512, or an allow-list of {sha512, sha256}.
  - Key types allowed: `ssh-ed25519` and `ecdsa-sha2-nistp256`.
  - ±300 s timestamp and a single-use nonce in the signed payload, copying /dev/null.
- **Hand-roll the browser signer** (about 40 lines, above) rather than adding a dependency.

**Nothing breaks the plan, but there are two design consequences:**

1. **Browser keys will be lost.** Safari's 7-day cap, private windows and cleared site data all delete them. "Approve this browser on your home node" must be a cheap, frequent flow, and keys must be revocable by fingerprint.
2. **mesg needs its own key registry.** CI deploy keys aren't on the user's GitHub account, so mesg can't rely only on `/users/{u}/keys` the way /dev/null does. CI keys must be registered explicitly, like browser keys.

Also treat XSS as equivalent to key theft for the life of the session. A strict CSP and no third-party script are part of the signing design.
