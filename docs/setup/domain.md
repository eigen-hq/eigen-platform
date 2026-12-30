> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Point your domain to it

One DNS record brings the console and every app to your server.

## Choose the address

Eigen puts every app under one domain: `console.cell.example.com`, `files.cell.example.com` and so on.

| | |
|---|---|
| **A part of your domain**, such as `cell.example.com` | The safe choice. Your website and mail stay as they are |
| **The whole domain**, `example.com` | Shorter: `console.example.com`. Good for a domain nothing else uses |

Choose with care: changing it later means moving to a new installation. Mail addresses can end in `@example.com` either way. Not sure yet? [Try it first](https://get.eigen-platform.com/docs/setup/try-first.md).

## Add the record

DNS is the address book of the internet: a record in it says which server a name leads to. You add it where you bought the domain, or where its DNS is managed. Look for **DNS**, **DNS settings**, **Zone** or **Name server records**, then **Add record**:

| Type | Name | Value |
|---|---|---|
| A | `*.cell.example.com` | `203.0.113.10` |

The star stands for every app you will install.

- Some providers add the domain by themselves. Then the name is only `*.cell`, or `*` for the whole domain.
- Is there a switch such as **Proxy** or **CDN** next to the record? Turn it off. The name has to lead straight to your server.
- A TTL is asked for? Leave what stands there, or take 300 to 3600.
- Does your server have an IPv6 address? You can add the same name as AAAA. A wrong AAAA record stops the certificates, so leave it out if you are not sure.

> [!WARNING]
> Using the whole domain? `*.example.com` also catches every name without a record of its own. If a website or mail already runs there, make sure `www` and the others have their own records first. `example.com` itself is never touched. [Every record in detail](https://get.eigen-platform.com/docs/setup/website.md).
>
> `mail` is special. If Eigen should host your mailboxes, `mail.example.com` has to lead to your new server. Does your mail provider use that name today? Then take `cell.example.com`.

## Check it

On your computer:

```bash
nslookup console.cell.example.com
```

It names your server's address, usually within minutes. On Windows, the first two lines are your own router: look below them, at `Name:`. Your domain stands there twice, as in `example.com.example.com`? Then take it out of the record's name. You need not wait: the installation shows the record again and goes on once it is there.

## Next

Should Eigen host your mailboxes, now or later? [Prepare mail](https://get.eigen-platform.com/docs/setup/mail.md), since it can take days. Otherwise [install](https://get.eigen-platform.com/docs/setup/install.md).
