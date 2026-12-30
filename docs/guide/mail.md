> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set up the cell's mail

Choose how the cell sends invites and warnings, through its own mail server or another one, and keep its mail out of spam.

The cell sends mail on its own: invites to new people and warnings to the admins. Until you set how it sends, nothing breaks: invites come back as links you hand over yourself, and warnings stay in the console.

Before you start: you need an admin role. Choose one way to send:

- The cell's own mail server: no outside service, and your people's mailboxes need it. Your hosting provider may have to open a port first, which takes days at some. A cell without a public address of its own (behind NAT) has none. It takes no memory until it is needed: it starts by itself with the first mailbox, the first app that sends mail, or once the cell sends through it, and stops again when nothing uses it.
- Another mail server: any service with SMTP, such as your company's mail server, Microsoft 365, Google Workspace or a mail delivery service.

## Use the cell's own mail server

1. Ask your hosting provider to allow outgoing mail on port 25 for your server. Many block it on new servers, some until the account is a few weeks old or its first invoice is paid. Look at the server's firewall there first: a rule that blocks mail you delete yourself.
2. At the hosting provider, set the server's reverse DNS (PTR) to `mail.cell.example.com`. Under **Delivery**, **Show me how** gives the values and says once it is right.
3. Open Mail, `https://console.cell.example.com/mail`. Press **Address and sending**: **Records of your domain** lists each DNS record your domain needs, with its exact value. Once the server runs, **Records** under **Delivery** shows them.
4. Add the records at your domain provider: SPF, DKIM and DMARC. With mailboxes, add MX last, once everyone has theirs: from then on mail to your domain arrives here and no longer at your provider until now. Add to an SPF record that exists, never make a second one. If your website or a newsletter sends mail from your domain too, its server belongs into the SPF record as well; its provider names the value. Each shows **Set** once DNS answers with it. If your DNS takes dynamic updates, the cell sets them itself ([Let the cell set its DNS records](https://get.eigen-platform.com/docs/guide/dns-records.md)).
5. Press **Address and sending**, then **Use the cell's own**. The cell checks that it reaches the mail servers of your people's addresses. If its own server does not run yet, it starts now: the first time that takes up to two minutes, a note on the page says so, and you only keep the page open.

Result: **Address and sending** says the mail is sent by the cell's own server, from `cell@cell.example.com`. **Delivery** draws the way of your mail out of the cell and into it, with each check other mail servers make as a station on it.

## Use another mail server

1. Open Mail. While nothing is set yet, the page asks for a mailbox to send from: where it knows your provider, your mail address and its password are enough; press **Check and save** and you are done. Else, or to leave the cell's own server, press **Another server** (under **Address and sending**, or **Sending** without a mail server of the cell's own).
2. Fill in **Server** (such as `smtp.example.com`), **Port**, **Login**, **Password** and **Sender** (such as `cell@example.com`). Port 465 switches **TLS from the start (port 465)** on by itself.
3. Press **Check and save**. The cell connects, signs in and checks the sender, without sending mail.

Result: the settings change only if the check worked. To edit them later, press **Change** beside the server.

## See what comes in and goes out

With the cell's own mail server, Mail shows the last 14 days as one picture, **Two weeks of mail**: a pile of letters for each day, what came in on the upper shelf and what went out on the lower one. Gray is what was caught as spam or came back. It starts with today; press a day for its numbers. **Spam** says how much the spam filter put into Junk today and in the last 14 days, and **Who sends** shows today's senders against their usual day. A mail in Junk is not lost: its person finds it in their Junk folder. If someone misses a mail, ask in the box on Mail; the agent looks where it went.

The cell counts only: it never reads a subject, a sender or a word of the mail for this. With another mail server set and no mail server of the cell's own, that server has these numbers, not the cell.

## Good to know

- Mailboxes and the mail of apps always use the cell's own server. With another server set, apps' mail is relayed through it.
- The cell checks its own mail server daily and shows the result under **Delivery**. When something turns bad, the admins get one mail and the warning channels a message.

Tip: ask the agents "why does our mail land in spam?" They read the records and the daily check, and tell you what to change at your DNS provider or hoster.

## If it does not work

- Invites and warnings land in spam, are refused, or stop arriving: a DKIM, SPF or DMARC record is not set or was removed, the PTR does not name `mail.cell.example.com`, the address is on a blocklist, or the other server's password changed. Look at **Delivery**: the line breaks at the station that needs a look. Press the station to read why, then **Fix with me**.
- "This server may not send mail to others yet": the hosting provider keeps port 25 closed for outgoing mail. Ask them to open it, or use another mail server.
- "There is no room for the mail server yet": it runs on the cell's first machine only, so another machine does not help. Pause an app nobody needs right now, or use another mail server.
- Mail from outside does not arrive, or mail apps outside the office cannot connect: ask Ops "why does our mail not arrive?". It checks from outside the cell which ports reach it and says for each port what blocks it: a firewall on the way ("port 25 is blocked before your cell: open it on your firewall or router, or ask your hosting provider"), a router that does not forward the port to the cell's machine, or the mail server itself. The daily check does the same and warns you.
- It asks for a person with a real mail address outside the cell's domain: give one person such an address first ([Add a person](https://get.eigen-platform.com/docs/guide/people.md)).
- **Check and save** fails: the message is the server's answer. Check server, port and TLS (587 with the box unticked, 465 with it ticked), the login, and that the sender belongs to the account.
- The server's address is on a blocklist: find what sent spam (a hacked account, an app with a bad login, an old open relay), then ask the list to remove it. The **Blocklists** station under **Delivery** links the list's lookup page. While the cell is listed, it holds any sender who sends more than usual.
- "Mail from outside waits at its senders": the final export of a move paused it, so no mail stays behind ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)). If you stay, press **Take mail again**.
- "Mail from ... is held" in your inbox: the cell stopped a sender who sent far more than usual or whose mail bounced a lot. Its mail waits; nothing is lost. The Mail page shows it at the top under **Waits for you**: press **Let it send** if it was wanted, or **Lock the mailbox** if someone took it over ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)).
- A newsletter or a shop mails more than 100 an hour or 500 a day: the rest waits and goes later. Under **Who sends**, press the sender (or **Another sender** for an address that sent nothing today), say how many people get its mail and press **Set its limit**; **Same as everyone** takes it away again.
- A wrong mail is going out right now: under **Who sends**, press the sender, then **Stop this sender**. Its mail waits until you press **Let it send**; mail to it still arrives.
- A warning about the MTA-STS policy: a policy of the mail domain names other mail servers while MX names the cell, so senders that follow it refuse mail. Change its `mx` lines or remove it.

## Details

The records **Records** lists under **Delivery**, each tagged **Set**, **Missing**, or **Not checked** when DNS did not answer (the next check looks again).

- SPF, TXT at `cell.example.com`: `v=spf1 ip4:<the server's address> -all`. Add `ip4:<address>` to one that exists: a second SPF record breaks both.
- DKIM, TXT at the selector the list shows, then `._domainkey.cell.example.com`: `v=DKIM1; k=rsa; p=<the key>`.
- DMARC, TXT at `_dmarc.cell.example.com`: `v=DMARC1; p=quarantine`.
- A at `mail.cell.example.com`, to the server's address. The wildcard record from the installation usually covers it. Mail runs over IPv4 only: other mail servers that try the wildcard's AAAA record first go on over IPv4.
- PTR, only at the hosting provider (on the server's page, in the network settings next to the IP address, as Reverse DNS, rDNS or PTR). Receivers check that name and address lead to each other.
- MX at `cell.example.com`: `10 mail.cell.example.com`. Only for mailboxes, not for sending.

- The port 25 check needs a person with an address outside the cell's domain, at a domain that takes mail. It sends no mail. With your own mail domain the sender is `cell@` that domain.
- What a refusal means: "does not take this name or password" is the login (some providers want an app password, made in the mailbox's settings); "does not answer" is the server or its port; "may not send as" is a sender the login does not own.
- Another server: port 587 with STARTTLS (the default) or 465 with TLS from the start; a server without TLS is refused. An empty password on a change keeps the old one if server and login stay the same.
- The daily check, also within the hour after a new mail domain or address, looks at records that stopped answering, the MTA-STS policy (none is fine), the certificate (the cell renews it; a warning means it did not) and the reputation lists you turned on ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)). With none turned on, it checks no blocklist and says so: look the server up by hand at [Spamhaus](https://check.spamhaus.org/) or [SpamCop](https://www.spamcop.net/bl.shtml); the **Blocklists** station links both with the server's address filled in. A blocklist that did not answer or refused the cell is never shown as clear: look the address up there yourself.
- The check from outside needs the naming service (setting CELL_NAMES_URL): it connects back to the cell's own address on 25, 465 and 993, and on 80 and 443, the way any mail server or person on the internet does, and reads the mail server's greeting. Nothing answering means a firewall on the way; an address that refuses means nothing takes the port there. Agents check now with `checkOutsidePorts`.
- Each sender's limits, the held senders, today's biggest senders and the cell's mail on each of the last 14 days (sent, bounced, received, spam; days are UTC days, and a day before the cell counted incoming mail has no received or spam): `listMailSenders`; a sender's own limit: `setSenderLimit`; `releaseMailSender` and `lockMailSender` decide on a held one.
- Agents read all this with `getMail` and propose settings with `setMail`. You approve them and type the password yourself: agents never see one.
