# Guide: Mail and mailboxes

The cell mails invites to new people and warns admins when something needs attention. With its own mail server it also keeps mailboxes for your people, on the cell's domain or on your company's own domain. Everything about mail is in Organization, `https://console.{{domain}}/organization`, sections **System mail** and **Mailboxes**. Without mail nothing breaks: invites come back as links to hand over, and warnings stay in the console.

Ask the agents: "set up mail", "why does our mail land in spam?" or "move our mail to example.com" in the ask box. The agent reads how the cell sends (`getMail`), which DNS records are set, and the daily mail health (blocklists, MTA-STS, certificate); it tells you which records to add and proposes the switch, and you approve it and enter any password yourself.

System mail, the first way: the cell's own mail server. It needs no outside service, but receivers take its mail only when it is set up like a proper mail server. The first time this takes a few days, because the hosting provider has to act.

1. Ask your hosting provider to allow outgoing mail on port 25 for your server. Many providers, Hetzner among them, block it on new servers.
2. At the hosting provider, set the server's reverse DNS (PTR) to `mail.{{domain}}`. In the Hetzner Cloud Console it is under the server, Networking, the edit button next to the IP address.
3. Add the DNS records at your domain provider. **System mail** lists each record with its exact value (SPF and DMARC as TXT records, the DKIM key as a TXT record at `mail._domainkey.{{domain}}`, the MX record for `{{domain}}` and an A record for `mail.{{domain}}`, which the wildcard record from the installation usually covers). Each shows **Set** once DNS answers with it.
4. Press **Use the cell's own server**. The cell first checks that it reaches the mail servers of your people's addresses on port 25; this needs at least one person with an address outside the cell's domain. If it does not reach them, nothing changes, and the console says why.

A cell behind NAT, without a public address of its own, has no own mail server: use another server.

System mail, the second way: another mail server. Any mail service with SMTP works, for example your company's mail server or a mail delivery service. Under **System mail**, press **Set up** (or **Use another server**), enter **Server**, **Port**, **Sender**, **Login** and **Password**, and press **Check and save**. The cell signs in once as a test and keeps the settings only if that works. The connection must use TLS: STARTTLS on port 587, or **TLS from the start (port 465)**.

Mailboxes (only with the cell's own mail server). Each person gets the address of their username at the cell's mail domain: `jane@{{domain}}` for the person `jane`, or `jane@example.com` once you switched to your company's own domain (below); **Mailboxes** shows the domain in use. people read and send mail in any mail app (Apple Mail, Outlook, Thunderbird, a phone's mail app). What you do once, on top of the records above:

- Open inbound TCP 25, 465 and 993 in your provider's firewall and the server's own: 25 receives mail from other servers, 465 sends from mail apps, 993 reads mail in mail apps.
- Set the MX record `{{domain}} MX 10 mail.{{domain}}` at your domain provider: other servers find your mail server through it.

The console cannot see your firewall from inside the cell. Check the ports from another computer, not from the server: `nc -vz mail.{{domain}} 25` says succeeded or open (repeat it for 465), and `openssl s_client -connect mail.{{domain}}:993 -quiet` shows the server's greeting.

Make a mailbox:

1. Under **Mailboxes**, press **Add a mailbox** and choose the person.
2. Open the mailbox and make a mail password for each device: enter where it is used, for example Phone, and press **Make a password**. The console shows it only this once.
3. In the mail app, add an account by hand (IMAP): the person's full address as email and login, the mail password from step 2, incoming server (IMAP) `mail.{{domain}}` port 993 with SSL/TLS, outgoing server (SMTP) `mail.{{domain}}` port 465 with SSL/TLS and password authentication.

Mail apps never get the person's cell password: each device has its own mail password, which you remove in the mailbox when the device is gone. Locking a person, removing them or resetting their second factor ends all their mail passwords at once; their mail stays until you remove the mailbox. Removing a mailbox deletes all its mail and cannot be undone. Mailboxes are backed up every night with their own schedule (see Guide: Backups and restore).

Your company's own mail domain (for example `@example.com` instead of `@{{domain}}`): under **Mailboxes**, press **Mail domain**, enter **The company's domain** and press **Check DNS**. The console lists the records to add at your domain provider, each marked **Set** once DNS answers with it. If the domain already has an SPF record, add the cell's address to it instead of a second one, and set the MX record last: until then, mail to the domain still goes to its current provider. Once DNS proves the domain yours (its DKIM record answers) and nobody's address is taken, press the switch. Every mailbox and the cell's sender then move to the new domain, and mail apps sign in with the new address; the mail server keeps the name `mail.{{domain}}`. **Back to** the cell's domain goes back any time. A cell has one mail domain at a time and no aliases. The agents read the current state with `getMailDomain`.

When mail goes wrong:

- Mail from the cell lands in spam: a record under **System mail** is not set, or the PTR does not name `mail.{{domain}}`.
- Mail sent to a mailbox does not arrive: the MX record is not set, or inbound port 25 is closed.
- A mail app cannot connect: inbound port 465 or 993 is closed. The login is the full address and a mail password from the console, not the cell password.
- A mail app warns about the certificate: the cell has self-signed certificates, or `mail.{{domain}}` does not point to the server yet; the cell gets its certificate once DNS answers.
- "port 25 is not reachable from the cell": the hosting provider blocks outgoing mail. Ask them to open port 25, or use another mail server.
