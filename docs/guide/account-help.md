> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Help someone who cannot sign in

Who forgot their password helps themselves; what you do for a lost phone, a stolen password or a locked account.

Most people get back in by themselves: the sign-in page sends them a new password's link. You help who lost their phone, is locked or gets no mail from the cell. Each fix starts on their sheet: open **Team and access**, `https://console.cell.example.com/team`, and click the person in the org chart. Someone who needs help often says so on their tile already.

Before you start: you need an admin role. For your own account, another admin does it. You are the only one? See "You are the only admin".

## Someone forgot their password

They press "Forgot your password?" on the sign-in page and type their username or mail address. A mail with a link comes within a minute, they choose a new password and sign in with it. The link works once, for an hour, and the code from their phone is still asked for. Each step after it waits an hour too, so nobody has to hurry.

Send them a link yourself when that does not reach them: the cell sends no mail yet, or their mail goes to a mailbox on the cell, which only opens once they are signed in. On their sheet, press **Send a link** under **Password**.

They get an invite to choose a new password, by mail or as a one-time password you hand over ([Add a person](https://get.eigen-platform.com/docs/guide/people.md)).

Or tell an agent: "Paul forgot his password." When the cell sends mail, Paul has the link a moment later.

## Someone else may know a password

Someone typed it into a fake page, it stood on a note, or their account does things they did not do. Do not wait for a new one, and do not lock them out.

1. On their sheet, press **Someone knows it** under **Password**.
2. Press **End it now** to confirm.

Or tell an agent what happened: "Lena entered her password on a fake page. Make it useless."

Result: the old password opens nothing any more, at once. Everyone signed in with it is out, on every device, and app passwords, mail passwords and connected assistants end too. Lena gets a mail with a link to choose a new one; without mail, you get a one-time password to hand over. Her second factor stays.

Note: a new link alone does not do this, and neither does "Forgot your password?". After **Send a link** the old password works until the person chose a new one.

## Someone has a new phone

With the old phone at hand they need nobody: in their Settings, under **Password and phone**, they press **New phone**, scan the code with the new one and take the old one out ([How people sign in](https://get.eigen-platform.com/docs/guide/sign-in.md)). Only a phone that is gone is yours to reset.

## Their phone is lost

This also ends their password, app passwords, sessions and mail passwords, because without a device the sign-in would skip the code. Tell them first: they set up mail on each device anew.

1. On their sheet, press **Lost it** under **Two-factor sign-in**.
2. Press **Block it and send the link** to confirm.
3. Make sure the new invite reaches them: by mail, or hand over the one-time password the sheet shows.

Result: they choose a new password with the invite. When the cell asks for a code from the phone (a second factor), they connect the new phone at their next sign-in.

Note: the invite is their only way back in.

## You are the only admin

You cannot sign in yourself, and nobody else has an admin role? The built-in account `admin` lets you in.

1. Sign in to the cell's first machine and run `sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d`. It shows the password of `admin`.
2. Open the console and sign in as `admin` with it.
3. Open **Team and access**, click yourself, and do what fits: **Send a link** for a forgotten password, **Lost it** for a lost phone.
4. Sign out and come back with your own account.
5. Give a second person the admin role, so that next time they help you ([Who may do what](https://get.eigen-platform.com/docs/guide/roles.md)).

## Unlock an account

On the sheet of someone marked "locked", press **Unlock**.

Until then their open page says that the account is locked for now and which admins unlock it; the sign-in page says that it is closed. After that they sign in again with the password and second factor they had. App passwords and mail passwords the lock ended stay ended: send a link, and for mail make a new mail password.

## Good to know

- An invite needs an email to go by mail. If the person has none, press **Add** beside **Mail goes to** on their sheet, type it, then send the link. The same form changes the name; the username stays. When their mail goes to a mailbox on the cell, they get a one-time password instead of a link: the mailbox opens only once they are signed in.
- Everyone changes their own mail address in Settings ([Tell the agents how you like it](https://get.eigen-platform.com/docs/guide/agents-and-you.md)).
- After ten wrong passwords in a row the sign-in blocks for a while. That is no lock: it lifts by itself.

## If it does not work

- **Send a link** is missing: the person is locked. Unlock them first.
- The invite is refused for a locked account: unlock them, then send the invite.
- The link in the invite mail does not work: it ran out after 7 days, a newer invite ended it, they chose a password with it already, or their mail address changed since. The page behind the link says which. When it says that somebody else is signed in, they press **Sign out** there and go on: the link opens again by itself. The person's sheet shows **Invitation ran out** with the day; press **Send the link again**. Who sent it and when stands under **Show for technicians**. An invite that waits shows **Invitation waits** the same way, and the person is marked invited on Team until they sign in. To take an invite back, press **Withdraw** there: someone who never signed in has nothing to keep, so the account goes with it, and you can invite them again any time.
- A right password is refused: ten wrong tries may have blocked the sign-in for a while. Wait.
- The code from the authenticator app is refused: the phone's clock may be off. Or press **Lost it**, as above.
- The new password is refused: it is shorter than the cell's password length, or equal to the username ([Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md)).
- Signing in loops back to the sign-in page: the person has no account, or it is locked or removed. Check Team.
- The console says "Something went wrong": press **Sign in again**.

## Details

- You cannot unlock, sign out or disconnect the phone of yourself, a machine account, an agent's account or a superuser: another admin does it.
- A person with no authenticator device shows "missing" under **Two-factor sign-in**, or "at the next sign-in" when the cell requires one, with no **Lost it**: there is nothing to reset.
- **Change name or mail address** saves only what you changed, so two admins editing one person do not undo each other. An empty email takes the address away. With a mailbox on the cell, their mail goes there from then on; without one, apps know the person by an address the cell gives them, `firstname.lastname@cell.example.com`, and nobody mails them. Either way, invites then show a one-time password.
- If the mail server does not answer at that moment, their mail passwords end once it does. Until then Team says on the person's tile "mail still open".
- Every one of these steps is in the audit log ([Read the audit log](https://get.eigen-platform.com/docs/guide/audit.md)). A phone disconnected this way also mails the other admins, and the person themselves: "Your second step to sign in was reset by" and your name.
