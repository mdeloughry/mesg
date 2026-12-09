// The live connection to one channel: joins over the WebSocket, keeps the
// messages in seq order, reconnects from the last seq it saw, and signs
// and sends posts. See docs/protocol.md, "Live connection".
import { useCallback, useEffect, useRef, useState } from 'react';

import { type Kind, type Signed, generateKeys, loadKeys, newNonce, publicKeyLine, saveKeys, sign } from '@/lib/signer';

export interface Author {
    uid: number;
    account: string;
}

export interface Message extends Signed {
    msgid: string;
    account: string;
    time: number;
    sig: string;
    seq: number;
    nsig: string;
}

type Frame =
    | { t: 'welcome'; channel: string; head: number; history: Message[]; here: Author[]; you: Author; node_key: string }
    | { t: 'msg'; m: Message }
    | { t: 'here'; here: Author[] }
    | { t: 'error'; nonce: string; error: string };

export type Status = 'connecting' | 'live' | 'offline';

const DEVICE = 'device';

// deviceKeys returns this browser's signing key, making one the first
// time. Ed25519 where the browser has it, P-256 otherwise.
async function deviceKeys(): Promise<CryptoKeyPair> {
    const stored = await loadKeys(DEVICE);
    if (stored) return stored.keys;
    let keys: CryptoKeyPair;
    try {
        keys = await generateKeys('Ed25519');
    } catch {
        keys = await generateKeys('P-256');
    }
    await saveKeys(DEVICE, { keys, createdAt: Date.now() });
    return keys;
}

export function useChannel(channel: string) {
    const [messages, setMessages] = useState<Message[]>([]);
    const [here, setHere] = useState<Author[]>([]);
    const [me, setMe] = useState<Author | null>(null);
    const [status, setStatus] = useState<Status>('connecting');
    const [errors, setErrors] = useState<string[]>([]);
    const [publicKey, setPublicKey] = useState('');
    const socket = useRef<WebSocket | null>(null);
    const lastSeq = useRef(0);
    const keys = useRef<CryptoKeyPair | null>(null);

    useEffect(() => {
        void deviceKeys().then(async (k) => {
            keys.current = k;
            setPublicKey(await publicKeyLine(k.publicKey));
        });
    }, []);

    useEffect(() => {
        let closed = false;
        let retry = 0;
        let timer: ReturnType<typeof setTimeout> | undefined;

        const add = (incoming: Message[]) => {
            const fresh = incoming.filter((m) => m.seq > lastSeq.current);
            if (fresh.length === 0) return;
            lastSeq.current = fresh[fresh.length - 1].seq;
            setMessages((old) => [...old, ...fresh]);
        };

        const open = () => {
            setStatus('connecting');
            const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
            const query = new URLSearchParams({ channel });
            if (lastSeq.current > 0) query.set('after', String(lastSeq.current));
            const ws = new WebSocket(`${scheme}://${location.host}/ws?${query}`);
            socket.current = ws;

            ws.onmessage = (event: MessageEvent<string>) => {
                const frame = JSON.parse(event.data) as Frame;
                switch (frame.t) {
                    case 'welcome':
                        retry = 0;
                        setStatus('live');
                        setMe(frame.you);
                        setHere(frame.here);
                        add(frame.history);
                        break;
                    case 'msg':
                        add([frame.m]);
                        break;
                    case 'here':
                        setHere(frame.here);
                        break;
                    case 'error':
                        setErrors((old) => [...old.slice(-4), frame.error]);
                        break;
                }
            };
            ws.onclose = () => {
                socket.current = null;
                if (closed) return;
                setStatus('offline');
                // Back off up to 30 s, with jitter so a node restart isn't
                // met by every client at once.
                const delay = Math.min(30_000, 500 * 2 ** retry++) * (0.5 + Math.random() / 2);
                timer = setTimeout(open, delay);
            };
        };

        open();
        return () => {
            closed = true;
            clearTimeout(timer);
            socket.current?.close();
        };
    }, [channel]);

    const post = useCallback(
        async (text: string) => {
            const ws = socket.current;
            if (!ws || ws.readyState !== WebSocket.OPEN || !me || !keys.current) return false;
            let kind: Kind = 'msg';
            let body = text;
            if (text.startsWith('/me ')) {
                kind = 'me';
                body = text.slice(4);
            }
            const m: Signed = {
                v: 1,
                channel,
                uid: me.uid,
                client_time: Date.now(),
                nonce: newNonce(),
                kind,
                reply: '',
                body,
            };
            ws.send(JSON.stringify({ t: 'post', m: { ...m, sig: await sign(keys.current, m) } }));
            return true;
        },
        [channel, me],
    );

    return { messages, here, me, status, errors, publicKey, post };
}
