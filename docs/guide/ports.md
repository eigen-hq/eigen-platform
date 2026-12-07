---
title: "Ports, calls and the firewall"
summary: "Open a port for an app that speaks more than the web (calls, games, mail, devices), use the cell's call server, and know what to open in your firewall."
area: Apps
icon: server
page: /apps
---

Browsers reach an app on its web address, `https://<name>.{{domain}}`, over port 443. Some apps need more: a video call needs UDP ports, a game server its own port, a Git or mail client a port of its own. Those are ports of the app. An admin opens each one on purpose, because a port skips the cell's sign-in.

## See an app's ports

On the app's page, section **Ports**: "only the web address", or "2 ports besides the web address". Each row shows the protocol (TCP or UDP), the port, what it is for, and one of these states:

- Open: the cell listens on it. The row shows the address to hand to clients, `<cell address>:<port>`, with a copy button.
- Inside the cell: the cell has no address of its own (a local cell), so only things inside the cell reach it, at `port-<name>.app-<app>:<port>`.
- Opening: the cell does it next.
- Blocked: the cell kept it closed; the row says why. Reasons: the machine itself listens on that port (SSH, the cluster), another app has it, it would reach the app's web port behind the cell's sign-in and skip the login, or the app's own service already uses that name.
- Asked for: a change that opens it waits for approval.
- Closing: a change that closes it waits or runs.

"A firewall your provider runs in front of the machine must let open ports through as well" shows under the list. The cell cannot open your provider's firewall for you.

A personal app opens no ports. A copy of an app has none either. Make a personal app a company app first (see Guide: Personal apps).

## Open a port

1. On the app's page, in the section **Ports**, press **Change ports** (admins).
2. Under "Add a port" type the **Port** (1 to 65535) and choose the protocol, UDP or TCP. Name it or leave the suggestion (for example `udp-7882`; at most 15 characters, lowercase letters, digits and dashes). Say **What it is for**. Press "Add to the list".
3. If the app listens on another port inside, or the app is a chart with several services, open "The app listens on another port or service": **Port in the app** and **Service**.
4. Press **Propose**. The change lists the ports it opens ("opens UDP 7882 (media)") and waits for approval. An admin decides every port opened or moved. A change that only closes a port or describes it again follows the app's usual approval.
5. After approval, the row turns Open. Give clients the address and port.

Rules:

- At most 16 ports per app. The list in the drawer is the whole list: your change replaces it, so a second change from an old list would drop the first. The console blocks a second port change while one waits.
- A port is reserved once per cell and protocol. Two apps cannot hold TCP 8080 on the same address.
- Ports the cell's own services take cannot be asked for: TCP 25, 80, 443, 465, 993 and 3478, and UDP 3478, 41478 and 49152 to 49407. Neither can the ports the machines use (30000 to 32767, SSH, the cluster).
- The ports a manifest declares are checked against the cluster first; a wrong one is refused with the reason before anyone approves it.
- No port ranges yet. Open each port singly.

Apps that need an extra name instead of a port (a second web name for calls, or a TLS stream) have them under **Addresses** on the page: up to 4 extra names of the cell's domain with a certificate each. An admin approves each one, since a name skips the cell's sign-in too. An app behind the cell's sign-in has none.

## Calls and the cell's TURN server

Video and voice calls need a helper in the middle when people sit behind strict networks: a TURN server. The cell runs one for all its apps. An app that makes calls (a conference app, a chat with calls, the office suite's calls) is given the cell's server and a key of its own; the app hands its people short-lived credentials. You do nothing per call.

How an app gets it: when the app is set up, switch on "Calls" in its setup (the setup of a deploy or **Change its setup** on a running app), or its manifest declares it. It needs an outside address, so on a local cell without one the app waits.

What it uses:

- `turn.{{domain}}` on port 443 (TLS), which passes strict networks that block other ports.
- UDP and TCP 3478.
- UDP 49152 to 49407, the relay ports.

The server only relays to peers on the internet and to the cell's own address. It does not reach other machines of the cell or private networks, and there is no TCP relay. Each app's key is its own; removing the app removes it, so a leaked key dies with the app. Keep no unencrypted UDP service on the cell's address: the provider's firewall no longer shields it from relayed callers.

## What to open in the firewall

At your provider's firewall for the machine that holds the cell's address, allow inbound:

- TCP 80 and 443 for the web and certificates.
- UDP and TCP 3478 and UDP 49152 to 49407 for calls.
- UDP 41478 for devices joining the cell's network.
- TCP 22 only from your own address, for administration.
- TCP 25, 465 and 993 only if the cell runs mailboxes (see Guide: System mail and mail health).
- Every port of an app that you opened above, with the same protocol.

Do not open 6443, 5001 or 51820 to the internet; they are for the machines of the cell among themselves. Behind a router that forwards ports (one-to-one NAT), the cell announces its public address for calls and for the address shown on a port's row.

## What an app reaches outward

Apart from these ways in, an app's own connections out are fenced. It reaches the internet on 80 and 443 and the ports it declares, plus the services of the cell it asked for (the database, mail, models, the TURN server). The app's page says "Reaches servers on the internet on ..., besides 80 and 443" when it declares any. If an app's log shows a connection that times out, an agent proposes the missing port. Private addresses, such as a NAS in your office network, stay closed and cannot be declared yet.

## What can go wrong

- A port is Blocked: read the row's message. Another app or the machine holds the port; choose another number or stop the other listener.
- A port is Open and a client still cannot connect: your provider's firewall, or a router in front, does not pass it.
- Calls connect but have no sound or video: the TURN ports (3478, 49152 to 49407) are not open at the provider.
- An app waits for a port: a local cell has no outside address; the port shows Inside the cell.
