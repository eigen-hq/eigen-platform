> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Bring your own app

Run an app that is not in the catalog, from a repository, an image, an archive, a Compose file or a manifest.

An app that is not in the catalog, such as a tool your developers built or an open-source app, comes in as a deploy: the cell reads it, prepares it, shows you what it gets, and installs it when you say so.

Before you start: you need an admin role and one of these: the app's name, a link to its Git repository, a container image such as `ghcr.io/team/wiki:2.1`, an archive of its files (`.zip`, `.tar.gz` or `.tgz`, up to 100 MB), or a Compose file or app manifest.

## Start the deploy

1. Open Apps, `https://console.cell.example.com/apps`, or the catalog, and press **Your own app**.
2. Give what you have and press **Read it** (for an app's name, **Find it**). For a repository, paste the link of the page you look at, such as a branch, a folder or a release. For a private repository, the cell asks for read access right there: a token, or a key it makes. The cell reads it and shows what it found as a picture: who opens it, its address and what it brings. Nothing installs yet.
3. Give the app a name, which is also its address, and choose who it is for: everyone, some groups, or **Just me** ([Run an app just for yourself](https://get.eigen-platform.com/docs/guide/personal-apps.md)). Below, turn on what it needs from the cell, such as a database. **Details** holds the sign-in, ports, folders, settings and keys.
4. Press **Prepare it**. The cell builds the image if the app has none. When the rules cannot settle how to run the app, the cell's packer agent works it out. You follow its work on the deploy page and can answer its questions there.

## Check it and install

1. If the page asks for values only you know, such as an API key or a mail password, enter them and press **Save it** (**Save them** for several). They go straight into the cell, and nobody reads them back.
2. Look at what comes with the app: who may open it, its database, files and keys. What widens its reach is said in words under the picture. **All it gets** opens the whole list, the same an approval slip shows. Press **Adjust** to change it with switches. Nobody writes YAML.
3. Press **Install** (**Update** for a new version of an app that runs). For a company app, this is the approval.

Result: the cell installs the app and checks that it answers on its address.

## Good to know

- **Show for technicians** at the bottom of the page of an install opens **What is inside**: what the app brings, each part one press deeper. For a Compose app it says which services run **In the app**, which come **From the cell** and which are **Left out**, with what people go without. **Add it** prepares the app again with that service.
- When the company already has an app for the same job, the question whether to install it says so. It is a hint; go on if you want both ([See what your apps do](https://get.eigen-platform.com/docs/guide/app-map.md)).
- An app whose Compose file brings a ClamAV uses the cell's malware scanner instead ([Keep malware out of files and mail](https://get.eigen-platform.com/docs/guide/quarantine.md)).
- Before it builds or installs anything, the cell checks the app's packages against its list of malicious ones. A find stops the deploy, and the agent can replace the package ([Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md)).
- The deploy page shows the install as a journey, with the app at the step it is in now. Press a step to see what went in and what came out. You can cancel a deploy until it is ready. All installs are at `https://console.cell.example.com/deploys`: each app on its way is a box that fills as it comes along, and beside it stands what waits for you.
- A copy of an open-source app with changes of your own keeps them over the project's new versions ([Run your own version of an app](https://get.eigen-platform.com/docs/guide/changed-apps.md)).
- To update the app, run the deploy again or press **Update from source** on the app's page ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).

## If it does not work

- The name is taken: the page says by what, and offers a free one to take with a tap. A name that breaks the rules says why.
- No port found: say which port the app listens on. Its documentation names it, often 80, 3000 or 8080.
- The deploy ends Failed: its page says which step failed, why, and what you can do, such as try again one of the ways the agent proposes, tell it what to change, or ask Ops.
- The deploy says Stopped: it brings a package known to be malicious. See [Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md).
- The deploy waits: a secret is still missing. Enter it.
- Its page says it **waits for free memory**: getting an app ready takes memory on the first machine for a few minutes, and that machine has none left to give. It goes on by itself as soon as there is room, and nothing done so far is lost. To speed it up, pause the app the page names; its data stays. Another machine does not help here, since this work runs on the first one. With room for one build, the next one starts after it, and a build and a backup wait for each other.
- The deploy waits in Check and says the app's address waits for its certificate: the app runs, and Let's Encrypt has not issued its certificate yet, often because the domain's weekly limit is used up. Nothing is wrong with the app. The deploy is done by itself once the certificate is there, at the time it names; the packer is not asked, as no manifest fixes it. If the app went meanwhile, the deploy ends Failed with the same cause.
- The source is too big: split the app or drop what it does not need.
- The app's log shows a connection that times out: it needs another port to the internet ([Let an app reach a device in your office](https://get.eigen-platform.com/docs/guide/office-devices.md)).

## Details

- A link may name a branch, a tag or a commit, and a folder. Page links of GitHub, GitLab, Forgejo and Gitea work. A Compose file or manifest is pasted or chosen as a file, up to 65,536 characters.
- A separate job fetches a repository: Git over https, or over ssh on port 22, no submodules, limits on size, number of files and time, only public addresses. A source is never run while it is read.
- The cell sorts the variables it finds: what only you enter, what it generates, and what it provides itself (a database, a cache, a bucket, mail, a login). A Compose file's own Postgres or Redis becomes the cell's.
- The packer tries a manifest up to 5 times for a personal app. Images are built in the cell, in the sandbox that own apps run in, and pinned by their digest, so what you approved is what runs.
- An app that does not answer on its health address within 3 minutes fails the deploy. It stays installed so an agent can find out why. The deploy keeps a history, so a restart of the cell or a closed browser loses nothing.
- A name is lowercase letters, digits and dashes, starts with a letter, has at most 40 characters and does not start with `cell-`. An update may be at most 1 MiB as the cluster stores it.
- A company app is a new image, which counts as high risk: an admin approves it, and no setting turns that off. A manager cannot approve a deploy or its updates. An app just for you installs at once. Agents only propose a deploy; once you approve it in the task, it is yours. They never see secret values.
- Secrets are not part of backups, so a cell restored from nothing asks for them again. Any value can be a secret, whatever its name: under **Details**, add it under secrets, or press the lock beside a setting. A setting whose name looks like a secret is refused as a plain setting. An app that already runs takes new ones too ([Install an app](https://get.eigen-platform.com/docs/guide/apps.md)).
- A company app of your own can bring what people write in it into Knowledge, for those who may read it in the app: its manifest says `needs.context: true`, and the app or a small connector beside it sends the texts. The description of the manifest shows how, with BookStack as the example.
- The cell keeps the image and the source of an app's last 5 builds that ran, of what runs and of what its last changes replaced. Older ones go by themselves, a day after their deploy ended at the earliest; so do those of a removed app, 30 days after its removal and once neither a backup nor data of it is left. The page of such an old version then says that its files are no longer kept. Your repository or your files are the original: the cell is no archive of them.
- Running a deploy again reads the source anew, also from another branch, tag or commit, and keeps the settings changed since. If the app is gone, it installs again.
- A manifest that breaks the cell's rules is refused before anyone approves it. An agent or assistant can install a manifest without a deploy (`installApp`): the cell reads its images at their registries first and refuses one it cannot read or that none of its machines runs. The slip may say "Runs on amd64 machines only".
