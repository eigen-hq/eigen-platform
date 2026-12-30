<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/mark-dark.svg">
  <img src="docs/images/mark-light.svg" width="56" alt="">
</picture>

# Eigen

**The IT department for companies without one.**

Pick your apps. Eigen runs them on your own server, and AI agents do the IT work.

[Install](https://get.eigen-platform.com/docs/setup/overview/) &nbsp;|&nbsp; [Documentation](https://get.eigen-platform.com/docs/) &nbsp;|&nbsp; [Dokumentation auf Deutsch](https://get.eigen-platform.com/docs/de/) &nbsp;|&nbsp; [Releases](https://github.com/eigen-hq/eigen-platform/releases)

<br>

<img src="https://get.eigen-platform.com/docs/console/readme/overview.webp" alt="The console of a company: everything is running, nothing waits for you">

</div>

## What you would ask IT

| You say | Eigen |
|---|---|
| **"We need something for our files."** | Installs Nextcloud with sign-in, database, certificate and backup. One click, or one sentence. |
| **"Ben starts on Monday."** | Makes his account, puts him in his team and sends the invite. |
| **"The app is down!"** | Has started it again, and tells you what it was. |
| **"Since the update nothing works."** | Is back on the version before, with your data. |
| **"Someone deleted a folder. Three weeks ago."** | Brings back that one folder. |
| **"The server is dead."** | One command on a new one: people, passwords, apps and data are back. |

You say what you want. What costs money or deletes data for good stays your decision, and nearly everything else can be undone.

<table>
<tr valign="top">
<td width="50%"><img src="https://get.eigen-platform.com/docs/console/readme/app.webp" alt="An app with its files, its database and everything it talks to"><br><b>Every app, as it really is.</b> What it holds, who uses it, whom it talks to.</td>
<td width="50%"><img src="https://get.eigen-platform.com/docs/console/readme/backups.webp" alt="A stack of nightly backups with copies in three places"><br><b>Backups you can see.</b> Every night, outside your server.</td>
</tr>
<tr valign="top">
<td><img src="https://get.eigen-platform.com/docs/console/readme/security.webp" alt="Seven layers of protection around the company"><br><b>Protected in layers.</b> From the sign-in to the running app.</td>
<td><img src="https://get.eigen-platform.com/docs/console/readme/machines.webp" alt="Four servers with their processors, memory and disks"><br><b>Starts on one server.</b> Add another when it gets tight.</td>
</tr>
</table>

## Install

On an empty server with Ubuntu, 16 GB of memory and a domain:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

It asks for the domain, takes about five minutes and ends with a link to your new console. [Step by step](https://get.eigen-platform.com/docs/setup/overview/), or [let your AI do it](https://get.eigen-platform.com/docs/setup/with-ai/).

> [!WARNING]
> **Pre-alpha.** Everything can still change with the next release. Put nothing on it that you cannot afford to lose.

**Only want to look?** With Node.js on your computer, this opens the console of a made-up company at `localhost:5210`:

```bash
git clone --depth 1 https://github.com/eigen-hq/eigen-platform
cd eigen-platform
make console-mock
```

## How it works

```mermaid
flowchart LR
  P["You, in the console"] --> API
  T["Terminal and scripts"] --> API
  A["Your own AI, over MCP"] --> API
  G["Eigen's agents"] --> API
  subgraph Cell["Your server"]
    API["One API<br>same rights, one log"] --> O["Operator<br>backup, change, check,<br>undo if it fails"]
    O --> Apps["Your apps"]
    O --> S["Sign-in, databases,<br>storage, mail, AI models"]
    S --- Apps
  end
```

- **Rules first, AI second.** Installing, updating, backing up and rolling back are plain code. Agents do what no rule covers, through the same API as you.
- **Any app.** From the [catalog](catalog), from a repository, or one your team built. An app says what it needs in [one file](docs/app-manifest.md).
- **Any AI.** Claude, OpenAI, others, or an open model on your own server.
- **Yours.** Your server, your data, open formats. Leave whenever you like and [take everything along](https://get.eigen-platform.com/docs/guide/move-out/).

## Find your way

| You want to | Read |
|---|---|
| Install and run it | [Documentation](https://get.eigen-platform.com/docs/) |
| Bring your own app | [Guide](https://get.eigen-platform.com/docs/guide/own-apps/), [app manifest](docs/app-manifest.md) |
| Connect Claude or another assistant | [Guide](https://get.eigen-platform.com/docs/guide/assistant/) |
| Use the terminal or the API | [Command `eigen`](https://get.eigen-platform.com/docs/guide/terminal/), [OpenAPI](api/openapi.yaml) |
| Understand how it is built | [Architecture](docs/architecture.md), [all docs in this repo](docs/README.md) |
| Change something | [Contributing](CONTRIBUTING.md) |

## License

[AGPL-3.0](LICENSE). Free for every company, and your apps and data stay yours: [what that means for you](LICENSING.md).
