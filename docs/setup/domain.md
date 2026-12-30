---
title: "Point your domain to it"
summary: "One DNS record brings every app to your server."
order: 3
---

<!-- picture: star -->

## Choose the address

| | |
|---|---|
| `cell.example.com` | A part of your domain. Your website and mail stay as they are. The safe choice |
| `example.com` | The whole domain, for shorter addresses. Good if nothing else uses it |

It cannot be changed later without moving. Mail addresses can end in `@example.com` either way.

<details>
<summary>I want the whole domain, and a website or mail uses it</summary>

`*.example.com` catches every name without a record of its own. Give `www` and the others their own records first. `example.com` itself is not touched. [Every record in detail](website.md).

`mail.example.com` has to lead to your new server if Eigen hosts your mailboxes. Does your mail provider use that name today? Then take `cell.example.com`.

</details>

## Add the record

Enter this where you manage your domain. Open the domain there, then DNS, and leave the other entries as they are:

| Type | Name | Value |
|---|---|---|
| A | `*.cell.example.com` | `203.0.113.10` |

The star stands for every app you will install.

<details>
<summary>I cannot find where</summary>

The yearly bill for the domain names the company. There it is called **DNS settings**, **DNS records**, **Zone** or **Name server settings**.

</details>

<details>
<summary>My form looks different</summary>

- It adds the domain by itself: enter only `*.cell`, or `*` for the whole domain.
- It has a switch **Proxy** or **CDN**: turn it off. The name has to lead straight to your server.
- It asks for a TTL: leave what stands there, or take 300 to 3600.

</details>

<details>
<summary>My server has an IPv6 address too</summary>

You can add the same name as AAAA. A wrong one stops the certificates, so leave it out if you are not sure.

</details>

## Check it

On your computer:

```bash
nslookup console.cell.example.com
```

It names your server's address, mostly within a few minutes, at worst a day. You need not wait: the installation goes on once the record is there.

<details>
<summary>It shows something else</summary>

- On Windows, the first two lines are your own router. Look below them, at `Name:`.
- Your domain stands there twice, as in `example.com.example.com`: take it out of the record's name.

</details>

## Next

Mailboxes of your own, now or later? [Prepare mail](mail.md). Otherwise [install](install.md).
