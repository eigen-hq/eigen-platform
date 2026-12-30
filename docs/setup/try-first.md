> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Try it first

Install under a test address, look around or rehearse a move, then start for real. Nothing you use today changes.

## Try Eigen

1. [Get a server ready](https://get.eigen-platform.com/docs/setup/server.md). You can skip mail.
2. At your domain provider, add one record: `*.try.example.com` to your server's address. Every other record stays.
3. [Install](https://get.eigen-platform.com/docs/setup/install.md) and enter `try.example.com` as the domain.

> [!TIP]
> The domain cannot be changed later. Take a name you would also keep, such as `cell.example.com`, and you never have to start over.

## Rehearse a move

You have Eigen on another server and want to see whether everything arrives before you move? Your old installation keeps running meanwhile.

1. On the old one, open Backups, press **Export everything**, then **Export now**. Do not press **Start the move**: that stops the old one.
2. On the new server, install under a test address as above. Press **Look around first**, and set up neither mail nor an AI model.
3. Connect the storage and bring everything in, as in [Move with an export](https://get.eigen-platform.com/docs/guide/move-or-leave.md#move-with-an-export). Do **not** press **Send the invites**.
4. Open your apps with the account you made during the installation.

> [!WARNING]
> An app that collects orders or posts something elsewhere now does it twice. Pause it on its page.

**Where are the mailboxes and passwords?**

They stay behind in a rehearsal, like apps built in Eigen. In the real move they come along.

Does it all look right? Empty the new server as below, then [move for real](https://get.eigen-platform.com/docs/guide/move-or-leave.md).

## Start for real

1. Want to keep something from the test? Export it: Backups, **Export everything**. It needs a [backup place](https://get.eigen-platform.com/docs/guide/backups.md).
2. Empty the server. This deletes everything on it, so check the address first:

   ```bash
   hostname -I
   sudo cell-remove --purge
   ```

3. [Point your real domain to it](https://get.eigen-platform.com/docs/setup/domain.md) and [install](https://get.eigen-platform.com/docs/setup/install.md) again.
4. Connect the same storage and [bring the export in](https://get.eigen-platform.com/docs/guide/move-out.md). Make the first account with another mail address than in the test, or your old one stays behind.
5. Delete the export from the storage. It is not encrypted.

**How often you can start over**

Let's Encrypt gives a domain 50 new certificates in 7 days, all its subdomains together, and the same name at most 5. Eigen needs about ten, and one more for each app. So with many apps, leave a week between the rehearsal and the move. If you reach the limit, the installation says from when on it works again.

