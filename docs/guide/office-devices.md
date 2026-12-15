---
title: "Let an app reach a device in your office"
summary: "Let an app talk to a printer, a NAS or another device in your office network, and nothing else there."
area: Apps
order: 11
icon: building
page: /apps
---

An app reaches the internet, but nothing in your company's own network until an admin lets it. Let it reach one device when a cell on your own servers sits next to it: the document app files scans on the office NAS, the wiki signs people in against the office directory, a monitor checks the printers.

## See what an app reaches

1. Open Apps, `https://console.{{domain}}/apps`, and press the app.
2. Press **Open** next to **What it reaches outside**: "The internet" first, then one row per device it may reach, such as "Office file server" with its port. The addresses are under **Show for technicians**.

## Let it reach a device

Before you start: you need the device's IPv4 address, such as 192.168.1.20, or its full name in your network, such as nas.office.lan.

1. On the app's page press **Open** next to **What it reaches outside**, then **Let it reach a device**.
2. Pick the kind of device: File server, Directory (LDAPS), Printer or NFS share. Or type the port and choose TCP or UDP.
3. Say **What it is** in your words, such as "Office file server", and enter **Its address or name**. Press "Add to the list".
4. Press **Propose**. An admin approves it, also for a personal app.

Result: the row shows "Asked for", and "Your network" once it is approved.

Tip: or ask Ops in the ask box, such as "The scanner app cannot reach our NAS". Ops reads the app's log, finds the address that times out and proposes the same change.

## Stop it

1. On the app's page press **Open** next to **What it reaches outside**, then **Let it reach a device** to open the list again.
2. Press **Remove** on the device, and press **Propose**.

## If it does not work

- The console refuses the address: it is not in a company network, or it belongs to the cell itself. The console says which and why. Only addresses in 10.x, 172.16 to 172.31 and 192.168.x can be added, and, once the cell's machines have IPv6, the IPv6 addresses of your network.
- A server on the internet cannot be reached: it needs no device entry, only its port. Ask Ops: when an app's log shows a connection to the internet that times out, an agent proposes the missing port.
- A name is not accepted: give the full name, such as nas.office.lan, not "nas". A name ending in .local comes from the device itself, which the cell does not hear: give the address or the name your router gives the device.
- A name does not work: your network's DNS server, the one the cell's machines ask, does not know it. Give the address instead.
- "is a public name": public DNS leads the name to the device too, so whoever runs that name's DNS could later point it at another device in your office. Give the name your router or directory gives the device, such as nas.fritz.box or nas.lan, or give its address and reserve that address for it in your router (a DHCP reservation), so it never changes.
- "could not ask public DNS": the cell checks every name with public DNS, and your network let no such question out. Try again, or give the address with a DHCP reservation.
- An IPv6 address is refused: the cell's machines have no IPv6 address yet. Give the device's IPv4 address or its name. Once a machine gets IPv6 from your network, the cell takes it within minutes, without a new installation. A cell installed with IPv4 only keeps refusing.
- The row says in orange that a name stopped resolving: the app keeps reaching the last address. Ask whoever runs your network to fix the name, or give the address instead.
- A copy of an app reaches no device, whatever its original reaches.

## Details

- Kinds of device and their ports: File server 445, Directory (LDAPS) 636, Printer 631, NFS share 2049. "Every port" opens every port and ping to that address, for a monitor.
- **Address** takes one IPv4 address, a range from its first address, such as 192.168.1.0/24, for several devices, or the device's full name in your network. Once the cell's machines have IPv6 it also takes an IPv6 address, such as fd00::20, or a range of /48 or narrower, such as your office network's /64. A range never opens the cell's own machines: in IPv6 it leaves out each machine's whole /64, and a range inside that /64 is refused, so give those devices one by one. **Show for technicians** under the list gives each row's range, ports and protocol.
- The cell looks a name up when you propose it and again every half minute, so the app follows the device when its address changes. It follows only names your office's own DNS answers: when a name moves to an address public DNS gives it too, the app keeps the last address and the row says why. The row shows where the name points now, such as "nas.office.lan (192.168.1.20)"; once the machines have IPv6, its IPv6 addresses too. Each address a name points to passes the same checks as an address typed in.
- The approval reads "Reaches Office file server in your network: 192.168.1.20, port 445".
- Always closed: loopback, link-local addresses with the cloud's metadata address 169.254.169.254, the cell's own network (10.42.0.0/16, 10.43.0.0/16) and the cell's machines. A range that holds a machine of the cell opens without it, also for a machine that joins later.
- Out of the cell, an app reaches the internet on ports 80 and 443 and the ports it declares, over IPv6 too once the machines have it, plus the services of the cell it asked for: the database, mail, models and the TURN server. Over IPv6 it leaves out the site of the cell's machines (their /48), where your own devices have addresses from the internet's space too: there it reaches only the devices you add here.
