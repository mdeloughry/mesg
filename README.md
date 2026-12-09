# mesg

```
$ mesg y
```

Live, IRC-style chat for developers. Sign in with GitHub, `/join` a channel and talk in real time. Every message is signed, and anyone will be able to run a node and link it into the network, like IRC servers used to be.

Named after the Unix `mesg` command, which decides whether other people can message your terminal.

> **Status: planning.** There's no code yet. This repo holds the product brief, the decisions made so far and the research behind them. The first build phase (P0) is next.

## The idea

- **Channels and commands.** `/join #go`, `/msg @someone`, `/me`, `/topic`, `/whois`, ops and voice. Plain text, dense, fast.
- **GitHub is your identity.** Read-only login, your handle is your GitHub handle, no passwords.
- **Signed messages.** Each browser holds its own Ed25519 key, enrolled silently when you sign in, and signs every message in OpenSSH's SSHSIG format. The terminal and CI sign with SSH keys you already have. One Go verifier checks them all.
- **One home node per channel.** The home node orders and counter-signs its channel's messages, so other nodes can relay them but can't forge or reorder them, and there are no netsplits.
- **A bouncer built in.** You stay in your channels while you're away and pick up where you left off.
- **Later:** linking nodes into a network, and an IRCv3 gateway for weechat, irssi and HexChat.

It is not a social network: no feeds, follows, likes or streaks. Just chat.

## Built with

[Laravel Go](https://laravel.com/go) (beta), Postgres, React + TypeScript via Inertia, and Tailwind. WebSockets are handled by the app itself, one goroutine per channel.

## Read more

- [`PRODUCT.md`](PRODUCT.md): what mesg is, who it's for, and what it isn't
- [`DECISIONS.md`](DECISIONS.md): every decision so far, and why
- [`docs/research/`](docs/research/): notes on Laravel Go, browser signing, and IRCv3/Ergo prior art

## Credits

Ideas for GitHub-only identity and SSH-signed posting come from [/dev/null](https://github.com/dev-null-sh/dev-null.sh) (MIT). The live layer owes everything to IRC.

## Licence

[MIT](LICENSE)
