> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Keep your website and mail

Which DNS records stay as they are when Eigen runs under the domain your website and mail use.

You take a part of your domain, such as `cell.example.com`? Then website and mail stay as they are. One thing concerns you later: if your mail addresses move to Eigen, read [Two servers send mail](#two-servers-send-mail).

With the whole domain, `*.example.com` leads to Eigen, and so does every name without a record of its own. Look through your DNS settings before you add the star:

| Record | What to do |
|---|---|
| `example.com` | Leave it. The star does not cover it |
| `www` | Needs its own record to your website. Add it if it has none |
| Other names you use, such as `shop` | The same |
| `mail` | Leave it while your mail stays at your provider. It leads to Eigen only if Eigen hosts your mailboxes |
| MX | Leave it while your mail stays at your provider |

A record of its own always goes before the star. That also means an old record named `console` or `auth` keeps those pages away from Eigen: delete it, or point it to your server.

## Two servers send mail

Your website sends mail from your domain, and Eigen does too? Then both belong in your SPF record. There is only ever one, so add to it:

```text
v=spf1 ip4:203.0.113.10 ip4:198.51.100.7 -all
```

Remove an address once its server no longer sends.

## Move the website to Eigen later

It can stay where it is for as long as you like. To move it:

1. [Install it as an app](https://get.eigen-platform.com/docs/guide/own-apps.md) and look at it under the address Eigen gives it.
2. [Give the app your domain](https://get.eigen-platform.com/docs/guide/app-domain.md), `example.com` and `www.example.com`. Eigen shows the records to change.
3. Cancel the old hosting once the new one has run for a few days. Orders or messages may have arrived there in between, so look first.
