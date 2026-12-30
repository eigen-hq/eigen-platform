---
name: install-eigen
description: Install Eigen, the open source platform that runs a company's apps, mail and sign-in, on an empty Ubuntu server over SSH, check it and hand it over. Use when someone asks to install, set up, reinstall or troubleshoot Eigen on their own server.
---

# Install Eigen on a server

You work over SSH. The person makes the decisions and does what needs their accounts. In commands, replace `cell.example.com` with their domain and `203.0.113.10` with the server's IPv4 address.

## Rules

- The server must be empty. If anything else runs on it (step 1), stop and ask. Never remove software or data to make room.
- Never print or ask for passwords, keys or tokens. The person types them into the console.
- The account link at the end is a secret: whoever opens it first owns the installation. Show it to the person only, never open it, never put it into a file, an issue or a log.
- `cell-remove --purge` deletes all data for good. Run it only when the person asked for exactly that.
- Do not repair the installation by hand (kubectl edit, iptables, apt). Run the installer again: it goes on where it stopped.
- The same failure three times: stop and show the person the step, the message and the last 20 log lines, without secrets.

## Ask first

1. The server's IPv4 address, and the user for SSH (default `root`).
2. The domain. Recommend a part of theirs, such as `cell.example.com`: website and mail stay untouched. It cannot be changed later without moving to a new installation.
3. Should Eigen host their mailboxes? If yes, step 3 applies.

## 1. Check the server

```bash
ssh root@203.0.113.10 '. /etc/os-release; echo "$ID $VERSION_ID"; uname -m; nproc; free -g | awk "/Mem/{print \$2}"; df -BG --output=avail / | tail -1; ss -Htlnp; test -e /etc/cell/install.env && echo INSTALLED'
```

| Expect | Otherwise |
|---|---|
| `ubuntu 24.04` or `ubuntu 26.04` | Ask the person to reinstall the server with Ubuntu 26.04 or 24.04 |
| `x86_64` | ARM is not supported yet. Another server is needed |
| 2 cores or more, 4 recommended | Another size |
| Memory 7 or more (8 GB), 15 recommended | Another size |
| 40G or more free | Another size |
| Listening: only sshd and systemd-resolved | Something else runs there. Stop and ask |
| No `INSTALLED` | Eigen is here already. The same command updates it. Ask what they want |

## 2. DNS

The person adds this at their domain provider. A proxy or CDN on the record must be off.

| Type | Name | Value |
|---|---|---|
| A | `*.cell.example.com` | `203.0.113.10` |

With a whole domain (`*.example.com`), first check that `www`, `mail` and other names in use have records of their own: the star catches all that do not.

Check, and go on only when it answers with the server's address:

```bash
dig +short console.cell.example.com A
dig +short console.cell.example.com AAAA   # empty, or the server's own IPv6
```

## 3. Mail, only for mailboxes on the server

- Reverse DNS of the IPv4 address, set at the **server** provider: `mail.cell.example.com`. Check: `dig +short -x 203.0.113.10`
- Outgoing port 25. Check: `ssh root@203.0.113.10 "timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' && echo open || echo closed"`

Closed, or not set yet: tell the person where to change it (https://get.eigen-platform.com/docs/setup/mail.md) and go on. Neither blocks the installation.

## 4. Firewall at the provider

Incoming from anywhere: TCP 80, 443, 3478. UDP 3478, 41478, 49152-49407. For mailboxes also TCP 25, 465, 993. TCP 22 from the person's own address. Outgoing: everything. Never 6443 or 51820.

## 5. Install

It takes about 5 minutes and keeps running when SSH drops. Start it in the background:

```bash
ssh root@203.0.113.10 'curl -fsSL https://get.eigen-platform.com -o /root/get.sh && CELL_DOMAIN=cell.example.com nohup bash /root/get.sh >/dev/null 2>&1 & sleep 2'
```

Look every 30 seconds, for 60 minutes at most:

```bash
ssh root@203.0.113.10 'cat /var/lib/cell/install.json'
```

| `state` | |
|---|---|
| `installing` | Wait. `steps` says how far it is |
| `ready` | Go on with step 6 |
| `failed`, `error.retry` true | Fix what `error.message` names (DNS, a port), then run step 5 again |
| `failed`, `error.retry` false | A setting or the server has to change first. Tell the person |

More in `/var/log/cell-install.log`. What each message means: https://get.eigen-platform.com/docs/setup/trouble.md

## 6. Check and hand over

```bash
curl -sS -o /dev/null -w '%{http_code} %{ssl_verify_result}\n' https://console.cell.example.com
```

Expect `200 0`. Then read the link and give it to the person:

```bash
ssh root@203.0.113.10 "k3s kubectl -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' | base64 -d"
```

Tell them:

1. Open the link, create the account, link an authenticator app. It works for 7 days.
2. Set the backup place and download the emergency sheet before real data goes in.
3. With mailboxes: open Mail, **Address and sending**, **Use the cell's own**, then add the records it shows.

## Afterwards

Work through the platform, not over SSH. The person connects you at `https://mcp.cell.example.com/mcp` (MCP with OAuth, they sign in in the browser): https://get.eigen-platform.com/docs/guide/assistant.md

Every page of the docs: https://get.eigen-platform.com/docs/llms.txt
