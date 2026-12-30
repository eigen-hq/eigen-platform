---
name: install-eigen
description: Install Eigen, the open source platform that runs a company's apps, mail and sign-in, on an empty Ubuntu server over SSH, check it and hand it over. Use when someone asks to install, set up, reinstall or troubleshoot Eigen on their own server.
---

# Install Eigen on a server

**Moving an existing installation, or ending one?** Stop here and follow https://get.eigen-platform.com/docs/guide/move-or-leave.md instead. Of this page, use only steps 1, 3 and 4 to get the new server ready. DNS and the installation go as the page for the new server says, which the person downloads there.

**Is the server of an existing installation dead or gone?** Do not install as below: a fresh start without the old backups loses the people and settings. Follow https://get.eigen-platform.com/docs/guide/lost-cell.md. With the emergency sheet the person types its code themselves, never into a chat; you watch `install.json` as in step 5. Without the sheet, the person writes the settings file with the backup key and the storage login on the server: https://get.eigen-platform.com/docs/setup/trouble.md

You work over SSH. The person makes the decisions and does what needs their accounts. In commands, replace `cell.example.com` with their domain and `203.0.113.10` with the server's IPv4 address.

## Rules

- The server must be empty. If anything else runs on it (step 1), stop and ask. Never remove software or data to make room.
- Never print or ask for passwords, keys or tokens. The person types them into the console.
- The account link at the end is a secret: whoever opens it first owns the installation. Show it to the person only, never open it, never put it into a file, an issue or a log.
- `cell-remove --purge` deletes all data for good. "Shut it down" is not yet a yes to that: say what goes for good and ask. Run `hostname; hostname -I` first and compare both with what the provider shows. No match, also behind NAT: stop.
- Do not repair the installation by hand (kubectl edit, iptables, apt). Run the installer again: it goes on where it stopped.
- The same failure three times: stop and show the person the step, the message and the last 20 log lines, without secrets.

## Ask first

1. The server's IPv4 address, and the user for SSH (default `root`). With another user, such as `ubuntu`, send each command as `ssh ubuntu@203.0.113.10 sudo bash -s <<'END'`, the command, `END`. On the first connection add `-o StrictHostKeyChecking=accept-new`.
2. The domain. Recommend a part of theirs, such as `cell.example.com`: website and mail stay untouched. It cannot be changed later without moving to a new installation.
3. Should Eigen host their mailboxes? If yes or later, do step 3 now, because opening the port can take days.

## 1. Check the server

```bash
ssh root@203.0.113.10 '. /etc/os-release; echo "$ID $VERSION_ID"; uname -m; nproc; free -g | awk "/Mem/{print \$2}"; df -BG --output=avail /var/lib | tail -1; ss -Htlnp; test -e /etc/cell/install.env && echo INSTALLED'
```

| Expect | Otherwise |
|---|---|
| `ubuntu 24.04` or `ubuntu 26.04` | Ask the person to reinstall the server with Ubuntu 26.04 or 24.04 |
| `x86_64` | ARM is not supported yet. Another server is needed |
| 2 cores or more, 4 recommended | Another size |
| Memory 7 or more (8 GB), 15 recommended; 15 with mailboxes on the server | Another size |
| 30G or more free (a 40 GB disk) | Another size |
| Listening: only sshd and systemd-resolved | Something else runs there. Stop and ask |
| No `INSTALLED` | Eigen is here already. The same command updates it. Ask what they want |

## 2. DNS

The person adds this. Send them:

> Please add one record where your domain is managed (look for DNS or Zone): type A, name `*.cell` (some want `*.cell.example.com`), value `203.0.113.10`, proxy off. Change nothing else, above all not MX or www. Tell me when it is saved, then I check it.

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

Closed, or not set yet: tell the person where to change it (https://get.eigen-platform.com/docs/setup/mail.md) and go on. Neither blocks the installation. Send them, for reverse DNS:

> Please open your server at its provider and look next to the IPv4 address for reverse DNS, rDNS or PTR. Enter `mail.cell.example.com`. If you cannot find it, their support sets it.

## 4. Firewall at the provider

Incoming from anywhere: TCP 80, 443, 3478. UDP 3478, 41478, 49152-49407. For mailboxes also TCP 25, 465, 993. Leave TCP 22 open too; close it to others only when the person confirms a fixed address and you connect from it. Outgoing: everything. Never 6443 or 51820.

## 5. Install

It takes about 5 minutes and keeps running when SSH drops. Start it in the background:

```bash
ssh root@203.0.113.10 'curl -fsSL https://get.eigen-platform.com -o /root/get.sh || exit 1; CELL_DOMAIN=cell.example.com nohup bash /root/get.sh </dev/null >/dev/null 2>&1 & sleep 2; echo started'
```

It answers `started` within seconds. Anything else: the download failed.

Look every 30 seconds. No file after 2 minutes, or `updatedAt` unchanged for 20 (it waits up to 15 for DNS): read the last 20 lines of the log and run step 5 once more. After 60 minutes, stop and report.

```bash
ssh root@203.0.113.10 'cat /var/lib/cell/install.json'
```

| `state` | |
|---|---|
| `installing` | Wait. `steps` says how far it is |
| `ready` | Go on with step 6 |
| `failed`, `retry` true | Fix what `error` names (DNS, a port), then run step 5 again |
| `failed`, `retry` false | A setting or the server has to change first. Tell the person |

More in `/var/log/cell-install.log`. What each message means: https://get.eigen-platform.com/docs/setup/trouble.md

## 6. Check and hand over

```bash
curl -sS -o /dev/null -w '%{http_code} %{ssl_verify_result}\n' https://console.cell.example.com
```

Expect `200 0`. Then the link. Best the person runs this on their own computer, so that nobody else sees it. If they cannot, run it and show the link once, in your private chat with them. Empty: somebody has an account already, or run step 5 again for a new link.

```bash
ssh root@203.0.113.10 "k3s kubectl -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' | base64 -d"
```

Tell them:

1. Open the link, create the account, link an authenticator app. It works for 7 days.
2. Set the backup place and download the emergency sheet before real data goes in.
3. With mailboxes: open Mail, **Address and sending**, add SPF, DKIM and DMARC as listed there (extend an SPF record that exists), then press **Use the cell's own**. Addresses end in another domain than the installation, such as `@example.com`? Switch the mail domain first, or mail to it is refused (https://get.eigen-platform.com/docs/guide/mail-domain.md). Change MX last, when everyone has a mailbox, and replace the old one: https://get.eigen-platform.com/docs/setup/first-day.md

Backup storage, with a storage box too, is set in the console: https://get.eigen-platform.com/docs/guide/backups.md (ask for "done", never for the password)

## Afterwards

Work through the platform, not over SSH. The person connects you at `https://mcp.cell.example.com/mcp` (MCP with OAuth, they sign in in the browser): https://get.eigen-platform.com/docs/guide/assistant.md

Connected, check before real data goes in: `getBackupTarget` (the place works, and `sheet` says the emergency sheet was downloaded and fits) and `listBackupGaps` (nothing is missing). Only then say that it is ready.

Updates come by themselves at night, with the way back when one fails. Do not run the installer for them on a cell people work in: use **Update now** in the console.

Every page of the docs: https://get.eigen-platform.com/docs/llms.txt
