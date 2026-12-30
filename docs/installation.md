# Install a cell

This guide sets up a cell on your own server. Afterwards you can reach the console at `https://console.<your domain>` and install apps.

Duration: about 15 minutes, of which the installation itself takes about 5.

## Overview

1. [Check the requirements](#requirements)
2. [Prepare the server](#1-prepare-the-server)
3. [Install the cell](#2-install-the-cell)
4. [Sign in](#3-sign-in)
5. [Set up backups](#4-set-up-backups)

A program that sets up cells for others needs no person at all: [Install without a person](#install-without-a-person).

Afterwards, the [guide](guide/README.md) takes over: it is for the people who run the cell, by task (your own assistant, people, apps, backups, machines, mail, models, agents), and the cell's agents and assistants answer from it with the cell's own addresses. Devices in the mesh: [below](#connect-devices).

## Requirements

| | Required |
|---|---|
| Server | Freshly installed, with root access over SSH |
| Operating system | Ubuntu 24.04 LTS (recommended) |
| Processor | x86_64, 4 cores (at least 2) |
| Memory | 16 GB (at least 8). On 8 GB the platform takes most of it: little room stays for apps, and the malware scan, voice input and reading aloud wait until a second machine brings room. The cell decides that by itself; there is nothing to set |
| Disk | 80 GB (at least 40) |
| Domain | A domain or subdomain for which you can set DNS records, for example `cell.example.com` |
| Backup target | An S3 bucket outside the server, for example Hetzner Object Storage. You set it up in the console after the installation. |

**IPv6.** Every cell runs IPv6 from its installation on, also on a server that has no IPv6 address yet. Once a machine gets one, from the provider or the office router, the cell uses it without a new installation: within minutes apps reach the devices in your network at their IPv6 addresses and the internet over IPv6, and with the next update (the same command, see Updates) the cell answers on the server's IPv6 address from outside. The machines still talk to each other over IPv4, so their network needs nothing more. IPv6 must only be switched on in the server's system, which it is by default; the installation says what to change if it is not. `CELL_IPV6=0` installs a cell with IPv4 only, for good.

The installation and the join command check the memory, the free disk and the system before they start and say in plain words what is missing. A joining machine needs at least 2 GB of memory and 15 GB of free disk. A system other than Ubuntu 24.04 or 26.04 gets a warning.

**The sandbox.** Every machine gets gVisor, the sandbox that people's own apps and all image builds run in ([personal apps](guide/personal-apps.md)). The installation downloads it, checks it against its checksum and tries it on the machine; an update brings it to machines already in the cell, without restarting what runs. It needs no setting and no virtual machines. If it does not run on a machine, the installation stops and says so.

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

3. **The DNS record.** The installation shows it and waits until it is there, so you can leave this until then. To set it now, at your domain provider:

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

It asks one thing: the domain. Then it shows the DNS record to set, waits until it is there, for up to an hour, and goes on by itself. Behind a proxy or a router the record leads to that one's address: press Enter to go on. A terminal set to German gets all of it in German.

```
  Installing the cell  v0.8.0

  Which domain should your cell have?
  For example cell.example.com. To restore a lost cell, paste the code from
  its emergency sheet.

  > cell.example.com

  Add this at your domain provider:

    Type    Name                 Value
    A       *.cell.example.com   203.0.113.10

  ✓ Domain                                   1m 12s
  ✓ Server                                   48s
  ✓ Storage and databases                    31s
  ✓ Security and sign-in                     40s
  ✓ Apps and agents                          12s
  ✓ Starting everything                      55s
  ✓ Finishing up                             3s

  ✓ Your cell is ready  4m 21s

  Open this link and create your account:

  https://console.cell.example.com/welcome#LPUnRrPeVC4cf7cAy7gBnUEc-0X8x5zY

  It works for 7 days. Whoever opens it first runs the cell.
```

If it stops, run the same command again: it goes on where it stopped. Everything it does stands in `/var/log/cell-install.log`.

### Bring a lost cell back

Run the same command on a new server and paste the code from the emergency sheet where it asks for the domain. The domain, the place of the backups and the key come from the code; the installation stops if the lost cell still answers, waits up to an hour for the DNS record to point to the new server, and brings accounts, settings and apps back. Without a terminal, set `CELL_RECOVERY_CODE` to the code.

## 3. Sign in

1. Open the link from step 2, on this computer or on any other.
2. Say who you are: your name and your mail address. The cell makes an account in your name, which runs the cell.
3. Set up the second factor with an authenticator app on your phone, and choose your password. The sign-in page asks for both this first time.
4. The console opens with the [setup](guide/start.md): say what your company does, and the cell sets up the apps that fit. Meanwhile it asks for the logins it needs from you (AI, backups, mail), and for your people.

The link is like a key to the empty cell: give it to nobody else. It works until someone has signed in who runs the cell, so a closed tab or a wrong mail address is no harm: open it again. After that it opens nothing. If it ran out or got lost, run the installation again: it shows a new one.

## 4. Set up backups

The setup asks for the backup target. Without one, the cell backs up nothing. Set it up, and save the emergency sheet the console offers then: it holds the backup key, without which no backup comes back into a new cell ([Guide: How backups keep your data safe](guide/how-backups.md)). Do both before you put data into apps: [Guide: Backups and restore](guide/backups.md). From here on, the [guide](guide/README.md) covers running the cell: [system mail and mailboxes](guide/mail.md), [more machines](guide/machines.md), [people](guide/people.md), [models](guide/models.md).

## Install without a person

For a program that sets up cells: one file with the settings and one command, on a fresh machine of any provider. It asks nothing, says in a form a program reads how it went, and mails the first person their invite. The program around it (renting the machine, DNS, an order) is yours; this section is what you can rely on.

### What you need

| | |
|---|---|
| Machine | As under [Requirements](#requirements): a fresh Ubuntu 24.04 LTS with 4 cores, 16 GB of memory (at least 8) and 80 GB of disk, a public IPv4 address of its own, root, and a way to leave one file on it and run one command at the first start (cloud-init, a first-boot script, or SSH once) |
| Network | The inbound ports of the [firewall table](#1-prepare-the-server). Outbound everything, at least DNS, 80, 443 and the port of your mail server. The cell needs no outbound port 25 for this |
| Address | One of the two ways under [The address](#the-address) |
| Mail server | Any SMTP server that takes mail for the cell, with TLS and a login: the invite goes out through it, later the warnings to the admins. Use port 587 or 465; many providers block 25 |
| Backup target | Optional: an S3 bucket of this cell alone, and the backup key, which you make and keep. Without the key no backup comes back |

Give every cell logins of its own (mail, bucket, model key), so that you can take one away without touching another cell.

### The file and the command

The settings file holds one `KEY=VALUE` per line, with the variables of the [settings table](#settings); lines that start with `#` are comments. Only root may own and read it (mode 0600), or the installation refuses it. It is read, never run, and an unknown key is refused. The command is the usual one, told where the file is:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_SETTINGS_FILE=/root/cell.env bash
```

With cloud-init, at any provider that takes user data:

```yaml
#cloud-config
write_files:
  - path: /root/cell.env
    permissions: "0600"
    content: |
      CELL_DOMAIN=cell.example.com
      CELL_ACME_EMAIL=ops@example.com
      # The first person: gets an admin account and the invite
      CELL_ADMIN_NAME=Anna Example
      CELL_ADMIN_EMAIL=anna@example.com
      # The mail server the cell sends through
      CELL_MAIL_HOST=smtp.example.com
      CELL_MAIL_USERNAME=cell-42
      CELL_MAIL_PASSWORD=<password>
      CELL_MAIL_FROM=cells@example.com
      # Backups from the first day
      CELL_BACKUP_S3_ENDPOINT=https://s3.example.com
      CELL_BACKUP_S3_REGION=eu-1
      CELL_BACKUP_S3_BUCKET=cell-42
      CELL_BACKUP_S3_ACCESS_KEY=<access key>
      CELL_BACKUP_S3_SECRET_KEY=<secret key>
      CELL_BACKUP_PASSWORD=<backup key, keep a copy>
      # Only if you host the cell for a customer: the hosting profile
      CELL_PLAN_NAME=Example Hosting
      CELL_PLAN_URL=https://example.com/account
      # and, if it may book more machines with you
      CELL_BOOKING_URL=https://example.com/api/cell
      CELL_BOOKING_TOKEN=<token of this cell>
      CELL_SUPPORT_NAME=Example Hosting support
      CELL_SUPPORT_EMAIL=support@example.com
      # Where the cell reports how far it is
      CELL_RESULT_URL=https://example.com/cells/42/result
      CELL_RESULT_TOKEN=<token of this cell>
runcmd:
  - |
    export CELL_SETTINGS_FILE=/root/cell.env
    for pause in 60 300 0; do
      curl -fsSL --retry 5 -o /root/get.sh https://get.eigen-platform.com && bash /root/get.sh
      # 0: ready. 2: a setting or the machine is wrong, trying again cannot help.
      case $? in 0 | 2) break ;; esac
      sleep $pause
    done
    rm -f /root/get.sh
```

**Secrets.** They are in no log, no command line and no file others may read, and the installation deletes the settings file once the cell is ready; after a failure it stays, so the same command goes on. The first password and the backup key are never printed where the output is no terminal. What you put into user data also stays with your provider, and on the machine in cloud-init's own copy (root only), for as long as the machine lives. Where that matters, leave the file out of the user data and have the machine fetch it once from you, with a token that works one time:

```yaml
runcmd:
  - umask 077 && curl -fsS -H "Authorization: Bearer <one-time token>" -o /root/cell.env https://example.com/cells/42/settings
```

### The address

| | A name of yours | A name from a naming service |
|---|---|---|
| Settings | `CELL_DOMAIN`, `CELL_ACME_EMAIL` | `CELL_NAME`, `CELL_NAMES_URL`, `CELL_NAMES_KEY`, `CELL_ACME_EMAIL` |
| DNS | You set `*.<domain>` A to the machine's public IPv4 address, and AAAA to its IPv6 address if it has one. At the best before the machine starts; the installation waits 15 minutes for the A record. Remove old records of the same name first, and keep the zone's negative TTL (the last number of its SOA record) at a minute or two, or a name asked for too early stays unknown for that long | Nothing: the machine registers itself and gets `<name>-<6 characters>.<zone>`. The result names the address |
| Certificates | By HTTP-01, so ports 80 and 443 must reach the machine: one per service and app, about 8 at the installation | By DNS-01, without an open port: one for the whole cell, its services and apps, so the installation waits for one |

**Many cells under one domain.** Let's Encrypt gives out 50 new certificates a week for one registered domain, all cells below it and all accounts together; renewals do not count. With one for each cell that has a name from the naming service, that is fifty new cells a week (a cell installed again counts again), and an installation over the limit ends with `retry: true` and the time from which it works again. For more, ask Let's Encrypt for a higher limit for the domain, some weeks ahead ([form](https://isrg.formstack.com/forms/rate_limit_adjustment_request)). An entry in the Public Suffix List would give every cell a limit of its own, but the list takes no entry made for that reason and usually none for a small service. A company with a domain of its own has the 50 to itself.

### The result

`/var/lib/cell/install.json` (root only) says how far the installation is, from its first second on and replaced as a whole at every step. With `CELL_RESULT_URL` the cell also sends the same JSON there with `POST` and `Authorization: Bearer <CELL_RESULT_TOKEN>`, at every step and at the end; answer with any 2xx. An address that does not answer never stops the installation, and the last report is tried for a minute.

```json
{
  "state": "failed",
  "release": "v1.2.3",
  "startedAt": "2026-12-11T10:00:00Z",
  "updatedAt": "2026-12-11T10:00:24Z",
  "domain": "cell.example.com",
  "console": "https://console.cell.example.com",
  "error": {"step": "Mail server smtp.example.com", "message": "the mail server smtp.example.com:587 does not work (CELL_MAIL_*): it refuses the login: 535 authentication failed", "retry": false},
  "steps": [{"name": "DNS record", "state": "done", "seconds": 1}, {"name": "Installer tools", "state": "done", "seconds": 19}, {"name": "Mail server smtp.example.com", "state": "failed"}]
}
```

| Field | Meaning |
|---|---|
| `state` | `installing`, `ready` (the cell answers and the invite went out) or `failed` |
| `error` | Only with `failed`: the step, the cause in a sentence or two for a person, and `retry`: `true` when the same run can work later (a download, DNS, a certificate), `false` when a setting or the machine has to change first |
| `invite` | Only with `ready` and `CELL_ADMIN_EMAIL`: `email`, `username` and `expiresAt`. Never the link: it signs in as that person |
| `moveIn` | Only with `CELL_MOVE_IN`: `folder`, the export the cell brings in. With `ready` its people are here; the apps go on coming in after it |
| `steps` | The steps so far, with their seconds, the last one `running` or `failed`. Show the names, do not build on them: a release may change them |

The command ends with 0 (`ready`), 2 (`failed` with `retry: false`) or another number (`failed` with `retry: true`). Run it again after a failure: it goes on where it stopped. A machine that has reported nothing 15 minutes after its start never got as far as the installation, and one that reports neither `ready` nor `failed` for 90 minutes is stuck: delete it and start with a new one. Before `ready` nobody has worked in the cell, so a new machine is always a clean start.

### The first person

`CELL_ADMIN_EMAIL` gets an account with the admin role and the invite, as the last step, so the link leads to a cell that works. The username is the part before the @. The link works for 7 days; while they have not signed in, the cell sends a new one when the old one ends, four in all. To send one again, or to another address, run the command again with `CELL_ADMIN_EMAIL` set. If the mail does not arrive, the link for the first account makes the same one: it lies in the cell, only root on the machine can read it (see [below](#if-something-goes-wrong)), and it is gone once they are in.

From here on the cell runs itself. Nothing of the installation keeps an access to it.

### A company that brings its cell along

The new cell can bring everything in from the old one while it installs (E-650). The company takes the final export on the old cell (Backups, **Move to a new server**); then the new machine starts with these settings beside the usual ones:

| | |
|---|---|
| Export | `CELL_MOVE_IN=newest` takes the newest complete export of the same domain, at most a day old; the name of an export's folder takes that one |
| Backup target | `CELL_BACKUP_S3_*` of the target that holds the export |
| Address | With a domain of the company: `CELL_DOMAIN`, and its record moves to the new machine after the final export. With a name from the naming service: the four lines of the `names.env` the admin downloaded (`CELL_NAMES_URL`, `CELL_NAMES_LABEL`, `CELL_NAMES_DOMAIN`, `CELL_NAMES_TOKEN`), without `CELL_DOMAIN` and `CELL_NAME`. They are secret: whoever has them points the name |
| First person | `CELL_ADMIN_EMAIL` with the address they had on the old cell. Their account comes along and keeps everything; not an address on the cell's own mail server, whose mailbox opens only after the first sign-in |

The installation waits up to 10 minutes until the people are in and is `ready` once the first person is invited. If the export is missing or too old, it fails with `retry: true` and the reason, and nobody is invited: run it again once the export is there. After `ready` the apps come in one by one. Then everyone else gets their invite, and the admins a mail that says what came, what is missing and who needs a one-time password.

### Let a cell book machines

A cell that runs short asks its host for one more machine: an admin presses **Add a machine**, or the cell does it itself within a budget somebody set (E-660, E-661). The cell always asks and the host only answers, so the host needs no access to the cell. With `CELL_BOOKING_URL` and `CELL_BOOKING_TOKEN` set, the cell makes these calls below that address, with JSON both ways and `Authorization: Bearer <token>`. Sizes of memory and disk are in bytes, prices a month with a currency of ISO 4217.

| Call | What the cell sends | What the host answers |
|---|---|---|
| `POST /bookings` | `need` (`memory`, `cpu`, `disk`: the least the machine should bring, 0 for no matter) and `return` (the page of the console to lead back to) | 201 with `id`, `url`, `expiresAt` and `machine` (`memory`, `cpu`, `disk`, `price`, `currency`): the machine you recommend. `url` is your page where somebody buys it, https and on the same host as `CELL_PLAN_URL` |
| `POST /bookings` | `need`, `request` (a name for this order) and `withinBudget: true` | 201 as above without `url`, and the machine is bought. 409 when it is beyond the budget or there is none. The same `request` again is the same order, never a second one |
| `POST /budget` | `return` | 201 with `id`, `url`, `expiresAt`: your page where somebody sets the budget |
| `DELETE /budget` | | Any 2xx: the budget is over. What was bought stays |
| `GET /machines` | | `machines`, each with `id`, `booking`, `name`, `state`, `memory`, `cpu`, `disk`, `price`, `currency` and, where something is wrong, `problem` (one sentence for people). Where you have them: `offer` (a machine to compare with, as `machine` above), `files` (what the plan includes for files, such as `500Gi`) and `budget` (`limit`, `used`, `currency`) |
| `PUT /machines/<id>/join` | `script`, `key`, `expiresAt` | Any 2xx. Start the machine now, and run on it, as root: `export CELL_JOIN_KEY=<key>; curl -fsSL <script> \| bash` |
| `PUT /ports` | `ports`: every port apps have open besides the cell's own, such as `["25565/tcp", "5060/udp"]`; the whole list each time, an empty one for none | 200 with `open`: the ones of them your firewall lets through by now. 404 when nothing of yours stands in front of the machines |
| `PUT /machines/<id>/state` | `state`: `joining`, `joined` or `left` | Any 2xx, also for a state you know already. From `joining` on, never start it anew. After `left`, delete it and stop charging |

The states of a machine: `booked` (bought, and waiting for the key), `starting` (you have the key and set it up), `failed` (you look after it) and `ended` (nobody pays for it any more). `name` is the machine's host name and becomes its name in the cell, so it has to be new there. A start that failed goes back to `booked`, and the cell sends a fresh key once the old one is nearly over.

- The cell takes in only machines of a booking it asked for, one after another. A key works for one machine and one hour.
- The new machine and the first one reach each other on TCP 6443 and UDP 51820, open to each other only ([Ports](#ports)).
- The cell asks every 15 seconds while something is on its way, otherwise once an hour.
- The ports are the firewall in front of every machine of the cell (E-720). The cell sends the list when it changes and once an hour, and every minute while one is missing in your answer; until then the console says that the port is opening. Close what is no longer in the list. The ports in [Ports](#ports) that the cell uses itself are never in it: keep those open from the start, the ones for mailboxes too. Leave out what no app may have open, such as SSH: the cell never sends it, and your firewall is the last to say so.
- A machine that only stopped answering is never reported as `left`. Do not delete one for another reason: its data goes with it.

### Hand a hosted cell over

When the company moves away, the plan in its console walks it through and ends with ending the plan at the host. Delete the machines only then, once the company's address no longer leads to them.

When the company keeps the machine and only the host leaves, run the installation once more on the server:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_HOSTING=none bash
```

It takes the hosting profile, what was booked and the host's support account out of the cell. At its end it lists what may still be the host's: the SSH keys that open the machine, the backup target and the mail server the cell sends through. Set new ones for those before the host ends its logins.

## Connect devices

Through the mesh, staff members reach the cell from their devices over an encrypted connection.

1. Install Tailscale: [tailscale.com/download](https://tailscale.com/download).
2. Run on the device:

   ```bash
   tailscale up --login-server=https://mesh.cell.example.com
   ```

3. Sign in in the browser with the cell account.

The mesh sleeps while no device is in it (E-1468). The first device wakes it and waits up to a minute.

Administrators and members of the group `cell-mesh` are allowed. You manage groups in the console under *Organization*.

## Updates

A cell takes new releases by itself, at night in its update window, and goes back to the one before when the console, the sign-in or an app does not come back ([Guide: Keep apps up to date](guide/updates.md)). Joined machines follow. The timer `cell-update` on the first machine does it; `sudo journalctl -u cell-update` says what it did. What the new release and the way back need is downloaded before anything changes, so an outage of the internet later on stops neither, and one before it only moves the update. An update that did not finish goes on by itself: at once after a power cut, an hour later when somebody stopped it.

A cell on a release before this came (v0.5.0 and older) needs the command of the installation once more, which also takes a release at once on any other:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

All settings and data are kept. An update also takes a new IPv6 address of the server, or its first one. The command never goes back to an older release than the cell runs, so it is also safe for changing a setting later. You install a specific release with `CELL_VERSION`:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_VERSION=v1.2.3 bash
```

Two settings decide which releases a cell takes: `CELL_UPDATES=early` for a cell that gets each one before the others, and `CELL_REPO` for one that follows a repository of your own.

A cell with a host (`CELL_BOOKING_URL`) tells it every hour, and right after an update, which release runs: `POST <CELL_BOOKING_URL>/result` with `Authorization: Bearer <CELL_BOOKING_TOKEN>`, in the form of [the result](#the-result) with `state`, `release`, `early`, `healthy` (the platform's own checks pass), `held` (an admin holds the release), `from` (the release before the last update) and `wentBack` (`release` and `error` of an update that did not work). It says nothing about the company's apps, people or data. A host that answers 404 is left alone.

### For whoever publishes releases

Before the tag, `make malware-index` brings the list of malicious packages in the platform's image up to date (E-1228), so a new cell has little to catch up on. `make release VERSION=vX.Y.Z` signs and publishes the tag once its update test passed (workflow `update-test`), as a pre-release: only cells with `CELL_UPDATES=early` take it. The workflow `releases` asks the address in `RELEASE_VERDICT` right after that and every hour, `GET <address>/<version>`, and expects `{"verdict": "go", "why": "..."}`: `go` makes the release the latest, which every cell and every new installation takes, `stop` puts the one before back, `wait` and no answer change nothing. `URGENT="closes a hole in the sign-in" make release ...` lets the cells take it in their next window. Nothing else is done by hand; to give a release to everyone without that address, mark it as the latest on GitHub. The last look is the workflow `first-test` with `published`: it types the command from the website into an empty machine.

## Remove the cell

On the server:

```bash
sudo cell-remove
```

It asks what should go, says what it removes and waits for a typed word:

| | Goes | Stays |
|---|---|---|
| `--keep-data` (recommended) | What runs: Kubernetes' processes, the cell's services, firewall rules and settings, the packages the installation added | The data, the accounts and the settings, on the machine |
| `--purge` | That, the data on every machine of the cell and every file of it | The backups and exports at their storage |
| `--purge-backups` | That, and the backups, the exports and the copies in other places, which go first | Nothing |

With `--yes` it asks nothing; alone, `--yes` keeps the data. It ends by checking the machine and saying that nothing of the cell is left, or what is. `sudo cell-remove --check` only looks. The console does the same under Backups ([Guide: Stop or delete the cell](guide/end-the-cell.md)).

After `--keep-data`, run the installation again on the same machine: it finds the kept data and brings the cell back with it, on the newest release. Without the kept data, delete it first (`sudo cell-remove --purge`).

To leave with everything, take a complete export first ([Guide: Move the whole cell to a new server, or leave for good](guide/move-or-leave.md)).

## Watch the cell from outside

The uptime address for a check from outside is in [Guide: Start here](guide/README.md).

## If something goes wrong

If an error occurs, the installation shows the failed step, the reason and the last lines of the log. The full log is in `/var/log/cell-install.log`.

| Message or behavior | Cause and solution |
|---|---|
| `*.cell.example.com has no DNS record` | The DNS record is missing or not active yet. Check the record, wait a few minutes, run again. |
| `ports 80/443 (tcp), 3478 (tcp, udp) or 41478 (udp) ... are taken` | Another program is using the ports, for example a web server or a TURN server. Stop it or use a dedicated server. |
| `Let's Encrypt could not check auth...` (step *Login page*) | Port 80 does not reach the server from the internet, so Let's Encrypt cannot verify the domain. Check the provider's firewall and the server's own (ufw, nftables rules that drop forwarded traffic), then run the installation again: it requests the certificate at once. |
| `Let's Encrypt gave no certificate for *...` (step *Login page*, a name from a naming service) | Let's Encrypt checks a record the naming service writes for the cell, and the check failed. Run the installation again: it requests the certificate at once. If it stops there again, the naming service does not write the record: tell whoever runs it. |
| `... did not start: 3 of 4 services are ready, and no other became ready for 10 minutes` | The message says which service is not ready and why. The installation waits as long as services keep getting ready, however slow the machine. Run it again: it keeps what is done and goes on there. |
| SSH connection dropped during the run | The run goes on. Follow it with `sudo tail -f /var/log/cell-install.log`. A second run started meanwhile stops with "another installation is running". |
| New machine does not appear | It is not in the private network of the first machine, or, over public addresses, the firewall blocks the ports between the machines. |
| Mail or the backup target do not work | See [Guide: Mail and mailboxes](guide/mail.md) and [Guide: Backups and restore](guide/backups.md). |
| The link for the first account is lost, ran out, or the output was no terminal | Run the installation again: it shows a new one while nobody runs the cell in their own name. To read the one the cell has: `sudo k3s kubectl -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' \| base64 -d` |
| Nobody who runs the cell can sign in any more | Every cell has a built-in account `admin` as the way back in. Its one-time password, valid until its first sign-in replaces it: `sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' \| base64 -d`. Then invite yourself again under **Team** and sign out |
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
| Ports of apps | Internet | Only what an app declares (`access.ports`) and an admin approved; the app's page names each one. A firewall of your provider in front of the machine must let them through as well; a host opens them by itself ([Let a cell book machines](#let-a-cell-book-machines)) |
| 6443/TCP, 51820/UDP | Other machines of the cell only | Traffic between the machines (private network or public addresses). Never open to the internet. |

### Settings

For an installation without prompts, set settings as environment variables before `bash`, or put them into a file ([Install without a person](#install-without-a-person)), which is the way for secrets:

```bash
curl -fsSL https://get.eigen-platform.com |
  CELL_DOMAIN=cell.example.com CELL_ACME_EMAIL=ops@example.com bash
```

The installation saves them in `/etc/cell/install.env`; later runs do not need them again.

| Variable | Meaning | Default |
|---|---|---|
| `CELL_VERSION` | Release that is installed; only this goes back to an older one than the cell runs | the latest; with `CELL_UPDATES=early` the newest; never an older one than the cell runs |
| `CELL_UPDATES` | `early`: the cell takes each release before the others, as our own production does (E-750); `default` ends that. Kept until set anew | a release that already ran well elsewhere |
| `CELL_REPO` | The GitHub repository the releases come from, `<owner>/<name>`, for whoever publishes their own. Kept until set anew | `eigen-hq/eigen-platform` |
| `CELL_DOMAIN` | Domain of the cell | asked for |
| `CELL_APPS_DOMAIN` | A second domain for people's own apps (E-500), such as `example-apps.com` for a cell at `cell.example.com`: another registrable domain, not a subdomain of the cell's, so an own app's scripts never see the cell's cookies. Point `*.CELL_APPS_DOMAIN` at the cell; each own app gets a certificate of its own. Until it is set, only admins start own apps; `none` removes a saved one. On a cell that signs its own certificates, set it with the installation: its own authority is made once, for the domains it knows then (E-1446) | none |
| `CELL_ACME_EMAIL` | Email for the account at Let's Encrypt, which needs none | none |
| `CELL_TLS` | `acme`: certificates from Let's Encrypt; `selfsigned`: the cell's own, which every browser warns of | `acme`, for a name no authority knows (`.test`, `.internal`, `.local`) `selfsigned` |
| `CELL_INGRESS_IP` | Public address of the cell | address of the default route |
| `CELL_NODE_IP` | Address for traffic between the machines | address in the private network, otherwise `CELL_INGRESS_IP` |
| `CELL_IPV6` | `0` installs a cell with IPv4 only, for good; only the first installation reads it (E-432, E-435) | `1`: IPv6 too, also before the server has an IPv6 address |
| `CELL_INGRESS_IP6` | IPv6 address of the cell; `none` for none, which later runs keep until one names an address | the server's stable IPv6 address from the internet; the cell follows it within minutes when it changes (E-453) |
| `CELL_PUBLIC_IP` | Where devices reach the cell, when a router in front of it forwards ports to `CELL_INGRESS_IP` (1:1 NAT); apps announce it for their ports (E-214), and a name from the naming service points to it (E-449); `none` removes a saved one, when the router is gone | `CELL_INGRESS_IP` |
| `CELL_CONN_LIMIT` | How many connections one address may hold to the cell's web ports at once (E-1081). Raise it when a large office comes in through one address. Kept until set anew | `2048` |
| `CELL_DNS01_RESOLVERS` | The DNS servers, `<address>:<port>` separated by commas, a cell with a name from the naming service asks when it renews its certificates. For a network that lets DNS out only to its own servers. Kept until set anew | `1.1.1.1:53,9.9.9.9:53` |
| `CELL_BACKUP_S3_*` | Backup target already at installation (`ENDPOINT`, `REGION`, `BUCKET`, `ACCESS_KEY`, `SECRET_KEY`); on a later run another target goes through the same check and switch as one set in the console, and the run waits for it | none, set it up in the console |
| `CELL_BACKUP_S3_PRIVATE_NETWORK` | `true` allows an `http://` endpoint, only with a private IP address as its host (no host name); otherwise the endpoint must be `https://` | `false` |
| `CELL_BACKUP_PASSWORD` | Backup key; a later run with another one stops, the key encrypts the backups | generated |
| `CELL_NAME`, `CELL_NAMES_URL`, `CELL_NAMES_KEY` | Instead of `CELL_DOMAIN`, at the first installation: the name the cell asks a naming service for, the service's address and its registration key. `CELL_NAMES_URL` alone also serves a cell on a domain of its own: the naming service then checks from outside which of the cell's ports reach it (E-538); kept by later runs | none |
| `CELL_NAMES_LABEL`, `CELL_NAMES_DOMAIN`, `CELL_NAMES_TOKEN` | With `CELL_NAMES_URL`, instead of `CELL_DOMAIN` and `CELL_NAME`: the name a cell brings along from its old server, the lines of its `names.env` (E-651). Ignored once the machine has a name | none |
| `CELL_MOVE_IN` | The export the new cell brings in by itself (E-650): `newest`, or an export's folder in the backup target. A later run with the same value does nothing | none |
| `CELL_NAMES_ZONE` | Only on the cell that runs the naming service for others: the domain it gives names under. Its DNS servers answer on port 53 (see Ports); at the domain's registrar, delegate it to `ns1.<zone>` with the cell's address as the glue record, and to a second DNS server: `ns2.<zone>` on a second machine with a public address, or an outside copy (`CELL_NAMES_COPIES`). Kept by later runs | none |
| `CELL_NAMES_COPIES` | Only there: outside DNS servers that hold a copy of the zone, their host names and the addresses to tell of a change, separated by spaces. Their transfer key is in the Secret `names-copies` (E-452). Kept until set anew, empty for none | none |
| `CELL_NAMES_BLOCKED` | Only there: the names (`acme-x1y2z3`, separated by spaces) it takes away from their cells for good (E-453). Kept until set anew, empty for none | none |
| `CELL_NAMES_PORT_CONTROL` | Only on the cell that runs the naming service: host:port of a server known to take port 25, such as any mail provider's MX. It proves the checker of cells' ports gets out on 25 itself; without it a port 25 that does not answer counts as unknown (E-538) | none |
| `CELL_COMPANY_NAME` | The company's name, which apps show (E-544). Set only while nobody decided on one, so a name an admin changed or emptied in the console stays | none: apps use their own |
| `CELL_LANGUAGE` | The language the company reads, `en` or `de` (E-1130): of the first mails to people, before they come by with a browser and a language of their own, of what the agents write to nobody in particular, and of apps that ask for it. Set only while the cell knows none | that of the first admin's browser |
| `CELL_ADMIN_EMAIL`, `CELL_ADMIN_NAME` | The first person: gets an account with the admin role and the invite. Needs a mail server | none: whoever opens the link shown at the end |
| `CELL_MAIL_HOST`, `CELL_MAIL_FROM` | The mail server the cell sends through, and the address its mails come from; checked before anything is installed. Set, it replaces the one set in the console | none, set it up in the console |
| `CELL_MAIL_USERNAME`, `CELL_MAIL_PASSWORD` | The login there | none |
| `CELL_MAIL_PORT`, `CELL_MAIL_TLS` | Its port; `true` when it speaks TLS from the start, `false` for STARTTLS | 587 with STARTTLS; port 465 with TLS from the start |
| `CELL_PLAN_NAME`, `CELL_PLAN_URL` | Hosting profile: who manages the cell's plan, and the https address where; the console links there. Kept until set anew, empty for none | none: the console shows nothing of a plan |
| `CELL_PLAN_BACKUPS` | Hosting profile: `true` when the backup target of `CELL_BACKUP_S3_*` belongs to the plan and ends with it. The company is then asked for a target of its own before it moves (E-651). Kept until set anew, `false` for not | not |
| `CELL_BOOKING_URL`, `CELL_BOOKING_TOKEN` | Hosting profile: where the cell asks its host for one more machine, and the token it shows there, of at least 20 characters and for this cell alone ([Let a cell book machines](#let-a-cell-book-machines)). Kept until set anew, `CELL_BOOKING_URL` empty for none | none: **Add a machine** leads to `CELL_PLAN_URL` |
| `CELL_HOSTING` | `none` hands a hosted cell over: the hosting profile, what was booked and the support account go (E-651) | the profile stays |
| `CELL_SUPPORT_EMAIL`, `CELL_SUPPORT_NAME` | Hosting profile: the support account the cell makes once, locked until an admin lets it in | none |
| `CELL_RESULT_URL`, `CELL_RESULT_TOKEN` | Where the installation reports how far it is, and the token it sends with it | none, only the file on the machine |
| `CELL_SETTINGS_FILE` | A file with these settings, root's alone; deleted once the cell is ready | none |
| `CELL_LLM_API_KEY` | Anthropic key for the model gateway; set, it replaces the providers on every run with one named `anthropic` (E-280) | without it: an admin sets a provider in the console (Organization, Models); until then agent tasks wait |

A host that names a price writes it into the hosting profile, ConfigMap `cell-hosting` in `cell-system`, next to the plan (E-564): `machinePrice` (what one more machine costs a month, such as `9.00`), `machineCurrency` (ISO 4217, such as `EUR`) and `machineDisk` (the disk it brings, such as `160Gi`), all three or none, and only with `CELL_PLAN_URL`. Written with `kubectl patch`, they stay through later runs of the installer. The console shows that price where it compares the ways to more room; without it, it shows none.

A cell with `CELL_BOOKING_URL` reads these three and `fileStorage` from its host instead, and writes them itself.

A host also says there how much room for files the plan includes (E-642): `fileStorage`, such as `500Gi`, the total its cell may keep in the shared storage. Without it the cell takes half of the disk, and never more than 70 % of it, whatever the plan says.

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
