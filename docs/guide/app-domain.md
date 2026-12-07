---
title: "Put an app on your own domain"
summary: "Open an app at a name of your company, such as wiki.example.com, and move it later without breaking links or sign-ins."
area: Apps
icon: globe
page: /apps
---

Every app has an address under the cell's domain, `<name>.{{domain}}`. If you want people to open the company wiki at `wiki.example.com` instead, or a customer-facing app on your brand's main address, give the app a domain of its own. The cell address stays as a fallback.

## Before you start

- You own the domain and can set DNS records at the place that manages it (your domain provider).
- It is an app of the company. A personal app and a copy of an app cannot have a domain of their own.
- One domain per app. Any name works that is outside the cell's domain. A name under `{{domain}}` is not a domain of your own: the app already has `<name>.{{domain}}`. The cell's own bare domain is allowed.
- Another app must not use the name. The cell refuses it with the reason.
- The cell must be able to get a certificate for the name. A cell whose certificates come from the cell's naming service, or are self-signed, cannot serve a domain of your own yet; the page then says "Not possible here".

## Steps

1. Open the app's page, section **Domain**, and press **Use your own domain** (an app that has one shows **Change domain**).
2. Type the name, for example `wiki.example.com`, and press **Use this domain**. The console refuses a name that is not a domain, one under the cell's domain, or the one the app already uses. You can also paste a link; the console takes the name out of it.
3. The change waits for approval like any change of an app. The section says "A domain change is on its way." Approve it under Changes at `https://console.{{domain}}/changes` or from the waiting slip on the page.
4. Once it is approved the page shows the one DNS record to set at your domain provider: its type (an `A` record, or `AAAA`, from the name to the cell's public address; a CNAME to the app's cell address works too), the name and the value, each with a copy button. Add it there.
5. Wait. The cell checks DNS every half minute and goes on by itself. Three steps show how far it is: DNS record, Certificate, Live.

The states of the tag: "Waiting for DNS" (the record is not there or points elsewhere), "Getting a certificate" (DNS is right, and Let's Encrypt is issuing one), "Live". "Not possible here" means the cell cannot serve this name at all; the message under it says why.

The cell asks for the certificate only once DNS answers with the cell's public address, because every failed attempt counts against Let's Encrypt's limits. The domain never holds the app up: while it is not live the app keeps working on its cell address.

## What changes when it is live

- The domain is the app's address. Links, sign-ins and the app's own settings for its base address use it. The app restarts once when it goes live.
- Sign-in works on both names. Before it is live, only the cell address takes sign-ins.
- The cell address keeps working as a fallback, also when the domain's DNS breaks.
- Keep the DNS record set. Without it, people who open the domain do not reach the app.

## Move an app to another domain

Press **Change domain**, type the new name and press **Move to this domain**. The old name keeps sending people to the app (the path and the query stay), so bookmarks and links keep working. You can keep up to 4 such names. Each one shows what it does:

- "Sends people on to <address>" once the move is live (a permanent redirect once the new domain is live, a temporary one while the app is still on its cell address).
- "Waiting for DNS" if the old name's record is gone. Links to it break until it works again.

No sign-in returns to an old name; people end up on the new one. When you no longer need an old name, press **Stop answering on** that name.

## Stop using a domain

Press **Stop using** the domain, then confirm. The app goes back to its cell address. The domain is kept as an old name that sends people to the cell address, until you stop it. You may remove the DNS record only after you stopped answering on it.

## What can go wrong

- Nothing happens after the record: wait a few minutes; DNS can take longer at some providers. The record's name and value must match exactly what the page shows.
- "Waiting for DNS" for long: you set the record at the wrong place, for example the name that is not the app's, or the value does not point at the cell. Compare it with the copy buttons.
- A certificate does not come: the page says why under "Getting a certificate".
- Refused when asking: the name is used by another app, is under the cell's domain, or the cell cannot get a certificate for it.
- Only admins change it. The agents can propose it (`updateApp` with an `access.domain`), and it waits for approval.
