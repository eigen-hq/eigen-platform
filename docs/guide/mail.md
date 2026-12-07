---
title: "System mail and mail health"
summary: "Set how the cell sends its own mail (invites, warnings), through its own server or another one, and keep it out of spam."
area: Mail
icon: mail
page: /organization
---

The cell sends mail on its own: invitations to new people, and warnings to the admins when something needs attention (Guide: Watch the health of the cell). This is system mail. It is set under Organization, `https://console.{{domain}}/organization`, in the section **System mail** (admins). Mailboxes for your people are a separate thing (Guide: Mailboxes for your people), and so is moving mail to your company's own domain (Guide: Your own mail domain).

Without system mail nothing breaks: invites come back as links you hand over yourself, and warnings stay in the console and in the warning channels (Guide: Watch the health of the cell). The section says "No mail server yet" until you set one.

The cell can send in two ways. Choose one.

## The cell's own mail server

The cell runs a mail server of its own (on a cell that has one: a cell behind NAT, without a public address of its own, does not). It needs no outside service and its mail goes straight from your server to each receiver. It is also the server your people's mailboxes use. The price: receivers accept its mail only when it looks like a proper mail server. The first setup takes a few days, because the hosting provider has to act.

1. Ask your hosting provider to allow outgoing mail on port 25 for your server. Many providers, Hetzner among them, block it on new servers until you ask.
2. At the hosting provider, set the server's reverse DNS (PTR) so that its public address answers `mail.{{domain}}`. In the Hetzner Cloud Console it is under the server, Networking, the edit button next to the IP address. Receivers check that the server's name and its address lead to each other, and mail from a server where they do not is often refused.
3. Add the DNS records at your domain provider. **System mail** lists each record with its exact value, the type and the name, and a tag that shows **Set** once DNS answers with it, **Missing** if it does not, and **Not checked** if DNS did not answer (the next check looks again). The records:
   - SPF, a TXT record at `{{domain}}`: `v=spf1 ip4:<the server's address> -all`. It says which server may send for the domain. If the domain already has an SPF record, add `ip4:<address>` to it instead of making a second one (a second SPF record breaks both).
   - DKIM, a TXT record at the name the list shows (the selector, then `._domainkey.{{domain}}`): `v=DKIM1; k=rsa; p=<the key>`. The cell signs its mail with the matching key.
   - DMARC, a TXT record at `_dmarc.{{domain}}`: `v=DMARC1; p=quarantine`. It tells receivers what to do with mail that fails the other checks.
   - A (or AAAA for an IPv6 address), at `mail.{{domain}}`, pointing at the server's address. The wildcard record from the installation usually covers it.
   - PTR, set at the hosting provider, as in step 2. DNS tools at your domain provider cannot set it.
   - MX, at `{{domain}}`: `10 mail.{{domain}}`. It sends mail for your domain to the server. Without it, mail to the domain goes elsewhere. Only needed for mailboxes, not for sending.
4. Press **Use the cell's own server**. The cell first checks that it reaches port 25 of the mail servers of your people's addresses, because sending needs it. This needs at least one person whose address is outside the cell's domain (an address on the cell's own domain does not count, nor does one whose domain takes no mail). If it does not reach them, nothing changes and the console says why: usually the provider blocks port 25, or there is no person with an outside address yet. Add one in Organization first.

The check writes no mail and changes nothing when it fails. When it passes, the line says the cell sends its own mail, the sender is `cell@{{domain}}` (or `cell@` of your own mail domain), and admins with a mail address hear when an app needs attention. **DNS records** under the line opens the list again at any time.

The section shows, as short sentences with a colored icon, how the server stands:

- "Receivers trust mail from the domain: SPF, DKIM and DMARC answer", or "Receivers may file mail ... as spam: DKIM does not answer yet" and the same for SPF and DMARC.
- "Mail to the domain comes to the cell", or "Mail goes elsewhere until its MX record names mail.{{domain}}".
- "The server's name and its address lead to each other, as receivers check", or what to set: the PTR at the hosting provider, or the A record.
- The daily health check, below.

## Another mail server

Any mail service with SMTP works: your company's mail server, Microsoft 365, Google Workspace, or a mail delivery service. Under **System mail** press **Set up** (the first time), **Change** (to edit the one you set) or **Use another server** (to leave the cell's own server). Enter:

- **Server**: its host name, such as `smtp.example.com`.
- **Port**: 587 with STARTTLS (the default) or 465 with TLS from the start.
- **Sender**: the address invites and warnings come from, such as `cell@example.com`. The service must accept it as a sender.
- **Login** and **Password**: the account the cell signs in with. When you change a setting and leave the password empty, the cell keeps the old one if the server and login are the same.
- **TLS from the start (port 465)**: tick it for port 465. The connection must use TLS in either form; a server that offers none is refused.

Press **Check and save**. The cell connects with TLS, signs in and checks that the sender is accepted, without sending any mail. Only if that works do the settings change. A refusal says why (wrong password, port closed, certificate error, sender not accepted).

An agent can propose the settings in its task (`setMail`); you approve it there and type the password yourself, because agents never see or send a password. The same call with its own server on is what **Use the cell's own server** does (the agent's version waits for your approval too). Agents read how the cell sends with `getMail`.

Mailboxes and mail for apps need the cell's own server. When you choose another server for system mail, the own server stays what it is for mailboxes, and apps that send mail with their own login keep working, relayed through the other server (Guide: Your own mail domain).

## Mail health

The cell checks its own mail server daily, and within the hour after a new mail domain or address, from inside the cell. The results show on **System mail** in plain sentences, and the admins get a mail (and the warning channels a message) once when something turns bad:

- Blocklists: Spamhaus ZEN and SpamCop for the server's address, Spamhaus DBL for the domain. "Not on Spamhaus ZEN and SpamCop" is good. A listing means many receivers refuse or bin the cell's mail: find what sent spam (a hacked account, an app with a bad login, an old open relay), then ask the list to remove it; the line links the list's lookup page. A list that did not answer the cell's resolver (Spamhaus refuses public resolvers and heavy use) is never shown as clear: look the address up there yourself.
- DNS records that were set and no longer answer: someone edited the zone. A record never set is the setup the list already shows.
- MTA-STS: a policy of the mail domain that names other mail servers while MX names the cell, which makes senders that follow it refuse mail. Change its `mx` lines or remove it. No policy is fine: it is optional.
- The certificate mail apps see, with its end date. The cell renews it itself; a warning means it did not.

The last line, "Checked <time>, again each day", tells when the check last ran.

## When something goes wrong

- Invites and warnings land in spam, or receivers refuse them: a record is not set (DKIM, SPF or DMARC; read **System mail**), or the PTR does not name `mail.{{domain}}`, or the address is on a blocklist.
- "port 25 is not reachable from the cell": the hosting provider blocks outgoing mail. Ask them to open port 25, or use another mail server.
- "a person needs a real mail address outside the cell's domain": give one person such an address first.
- **Check and save** fails: the message is the server's answer. Check server, port and TLS (587 with the box unticked, 465 with it ticked), the login, and that the sender belongs to the account.
- Mail worked and stopped: a mail server password changed, a record was removed, or the address is listed. Open **System mail** and read the sentences.
- Ask an agent: "why does our mail land in spam?" The agent reads `getMail`, which records are set and the daily health, and tells you what to change at your DNS provider or hoster.
