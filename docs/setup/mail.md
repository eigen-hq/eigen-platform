> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Prepare mail

Reverse DNS and port 25: what they are, whether you need them, and how to set them at any provider.

## Do you need this?

| What you want | |
|---|---|
| Mailboxes such as `anna@example.com` on your own server | Yes, do both steps |
| Mail stays at Microsoft, Google or another provider | No. [Go on with the installation](https://get.eigen-platform.com/docs/setup/install.md) |
| Not sure yet | Skip it. You can do it at any time |

Without it, everything else works: apps, sign-in, certificates. Invites and warnings can go out through a mailbox you already have.

## Why mail needs more than a website

Anyone can rent a server and send mail in your name. So before Gmail or Outlook accept a mail, they check who sends it:

1. Your server connects and says: "I am `mail.cell.example.com`."
2. The other side looks up the server's address. Which name belongs to `203.0.113.10`?
3. The names match: the mail is accepted. They do not: spam, or refused.

Normal DNS leads from a name to an address. This lookup goes the other way, from the address to a name. That is why it is called **reverse DNS** (also rDNS or PTR record). It names the mail server because only mail servers get checked this way. Browsers never ask for it.

The address belongs to your server provider, so you set the entry there, **not where you bought the domain**.

## 1. Set reverse DNS

At your server provider, set the reverse DNS of the **IPv4 address** to:

```text
mail.cell.example.com
```

That is `mail.` and the domain you will install Eigen under. IPv6 needs none.

**Where it is.** Open the page of your server at the provider and look at the network settings, next to the IPv4 address. It is called **Reverse DNS**, **rDNS**, **PTR** or **reverse lookup**. Often a pencil or a menu beside the address opens it. Something like `static.10.113.0.203.provider.example` stands there already: replace it.

- Not there? The support sets it for you: "Please set the reverse DNS of 203.0.113.10 to mail.cell.example.com."
- Refused, because the name does not lead to the server? [Set the domain](https://get.eigen-platform.com/docs/setup/domain.md) first, then try again.

Check it on your computer. It can take a while until the new name shows:

```bash
nslookup 203.0.113.10
```

The answer names `mail.cell.example.com`. On Windows, the first two lines are your own router: look below them.

## 2. Open port 25

Mail servers talk to each other on port 25. Many providers keep it closed for outgoing mail until you ask, to stop spammers.

Check it on the server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

It says `open`? Then you are done. It says `closed`:

1. Look at the firewall of your server at the provider. A rule there may block outgoing mail or port 25. Delete it.
2. No such rule? Ask the support: "Please open outgoing port 25 for 203.0.113.10. I run the mail server of my company there. Reverse DNS is set." Some providers open it only for accounts that are a few weeks old or have paid their first invoice.

Install anyway in the meantime. Until it opens, Eigen can send through a mailbox you already have.

## Later, in the console

SPF, DKIM, DMARC and MX come after the installation. The console shows each record with its exact value: [Set up mail](https://get.eigen-platform.com/docs/guide/mail.md).

## Next

[Install](https://get.eigen-platform.com/docs/setup/install.md).
