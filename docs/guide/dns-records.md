> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let the cell set its DNS records

Give the cell a key for your domain's DNS once, and it sets and keeps the records it needs: its address, your apps' domains and its mail.

The cell needs records at your domain's DNS: its address, each app's own domain, and what its mail server needs once you use it. While entries are missing, Addresses shows one card at the top. **Show me how** beside an entry says where it goes, gives the values to copy and notices by itself once it is there. If somebody else looks after your domain, open **More help** there and copy the message for them. Or press **Let me set them**. Once the cell holds the key, **Enter them** sets all the mail entries at once. The cell sets them through the open standard for changing DNS records (dynamic updates, RFC 2136, with a TSIG key), which your own DNS server and some DNS providers offer. It never needs a provider's own account or token.

Before you start: you need an admin role, and from your DNS the server that takes updates for the zone (its primary, such as ns1.example.com), and a key for that zone: its name, its algorithm (usually hmac-sha256) and its secret. Your DNS's own page or its admin gives you these. BIND, Knot, PowerDNS and Technitium all make such keys.

## Let the cell set them

1. Open Addresses, `https://console.cell.example.com/addresses`. Under **Domain**, press **Connect**.
2. Fill in **Domain**, **Its DNS server**, **Key name**, **Algorithm** and **Secret**, and press **Connect**.
3. The cell adds a test record and removes it again. Only if both work does it keep the key.

Or ask Ops in the ask box, such as "Set our DNS records yourself, our DNS server is ns1.example.com and the key is called cell". Ops proposes to connect your zone; approve it and type the key's secret yourself: agents never see it.

Result: the cell adds every record that is missing at once, and from then on keeps its records right, every 10 minutes, also when the cell's address changes.

## Take the key back

Under **Domain**, press **Forget the key** next to the domain and confirm with **Forget it**. The records stay as they are, so nothing breaks; from then on you set new ones by hand. To let the cell do it again, connect the domain once more with its key.

## What waits for you

The cell never overwrites what someone else set without you. When a name already holds other values, the change waits:

- MX: mail for your domain still goes elsewhere, such as Google Workspace or Microsoft 365. Letting the cell set it moves the domain's mail to the cell.
- SPF: your domain already names other senders. The cell adds its own address to the record and keeps the others.
- An app's domain that still points somewhere else, and an app's new domain: a new name in your DNS is yours to approve once.

The Addresses page shows them at the top under **Waits for you**. **Show for technicians** says what each holds now and what the cell would write. Press **Change it**, or **Ask**. When Ops proposes them, they come as one change to approve. **All records** under **Domain** lists every record with its state.

## Certificates

Every address is encrypted with a certificate that the cell renews by itself, a third of its term before it ends (90 days at Let's Encrypt, so about a month before). On Addresses each address shows until when its certificate is valid, and under **Certificates** a bar shows how much is over of the term of the one that ends first. Open an address to see the day it renews.

A cell with a name from a naming service has one certificate for all its addresses, the console, the sign-in and the mail server included: **Certificates** says "One certificate", "for every address", and an address says its certificate is shared by every address. A name of your own for an app has its own. A cell on a domain of its own has one per address.

A certificate that did not renew in time, with less than a fifth of its term left, waits at the top under **Waits for you**; **Show for technicians** says what holds it up, in the words of the certificate authority. Usually it is a DNS record that no longer points at the cell. Press **Fix with me** and the agent looks at it with you. The admins get a warning as well.

## If it does not work

- The server does not answer over TCP: check the server's name and port (53 by default), and that it lets the cell's address in.
- "does not accept the key": copy the key's name, algorithm and secret again.
- "refuses changes": the key may not update this zone. At your DNS, allow it (BIND: update-policy; Knot: an ACL with the update action).
- "the cell's clock is off": ask Ops to check the time on the cell's machines.
- Your DNS provider offers no dynamic updates: for mail, **Show me how** has the new entries as a file, which many providers import. Otherwise press **Show me how** at the top of Addresses and enter the values yourself, or copy the message for whoever looks after your domain under **More help**.
- A record the cell could not set later: you get a warning with the record and the reason.

## Details

- The cell changes single records, never a whole set: other TXT records at a name, such as a site verification, stay. A DMARC record that exists counts as set, even a stricter one.
- What the cell adds by itself: a record whose name holds nothing in its way (except a new app domain), a record it set before, and names that are its own: its wildcard `*.cell.example.com` on a domain of its own, its DKIM key and its mail server's name.
- The PTR record of the mail server is always set at your hosting provider ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).
- The cell remembers what each name held before it first changed it, so the old values can be set back.
- Forgetting the key leaves the records as they are.
- Agents read the records and their state with `getDNS`, propose the key with `setDNSZone` and the changes that wait with `setDNSRecords`.
- `listCertificates` gives each certificate with the names it covers, when it began, ends and renews, and whether it is late with why. A name with `*.` covers one label below it: `files.cell.example.com` has the wildcard's. Admins, agents and auditors read it.
