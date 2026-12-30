> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Install

One command, one question, about 5 minutes.

[Open the window for commands](https://get.eigen-platform.com/docs/setup/server.md#open-a-window-for-commands) and sign in to the server:

```bash
ssh root@203.0.113.10
```

Paste this:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

It asks for your domain. Type `cell.example.com` and press Enter.

```text
  Which domain should your cell have?

  > cell.example.com

  Add this at your domain provider:

    Type    Name                 Value
    A       *.cell               203.0.113.10

  ✓ Domain
  ✓ Server
  ✓ Storage and databases
  ✓ Security and sign-in
  ✓ Apps and agents
  ✓ Starting everything
  ✓ Finishing up

  ✓ Your cell is ready

  Open this link and create your account:

  https://console.cell.example.com/welcome#…
```

If the DNS record is not there yet, the command shows it and waits, for up to an hour. It shows the name the way most providers want it, without your domain at the end. Your provider wants it in full? Then enter `*.cell.example.com`.

> [!WARNING]
> Whoever opens the link first runs your installation. Do not share it. It works for 7 days.

Then open the link and [set it up](https://get.eigen-platform.com/docs/setup/first-day.md).

## It stopped

Run the same command again. It goes on where it stopped. The reason is on the screen, and [here is what to do about each](https://get.eigen-platform.com/docs/setup/trouble.md).

Your connection dropped? The installation goes on without you. Watch it with:

```bash
sudo tail -f /var/log/cell-install.log
```
