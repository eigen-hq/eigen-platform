---
title: "Your own mail domain"
summary: "Put your people's addresses on your company's domain, such as anna@example.com, and let apps send from it."
area: Mail
icon: mail
page: /organization
---

By default, mail addresses on the cell end in the cell's own domain, such as `jane@{{domain}}`. That is a technical name nobody hands to customers. This section moves the cell's mail to your company's domain, such as `jane@example.com`, and explains how apps then send mail as `wiki@example.com` and arrive, instead of landing in spam.

It needs the cell's own mail server (Guide: System mail and mail health) and works with mailboxes (Guide: Mailboxes for your people). A cell has one mail domain at a time and no aliases: all mailboxes move together, and a second domain or a nickname such as `anna@` for the username `anna.smith` does not exist.

## Move mail to your domain

Under Organization, `https://console.{{domain}}/organization`, in **Mailboxes**, press **Mail domain** (admins).

1. Type **The company's domain**, such as `example.com` (a name with a dot, in lowercase, not an address), and press **Check DNS**.
2. The console looks up the records your domain needs, right now, and shows each: **Set** once DNS answers with it, **Missing** if it does not, **Not checked** if DNS gave no answer. Add what is missing at your domain provider, then press **Check DNS** again. The records, with the exact values the console shows (copy them from there):
   - DKIM, a TXT record under `<selector>._domainkey.example.com` with the cell's public key. It proves the domain is yours, and it makes receivers trust mail the cell signs. It is the one record the switch waits for.
   - SPF, a TXT record at `example.com`: `v=spf1 ip4:<the server's address> -all`. If the domain already has an SPF record (many do: for the office suite, a newsletter tool), add `ip4:<address>` to it instead of making a second one, which would break both.
   - DMARC, a TXT record at `_dmarc.example.com`: `v=DMARC1; p=quarantine`.
   - MX, at `example.com`: `10 mail.{{domain}}`. Set it last: until then, mail to `example.com` still goes to its current provider, and the console says "Mail ... goes elsewhere until its MX record names mail.{{domain}}".
   - The server's own name, A and PTR, stay on the cell's domain and need no change: the server keeps the name `mail.{{domain}}`, so its certificate and address records are already right.
3. The console shows whether the domain is "proven yours". Until DKIM answers it says "Add the DKIM record below first", and the switch button is disabled. The console also lists:
   - the people whose mail the switch would put into a mailbox that is not theirs (**taken**: `anna@example.com` of the person `anna.smith` while the mailbox `anna` is another person's, or an address an app sends from). The switch waits until none is left: give them another address or their own mailbox first.
   - the people whose address on the new domain has no mailbox yet (**missing**): once the cell takes the domain, the mail it sends them bounces. Add their mailboxes first. This does not block the switch.
4. Press **Switch to** and the domain, when proven and nobody is taken. The page first says what happens: every mailbox and the cell's sender move to `@example.com`, mail apps then sign in with the new address, and mail to the old address is no longer taken.

What the switch does, in a minute or so:

- Every mailbox, the logins of their mail apps and the lists `postmaster@` and `abuse@` move to the new domain. People sign in to their mail apps with the new address and the same mail password. They must change the account's login (and the email address) in each device, or make a new account. Mail to the old address is refused from then on. Tell your people before you press it.
- The cell's own mail (invites, warnings) comes from `cell@example.com`.
- Apps that send mail get addresses on the new domain (below).
- Invites and the delivery check follow the new domain. Mail to `@example.com` is delivered by the cell itself from now on, so MX must be set (or mail to the domain goes missing).
- No new certificate is needed: the server's name did not change.

Go back any time: open **Mail domain** and press **Back to** the cell's domain. No DNS record is needed to go back. Everything moves back the same way; the records you added stay at your domain provider until you remove them.

Agents help with this. Ask "move our mail to example.com". The agent reads what the domain needs (`getMailDomain`: which records are set, whether it is proven, who would be taken or missing), tells you which records to add at your DNS provider (MX last, and the cell's address added to an existing SPF record), and proposes the switch (`setMailDomain`) only once the domain is proven and nobody is taken. You approve the proposal and everything moves, because every address changes, which only a person decides. After you approve, the agent reads `getMail` to confirm that it worked. The agent cannot add the DNS records: you do that at your domain provider.

## Apps that send mail

Many apps send mail (a wiki's notifications, a ticket tool's replies, a password manager's invitations). An app declares that in its manifest with `needs.mail`. The cell then gives the app a login of its own on the cell's mail server, `<app>@example.com` (or on the cell's domain), so you hand out no password and the app never gets the cell's credentials.

- The app's page has a section **Mail**. It says "Sends as wiki@example.com", whether the cell's mail server delivers it or relays it through the mail server the cell sends system mail through, and that it can send from this address only and replies to it are refused. **Login** shows the server (inside the cell only), the user and where the password is kept.
- While the cell makes the login, the section says "Getting its mail login", or "No mail login yet" with the reason and **Waiting**, and the app starts once it has one. A cell without its own mail server gives no login, and the app waits and says why. A name that a person's mailbox or the server's reserved names (such as `postmaster`) already has waits for another name.
- The app sends as itself only. Its From address is exactly its own, and a different one is refused. Mail to the app's address is refused: it does not read mail. An app that should receive mail (a ticket tool's inbox) is a different feature that does not exist.
- Mail goes out signed with DKIM for the mail domain, so receivers trust it as much as your people's mail. With another server set as system mail, the app's mail is relayed through it instead.
- Company apps only. A personal app and a copy of an app get the same settings but with a password the server does not know: they start but send nothing as the company, and the section says "Sends no mail". A copy so that people never get its mail twice.
- When you switch the mail domain, the app's address moves with it. If a person's address on the new domain is the same as an app's (`wiki@example.com` while a person has it), the switch lists it under taken, and the cell never lets an app take a person's address.
- Remove the app, or take `needs.mail` away, and its account goes with its login and the mail it got.
- An agent that packages or fixes an app wires its mail settings to these values (the server, the user, the From) and checks `mail` of the app after the change.

## When something goes wrong

- **Switch to** is disabled: the domain is not proven yet (the DKIM record does not answer, or DNS has not spread; wait and press **Check DNS** again) or someone is taken.
- The switch fails with "add the TXT record ... first": the DKIM record is not visible to the cell's resolver yet.
- After the switch, mail to the domain does not arrive: MX is not set, or still points to your old provider, or ports 25, 465 and 993 are closed (Guide: Mailboxes for your people).
- Mail from the cell lands in spam: SPF, DKIM or DMARC for the new domain is not set; the **System mail** sentences say which. If you have an SPF record at the domain from before, it may not include the cell's address.
- Mail apps cannot sign in after the switch: they still use the old address as login. Change it to the new address.
- A warning that the MTA-STS policy of your domain names other servers: one from the old provider is still published. Change its `mx` lines or remove it, or senders that follow it refuse mail to the domain once MX names the cell.
- The wiki's mail does not arrive: open its page, **Mail**. A failed login says which step failed and that the cell tries again; check the cell's mail server is healthy under **System mail**.
