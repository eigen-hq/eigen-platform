# Guide: Backups and restore

The cell backs up every company app once a day, its files and its database, encrypted, to a backup target outside the cell. Without a target, nothing leaves the cell and no app is backed up: set one up first, before you put data into apps. Everything about backups is under Backups, `https://console.{{domain}}/backups`.

Set up where the backups go (the backup target):

1. Make a place for them outside the cell: an S3 bucket (for example Hetzner Object Storage, AWS or MinIO) with access keys, a Storage Box or SFTP server, a WebDAV folder (Nextcloud, ownCloud, a NAS) or an SMB share (only at an address in your private network).
2. Under Backups, press **Set a target** (or **Move the backups** to change it), choose the kind and enter its address and login.
3. Press **Check and use**. The cell writes a test file there and deletes it again, which takes seconds to two minutes. Only if that works does the target change; otherwise nothing changes, and the console says why, usually a wrong key, a wrong bucket name or a read-only key.

Backups made so far stay in the old target, and the cell restores only from the new one. The cell checks the target every hour and says on Backups when that fails. You can also ask the agents to set it up ("back up to my Hetzner bucket"): the agent proposes the target, and you enter the keys as you approve it; agents never see them. Scripts set it with `setBackupTarget` and read it with `getBackupTarget`.

How long copies stay: each copy stays 30 days, and the 3 newest copies of each app however old. **Change** on Backups sets both (7 to 365 days). Expired copies are deleted for good.

See the backups: Backups shows each app's backups with a strip of the last 14 days, the apps without a working backup first (**No copy**, **Failed**, **Late**), and the history of every backup. Each app's page has its own **Backups** section with its newest six.

Back up now: **Back up now** on Backups backs up the apps you tick, and on an app's page that app; the apps keep running. Personal apps and copies keep no backups. Mailboxes and the platform's own records keep their own schedule.

Keep a backup beyond the retention, for example the one before a risky update: **Keep** on it in the history. It then stays under **Kept beyond the retention** until an admin presses **Release**. An agent may keep a backup but never release one.

Bring a backup back (restore): on the app's page, in its **Backups** section, press **Bring back** on the backup you want and confirm. This replaces the app's current data with the backup's: the cell first backs up the current state, stops the app, puts the backup's data in place and starts it again. If that fails, the cell puts the backup of the current state back, and the change ends as failed. The restore waits under Changes at `https://console.{{domain}}/changes` until someone approves it: an admin, or a manager for the apps of their own departments.

Look into a backup without touching the app (a copy): press **Copy** on a backup and confirm. Once approved, the cell installs the app a second time as `<app>-copy` at its own address with the backup's data; the original stays as it is. A copy keeps the original's sign-in, has no internet access or mail, makes no backups of its own, and there is one copy per app at a time. Removing the copy deletes its data.

Ask the agents: "restore the wiki to yesterday" in the ask box on Overview or on the app's page. The agent proposes bringing back the backup (`restoreApp`) or a copy (`copyApp`), and you approve it under Changes.

Mailboxes: Backups has a section of their own; **Restore a copy** brings the mailboxes back to a backup, and mail that arrived after it is lost.

The backup key: the cell encrypts the backups with a key it made at installation. Keep it outside the cell, with the bucket's keys: on the first machine, `sudo k3s kubectl -n cell-system get secret backup-target -o jsonpath='{.data.password}' | base64 -d` prints it.
