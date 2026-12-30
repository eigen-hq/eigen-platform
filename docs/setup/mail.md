---
title: "Prepare mail"
summary: "Two settings, so that Gmail and Outlook accept mail from your server."
order: 4
---

Only for mailboxes such as `anna@example.com` on your own server. Not sure? Keep your mail where it is today and [install](install.md). You can bring it over at any time.

## 1. Set reverse DNS

<!-- picture: reverse-dns -->

Gmail and Outlook often refuse mail from a server without the right name. Enter it where you rent the **server**: open the server there, then network or IP addresses. It stands beside the IPv4 address, also called **rDNS** or **PTR**:

| Address | Reverse DNS |
|---|---|
| `203.0.113.10` | `mail.cell.example.com` |

Something like `static.10.113.0.203.provider.example` stands there already. Replace it. IPv6 needs none.

<details>
<summary>Why mail needs this</summary>

Anyone can rent a server and send mail in your name. So the other side looks up which name belongs to your server's address. It is the name your server gave: the mail is accepted. It is another: spam, or refused.

DNS leads from a name to an address. This goes the other way, hence reverse DNS. Only mail servers are checked like this, so it holds the name of yours. The address belongs to your server provider. That is why you set it there and not where you bought the domain.

</details>

<details>
<summary>I cannot find it</summary>

Then support sets it for you. For a server in your office, your internet provider does.

```text
Please set the reverse DNS of 203.0.113.10 to mail.cell.example.com.
```

</details>

<details>
<summary>It is refused</summary>

Most often because the name does not lead to the server yet. [Point your domain to it](domain.md) first, then try again.

</details>

<details>
<summary>Check it</summary>

On your computer. It can take a while until the new name shows:

```bash
nslookup 203.0.113.10
```

On Windows, the first two lines are your own router. Look below them.

</details>

## 2. Open port 25

Your server sends mail through port 25. Many providers keep it closed on new servers. Check it on the server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

`open`? Then you are done.

`closed`? Ask your server provider's support:

```text
Please open outgoing port 25 for 203.0.113.10. I run the mail server of my company there. Reverse DNS is set.
```

Install meanwhile. Until it opens, Eigen can send through a mailbox you already have.

<details>
<summary>They say it is open</summary>

Remove a rule in the firewall of your server that blocks outgoing mail.

</details>

<details>
<summary>They refuse</summary>

Some only open it after the first paid bill, or once the account is a few weeks old. Ask what is missing.

</details>

SPF, DKIM, DMARC and MX come after the installation. The console shows each with its value: [Set up mail](../guide/mail.md).
