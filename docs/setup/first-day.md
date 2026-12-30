> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set it up

Your account, your apps, backups and mail. Then it runs by itself.

## Your account

1. Open the link from the installation.
2. Enter your name and a mail address that works today, for example at your current provider. Warnings go there.
3. Link an authenticator app on your phone and choose a password.

## Your apps

Say in one sentence what your company does. You get a list of apps that fit. Leave out what you do not want and say yes.

It then asks for three logins only you have. Each can wait.

| | |
|---|---|
| AI model | So the agents can look into problems and answer you. [Choose one](https://get.eigen-platform.com/docs/guide/models.md) |
| Backups | A place outside the server. [Which ones work](https://get.eigen-platform.com/docs/guide/backups.md) |
| Mail | A mailbox that sends invites and warnings. [Details](https://get.eigen-platform.com/docs/guide/mail.md) |

**You come from another server with Eigen**

You entered the code of your old one? Sign in as before, everything comes by itself. With an export, press **Look around first** and [bring everything in](https://get.eigen-platform.com/docs/guide/move-or-leave.md).

**My mailbox refuses the password**

With a second step at sign-in, make an app password in the settings of your mailbox and use that. Do you want a mail server of your own instead? Skip this.

## Before real data goes in

1. **Set the backup place.** Without one, nothing is backed up and apps with data get no updates.
2. **Download the emergency sheet**: Backups, **Restore something**, **Everything**, **Download it**. It brings everything back if the server is lost, so keep it somewhere else, such as printed in a safe.
3. **Try it once.** Install a small app, [back it up](https://get.eigen-platform.com/docs/guide/backup-now.md), [restore it](https://get.eigen-platform.com/docs/guide/restore.md), remove it.

**Where to keep the sheet, and when to get a new one**

On paper and on a USB stick, for example. Not only in a passwords app on this server: that would be gone with it. Changed the backup place? Download a new sheet.

## Your own mail server

Only if you [prepared mail](https://get.eigen-platform.com/docs/setup/mail.md):

1. In the console, open Mail, then **Address and sending**. Add SPF, DKIM and DMARC from **Records of your domain** at your domain provider: they prove that your mail is really from you. **Show me how to enter them** gives each value to copy. There is an SPF record already? Add to it, never make a second one. Each turns to **Set** once it works.
2. Press **Use the cell's own**.
3. [Give everyone a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md).
4. **Replace** the MX record of your domain with the one the console shows. Write the old one down first.

> [!WARNING]
> From the new MX record on, all mail arrives here. Mail at your current provider stays there, so bring it over before you cancel.

**Our addresses end in another domain than the installation**

Such as `@example.com`, while Eigen runs under `cell.example.com`: [switch to that domain](https://get.eigen-platform.com/docs/guide/mail-domain.md) before you change MX. It has SPF, DKIM and DMARC records of its own.

**What to enter for MX**

MX says where mail to your domain goes. Its name is `@` or empty for the domain itself. Your domain has one already: replace it. A second one beside it splits your mail between both.

**How to bring old mail over**

- From Microsoft 365 and Google Workspace, [Eigen does it](https://get.eigen-platform.com/docs/guide/move-your-company.md).
- From any other provider, each person adds both mailboxes to a mail app such as Outlook or Thunderbird and drags the old folders across.

## Your team

[Add everyone at once](https://get.eigen-platform.com/docs/guide/people.md): paste names and addresses from a mail or a list. Make one of them an admin too: if you lose your phone, only another admin lets you back in without the server.

## From now on

Everything runs by itself. When something needs you, you get a mail. For the rest, ask in the console or [connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md).

| When | |
|---|---|
| Someone starts | [Add a person](https://get.eigen-platform.com/docs/guide/people.md) |
| Someone leaves | [Remove a person](https://get.eigen-platform.com/docs/guide/remove-person.md) |
| Someone cannot sign in, or lost their phone | [Help them](https://get.eigen-platform.com/docs/guide/account-help.md) |
| An app does not work | [Fix it](https://get.eigen-platform.com/docs/guide/app-problems.md) |
| Something was deleted | [Restore it](https://get.eigen-platform.com/docs/guide/restore.md) |
| An app must not change right now | [Hold its version](https://get.eigen-platform.com/docs/guide/updates.md) |
| The console does not open | [What to do first](https://get.eigen-platform.com/docs/guide/app-problems.md) |
| The server is gone | [Restore everything](https://get.eigen-platform.com/docs/guide/lost-cell.md) with the emergency sheet |
