> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set where backups go

Choose a place outside the cell for the copies of your apps, so you can restore their data.

The cell copies every company app's data on a schedule, but only once you tell it where the copies go: a backup target, a place outside the cell. Until then no app is backed up, and apps with data get no new versions, as the cell copies an app before it updates it. Who opens an app and its settings change as ever. So do this before people put data into apps. How the copies work is in [How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md).

Before you start: you need an admin role and a place for the copies with its own login. Any of these works:

- Cloud storage (S3): a folder at a storage company, or on a machine of yours that speaks S3. You need its address and two keys, which work like a user name and a password: the access key and the secret key. The cell makes its own folder there, which they call a bucket.
- SFTP, such as a storage box: a server you reach over SSH, with a password or an SSH key.
- WebDAV: a folder on Nextcloud, ownCloud or another WebDAV server, with a user and password.
- SMB: a share on a NAS or file server in your own network.

## No place yet

Take cloud storage at a company that offers it: it is away from your server, and nobody has to look after it. It is sold as Object Storage or S3 storage and paid by the month, by how much lies in it. Best is a company other than the one your server stands at, or another location.

1. Make an account there and turn on the object storage.
2. Create an access key. Look for Access keys, S3 credentials or API keys. It must be allowed to read, write and delete, and to make a bucket. You get two: the access key, and the secret key, which shows only once. Leave that page open until both are in the cell.
3. Note the endpoint, the address of the storage. It starts with `https://` and usually stands beside the keys or in the overview of the storage.
4. Open Backups, `https://console.cell.example.com/backups`, press **Choose a place**, then **Set a target**. Enter the three. **Show me how to get these** says the same steps beside the form. The cell makes its folder there and puts the copies in it.

Keep address and keys, next to the emergency sheet for example. You need them again when you move to another server.

## With a storage box

A storage box is rented disk space that you reach over SFTP.

1. In its settings, turn on SSH or SFTP, and access from outside when your server stands elsewhere.
2. Make a login of its own for the cell that sees only a folder of its own, usually called sub-account or sub-user. Note server, port, user and password. Keep them: a new server needs this same login to bring everything in.
3. In the form, press **I have room elsewhere**, choose **Storage Box or server**, and enter them.

Does something else lie there already, such as the copies of a NAS? Then take a snapshot of the box first. With its own login the cell cannot touch the rest. One exception: when you move to a new server, the new one uses the old one's login. Change the main password only if you can enter it at once everywhere it is used.

## Set the target

1. Open Backups, `https://console.cell.example.com/backups`, and press **Choose a place** in the picture. It opens **Where the backups go**; press **Set a target** there.
2. Without a place yet, get one first, as above. For cloud storage, enter its address and the two keys. For anything else press **I have room elsewhere**, say **Where do you have room?** and fill in what the form asks for: for SFTP the server and a **Password** or an **SSH key**; for WebDAV the folder's **URL**; for SMB the **Address** and **Share**.
3. Press **Check and use**. The cell writes a small test file to the target, reads it back and deletes it. This takes a few seconds, at most two minutes.

Result: the target shows **in use**, and the picture under **Copies** shows it as the first copy. From now on each app with data is backed up on its schedule, daily unless its maker set another. To have copies right away, see [Back up now, or keep a backup](https://get.eigen-platform.com/docs/guide/backup-now.md).

Tip: you can also ask the agents in the ask box, for example "back up to my bucket". The agent proposes the target, and you approve it and type the keys yourself: agents never see a key.

Next: download your emergency sheet, the one page that restores everything if the cell is ever gone ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)).

## Move the backups somewhere else

Under **Copies**, press the target in the picture, then **Move the backups**, and fill in the new target the same way. The cell waits until running backups and restores are done, then switches and backs up every app there at once; the accounts, the platform's own records and what you set follow within the hour. Copies made before stay where they were, and the cell restores only from the new target. To get an old copy back, move the target back.

## Keep a copy in more places

One place outside the cell is enough to survive a lost machine. A second place also survives a lost provider, a closed account or a target someone wiped. Each place holds a copy of the same backups, still encrypted with your backup key.

Before you start: cloud storage (S3) in another place than the target, with keys that may read, write and delete in it. Another provider or location works, and so does a machine in your office that runs an S3 server.

1. Under **Copies** on Backups, press **Add a place**.
2. Enter the address and the two keys. **Show me how to get these** says where they are. The cell makes the folder there itself; **Change** lets you name one that exists. For a machine in your office reached over plain `http`, tick that it stands in your own network.
3. Press **Check and add**. The cell checks the place as it checks a target, then keeps it. The backup target stays as it is.

Result: the picture under **Copies** shows the place next to the target. Once the backups of a night are done, the cell copies them to every place, and each place shows a check with the time of its last complete copy. Press a place to see what it holds, or **Remove this place** to stop the copies; what it holds stays there.

If the cell is lost, your emergency sheet restores it from the target. If the target is gone as well, install the new cell with your backup key and one of the places as its backup target: the place holds the same backups, so the new cell restores the apps from them ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)). If only the target is lost, the apps keep running: set a new target, and the places keep the copies made so far.

## If it does not work

- **The new target did not pass**: the cell could not use the target, so nothing changed, and the line under it says why. Usually a wrong key or secret, a folder that does not exist, a key that may not make a folder or may only read, a wrong port (SFTP usually answers on 22, some storage boxes on 23), or a firewall. Fix it and press **Check and use** again.
- **check failed** on the target in use, and the top of Backups says so, with **Open the target**: the cell can no longer reach it, for example because a key expired, the bucket was deleted or the target is full. The line under it says which of these it is and what to do. Fix it at the target; the cell checks again within 10 minutes.
- The page says that another cell goes on with these backups: the cell came back on another server from its emergency sheet, and this server was switched on again. It only reads the backups now, so the two never mix. End this cell if nobody needs it any more ([Stop or delete the cell](https://get.eigen-platform.com/docs/guide/end-the-cell.md)). To go on here instead, switch the other server off, then press **I have room elsewhere** here and enter the same storage again.
- An SMB address is refused: SMB is not safe over the internet, so the cell takes only an address in your private network.

## Details

- What each kind asks for: S3 with its **Endpoint** and two keys. **Change** opens what is decided for you: the region, which the cell reads out of the address where it stands in it, and a bucket you have there already. Without one the cell makes a bucket named after its domain, such as `mueller-bau-de-backups-x7k2qa`, which the keys must be allowed to; SFTP with host, port and user, signing in with a password or a private key without a passphrase whose public key is already on the server; WebDAV with the server type (**Nextcloud**, **ownCloud** or **Another**); SMB with **Port** (445) and an optional **Domain** such as `WORKGROUP`.
- Every kind takes an optional folder. Empty means a folder named after the cell's domain and a mark of its backup key, such as `mueller-bau.de-4f2a9c`, so several cells can share one bucket or one storage box, and a cell that moved never writes among the old one's backups. If you name a folder that is in use already, what is in it stays as it is: the cell takes a folder beside it with its mark at the end, and the page says so. With the same login each of them could open the other's folder, though: give each a login of its own that sees only its folder, at a storage box a sub-account.
- Plain `http` without TLS is refused unless you tick that it is on a private network on purpose, and then only to a private address.
- SFTP trusts the server's host key it reads at the check, and only that one (`Trusts host key` on the page). Compare its fingerprint with the one your provider shows.
- The cell tests the target in use every hour (a write, a read, a delete), and again within 10 minutes after a failure. A failure that lasts 15 minutes is mailed to the admins and sent to the warning channels ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)).
- While the target moves, new backups, restores and changes wait. Copies on the former target show as made there; the cell never prunes them, and none of them can be kept beyond the retention any more.
- A copy runs after the backups, while no backup runs and the target answers its check; one that fails is tried again an hour later. The first copy of large backups takes hours. A check means the place holds every app backup that had ended when its last copy started; the mailboxes and the platform's own records follow with the next copy.
- A place that lacks the backups for more than a day (a key expired, a full bucket, a machine that is off) is a warning: Backups says so on top with the reason and offers **Fix with agent**, the line to the place breaks in the picture, and the admins get a mail, also in their quiet hours, since one copy fewer than you set puts data at risk. It ends once the place holds every backup again.
- A place's name stays: to point it at another bucket, remove it and add it again.
- A copy mirrors the target's folder: when the cell removes old backups from the target, the next copy removes them from the place too. Nothing goes at once: what a copy would delete waits in a folder next to it (its name ends in `.removed`) through the cell's retention, so a target that was wiped does not empty a place.
- After the target moves, the next copy to each place holds the new target's backups; the former ones wait in that folder too.
- Scripts use `setBackupTarget`, `getBackupTarget`, `setBackupPlace` and `removeBackupPlace`. The target and its places never show a secret.
