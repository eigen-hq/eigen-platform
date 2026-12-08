---
title: "Bring your own app"
summary: "Run an app that is not in the catalog, from a repository, an image, an archive, a Compose file or a manifest, and what the cell does with it."
area: Apps
icon: code
page: /apps
---

The catalog covers common apps. Anything else, such as a tool your developers built or an open-source app from a repository, comes in as a deploy. A deploy is the cell's way of taking something in, reading it, preparing it and installing it. Only admins start one. The flow below is described in plain words because the screens for it change; the console shows the same steps.

## What you can bring

On the Apps page, admins add an app in one of these ways:

- The app's name. If the catalog has it, that is installed. If not, an agent looks for the app and proposes how to deploy it, and you approve its proposal.
- A link to a Git repository (an https link). You may name a branch, a tag or a commit, and a folder inside the repository when the app is not at the top. Paste the link of the page you look at on GitHub, GitLab, Forgejo or Gitea, such as a branch, a folder, a tag, a release or a commit, and the cell reads the repository, the branch or tag and the folder out of it.
- A container image, such as `ghcr.io/team/wiki:2.1`, with its tag. For an image that names no port, the platform asks which port the app listens on, or an agent looks it up.
- An archive of the app's files: a `.zip`, `.tar.gz` or `.tgz` up to 100 MB, with the folder of the app if it is not at the top.
- A Compose file or an app manifest, pasted or chosen as a file, up to 65,536 characters. The cell recognises which of the two it is; you may tell it.

Nothing is installed by this step. The cell only reads what you gave it.

## What the cell does with it

1. It reads the source. A repository is fetched by a separate job in the cell (https and git only, no submodules, with limits on size, number of files and time, and only to public addresses). A source is never run while it is read.
2. It says what it found: an app manifest, a Compose file, a Dockerfile, a language project, a finished image, or nothing it knows. It lists the port the app listens on, its services, the commit, the image and which machine types it runs on. It also lists the variables it found in the files and sorts them: what only you can enter (passwords, keys), what the cell generates, and what the cell can provide itself (a database, a cache, a bucket, mail, a login).
3. If the rules cannot settle it (a Compose file, two projects, no Dockerfile), a packer agent reads it and writes the manifest. It tries the manifest up to 5 times for a personal app and stops there.
4. You name the app and choose who it is for: the company, or just you (see Guide: Personal apps). You see what the app gets before it installs and change it with switches: a database (PostgreSQL, MariaDB or MySQL), a cache, a bucket, calls, the cell's models, how people sign in, ports and extra names, folders that must survive restarts with their sizes, settings, and secrets. A Compose file's own Postgres or Redis becomes the cell's. Nobody writes YAML for this.
5. It builds the image when the app has none, in a build area of the cell, and keeps every image pinned by its digest, so what you approved is what runs.
6. For a company app the cell prepares the change and waits for you to press install. That is the approval. You can adjust the setup first; the cell then prepares it again.
7. It checks the app: the certificate, the route and an answer from the app on its health address. An app that does not answer within 3 minutes fails the deploy. It stays installed so an agent can find out why.

The deploy keeps a history, so a restart of the cell or a closed browser loses nothing. You can cancel a deploy until it is ready; the cell takes back what had not started.

## Follow it on the deploy page

On the deploy page, the steps from fetching the app to running it stand in a row; press one to see what it does, what went in and what came out. While the cell's packer agent prepares the app, you follow its work in the Prepare step and can tell it something or answer its question there. **What is inside** shows what the app brings, each part one press deeper: its services, its settings and secrets, what it is built with and its files. When a step fails, the page says which one, why in plain words, and what you can do: try again one of the ways the agent proposes, tell it what to change, try again as it is, or ask Ops. The evidence is one press deeper.

Once the app's manifest is written, **What is inside** also answers whether a Compose app runs complete. Its services stand in three groups: **In the app**, **From the cell** (the cell's database, cache, storage, mail server, TURN server, sign-in or web entrance does their work instead) and **Left out**. Each left-out service says what people go without, such as "Incoming mail is not checked for spam.", and whether its Compose file treats it as optional. **Add it** has the packer prepare the app again with that service; nothing changes until you install it. **Ask** puts the service into the ask box below as the subject of your question. A service the cell cannot run yet, such as a call server of the app's own, says so instead of offering **Add it**. Before you install, the card above says the same in one line, such as "Without livekit, rembg and rspamd".

## Secrets and credentials

A value that only a person knows (an API key, an SMTP password) is a secret. You enter it once in the console after the deploy is started. It goes straight into the cell and nobody reads it back, no page, no agent, no assistant. To change it, enter it again. A setting whose name looks like a secret is refused as a plain setting; the console offers to move it to secrets. Secrets are not part of backups, so a cell restored from nothing asks for them again.

## Approval and risk

- An admin approves a company app: it is a new image, which counts as high risk. A company-wide app always needs an admin; no setting turns that off.
- An app that is just for you installs at once. In this cell only admins start any deploy (see Guide: Personal apps).
- An agent can only propose a deploy: an image, a repository or a catalog entry. You approve it in the task, and it is yours from then on.
- A manager cannot approve a deploy; a deploy's update brings new software, so it waits for an admin even for an app open only to a department.

## Running it again and updating

A finished deploy can be run again: a repository is read anew (also from another branch, tag or commit), an image is read again, a Compose file or manifest gets a new version, an archive gets new files. This updates the app and keeps the settings changed since. If the same commit or nothing changed, it ends without a change. Updating is covered in Guide: Updates, including following a repository's new releases or commits by itself.

An app made by a deploy keeps its source: its page offers **Update from source**, and a chip that links to the deploy. If the app is gone, running the deploy again installs it again.

## What can go wrong

- The name is taken or invalid. A name is lowercase letters, digits and dashes, starts with a letter, has at most 40 characters and does not start with `cell-`. Another app, another deploy or a subdomain already using the name is a refusal with the reason in the message.
- The source is too big, an archive is over 100 MB, or the update is larger than 1 MiB as the cluster stores it. The deploy fails and says so; split the app or drop what it does not need.
- No port found. The platform could not tell which port the app listens on. Say it in the start step; the app's documentation names it, often 80, 3000 or 8080.
- Build fails or no health answer. The deploy ends Failed with the reason on its page. Read what it found, adjust the setup or the files, and run it again.
- A secret is still missing. The deploy waits for you until you enter it.
- A manifest that does not fit the cell's rules is refused at once, with the reason in the message, before anyone is asked to approve it.
- An agent or a person's assistant can install an app manifest straight away (`installApp`), without a deploy. The cell reads its images at their registries first, as a deploy does: the install runs each by the digest it has then, and runs only on the machines all its images run on. The install's slip says "Runs on amd64 machines only" when that is one kind of machine. An image the cell cannot read (no such tag, a private registry) or one none of the cell's machines runs is refused before anyone approves, with what the registry or the machines said; a registry that does not answer means try again in a minute.
- The cell has a network fence: an app reaches the internet only on 80, 443 and the ports it names. If the app's log shows a connection that times out, an agent proposes the missing port; see Guide: Ports, calls and the firewall.

## What an agent can do

Agents package a Compose file as an app, read a failed deploy, propose a deploy and a fix. They propose; a person decides what installs. They never see secret values.
