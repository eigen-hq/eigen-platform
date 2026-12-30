---
title: "Run Eigen on your own server"
summary: "From an empty server to your first app: what you need, in which order, and how long it takes."
order: 1
---

You need a server, a domain and one command. The command takes about 5 minutes, everything around it about half an hour.

1. [Get a server ready](server.md): size, Ubuntu, firewall. 15 minutes.
2. [Point your domain to it](domain.md): one DNS record. 5 minutes.
3. [Prepare mail](mail.md), only if Eigen should host your mailboxes. 5 minutes, but some providers take days to open the mail port. Start this one early.
4. [Install](install.md): one command. 5 minutes.
5. [Set it up](first-day.md): your account, apps, backups. 15 minutes.

Already have it running elsewhere? [Move to a new server](../guide/move-or-leave.md). Coming from Microsoft 365 or Google Workspace? Install first, then [bring your company over](../guide/move-your-company.md).

You can also [let your AI do it](with-ai.md), or [try it first](try-first.md) under a test address.

## What you need

| | |
|---|---|
| Server | 4 cores, 16 GB of memory, 80 GB of disk, x86. Any provider, or a machine of your own |
| Domain | One you own, with access to its DNS settings |
| Backup storage | Cloud storage (S3), a storage box, a NAS or any SFTP server. Can wait until after the installation |
| AI model | A key or subscription, for the agents. Can wait too |

## What it costs

Eigen itself is free and open source. You pay for the server, the domain and the backup storage, each at the provider you choose. If you use the agents, you also pay for the AI model by use, $50 a month at most unless you change it.
