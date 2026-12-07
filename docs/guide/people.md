# Guide: Invite people, roles and groups

You add the people of your company in the console under Organization, `https://console.{{domain}}/organization`, section **People**. Only admins add, change, lock and remove people; an agent cannot.

Invite someone (add a person):

1. Press **Add a person**.
2. Enter **Username** (lowercase letters, digits, dot, underscore and hyphen), **Name** and **Email**. Leave **First password** empty to send an invite. Tick the groups the person belongs to.
3. Press **Add**.

What the invite does: when the cell sends mail (see Guide: Mail and mailboxes) and the person has an email address, the cell mails them a link that works for 7 days. Without mail, the console shows a one-time password instead: hand it over with the console's address, `https://console.{{domain}}`. The person signs in, chooses their own password and, if the cell's sign-in rules ask for it, sets up a second factor with an authenticator app. On a cell with its own mail server, an email on the cell's own domain must be the person's own mailbox address, their username at the domain.

With a first password the person can sign in at once. Send a new invite with **Invite** on the person's row: it replaces the open invite and the person's last password.

Change a person: **Edit** changes name and email. **Account help** in the person's drawer holds:

- **Reset password**: a new invite.
- **Reset second factor**: removes their authenticator devices and also ends their password, app passwords, sessions and mail passwords, so the new invite is their only way back in.
- **Sign out everywhere**: ends their sessions.
- **Lock**: stops every sign-in until an admin unlocks the account; it also ends the open invite, app passwords and mail passwords. Their mail stays. Apps keep their own sessions until those run out.
- **Unlock**: lets them sign in again; app and mail passwords stay revoked, so send an invite after.

Remove a person: **Remove** on their row locks them at once and deletes the account after 20 days; tick the mailbox to remove it with them. Until then the row offers **Restore** (their groups come back, the revoked passwords do not) and **Delete now**. Their username stays taken until the account is deleted. Admins cannot lock or remove themselves.

Accounts for scripts: tick the machine account box in **Add a person**. A machine account signs in to the API with an app password and no second factor; the console shows the app password once, and **App password** on its row makes a new one that replaces the old. People get no app password: they sign in with their own password.

Roles. A person's role comes from the groups they are in: `cell-admins` (admin), `cell-managers` (manager), `cell-auditors` (auditor), `cell-viewers` (viewer). The highest counts.

- Admin: runs the cell, everything in this guide.
- Manager: sees the state of the cell and decides on updates, restarts and restores of the apps that are open only to their departments; the rest waits for an admin.
- Auditor: reads the cell, Organization and the audit log, and changes nothing.
- Viewer: reads apps, changes, backups and machines. People, agents and the inside of apps are for admins.
- Without a role: sees only Knowledge, where people share how-tos, policies and links. Most of your staff are here: they open the apps their groups give them.

Groups, departments and teams, section **Groups**:

1. Press **New group**, enter **Name** and choose **Kind**: a group (everyone in it gets its apps), a department (holds teams; everyone in its teams gets its apps too) or a team (belongs to a department and gets its apps too). Press **Add group**.
2. Open the group, tick its members and press **Save members**.

Changes to members and kinds apply at once, with no approval; people get the apps of their new groups at their next sign-in. There are two levels: departments and their teams. Which groups may open an app is set on the app's page (see Guide: Install apps and decide who opens them); the groups' rows show their apps.

Sign-in rules: **Sign-in rules** in Organization, then **Everyone needs a second factor**, makes every person sign in with a second factor from an authenticator app.

Mailboxes for people are in Guide: Mail and mailboxes.
