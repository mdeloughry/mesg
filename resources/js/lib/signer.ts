// mesg's browser signer: the canonical bytes of a message (matching the Go
// `protocol` package and protocol/testdata/canonical-v1.json) and an
// OpenSSH SSHSIG over them, made with a non-extractable WebCrypto key.

export const NAMESPACE = 'mesg-v1';
const INTENT = 'mesg.msg';

export type Kind = 'msg' | 'me' | 'topic' | 'pin' | 'redact' | 'react';

export interface Signed {
    v: number;
    channel: string;
    uid: number;
    client_time: number; // Unix milliseconds
    nonce: string; // 16 bytes, base64url without padding
    kind: Kind;
    reply: string;
    body: string;
}

const te = new TextEncoder();

function cat(...parts: Uint8Array[]): Uint8Array<ArrayBuffer> {
    const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let i = 0;
    for (const p of parts) {
        out.set(p, i);
        i += p.length;
    }
    return out;
}

function u32(n: number): Uint8Array {
    const out = new Uint8Array(4);
    new DataView(out.buffer).setUint32(0, n);
    return out;
}

function u64(n: number): Uint8Array {
    if (!Number.isSafeInteger(n) || n < 0) throw new RangeError(`not a safe unsigned integer: ${n}`);
    const out = new Uint8Array(8);
    new DataView(out.buffer).setBigUint64(0, BigInt(n));
    return out;
}

function str(value: Uint8Array | string): Uint8Array {
    const bytes = typeof value === 'string' ? te.encode(value) : value;
    return cat(u32(bytes.length), bytes);
}

function mpint(b: Uint8Array): Uint8Array {
    let i = 0;
    while (i < b.length - 1 && b[i] === 0) i++;
    const trimmed = b.slice(i);
    return str(trimmed[0] & 0x80 ? cat(new Uint8Array([0]), trimmed) : trimmed);
}

export function base64(b: Uint8Array): string {
    let s = '';
    for (const byte of b) s += String.fromCharCode(byte);
    return btoa(s);
}

export function fromBase64Url(s: string): Uint8Array {
    const std = s.replace(/-/g, '+').replace(/_/g, '/');
    const bin = atob(std + '='.repeat((4 - (std.length % 4)) % 4));
    return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

export function toBase64Url(b: Uint8Array): string {
    return base64(b).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function newNonce(): string {
    return toBase64Url(crypto.getRandomValues(new Uint8Array(16)));
}

// canonical returns the bytes an author signs. Keep in step with
// protocol.Signed.Canonical in Go.
export function canonical(m: Signed): Uint8Array<ArrayBuffer> {
    return cat(
        str(INTENT),
        u32(m.v),
        str(m.channel),
        u64(m.uid),
        u64(m.client_time),
        str(fromBase64Url(m.nonce)),
        str(m.kind),
        str(m.reply),
        str(m.body),
    );
}

export type Algorithm = 'Ed25519' | 'P-256';

function isEd25519(key: CryptoKey): boolean {
    return key.algorithm.name === 'Ed25519';
}

async function publicKeyBlob(pub: CryptoKey): Promise<Uint8Array> {
    const raw = new Uint8Array(await crypto.subtle.exportKey('raw', pub));
    return isEd25519(pub)
        ? cat(str('ssh-ed25519'), str(raw))
        : cat(str('ecdsa-sha2-nistp256'), str('nistp256'), str(raw));
}

// publicKeyLine returns the key in authorized_keys form, e.g. "ssh-ed25519 AAAA…".
export async function publicKeyLine(pub: CryptoKey): Promise<string> {
    return `${isEd25519(pub) ? 'ssh-ed25519' : 'ecdsa-sha2-nistp256'} ${base64(await publicKeyBlob(pub))}`;
}

// sign returns an SSHSIG (sha512, namespace mesg-v1) over the message's
// canonical bytes, as the standard base64 of the blob.
export async function sign(keys: CryptoKeyPair, m: Signed): Promise<string> {
    const ed = isEd25519(keys.privateKey);
    const hash = new Uint8Array(await crypto.subtle.digest('SHA-512', canonical(m)));
    const toSign = cat(te.encode('SSHSIG'), str(NAMESPACE), str(''), str('sha512'), str(hash));
    const raw = new Uint8Array(
        await crypto.subtle.sign(ed ? 'Ed25519' : { name: 'ECDSA', hash: 'SHA-256' }, keys.privateKey, toSign),
    );
    const sig = ed
        ? cat(str('ssh-ed25519'), str(raw))
        : cat(str('ecdsa-sha2-nistp256'), str(cat(mpint(raw.slice(0, 32)), mpint(raw.slice(32)))));
    const blob = cat(
        te.encode('SSHSIG'),
        u32(1),
        str(await publicKeyBlob(keys.publicKey)),
        str(NAMESPACE),
        str(''),
        str('sha512'),
        str(sig),
    );
    return base64(blob);
}

export function generateKeys(algorithm: Algorithm): Promise<CryptoKeyPair> {
    const params = algorithm === 'Ed25519' ? { name: 'Ed25519' } : { name: 'ECDSA', namedCurve: 'P-256' };
    return crypto.subtle.generateKey(params, false, ['sign', 'verify']) as Promise<CryptoKeyPair>;
}

// Keys live in IndexedDB as CryptoKey objects (structured clone), so the
// private key never leaves the browser and script can't read its bytes.
const DB = 'mesg';
const STORE = 'keys';

function openDb(): Promise<IDBDatabase> {
    return new Promise((resolve, reject) => {
        const req = indexedDB.open(DB, 1);
        req.onupgradeneeded = () => req.result.createObjectStore(STORE);
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error);
    });
}

function request<T>(r: IDBRequest<T>): Promise<T> {
    return new Promise((resolve, reject) => {
        r.onsuccess = () => resolve(r.result);
        r.onerror = () => reject(r.error);
    });
}

export interface StoredKeys {
    keys: CryptoKeyPair;
    createdAt: number;
}

export async function loadKeys(name: string): Promise<StoredKeys | undefined> {
    const db = await openDb();
    try {
        return (await request(db.transaction(STORE).objectStore(STORE).get(name))) as StoredKeys | undefined;
    } finally {
        db.close();
    }
}

export async function saveKeys(name: string, stored: StoredKeys): Promise<void> {
    const db = await openDb();
    try {
        await request(db.transaction(STORE, 'readwrite').objectStore(STORE).put(stored, name));
    } finally {
        db.close();
    }
}

export async function deleteKeys(name: string): Promise<void> {
    const db = await openDb();
    try {
        await request(db.transaction(STORE, 'readwrite').objectStore(STORE).delete(name));
    } finally {
        db.close();
    }
}
