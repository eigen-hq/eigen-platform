> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Use your own mail domain

Put your people's addresses on your company's domain, such as anna@example.com, and let apps send from it.

Mail addresses on the cell end in its technical domain, such as `jane@cell.example.com`. Move them to your company's domain, such as `jane@example.com`. Apps that send mail move with it.

If your company is at Microsoft 365 or Google Workspace today, do not start here: [Bring your company over from Microsoft 365 or Google Workspace](https://get.eigen-platform.com/docs/guide/move-your-company.md). It brings the mailboxes too and switches the domain at the right moment.

Before you start: you need an admin role, the cell's own mail server ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)) and access to your domain's DNS. Tell your people first: after the switch their mail apps need the new address as login.

## Move mail to your domain

1. Open Mail, `https://console.cell.example.com/mail`, press **Address and sending** and, beside **Your own domain**, **Set up**.
2. Type your domain, such as `example.com`, and press **Check**.
3. Add each record shown as **Missing** at your domain provider, with the value the console shows: DKIM, SPF and DMARC. Press **Check** again until the console says the domain is proven yours.
4. Look at the people listed. Give each one under **Mail would land in the wrong mailbox** another address or their own mailbox: the switch waits for them. Add a mailbox for each one under **No mailbox here yet**, or mail to them bounces.
5. Press **Switch to** `example.com`. The page first says what will happen. Mail from outside still goes to your current provider.
6. Right after it, replace the MX record of your domain with the one the console shows. Take the old ones away, or mail goes now here, now there. Not before the switch: until then the cell refuses mail to that domain.

Result: within a minute or so, every mailbox, the cell's sender `cell@example.com` and the apps' addresses are on `@example.com`. People sign in to their mail apps with the new address and the same mail password: they change the login and the address in each device, or make a new account. Mail to the old addresses is refused from then on. For a day or two some mail may still reach the old provider, so look there too before you cancel.

## Go back

Press **Address and sending** and, beside your domain, **Change**, then **Back to** `cell.example.com`. No DNS record is needed, and everything moves back the same way.

## Good to know

- A cell has one mail domain at a time: all mailboxes, shared ones too, move together, and there is no second domain or nickname for a person. For an address several people answer, such as `contact@`, make a shared mailbox ([Give people a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md)).
- An app that sends mail, such as a wiki's notifications, gets a login of its own on the cell's mail server, so you hand out no password. Its page says under **Mail** what it sends as, such as `wiki@example.com`. Mail to that address is refused. An app that answers mail gets a shared mailbox instead ([Give people a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md)).

Tip: ask the agents "move our mail to example.com". They tell you which records to add and propose the switch once the domain is proven and no mail would land in the wrong mailbox. You approve it, and you add the DNS records yourself.

## If it does not work

- **Switch to** is disabled: the domain is not proven yet (the DKIM record does not answer, or DNS has not spread: wait and press **Check** again), or mail of someone would land in the wrong mailbox.
- The switch fails with "add the TXT record ... first": the cell does not see the DKIM record yet.
- Mail to the domain does not arrive after the switch: MX is not set or still names your old provider, or ports 25, 465 and 993 are closed ([Give people a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md)).
- Mail from the cell lands in spam: SPF, DKIM or DMARC for the new domain is not set; **Delivery** says which. An SPF record from before may lack the cell's address.
- Mail apps cannot sign in after the switch: they still use the old address as login. Change it to the new one.
- A warning that the MTA-STS policy of your domain names other servers: the old provider's policy is still published. Change its `mx` lines or remove it, or senders that follow it refuse mail.
- An app's mail does not arrive: open its page, **Mail**. A failed login says which step failed and that the cell tries again. Check that the mail server is healthy under **Delivery**.

## Details

- The domain: a name with a dot, in lowercase, not an address. **Not checked** means DNS gave no answer.
- DKIM: TXT at `<selector>._domainkey.example.com` with the cell's public key. It proves the domain is yours and is the one record the switch waits for. Until it answers, the console says "Add the DKIM record below first".
- SPF: TXT at `example.com`, `v=spf1 ip4:<the server's address> -all`. Many domains have one already: add `ip4:<address>` to it, since a second one breaks both.
- DMARC: TXT at `_dmarc.example.com`, `v=DMARC1; p=quarantine`.
- MX: at `example.com`, `10 mail.cell.example.com`. Until it is set the console says mail "goes elsewhere until its MX record names mail.cell.example.com".
- The server keeps the name `mail.cell.example.com`, so its A and PTR records and its certificate need no change.
- **Mail would land in the wrong mailbox**: the switch would put someone's mail into a mailbox not theirs, such as `anna@example.com` of the person `anna.smith` while the mailbox `anna` is another person's, or an address an app sends from. The cell never lets an app take a person's address.
- The switch also moves the logins of mail apps and the lists `postmaster@` and `abuse@`. Invites and the delivery check follow the new domain.
- An app asks for mail with `needs.mail` in its manifest and gets the login `<app>@` the mail domain. **Login** on its page shows the server (inside the cell only), the user and where the password is kept.
- An app's From must be exactly its own address. Its mail is signed with DKIM for the mail domain, or relayed through the other server when one is set for system mail.
- Until an app has a login it waits and says why ("No mail login yet", **Waiting**), for example without the cell's own mail server, or when a mailbox or a reserved name such as `postmaster` has its name. Personal apps and copies start but send nothing ("Sends no mail"). Removing the app or `needs.mail` removes its account and its mail.
- Agents read the domain's state with `getMailDomain`, propose the switch with `setMailDomain`, which a person approves, and confirm it with `getMail`. They cannot add DNS records.
