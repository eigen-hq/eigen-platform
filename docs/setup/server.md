---
title: "Get a server ready"
summary: "Empty, with Ubuntu, and open to the right visitors."
order: 2
---

## Create it

At any provider, where it is called cloud server, VPS or root server, or a machine of your own. It has to be empty.

| | Recommended | At least |
|---|---|---|
| System | Ubuntu 26.04 LTS | Ubuntu 24.04 LTS |
| Memory | 16 GB | 8 GB |
| Processor | 4 cores, x86 | 2 cores, x86 |
| Disk | 80 GB | 40 GB |

It needs a public IPv4 address. Give it your SSH key while you create it, if you have one.

<details>
<summary>What is an SSH key, and how do I make one?</summary>

A file on your computer that opens the server instead of a password. Run this in the [window for commands](#sign-in), press Enter at each question, and give your provider the line the second command shows:

```bash
ssh-keygen -t ed25519
cat ~/.ssh/id_ed25519.pub
```

</details>

<details>
<summary>Can it grow later?</summary>

Yes. Most providers make a server bigger in place: back up, shut it down, pick the next size, start it. Address and data stay. Or [add a second server](../guide/machines.md). A [move](../guide/move-or-leave.md) is only for another provider.

</details>

## Sign in

On your computer:

```bash
ssh root@203.0.113.10
```

You are in when you see a line such as `root@server:~#`. From now on, what you type runs on the server. `exit` leaves it.

<details>
<summary>Where do I type this?</summary>

- **Windows**: open the Start menu, type `PowerShell`, press Enter. A right click pastes.
- **Mac**: open the app Terminal.
- **Linux**: open the terminal.

To copy from the window, mark the text, then press Enter on Windows or Cmd+C on a Mac.

</details>

<details>
<summary>It asks something</summary>

- Whether to trust the server: type `yes` and press Enter. It asks only the first time.
- For a password: it is in your provider's mail. Nothing shows while you type or paste it. Press Enter.

</details>

<details>
<summary>My provider names another account than root</summary>

Use that name, such as `ubuntu@203.0.113.10`, and type `sudo -i` once you are in.

</details>

## Open the ports

<!-- picture: ports -->

Open the server where you rent it, then its firewall (also called **Security group** or **Inbound rules**). In an office, forward the ports in the router. There is no firewall? Then everything is open and you are done.

Let these in, from anywhere, IPv4 and IPv6:

| For | Protocol | Port |
|---|---|---|
| Pages and apps | TCP | 80, 443 |
| Signing in to the server | TCP | 22 |
| Calls | TCP and UDP | 3478 |
| Calls | UDP | 49152 to 49407 |
| Devices, only with the company network | UDP | 41478 |
| Mail, only with your own mailboxes | TCP | 25, 465, 993 |

Leave outgoing traffic open. Never open 6443 or 51820 to the internet: the platform manages itself over them.

<details>
<summary>I cannot find the firewall</summary>

Some providers keep firewall and network in a panel of their own for the server, apart from your customer account. Its address is in the mail that came with the server.

</details>

<details>
<summary>May I close port 22 to others?</summary>

Only if your internet connection has a fixed address: then open it for that one. With a changing one you lock yourself out. Not sure? Leave it open, and use a key or a long password.

A server of yours with a fixed address can be the way in too: `ssh -J root@198.51.100.7 root@203.0.113.10`.

</details>

<details>
<summary>The server finds no other server by name</summary>

`getent hosts ubuntu.com` on the server shows nothing? Then the firewall drops the answers to UDP requests (it is "stateless"). Add two rules for incoming UDP, both to any destination port: one with **source** port 53 (DNS), one with **source** port 123 (time).

</details>
