> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Install

One command, one question, about 5 minutes.

[Sign in to the server](https://get.eigen-platform.com/docs/setup/server.md#sign-in):

```bash
ssh root@203.0.113.10
```

Paste this:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

It asks for your domain. Type `cell.example.com` and press Enter.

```text
  ✓  This server                    Ubuntu 24.04, 16 GB RAM, 150 GB free
  ✓  Domain                         cell.example.com
  ✓  DNS record                     18s

  ✓  System                         41s
  ⠸  Storage and databases          12s  Longhorn: 3 of 8 ready
     Your data lives here, on your own server.
  ·  Security and sign-in
  ·  Apps and agents
  ·  Starting everything
  ·  Finishing up

  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  18 %  about 3 min left
```

It ends with a link. Open it and [set everything up](https://get.eigen-platform.com/docs/setup/first-day.md).

> [!WARNING]
> Whoever opens the link first runs your installation. Do not share it. It works for 7 days.

**The DNS record is not there yet**

The command shows it and waits, for up to an hour. Press `?` and it explains the record. Some providers add your domain by themselves: then the name is only `*.cell`.

## It stopped

Run the same command again. It goes on where it stopped. The reason is on the screen, and [here is what to do about each](https://get.eigen-platform.com/docs/setup/trouble.md).

Closed the window, or the connection dropped? The installation goes on, and the same command shows it to you again.

**From your own computer**

Instead of signing in first, run the command on your Mac or Linux computer and name your server:

```bash
curl -fsSL https://get.eigen-platform.com | bash -s -- --on root@203.0.113.10
```

It signs in with your SSH key, or asks for the password. The first time it shows the server's fingerprint. Compare it with the one your hoster shows. From there it goes on as above, even if the connection drops on the way.

On Windows, in PowerShell:

```powershell
ssh -t root@203.0.113.10 "curl -fsSL https://get.eigen-platform.com | bash"
```

Without any question, for scripts and AI agents: [all options](https://github.com/eigen-hq/eigen-platform/blob/main/docs/installation.md#the-command-and-its-options).

