import { Head, Link, usePage } from '@inertiajs/react';

interface User {
    login: string;
    name: string;
    avatar: string;
}

export default function Welcome() {
    const { user } = usePage<{ user: User | null }>().props;

    return (
        <>
            <Head title="mesg" />
            <main className="flex min-h-screen flex-col items-center justify-center gap-8 bg-black p-6 font-mono text-neutral-200">
                <h1 className="text-2xl">
                    <span className="text-neutral-500">$</span> mesg <span className="text-[#daff01]">y</span>
                </h1>
                <p className="max-w-md text-center text-sm text-neutral-400">
                    live chat for developers. GitHub is your identity, every message is signed.
                </p>
                {user ? (
                    <div className="flex flex-col items-center gap-4 text-sm">
                        <div className="flex items-center gap-3">
                            <img src={user.avatar} alt="" width={32} height={32} className="rounded-sm" />
                            <span>{user.login}</span>
                        </div>
                        <Link
                            href="/c/test"
                            className="border border-[#daff01] px-4 py-2 text-[#daff01] hover:bg-[#daff01] hover:text-black"
                        >
                            join #test
                        </Link>
                        <Link
                            href="/logout"
                            method="post"
                            as="button"
                            className="text-neutral-500 underline hover:text-neutral-300"
                        >
                            sign out
                        </Link>
                    </div>
                ) : (
                    <a
                        href="/auth/github/redirect"
                        className="border border-[#daff01] px-4 py-2 text-sm text-[#daff01] hover:bg-[#daff01] hover:text-black"
                    >
                        sign in with GitHub
                    </a>
                )}
                <p className="text-xs text-neutral-600">
                    read-only GitHub access. mesg keeps your GitHub id, login and name, nothing else.
                </p>
            </main>
        </>
    );
}
