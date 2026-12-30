> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# If the installation stops

What each message means and what to do.

First run the same command again. It goes on where it stopped, and nothing breaks. The full log is in `/var/log/cell-install.log`.

## Domain

**"leads nowhere yet"**

The DNS record is missing or not active yet. [Check it](https://get.eigen-platform.com/docs/setup/domain.md#check-it), wait a few minutes, run again.

**"leads to another server"**

The record holds another address. Change it to your server's. Is a proxy or CDN switched on for the record? Turn it off.

**The AAAA record leads elsewhere**

Change it to the server's IPv6 address, or delete it.

## Certificates

**"Let's Encrypt could not check"**

Port 80 does not reach your server. Open it at your [provider's firewall](https://get.eigen-platform.com/docs/setup/server.md#open-the-ports), and on the server itself if you use ufw.

## Server

**"ports are taken by another program"**

Something else runs on the server, often a web server. Stop it, or take an empty server.

**Too little memory or disk**

Take a bigger server. 8 GB of memory and 40 GB of disk are the minimum.

**"another installation is running"**

It goes on from before. In a terminal the same command shows it.

**"did not start"**

The message names the service and the reason. Run the command again; it waits as long as services keep coming up.

**"IPv6 is switched off"**

Switch it on as the message says. Or install without it, which cannot be changed later:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

## From your own computer

**"does not let … in"**

The user or the password is wrong, or the server takes keys only. Name yours with `--identity ~/.ssh/my-key`.

**"has another fingerprint"**

Another machine answers at this address, or the server was set up anew. Compare with what your hoster shows before you go on.

**"does not answer on port 22"**

The address is wrong, the server is off, or a firewall keeps SSH out.

## Account

**The link is lost or ran out**

Run the installation again. It shows a new one until somebody has an account.

**Nobody can sign in any more**

The account `admin` is the way back in. This shows its one-time password on the server:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

Sign in as `admin`, then [help your own account](https://get.eigen-platform.com/docs/guide/account-help.md).

## The server is lost

With the emergency sheet: [do what it says](https://get.eigen-platform.com/docs/guide/lost-cell.md).

**There is no emergency sheet**

You need the backup key and the login of the storage that holds the backups. Without the key nobody can read them. [Install](https://get.eigen-platform.com/docs/setup/install.md) on the new, empty server and type `backup` where it asks for the domain. People, settings and apps [come back by themselves](https://get.eigen-platform.com/docs/guide/lost-cell.md).

**The same without questions, for scripts and AI**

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

## Start over

A failed installation does not need this: run the same command again. This removes everything from the server for good, data included. Look first with `hostname -I` whether you are on the right one:

```bash
sudo cell-remove --purge
```

## Still stuck

Give your AI the last lines of the log and this page, or [open an issue](https://github.com/eigen-hq/eigen-platform/issues). Look through the lines first and take out what is private.
