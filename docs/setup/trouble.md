---
title: "If the installation stops"
summary: "What each message means and what to do."
order: 7
---

First run the same command again. It goes on where it stopped, and nothing breaks. The full log is in `/var/log/cell-install.log`.

## Domain

<details>
<summary>"leads nowhere yet"</summary>

The DNS record is missing or not active yet. [Check it](domain.md#check-it), wait a few minutes, run again.

</details>

<details>
<summary>"leads to another server"</summary>

The record holds another address. Change it to your server's. Is a proxy or CDN switched on for the record? Turn it off.

</details>

<details>
<summary>The AAAA record leads elsewhere</summary>

Change it to the server's IPv6 address, or delete it.

</details>

## Certificates

<details>
<summary>"Let's Encrypt could not check"</summary>

Port 80 does not reach your server. Open it at your [provider's firewall](server.md#open-the-ports), and on the server itself if you use ufw.

</details>

## Server

<details>
<summary>"ports are taken by another program"</summary>

Something else runs on the server, often a web server. Stop it, or take an empty server.

</details>

<details>
<summary>Too little memory or disk</summary>

Take a bigger server. 8 GB of memory and 40 GB of disk are the minimum.

</details>

<details>
<summary>"another installation is running"</summary>

It goes on from before. In a terminal the same command shows it.

</details>

<details>
<summary>"did not start"</summary>

The message names the service and the reason. Run the command again; it waits as long as services keep coming up.

</details>

<details>
<summary>"IPv6 is switched off"</summary>

Switch it on as the message says. Or install without it, which cannot be changed later:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

</details>

## From your own computer

<details>
<summary>"does not let … in"</summary>

The user or the password is wrong, or the server takes keys only. Name yours with `--identity ~/.ssh/my-key`.

</details>

<details>
<summary>"has another fingerprint"</summary>

Another machine answers at this address, or the server was set up anew. Compare with what your hoster shows before you go on.

</details>

<details>
<summary>"does not answer on port 22"</summary>

The address is wrong, the server is off, or a firewall keeps SSH out.

</details>

## Account

<details>
<summary>The link is lost or ran out</summary>

Run the installation again. It shows a new one until somebody has an account.

</details>

<details>
<summary>Nobody can sign in any more</summary>

The account `admin` is the way back in. This shows its one-time password on the server:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

Sign in as `admin`, then [help your own account](../guide/account-help.md).

</details>

## The server is lost

With the emergency sheet: [do what it says](../guide/lost-cell.md).

<details>
<summary>There is no emergency sheet</summary>

You need the backup key and the login of the storage that holds the backups. Without the key nobody can read them. [Install](install.md) on the new, empty server and type `backup` where it asks for the domain. People, settings and apps [come back by themselves](../guide/lost-cell.md).

</details>

<details>
<summary>The same without questions, for scripts and AI</summary>

With your values:

```bash
(umask 077; cat > /root/cell.env) <<'END'
CELL_DOMAIN=cell.example.com
CELL_MOVE_IN=backups
CELL_BACKUP_PASSWORD=<backup key>
CELL_BACKUP_SFTP_HOST=<server>
CELL_BACKUP_SFTP_USER=<user name>
CELL_BACKUP_SFTP_PASSWORD=<password>
END
curl -fsSL https://get.eigen-platform.com | CELL_SETTINGS_FILE=/root/cell.env bash
```

For another storage, replace the three lines with `SFTP`:

| Storage | Lines |
|---|---|
| S3 | `CELL_BACKUP_S3_ENDPOINT`, `_REGION`, `_BUCKET`, `_ACCESS_KEY`, `_SECRET_KEY` |
| WebDAV | `CELL_BACKUP_WEBDAV_URL`, `_USER`, `_PASSWORD` |
| Network drive (SMB) | `CELL_BACKUP_SMB_HOST`, `_SHARE`, `_USER`, `_PASSWORD` |
| SFTP with an SSH key | `CELL_BACKUP_SFTP_KEY_FILE` instead of `_PASSWORD` |

</details>

## Start over

A failed installation does not need this: run the same command again. This removes everything from the server for good, data included. Look first with `hostname -I` whether you are on the right one:

```bash
sudo cell-remove --purge
```

## Still stuck

Give your AI the last lines of the log and this page, or [open an issue](https://github.com/eigen-hq/eigen-platform/issues). Look through the lines first and take out what is private.
