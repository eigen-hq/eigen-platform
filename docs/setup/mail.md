> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Prepare mail

Reverse DNS and port 25: what they are, whether you need them, and where to find them at your provider.

## Do you need this?

| What you want | |
|---|---|
| Mailboxes such as `anna@example.com` on your own server | Yes, do both steps |
| Mail stays at Microsoft, Google or another provider | No. [Go on with the domain](https://get.eigen-platform.com/docs/setup/domain.md) |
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

| Provider | Where |
|---|---|
| Hetzner Cloud | Your server, **Networking**, the IPv4 address ([help](https://docs.hetzner.com/cloud/servers/cloud-server-rdns)) |
| netcup | [Server Control Panel](https://www.servercontrolpanel.de), your server, **Network**, **Reverse DNS** next to the IPv4 address, then save ([help](https://www.netcup.com/de/helpcenter/dokumentation/server/netzwerk)) |
| IONOS | Cloud Panel, **Public IP**, the address, the pencil next to **Reverse DNS** ([help](https://www.ionos.com/help/server-cloud-infrastructure/ip-addresses/overview-public-ip)) |
| OVHcloud | **Network**, **Public IP addresses**, the address, **Reverse DNS**. [Set the domain](https://get.eigen-platform.com/docs/setup/domain.md) first, OVH checks it ([help](https://docs.ovhcloud.com/en/guides/bare-metal-cloud/virtual-private-servers/configuring-reverse-dns.md)) |
| Contabo | Customer panel, **Reverse DNS Management**, the pencil next to the address ([help](https://contabo.freshdesk.com/en/support/solutions/articles/103000336144-dns-and-rdns-managment-with-contabo)) |
| Others | Look for "reverse DNS", "rDNS" or "PTR" next to the IP address, or ask support |

Check it on your computer. It can take a while until the new name shows:

```bash
nslookup 203.0.113.10
```

The answer names `mail.cell.example.com`.

## 2. Open port 25

Mail servers talk to each other on port 25. Many providers keep it closed for outgoing mail until you ask, to stop spammers.

| Provider | What to do |
|---|---|
| Hetzner Cloud | Closed. You can request it after one month and your first paid invoice ([help](https://docs.hetzner.com/cloud/servers/faq/#why-can-i-not-send-any-mails-from-my-server)) |
| netcup | Server Control Panel, **Firewall**, delete the policy **netcup Mail block**, save ([help](https://www.netcup.com/de/helpcenter/dokumentation/server/firewall)) |
| IONOS | Closed. Call support. They want to see reverse DNS and an SPF record first ([help](https://www.ionos.com/help/server-cloud-infrastructure/firewall-policies/unblocking-port-25-for-sending-emails/)) |
| Others | Run the check below. If it says closed, ask support |

Check it on the server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

Still closed? Install anyway. Until it opens, Eigen can send through a mailbox you already have.

## Later, in the console

SPF, DKIM, DMARC and MX come after the installation. The console shows each record with its exact value: [Set up mail](https://get.eigen-platform.com/docs/guide/mail.md).
