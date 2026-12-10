# Install a cell

This guide sets up a cell on your own server. Afterwards you can reach the console at `https://console.<your domain>` and install apps.

Duration: about 30 minutes, of which about 20 minutes are spent waiting for the setup.

## Overview

1. [Check the requirements](#requirements)
2. [Prepare the server](#1-prepare-the-server)
3. [Install the cell](#2-install-the-cell)
4. [Sign in](#3-sign-in)
5. [Set up backups](#4-set-up-backups)

Afterwards, the [guide](guide/README.md) takes over: it is for the people who run the cell, by task (your own assistant, people, apps, backups, machines, mail, models, agents), and the cell's agents and assistants answer from it with the cell's own addresses. Devices in the mesh: [below](#connect-devices).

## Requirements

| | Required |
|---|---|
| Server | Freshly installed, with root access over SSH |
| Operating system | Ubuntu 24.04 LTS (recommended) |
| Processor | x86_64, 4 cores (at least 2) |
| Memory | 8 GB (at least 6) |
| Disk | 80 GB (at least 40) |
| Domain | A domain or subdomain for which you can set DNS records, for example `cell.example.com` |
| Email address | For the Let's Encrypt certificates |
| Backup target | An S3 bucket outside the server, for example Hetzner Object Storage. You set it up in the console after the installation. |

**IPv6.** Every cell runs IPv6 from its installation on, also on a server that has no IPv6 address yet. Once a machine gets one, from the provider or the office router, the cell uses it without a new installation: within minutes apps reach the devices in your network at their IPv6 addresses and the internet over IPv6, and with the next update (the same command, see Updates) the cell answers on the server's IPv6 address from outside. The machines still talk to each other over IPv4, so their network needs nothing more. IPv6 must only be switched on in the server's system, which it is by default; the installation says what to change if it is not. `CELL_IPV6=0` installs a cell with IPv4 only, for good.

The installation and the join command check the memory, the free disk and the system before they start and say in plain words what is missing. A joining machine needs at least 2 GB of memory and 15 GB of free disk. A system other than Ubuntu 24.04 or 26.04 gets a warning.

> **Other systems:** Ubuntu 22.04 LTS and Debian 12 or 13 should also work, but are not tested yet. Older versions no longer receive security updates and are not supported.

## 1. Prepare the server

The examples show the Hetzner Cloud Console; with other providers the settings have similar names.

1. **Create a server** with Ubuntu 24.04.

   Do you plan to use more than one machine? Create a private network under *Networks* and attach the server to it **before** you install. The installation detects the network by itself.

2. **Create a firewall** (*Firewalls*, *Create Firewall*) and assign it to the server:

   | Direction | Protocol | Port | Source |
   |---|---|---|---|
   | Inbound | TCP | 80 | Anywhere |
   | Inbound | TCP | 443 | Anywhere |
   | Inbound | UDP | 3478 | Anywhere |
   | Inbound | TCP | 3478 | Anywhere |
   | Inbound | UDP | 49152-49407 | Anywhere |
   | Inbound | UDP | 41478 | Anywhere |
   | Inbound | TCP | 22 | Only your own IP address |

   Anywhere means any IPv4 and any IPv6 address. Do not add outbound rules: then outbound traffic is allowed, which the cell needs.

   Do you want [mailboxes](guide/mail.md) on your domain? Then also open inbound TCP 25, 465 and 993 from anywhere. You can add them later.

3. **Set a DNS record** at your domain provider:

   | Name | Type | Value |
   |---|---|---|
   | `*.cell.example.com` | A | Public IPv4 address of the server |
   | `*.cell.example.com` | AAAA | Public IPv6 address of the server, if it has one |

   The A record is enough: all services of the cell live under this domain, for example `console.cell.example.com`. The AAAA record lets devices on IPv6 reach the cell directly; the installation names the address. A wrong AAAA record stops the certificates, as Let's Encrypt checks over IPv6 first.

   A whole domain works too: with `example.com` and the record `*.example.com`, the console is `console.example.com` and mail addresses end in `@example.com`. The cell never serves `example.com` itself, so it and `www.example.com` stay free for a website elsewhere; a record for a single name wins over the wildcard.

## 2. Install the cell

Log in to the server over SSH and run:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

The command downloads the latest release and asks for the domain and the email address. Before it sets anything up, it checks the DNS record and the ports and stops with an explanation if something is missing.

At the end, this appears:

```
  ✓ Cell ready in 18m 40s

  Console     https://console.cell.example.com
  User        admin
  Password    3f9c...
              Shown only now. The first sign-in replaces it.
  Backups     not set up yet: add a target in the console under Backups
  Backup key  9a1b...
              Shown only now. Keep it outside the cell: a restore into a new cell needs it.
```

Write down both values, for example in a password manager. They appear only this once.

> **Important:** Without the backup key, no backup can be restored into a new cell.

## 3. Sign in

1. Open `https://console.cell.example.com`.
2. Sign in as `admin` with the password from step 2.
3. Choose your own password, then set up the second factor with an authenticator app. The sign-in page asks for both the first time.

## 4. Set up backups

Without a backup target, the cell backs up nothing. Set it up before you put data into apps: [Guide: Backups and restore](guide/backups.md). From here on, the [guide](guide/README.md) covers running the cell: [system mail and mailboxes](guide/mail.md), [more machines](guide/machines.md), [people](guide/people.md), [models](guide/models.md).

## Connect devices

Through the mesh, staff members reach the cell from their devices over an encrypted connection.

1. Install Tailscale: [tailscale.com/download](https://tailscale.com/download).
2. Run on the device:

   ```bash
   tailscale up --login-server=https://mesh.cell.example.com
   ```

3. Sign in in the browser with the cell account.

Administrators and members of the group `cell-mesh` are allowed. You manage groups in the console under *Organization*.

## Updates

The same command as for the installation fetches the latest release:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

All settings and data are kept. An update also takes a new IPv6 address of the server, or its first one. You install a specific release with `CELL_VERSION`:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_VERSION=v1.2.3 bash
```

## Watch the cell from outside

The uptime address for a check from outside is in [Guide: Start here](guide/README.md).

## If something goes wrong

If an error occurs, the installation shows the failed step, the reason and the last lines of the log. The full log is in `/var/log/cell-install.log`.

| Message or behavior | Cause and solution |
|---|---|
| `*.cell.example.com has no DNS record` | The DNS record is missing or not active yet. Check the record, wait a few minutes, run again. |
| `ports 80/443 (tcp), 3478 (tcp, udp) or 41478 (udp) ... are taken` | Another program is using the ports, for example a web server or a TURN server. Stop it or use a dedicated server. |
| `Let's Encrypt could not check auth...` (step *Login page*) | Port 80 does not reach the server from the internet, so Let's Encrypt cannot verify the domain. Check the provider's firewall and the server's own (ufw, nftables rules that drop forwarded traffic), then run the installation again: it requests the certificate at once. |
| SSH connection dropped during the run | The run goes on. Follow it with `sudo tail -f /var/log/cell-install.log`. A second run started meanwhile stops with "another installation is running". |
| New machine does not appear | It is not in the private network of the first machine, or, over public addresses, the firewall blocks the ports between the machines. |
| Mail or the backup target do not work | See [Guide: Mail and mailboxes](guide/mail.md) and [Guide: Backups and restore](guide/backups.md). |
| Initial password not written down | On the server: `sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' \| base64 -d` (valid until the first sign-in replaces it) |
| The first start fails (Kubernetes or its network does not come up) | The cell was set up with IPv6 and keeps that on every run. Remove Kubernetes with `sudo /usr/local/bin/k3s-uninstall.sh`, then run the installation again with `CELL_IPV6=0` for a cell with IPv4 only. |
| `IPv6 is switched off in this machine's kernel` or `on this machine` | The cell runs IPv6 inside, also without an IPv6 address. Switch it on as the message says, or install with `CELL_IPV6=0`. |
| `*.cell.example.com AAAA points to ...` or `has an AAAA record, but this machine has no IPv6 address` | Set the AAAA record to the address the message names, or remove it. Let's Encrypt checks over IPv6 first, so a wrong record stops the certificates. |
| The server got another address (a move, a new lease from the router) | Wait about 10 minutes: the cell notices and takes the new address by itself. With a domain of your own, set the DNS records the mail to the admins names. Follow it with `sudo journalctl -u cell-address`. An address you set yourself (`CELL_INGRESS_IP`, `CELL_PUBLIC_IP`) to something other than what the server finds stays: run the installation again with the new one. If other machines joined the cell, give the first one a fixed address in their network. |
| Backup key not written down | On the server: `sudo k3s kubectl -n cell-system get secret backup-target -o jsonpath='{.data.password}' \| base64 -d` |

You can run the installation again at any time; it changes only what is missing.

## Reference

### Ports

| Port | From | Purpose |
|---|---|---|
| 80/TCP | Internet | Let's Encrypt verifies the domain; redirect to HTTPS |
| 443/TCP | Internet | Console, sign-in, API, all apps, mesh |
| 3478/UDP, 3478/TCP | Internet | The cell's TURN server: calls in apps that declare `needs.turn` get through NATs (E-252) |
| 49152-49407/UDP | Internet | The TURN server's relay ports |
| 41478/UDP | Internet | Mesh: direct connections between devices and cell |
| 53/UDP, 53/TCP | Internet | Only on the cell that runs the naming service for others (`CELL_NAMES_ZONE`): its DNS servers answer for the zone, on the first machine and on a second machine with a public address (E-443), and outside copies fetch the zone there (E-452) |
| The ports above over IPv6 | Internet | Once the server has an IPv6 address: the same ports to it. A provider's firewall rule for "any IPv6" covers it |
| 25/TCP outbound | The cell to the internet | The cell's own mail server delivers mail; many providers open it only on request |
| 25/TCP | Internet | Only for mailboxes: other mail servers deliver mail to the cell |
| 465, 993/TCP | Internet | Only for mailboxes: mail apps send (465) and read (993) mail, both with TLS |
| Ports of apps | Internet | Only what an app declares (`access.ports`) and an admin approved; the app's page names each one. A firewall of your provider in front of the machine must let them through as well |
| 6443, 5001/TCP, 51820/UDP | Other machines of the cell only | Traffic between the machines (private network or public addresses). Never open to the internet. |

### Settings

For an installation without prompts, for example from a script, set settings as environment variables before `bash`:

```bash
curl -fsSL https://get.eigen-platform.com |
  CELL_DOMAIN=cell.example.com CELL_ACME_EMAIL=ops@example.com bash
```

The installation saves them in `/etc/cell/install.env`; later runs do not need them again.

| Variable | Meaning | Default |
|---|---|---|
| `CELL_VERSION` | Release that is installed | the latest |
| `CELL_DOMAIN` | Domain of the cell | asked for |
| `CELL_ACME_EMAIL` | Email for Let's Encrypt | asked for; empty: self-signed certificates |
| `CELL_INGRESS_IP` | Public address of the cell | address of the default route |
| `CELL_NODE_IP` | Address for traffic between the machines | address in the private network, otherwise `CELL_INGRESS_IP` |
| `CELL_IPV6` | `0` installs a cell with IPv4 only, for good; only the first installation reads it (E-432, E-435) | `1`: IPv6 too, also before the server has an IPv6 address |
| `CELL_INGRESS_IP6` | IPv6 address of the cell; `none` for none | the server's stable IPv6 address from the internet; the cell follows it within minutes when it changes (E-453) |
| `CELL_PUBLIC_IP` | Where devices reach the cell, when a router in front of it forwards ports to `CELL_INGRESS_IP` (1:1 NAT); apps announce it for their ports (E-214), and a name from the naming service points to it (E-449) | `CELL_INGRESS_IP` |
| `CELL_BACKUP_S3_*` | Backup target already at installation (`ENDPOINT`, `REGION`, `BUCKET`, `ACCESS_KEY`, `SECRET_KEY`); on a later run another target goes through the same check and switch as one set in the console, and the run waits for it | none, set it up in the console |
| `CELL_BACKUP_S3_PRIVATE_NETWORK` | `true` allows an `http://` endpoint, only with a private IP address as its host (no host name); otherwise the endpoint must be `https://` | `false` |
| `CELL_BACKUP_PASSWORD` | Backup key; a later run with another one stops, the key encrypts the backups | generated |
| `CELL_LLM_API_KEY` | Anthropic key for the model gateway; set, it replaces the providers on every run with one named `anthropic` (E-280) | without it: an admin sets a provider in the console (Organization, Models); until then agent tasks wait |

### Backup target through the API

The console uses the same interface as scripts and AI agents. Give a script or an agent an account of its own: in the console under *Organization*, create a machine account, for example `backup-bot`, in the group `cell-admins`. The console shows its app password once. People get no app password: they sign in with their own password and second factor. The app password is exchanged for an access token, which is used to set the target:

```bash
curl -fsS https://auth.cell.example.com/realms/cell/protocol/openid-connect/token \
  -d grant_type=password -d client_id=cell-api -d 'scope=openid profile' \
  -d username=backup-bot -d password=<app password>
# access_token from the response:
curl -fsS -X PUT https://api.cell.example.com/v0/backup-target \
  -H 'Authorization: Bearer <access_token>' -H 'Content-Type: application/json' \
  -d '{"endpoint": "https://fsn1.your-objectstorage.com", "region": "fsn1",
       "bucket": "<bucket>", "accessKey": "<access key>", "secretKey": "<secret key>"}'
```

`GET /v0/backup-target` shows the target and the result of the test. The full description of the API is at `https://api.cell.example.com/openapi.yaml`.
