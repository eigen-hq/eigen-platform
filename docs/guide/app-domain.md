---
title: "Put an app on your own domain"
summary: "Open an app at a name of your company, such as wiki.example.com, and move it later without breaking links."
area: Apps
order: 6
icon: globe
page: /apps
---

Every app has an address under the cell's domain, `<name>.{{domain}}`. Give it a domain of your own, such as `wiki.example.com`, when people should open it at your company's name. The cell address keeps working as a fallback.

Before you start: you need an admin role, a company app (not a personal app or a copy of an app), and a domain whose DNS records you can set at your domain provider.

## Give the app its domain

1. Open the app's page from Apps, `https://console.{{domain}}/apps`, and under **Domain** press **Use your own domain**.
2. Type the name, for example `wiki.example.com`, and press **Use this domain**.
3. Approve the change under Changes, `https://console.{{domain}}/changes`, or from the waiting slip on the app's page.
4. The page now shows the DNS record to set: its type, name and value, each with a copy button. Add it at your domain provider. Once the cell has an IPv6 address, the page shows an AAAA record too, for devices on IPv6: add both.
5. Wait. The cell checks DNS every half minute and goes on by itself through three steps: DNS record, Certificate, Live.

Result: the tag shows "Live". Links and sign-ins use the new domain, and the app restarts once.

Note: keep the DNS record set. Without it, people who open the domain do not reach the app.

## Move to another domain, or stop using one

To move, press **Change domain**, type the new name and press **Move to this domain**. The old name keeps sending people to the app, so bookmarks and links keep working. When you no longer need it, press **Stop answering on** that name.

To go back to the cell address, press **Stop using** and confirm. Remove the DNS record only after you stopped answering on the old name.

## If it does not work

- Nothing happens after you set the record: wait a few minutes, as DNS takes longer at some providers. The record's name and value must match the page exactly.
- "Waiting for DNS" for long: the record is at the wrong place, on the wrong name, or does not point at the cell. Compare it with the copy buttons.
- "The AAAA record ... points at ...": set it to the IPv6 address the page shows, or remove it.
- "Getting a certificate" does not end: the page says why.
- "Not possible here": this cell cannot serve a domain of your own, for example because its certificates come from the cell's naming service or are self-signed. The message says why.
- The name is refused: another app uses it, it is under the cell's domain, or the cell cannot get a certificate for it.

## Details

- One domain per app. Any name outside the cell's domain works, and the cell's own bare domain is allowed. A name under `{{domain}}` is refused, since the app already has one. The console takes the name out of a pasted link.
- The record is an `A` record, or `AAAA`, from the name to the cell's public address. A CNAME to the app's cell address works too. An AAAA record that points elsewhere keeps the name waiting, as Let's Encrypt checks over IPv6 first.
- The cell asks Let's Encrypt for a certificate only once DNS answers with the cell's public address, because every failed attempt counts against its limits. Until the domain is live the app keeps working on its cell address, and only the cell address takes sign-ins. Once live, sign-in works on both names, and the app's own settings for its base address use the domain.
- After a move, the old name redirects with the path and query, permanently once the new domain is live and temporarily while the app is still on its cell address. An old name whose record is gone shows "Waiting for DNS", and links to it break. Up to 4 old names are kept. No sign-in returns to an old name.
- **Stop using** keeps the domain as an old name that sends people to the cell address, until you stop answering on it.
- Only admins change the domain. Agents can propose it with `updateApp` and an `access.domain`, and it waits for approval.
