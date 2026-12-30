> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set it up

Your account, your apps, backups and mail. Then it runs by itself.

## Your account

1. Open the link from the installation.
2. Enter your name and a mail address that works today and lies outside this installation, for example at your current provider. Warnings go there.
3. Link an authenticator app on your phone, such as Google Authenticator or 2FAS, and choose a password.

## Your apps

Coming from another server with Eigen? Press **Look around first** and [bring everything in](https://get.eigen-platform.com/docs/guide/move-or-leave.md).

Say in one sentence what your company does, for example "We are a carpentry with 12 people, we write quotes and need a place for files." You get a list of apps that fit. Leave out what you do not want and say yes. They install while you go on.

It then asks for three logins only you have. You can skip each one and do it later.

| | |
|---|---|
| AI model | The agents need one to look into problems and answer you ([choose one](https://get.eigen-platform.com/docs/guide/models.md)) |
| Backups | A place outside the server ([which ones work](https://get.eigen-platform.com/docs/guide/backups.md)) |
| Mail | For invites and warnings. Your mail address and its password are enough; Gmail and some others want an app password, which you make in your mailbox's settings ([mail](https://get.eigen-platform.com/docs/guide/mail.md)). Your own mail server instead? Skip this |

## Before you put real data in

1. **Set the backup place.** Without one, nothing is backed up.
2. **Download the emergency sheet**: Backups, **Restore something**, **Everything**, **Download it**. It is the one page that brings everything back if the server is lost. Keep it outside the server, for example printed in a safe and on a USB stick. Not only in a passwords app on this server: that would be gone with it. Changed the backup place? Download a new one.
3. **Try it once.** Install a small app, [back it up](https://get.eigen-platform.com/docs/guide/backup-now.md), [restore it](https://get.eigen-platform.com/docs/guide/restore.md), remove it.

## Turn on your own mail server

Only if you [prepared mail](https://get.eigen-platform.com/docs/setup/mail.md):

1. In the console, open Mail, then **Address and sending**. Add SPF, DKIM and DMARC from **Records of your domain** at your domain provider. Each one turns to **Set** once it works.
2. Press **Use the cell's own**.
3. [Give everyone a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md).
4. Mail should end in another domain than the installation, such as `@example.com`? [Switch to that domain](https://get.eigen-platform.com/docs/guide/mail-domain.md). It has SPF, DKIM and DMARC records of its own.
5. Then change MX, the record that says where mail to your domain goes. Your domain has one already, your current provider's: write it down and **replace** it. A second one beside it splits your mail between both. For the domain itself the name is `@` or empty.

> [!WARNING]
> From the MX record on, all mail to your domain arrives here and no longer at your current provider. Mail that lies there does not come along by itself. From Microsoft 365 and Google Workspace [Eigen brings it over](https://get.eigen-platform.com/docs/guide/move-your-company.md). From any other provider, each person adds both mailboxes to a mail app such as Outlook or Thunderbird and drags the old folders across. Cancel the old mailboxes only after that.

## Your team

[Add everyone at once](https://get.eigen-platform.com/docs/guide/people.md): paste names and addresses from a mail or a list. Let one of them be an admin too, so it does not depend on you alone.

Bringing mail and files from Microsoft 365 or Google Workspace? [Move your company over](https://get.eigen-platform.com/docs/guide/move-your-company.md).

## From now on

Updates, backups and repairs happen by themselves. When something needs you, you get a mail. For everything else, ask in the console, or [connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md).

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
