# mesg

`$ mesg y`

**mesg** is live, IRC-style chat for developers. You sign in with GitHub, `/join` a channel and talk in real time. Anyone can run a node and link it into the network, like IRC servers, and every message is signed, so a node that relays a message can't fake who said it.

Domain: `mesg.sh`. Named after the Unix `mesg` command, which decides whether other users can message your terminal.

## Who it's for

Developers who miss IRC's speed and simplicity, find Discord and Slack too heavy, and want a chat where everyone is a real developer with a public GitHub identity.

## What it is

- **Channels:** live rooms with a list of who's here, ops (`@`), voice (`+`) and a topic. `/join #anything` creates a channel. `#owner/repo` channels can only be claimed by that repo's maintainers.
- **DMs:** `/msg @user`, one-to-one and small groups. A first message from someone you don't share a channel with arrives as a request.
- **Commands first:** `/join`, `/part`, `/msg`, `/me`, `/topic`, `/whois`, `/away`, `/ignore`, `/list`, `/pin`, `/op`, `/voice`, `/ban`, and `/slap`. Every command also has a button.
- **Bouncer built in:** your node keeps you in your channels while you're away and marks where you stopped reading (HEAD).
- **Code-native:** highlighted code blocks, `owner/repo#123` links, and long pastes that collapse.
- **Terminal and CI:** post from the shell or a GitHub Action, signed with an SSH key already on your GitHub account.
- **IRC gateway (later):** weechat, irssi and HexChat can connect.
- **Bring your own node (later):** each channel has one home node that orders its messages, and other nodes subscribe and relay.

## What it isn't

- **Not a social network.** No posts, feeds, follows, stars, likes, streaks, XP or engagement notifications. We take /dev/null's *tech* (GitHub identity, SSH signing, device keys), not its social features.
- **Not a support forum or a Discord replacement.** No Q&A or "solved" threads, no roles-and-bots sprawl.
- **No identity outside GitHub.** No passwords, no editing your profile locally.

## Principles

1. **Live and light.** Plain text, dense layout, fast. Chat comes first, and everything else stays out of the way.
2. **GitHub is the source of truth for identity.** Login is read-only. Handles are GitHub handles, and accounts are matched by GitHub ID.
3. **Signed, not trusted.** Messages carry the author's signature and the home node's signature, so relaying nodes can't forge or reorder them.
4. **Store as little as possible.** Assume the database will leak: keep only what a feature needs, and erase it all when the account is deleted.
5. **Same rules everywhere.** Web, terminal, CI and the IRC gateway share validation, rate limits and moderation.
6. **Wit in the copy, clarity in the action.** Dry, terminal-literate humour in the copy, while labels say plainly what they do.

## Voice

Dry, terminal-literate, understated. Written lowercase as `mesg`. Lore is welcome when it doesn't cost clarity (`mesg n` for do-not-disturb, `/slap` with a large trout).

## Project goals

This is a for-fun experiment with three aims: learn **Laravel Go**, learn to build a product with AI, and build something fun. It will go public eventually, so we run a compliance check (Online Safety Act, UK GDPR, minimum age) before the public beta.

Plan: https://claude.ai/artifact/CeUpvNaCrUqhBaNadkQVpA
