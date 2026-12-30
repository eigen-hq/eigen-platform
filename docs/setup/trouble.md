---
title: "If the installation stops"
summary: "What each message means and what to do."
order: 7
---

First run the same command again. It goes on where it stopped, and nothing breaks. The full log is in `/var/log/cell-install.log`.

## Domain

**"leads nowhere yet"**: the DNS record is missing or not active yet. [Check it](domain.md#check-it), wait a few minutes, run again.

**"leads to another server"**: the record holds another address. Change it to your server's. Is a proxy or CDN switched on for the record? Turn it off.

**The AAAA record leads elsewhere**: change it to the server's IPv6 address, or delete it.

## Certificates

**"Let's Encrypt could not check"**: port 80 does not reach your server. Open it at your [provider's firewall](server.md#open-the-ports), and on the server itself if you use ufw.

## Server

**"ports are taken by another program"**: something else runs on the server, often a web server. Stop it, or take an empty server.

**Too little memory or disk**: take a bigger server. 8 GB of memory and 40 GB of disk are the minimum.

**"another installation is running"**: it goes on from before. In a terminal the same command shows it.

**"did not start"**: the message names the service and the reason. Run the command again; it waits as long as services keep coming up.

**"IPv6 is switched off"**: switch it on as the message says, or install without it:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

## From your own computer

**"does not let … in"**: the user or the password is wrong, or the server takes keys only. Name yours with `--identity ~/.ssh/my-key`.

**"has another fingerprint"**: another machine answers at this address, or the server was set up anew. Compare with what your hoster shows before you go on.

**"does not answer on port 22"**: the address is wrong, the server is off, or a firewall keeps SSH out.

## Account

**The link is lost or ran out**: run the installation again. It shows a new one until somebody has an account.

**Nobody can sign in any more**: the account `admin` is the way back in. This shows its one-time password on the server:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

## Start over

A failed installation does not need this: run the same command again. This removes everything from the server for good, data included. Look first with `hostname -I` whether you are on the right one:

```bash
sudo cell-remove --purge
```

## Still stuck

Give your AI the last lines of the log and this page, or [open an issue](https://github.com/eigen-hq/eigen-platform/issues). Look through the lines first and take out what is private.
