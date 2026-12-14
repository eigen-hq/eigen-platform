---
title: "Set where backups go"
summary: "Choose a place outside the cell for the copies of your apps, so you can bring their data back."
area: Data and backups
order: 1
icon: backups
page: /backups
picture: backup
---

The cell copies every company app's data on a schedule, but only once you tell it where the copies go: a backup target, a place outside the cell. Until then no app is backed up, so do this before people put data into apps. How the copies work is in Guide: How backups keep your data safe.

Before you start: you need an admin role and a place for the copies with its own login. Any of these works:

- S3: a bucket at Hetzner Object Storage, AWS, MinIO or another S3 service, with an access key and secret key that may read, write and delete in it.
- SFTP or a Hetzner Storage Box: a server you reach over SSH, with a password or an SSH key.
- WebDAV: a folder on Nextcloud, ownCloud or another WebDAV server, with a user and password.
- SMB: a share on a NAS or file server in your own network.

## Set the target

1. Open Backups, `https://console.{{domain}}/backups`, and press **Set a target** at the top. It opens **Every backup and setting**; press **Set a target** there.
2. Choose the **Kind** and fill in what the form asks for: for S3 the **Provider**, **Bucket**, **Access key** and **Secret key**; for SFTP the server and a **Password** or an **SSH key**; for WebDAV the folder's **URL**; for SMB the **Address** and **Share**.
3. Press **Check and use**. The cell writes a small test file to the target, reads it back and deletes it. This takes a few seconds, at most two minutes.

Result: **Where the copies go** shows the target as **in use**. From now on each app with data is backed up on its schedule, daily unless its maker set another. To have copies right away, see Guide: Back up now, or keep a backup.

Tip: you can also ask the agents in the ask box, for example "back up to my Hetzner bucket". The agent proposes the target, and you approve it and type the keys yourself: agents never see a key.

## Move the backups somewhere else

Under **Copies**, press **Every backup and setting**, then **Move the backups**, and fill in the new target the same way. The cell waits until running backups and restores are done, then switches. Copies made before stay where they were, and the cell restores only from the new target. To get an old copy back, move the target back.

## If it does not work

- **Failed, nothing changed**: the cell could not use the target, and the message under it says why. Usually a wrong key or secret, a bucket or folder that does not exist, a key that may only read, a wrong port (a Storage Box answers on 23 with SSH support on, else on 22), or a firewall. Fix it and press **Check and use** again.
- **check failed** on the target in use, and the top of Backups says it does not answer, with **Check the target**: the cell can no longer reach it, for example because a key expired, the bucket was deleted or the target is full. Fix it at the target; the cell checks again within 10 minutes.
- An SMB address is refused: SMB is not safe over the internet, so the cell takes only an address in your private network.

## Details

- What each kind asks for: S3 with **Hetzner Object Storage** (its **Location**) or **Another S3 service** (its **Endpoint** and an optional region); SFTP with **Hetzner Storage Box** (a user such as `u123456`) or **Another SFTP server** (host, port, user), signing in with a password or a private key without a passphrase whose public key is already on the server; WebDAV with the server type (**Nextcloud**, **ownCloud** or **Another**); SMB with **Port** (445) and an optional **Domain** such as `WORKGROUP`.
- Every kind takes an optional folder. Empty means a folder named after the cell's domain, so several cells can share one bucket.
- Plain `http` without TLS is refused unless you tick that it is on a private network on purpose, and then only to a private address.
- SFTP trusts the server's host key it reads at the check, and only that one (`Trusts host key` on the page). Compare its fingerprint with the one your provider shows.
- The cell tests the target in use every hour (a write, a read, a delete), and again within 10 minutes after a failure. A failure that lasts 15 minutes is mailed to the admins and sent to the warning channels (Guide: Get warnings by mail or chat).
- While the target moves, new backups, restores and changes wait. Copies on the former target show as made there; the cell never prunes them, and none of them can be kept beyond the retention any more.
- Scripts use `setBackupTarget` and `getBackupTarget`. The target never shows a secret.
