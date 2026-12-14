---
title: "Let the cell set its DNS records"
summary: "Give the cell a key for your domain's DNS once, and it sets and keeps the records it needs: its address, your apps' domains and its mail."
area: Machines and health
order: 7
icon: globe
page: /addresses
---

The cell needs records at your domain's DNS: its address, each app's own domain, and what its mail server needs. You can copy each by hand, or let the cell set them. It does that through the open standard for changing DNS records (dynamic updates, RFC 2136, with a TSIG key), which your own DNS server and some DNS providers offer. It never needs a provider's own account or token.

Before you start: you need an admin role, and from your DNS the server that takes updates for the zone (its primary, such as ns1.example.com), and a key for that zone: its name, its algorithm (usually hmac-sha256) and its secret. Your DNS's own page or its admin gives you these. BIND, Knot, PowerDNS and Technitium all make such keys.

## Let the cell set them

1. Open Addresses, `https://console.{{domain}}/addresses`. Under **Domain**, press **Connect**.
2. Fill in **Domain**, **Its DNS server**, **Key name**, **Algorithm** and **Secret**, and press **Connect**.
3. The cell adds a test record and removes it again. Only if both work does it keep the key.

Or ask Ops in the ask box, such as "Set our DNS records yourself, our DNS server is ns1.example.com and the key is called cell". Ops proposes to connect your zone; approve it and type the key's secret yourself: agents never see it.

Result: the cell adds every record that is missing at once, and from then on keeps its records right, every 10 minutes, also when the cell's address changes.

## What waits for you

The cell never overwrites what someone else set without you. When a name already holds other values, the change waits:

- MX: mail for your domain still goes elsewhere, such as Google Workspace or Microsoft 365. Letting the cell set it moves the domain's mail to the cell.
- SPF: your domain already names other senders. The cell adds its own address to the record and keeps the others.
- An app's domain that still points somewhere else, and an app's new domain: a new name in your DNS is yours to approve once.

The Addresses page shows them at the top under **Waits for you**, each with what it holds now and what the cell would write. Press **Change it**, or **Ask first**. When Ops proposes them, they come as one change to approve. **All records** under **Domain** lists every record with its state.

## If it does not work

- "does not answer on TCP": check the server's name and port (53 by default), and that it lets the cell's address in.
- "does not accept the key": copy the key's name, algorithm and secret again.
- "refuses changes": the key may not update this zone. At your DNS, allow it (BIND: update-policy; Knot: an ACL with the update action).
- "the cell's clock is off": ask Ops to check the time on the cell's machines.
- Your DNS provider offers no dynamic updates: set the records by hand. Ops lists each with its exact value.
- A record the cell could not set later: you get a warning with the record and the reason.

## Details

- The cell changes single records, never a whole set: other TXT records at a name, such as a site verification, stay. A DMARC record that exists counts as set, even a stricter one.
- What the cell adds by itself: a record whose name holds nothing in its way (except a new app domain), a record it set before, and names that are its own: its wildcard `*.{{domain}}` on a domain of its own, its DKIM key and its mail server's name.
- The PTR record of the mail server is always set at your hosting provider (Guide: Set up the cell's mail).
- The cell remembers what each name held before it first changed it, so the old values can be set back.
- Forgetting the key leaves the records as they are.
- Agents read the records and their state with `getDNS`, propose the key with `setDNSZone` and the changes that wait with `setDNSRecords`.
