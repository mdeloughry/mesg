import { Head } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { type Message, useChannel } from '@/lib/channel';

function clock(ms: number): string {
    return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function Line({ m }: { m: Message }) {
    const when = <span className="text-neutral-600">{clock(m.time)}</span>;
    switch (m.kind) {
        case 'me':
            return (
                <p>
                    {when} <span className="text-[#daff01]">* {m.account}</span> {m.body}
                </p>
            );
        case 'topic':
            return (
                <p className="text-neutral-400">
                    {when} -- {m.account} set the topic: {m.body}
                </p>
            );
        case 'msg':
            return (
                <p>
                    {when} <span className="text-[#daff01]">&lt;{m.account}&gt;</span> {m.body}
                </p>
            );
        default:
            return null;
    }
}

export default function Show({ channel }: { channel: string }) {
    const { messages, here, status, errors, publicKey, post } = useChannel(channel);
    const [draft, setDraft] = useState('');
    const end = useRef<HTMLDivElement>(null);

    useEffect(() => end.current?.scrollIntoView({ block: 'end' }), [messages]);

    async function submit(e: FormEvent) {
        e.preventDefault();
        const text = draft.trim();
        if (text && (await post(text))) setDraft('');
    }

    return (
        <>
            <Head title={channel} />
            <div className="flex h-screen bg-black font-mono text-sm text-neutral-200">
                <main className="flex min-w-0 flex-1 flex-col">
                    <header className="flex items-center gap-3 border-b border-neutral-800 px-4 py-2">
                        <h1 className="text-[#daff01]">{channel}</h1>
                        <span className={status === 'live' ? 'text-neutral-500' : 'text-orange-400'}>[{status}]</span>
                    </header>
                    <div className="flex-1 overflow-y-auto px-4 py-2 break-words whitespace-pre-wrap">
                        {messages.length === 0 && <p className="text-neutral-600">-- nothing here yet</p>}
                        {messages.map((m) => (
                            <Line key={m.msgid} m={m} />
                        ))}
                        <div ref={end} />
                    </div>
                    {errors.length > 0 && (
                        <div className="border-t border-neutral-800 px-4 py-1 text-red-400">
                            {errors.map((error, i) => (
                                <p key={i}>! {error}</p>
                            ))}
                        </div>
                    )}
                    <form onSubmit={(e) => void submit(e)} className="flex border-t border-neutral-800">
                        <label htmlFor="draft" className="px-4 py-2 text-neutral-500">
                            &gt;
                        </label>
                        <input
                            id="draft"
                            value={draft}
                            onChange={(e) => setDraft(e.target.value)}
                            maxLength={4096}
                            autoComplete="off"
                            autoFocus
                            placeholder={status === 'live' ? `message ${channel}, or /me` : 'reconnecting…'}
                            className="flex-1 bg-transparent py-2 pr-4 outline-none placeholder:text-neutral-700"
                        />
                    </form>
                </main>
                <aside className="hidden w-56 border-l border-neutral-800 p-4 md:block">
                    <h2 className="mb-2 text-neutral-500">here ({here.length})</h2>
                    <ul>
                        {here.map((a) => (
                            <li key={a.uid}>{a.account}</li>
                        ))}
                    </ul>
                    <h2 className="mt-6 mb-2 text-neutral-500">this browser&apos;s key</h2>
                    <p className="text-xs break-all text-neutral-600">{publicKey || '…'}</p>
                </aside>
            </div>
        </>
    );
}
