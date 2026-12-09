// TEMPORARY: browser signer check for #2. Delete with handlers/spike.
import { useEffect, useState } from 'react';

import {
    type Algorithm,
    type Signed,
    canonical,
    deleteKeys,
    generateKeys,
    loadKeys,
    newNonce,
    publicKeyLine,
    saveKeys,
    sign,
} from '@/lib/signer';

interface Vector {
    name: string;
    message: Signed;
    canonical_hex: string;
}

interface Row {
    name: string;
    canonical: string;
    guard: string;
    keygen: string;
}

interface Report {
    algorithm: Algorithm;
    stored: string;
    extractable: string;
    fingerprint: string;
    rows: Row[];
    error?: string;
}

const ALGORITHMS: Algorithm[] = ['Ed25519', 'P-256'];

function hex(b: Uint8Array): string {
    return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}

async function check(algorithm: Algorithm, vectors: Vector[]): Promise<Report> {
    const name = `spike-${algorithm}`;
    let stored = await loadKeys(name);
    let state = 'reused from IndexedDB';
    if (stored) {
        state += ` (made ${new Date(stored.createdAt).toLocaleString()})`;
    } else {
        stored = { keys: await generateKeys(algorithm), createdAt: Date.now() };
        await saveKeys(name, stored);
        state = 'new, saved to IndexedDB';
    }
    const { keys } = stored;

    let extractable = `refused (extractable=${String(keys.privateKey.extractable)})`;
    try {
        await crypto.subtle.exportKey('pkcs8', keys.privateKey);
        extractable = 'EXPORTED — key is extractable';
    } catch {
        // expected
    }

    const live: Signed = {
        v: 1,
        channel: '#test',
        uid: 583231,
        client_time: Date.now(),
        nonce: newNonce(),
        kind: 'msg',
        reply: '',
        body: `live from ${navigator.userAgent.slice(0, 60)}`,
    };
    const items = [
        ...vectors.map((v) => ({ name: v.name, live: false, message: v.message, expected: v.canonical_hex })),
        { name: 'live message (real clock)', live: true, message: live, expected: '' },
    ];

    const signed = await Promise.all(items.map(async (it) => ({ ...it, sig: await sign(keys, it.message) })));
    const res = await fetch('/_spike/signer', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ publicKey: await publicKeyLine(keys.publicKey), items: signed }),
    });
    if (!res.ok) throw new Error(`verify request: ${res.status} ${await res.text()}`);
    const body = (await res.json()) as { fingerprint: string; results: { guard: string; keygen: string }[] };

    return {
        algorithm,
        stored: state,
        extractable,
        fingerprint: body.fingerprint,
        rows: signed.map((it, i) => ({
            name: it.name,
            canonical: it.expected === '' ? 'n/a' : hex(canonical(it.message)) === it.expected ? 'ok' : 'MISMATCH',
            guard: body.results[i].guard,
            keygen: body.results[i].keygen,
        })),
    };
}

function summary(reports: Report[]): string {
    const lines = [navigator.userAgent];
    for (const r of reports) {
        if (r.error) {
            lines.push(`${r.algorithm}: ERROR ${r.error}`);
            continue;
        }
        const count = (f: (row: Row) => boolean) => `${r.rows.filter(f).length}/${r.rows.length}`;
        lines.push(
            `${r.algorithm}: key ${r.stored}; export ${r.extractable.split(' ')[0]}; ` +
                `canonical ${count((x) => x.canonical !== 'MISMATCH')}, guard ${count((x) => x.guard === 'ok')}, ` +
                `ssh-keygen ${count((x) => x.keygen === 'ok')}`,
        );
    }
    return lines.join('\n');
}

export default function Signer({ vectors }: { vectors: Vector[] }) {
    const [reports, setReports] = useState<Report[] | null>(null);
    const [secure] = useState(() => window.isSecureContext && 'subtle' in crypto);

    useEffect(() => {
        if (!secure) return;
        void (async () => {
            const out: Report[] = [];
            for (const algorithm of ALGORITHMS) {
                try {
                    out.push(await check(algorithm, vectors));
                } catch (e) {
                    const error = e instanceof Error ? `${e.name}: ${e.message}` : String(e);
                    out.push({ algorithm, stored: '', extractable: '', fingerprint: '', rows: [], error });
                }
            }
            setReports(out);
        })();
    }, [secure, vectors]);

    async function reset() {
        for (const a of ALGORITHMS) await deleteKeys(`spike-${a}`);
        window.location.reload();
    }

    return (
        <main className="min-h-screen bg-black p-6 font-mono text-sm text-neutral-200">
            <h1 className="mb-4 text-[#daff01]">[spike] // browser signer</h1>
            {!secure && <p className="text-red-400">Not a secure context: crypto.subtle is unavailable here.</p>}
            {secure && !reports && <p>running…</p>}
            {reports && (
                <>
                    <p className="mb-2 text-neutral-400">Copy this back:</p>
                    <pre className="mb-6 border border-neutral-700 p-3 whitespace-pre-wrap select-all">
                        {summary(reports)}
                    </pre>
                    {reports.map((r) => (
                        <section key={r.algorithm} className="mb-6">
                            <h2 className="text-[#00d9ff]">{r.algorithm}</h2>
                            {r.error ? (
                                <p className="text-red-400">{r.error}</p>
                            ) : (
                                <>
                                    <p>key: {r.stored}</p>
                                    <p>private key export: {r.extractable}</p>
                                    <p>fingerprint: {r.fingerprint}</p>
                                    <table className="mt-2">
                                        <thead className="text-neutral-500">
                                            <tr>
                                                <th className="pr-6 text-left">message</th>
                                                <th className="pr-6 text-left">canonical</th>
                                                <th className="pr-6 text-left">Go guard</th>
                                                <th className="text-left">ssh-keygen</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {r.rows.map((row) => (
                                                <tr key={row.name}>
                                                    <td className="pr-6">{row.name}</td>
                                                    <td className="pr-6">{row.canonical}</td>
                                                    <td className="pr-6">{row.guard}</td>
                                                    <td>{row.keygen}</td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </>
                            )}
                        </section>
                    ))}
                    <p className="text-neutral-400">
                        Reload once: both keys should say "reused from IndexedDB".{' '}
                        <button className="text-[#00d9ff] underline" onClick={() => void reset()}>
                            Delete keys
                        </button>
                    </p>
                </>
            )}
        </main>
    );
}
