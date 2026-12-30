> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Put an app on your own domains

Open an app at names of your company, such as wiki.example.com and shop.example.org, as many as you want, and move it later without breaking links.

Every app has an address under the cell's domain, `<name>.cell.example.com`. Give it domains of your own, such as `wiki.example.com`, when people should open it at your company's name. An app can have as many as you want: one is its main address, and the others forward people there. The cell address keeps working as a fallback.

Before you start: you need an admin role, a company app (not a personal app or a copy of an app), and domains whose DNS records you can set at your domain provider.

## Give the app its domains

1. Open the app's page from Apps, `https://console.cell.example.com/apps`, press **Address** under **How one gets in**, and under **Its names** press **Use your own domain** (or **Add a domain** when it has one already).
2. Type the name, for example `wiki.example.com`. To add several at once, separate them with spaces or commas. A pasted link gives its name. Press **Add it**.
3. Each name now opens to the DNS record to set: its type, name and value, each with a copy button, and what DNS answers for the name now. Add the record at your domain provider. Once the cell has an IPv6 address, the page shows an AAAA record too, for devices on IPv6: add both. If the cell holds a key for that domain's DNS, ask Ops to set the records: you approve them once, and the cell sets them and keeps them right ([Let the cell set its DNS records](https://get.eigen-platform.com/docs/guide/dns-records.md)).
4. Wait. The cell checks DNS every half minute and goes on by itself through three steps: DNS record, Certificate, Live.

Result: the name shows "Live". The first name an app gets is its main address: links, sign-ins and the app's own settings use it, and the app restarts once. Every other name forwards people to the main address, with the path and query kept.

Note: keep the DNS records set. Without them, people who open the names do not reach the app.

## With the guided path

For one name, Addresses (`https://console.cell.example.com/addresses`) leads you through it: press **Own name**, pick the app, type the name and press **Lead it to** the app. The sheet then shows the one record to set at your provider, or sets it itself with **Set the record** when the cell holds the key of your DNS ([Let the cell set its DNS records](https://get.eigen-platform.com/docs/guide/dns-records.md)), and follows the name until it is live.

## The overview

The sheet shows how many names the app has and how many are live, waiting for DNS or without a certificate. Each name is a row: the main address first, then the names that forward, then the cell address. Press **More** on a row to see its record and steps. A name that needs you, because DNS does not point at the cell yet or its certificate failed, opens by itself.

## Change the main address, or remove a name

- To make another name the main address, open it and press **Make it the main address**. Only a live name can be the main address, so the app never falls back while you switch. The old main address then forwards to the new one.
- To go back to the cell address, press **Make it the main address** on the cell address row. Your names keep forwarding there.
- To remove a name, open it, press **Remove** and confirm. Links to that name break. Remove its DNS record only afterwards. Removing the main address makes the cell address the app's address, and the other names forward there.

A change starts by itself right after you save it. Until it is through, the sheet says "A change of its names is on its way."

## Give an address of the app a name of your own

Some apps have more addresses than their web address, listed under **Addresses**: a second web name, or a TLS stream on port 443 such as a call relay. Each can have one name of your own, for example `turn.example.com`.

1. Under **Its names** press **Add a domain** and type the name.
2. Under **Leads to**, choose the address instead of the app. Press **Add it**.
3. Set the DNS record the row shows, as for any name.

Result: the name shows "Live" and "Leads to" that address. Under **Addresses** the app shows your name, and the app's settings use it. The cell's name for the address keeps working. Such a name cannot become the main address; remove it like any name.

## If it does not work

- "Waiting for DNS" with "DNS answers now: nothing yet": the record is not set, or DNS has not spread yet. Wait a few minutes, as DNS takes longer at some providers.
- "Waiting for DNS" with an address under "DNS answers now": the record points elsewhere, for example at your old host or at a proxy in front of your domain. Set it to the value on the page.
- "The AAAA record ... points at ...": set it to the IPv6 address the page shows, or remove it.
- "Getting a certificate" for minutes, then "Certificate not issued" with a reason: the cell's own check before it asks Let's Encrypt fails, often because a proxy or a CDN sits in front of the name, or port 80 is closed while 443 is open. The page shows the reason after 3 minutes.
- "The cell disconnected the app from the network": nothing is wrong with the name or a port. Decide on the app's page how it comes back ([An app did something no app should](https://get.eigen-platform.com/docs/guide/sensor.md)); the certificate then follows by itself.
- "Certificate not issued": Let's Encrypt could not issue the certificate. The page says why in plain words, for example that it could not reach the cell on port 80, and what to do. The message as it came is under "Show for technicians". The cell tries again by itself, the first times every quarter of an hour, and the page says when: once you opened the port or set the record, there is nothing to press. Press **Ask the agent** to have Ops look into it.
- "Let's Encrypt, which gives out the certificates, has a problem of its own at the moment": nothing is wrong at your end. The cell asks again after a minute, then after 5 and 15 minutes, then less often, and the page says when.
- "Not possible here": this cell cannot serve a domain of your own. The message says why, for example that the cell is not reachable from the internet.
- The name is refused: another app uses it, it is under the cell's domain, or the cell cannot get a certificate for it.

## Details

- Up to 100 names per app. Any name outside the cell's domain works, and the cell's own bare domain is allowed. A name under `cell.example.com` is refused, since the app already has one.
- The record is an `A` record, or `AAAA`, from the name to the cell's public address. A CNAME to the app's cell address works too. An AAAA record that points elsewhere keeps the name waiting, as Let's Encrypt checks over IPv6 first.
- The cell asks Let's Encrypt for a certificate per name only once DNS answers with the cell's public address, because every failed attempt counts against its limits. Let's Encrypt issues at most 50 new certificates per registered domain a week, so many names under one domain may take days.
- Until the main address is live, the app works on its cell address, and the other names forward there. Sign-ins return only to the main address and the cell address.
- The other names forward with a temporary redirect, not a permanent one: browsers keep a permanent redirect for good, and you can make any name the main address later.
- Cells whose address comes from the cell's naming service serve domains of their own too: Let's Encrypt checks the name on port 80, so the cell must be reachable from the internet.
- An app that encrypts its own ports gets a certificate for its main address and every live name ([Open a port for an app](https://get.eigen-platform.com/docs/guide/ports.md)).
- Only admins change the domains. An agent does it with `updateApp` and `access.domain`, `access.aliases` and `access.hosts[].domain`: at once when an admin asks for it and names the app and the address, otherwise it waits for approval.
