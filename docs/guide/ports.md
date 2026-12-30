> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Open a port for an app

Open a port for an app that speaks more than the web, such as calls, a game server or a Git client, and know whether a firewall in front of the cell has to follow.

Browsers reach an app on its web address, `https://<name>.cell.example.com`. Some apps need more: a video call needs UDP ports, a game server its own port, a Git or mail client a port of its own. An admin opens each one on purpose, because a port skips the cell's sign-in.

## See an app's ports

1. Open Apps, `https://console.cell.example.com/apps`, and press the app.
2. Under **How one gets in**, press **Address** and look under **Ports besides the web**.

Each row shows what the port is for, its protocol (TCP or UDP) and number, and its state. An Open row copies the address to give clients by name, `<the app's address>:<port>`; **Show for technicians** shows the cell's IP address. A name keeps working when the cell moves to another address, and any of the app's own domains works the same way.

## Open a port

1. Under **Ports besides the web**, press **Change ports**.
2. Type the **Port**, choose UDP or TCP, and say **What it is for**. Press "Add to the list".
3. If the app listens on another port inside, open "Name, and the port or service inside" and fill in **Port inside**.
4. Press **Save**. Only an admin opens a port.
5. Does your company run the server itself? Then open the same port at your provider's firewall too: the cell cannot do that for you. When somebody hosts the cell for you, you do nothing: the cell tells them, and they let the port through.

Result: once the change ran, the row turns Open. On a hosted cell it says Opening for a few minutes, until the host lets the port through. Give clients the address and port.

## Calls

Video and voice calls need a helper when people sit behind strict networks: a TURN server. The cell runs one for all its apps, and you do nothing per call. To give an app calls, turn on "Calls" in its setup: when you deploy it, or on a running app under **Settings** at the top of its page. An app's manifest can also declare it.

A call of more than about 8 people needs a call server: browsers can no longer send everyone's video to everyone. An app that brings one in its manifest gets a call server of its own, which the cell runs, updates and repairs for it. An admin approves it once, since it opens two ports. Nobody else's app can join its calls.

1. Open Apps, `https://console.cell.example.com/apps`, and press the app.
2. Under **How it is set up**, press **Calls**.
3. The picture that opens shows callers, the call server and the app, and whether the line between callers and the server is whole.
4. The sentence under it says how far callers get, from the cell's address, and what to do: nothing on a hosted cell, open the two ports at your provider's firewall, or forward them on the router in front of the cell. The rows below show where browsers connect and the media ports for UDP and TCP with their state.

The overview shows the call server on the machine it runs on, with a dot that turns orange while it does not answer.

## Encryption on its ports

Some apps encrypt their own connections on their ports, such as a mail, chat or database server. They need a certificate that people's devices trust for the name they type. Turn on "Encryption on its ports" in the app's setup: when you deploy it, or on a running app under **Settings** at the top of its page. The app reads where its certificate and key are from `TLS_CERT_FILE` and `TLS_KEY_FILE`; press **Change** there if it reads other variables.

Result: under **Ports besides the web** a line says which names the certificate is valid for: the app's address on the cell and every domain of your own that is live. The cell renews it by itself and restarts the app then. Until the first one is issued, the app waits and the line says why.

## What to open in the firewall

Only when your company runs the server itself. On a cell somebody hosts for you, the host keeps all of this open.

At your provider's firewall for the machine that holds the cell's address, allow inbound:

- TCP 80 and 443, for the web and certificates.
- UDP and TCP 3478, and UDP 49152 to 49407, for calls.
- UDP 41478, for devices joining the cell's network.
- TCP 22 only from your own address, for administration.
- TCP 25, 465 and 993 only if the cell runs mailboxes ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).
- Every port you opened for an app, with the same protocol.
- The media ports of each app's call server, TCP and UDP, from 7881 on: **Calls** on the app's page names them.

Do not open 6443 or 51820 to the internet: they are for the cell's machines among themselves.

## If it does not work

- A port is Blocked: read the row's message. Another app or the machine itself holds the port; choose another number or stop the other listener.
- A port on a hosted cell stays Opening for more than half an hour: the row says since when the host is late. The cell keeps asking; write to the host's support.
- A port is Open and a client still cannot connect: your provider's firewall, or a router in front, does not pass it.
- Calls connect but have no sound or video: the call ports (3478, 49152 to 49407) are not open at your provider.
- Large calls fail while small ones work: the call server's media ports are not open at your provider or not forwarded on your router. **Calls** on the app's page says which ports and where to open them. Ask the agent from the app's page if it still fails.
- The cell's address is inside your own network: people there join calls, nobody from the internet. Forward the two media ports from a public address, or run the cell on a machine with a public address.
- A port shows Inside the cell, or an app with calls waits: the cell has no outside address of its own, as on a local cell.
- A personal app or a copy of an app cannot open ports. Make a personal app a company app first ([Run an app just for yourself](https://get.eigen-platform.com/docs/guide/personal-apps.md)).

## Details

- States: Open; Inside the cell (only reachable inside, at `port-<name>.app-<app>:<port>`); Opening; Blocked (the machine listens there, another app has it, it would skip the sign-in in front of the app's web port, or the app's service already uses that name); Asked for (waits for approval); Closing. On a hosted cell a port is Opening until the host lets it through.
- A port has a name, suggested such as `udp-7882`: at most 15 characters, lowercase letters, digits and dashes. **Service** picks the service of a chart app with several. A change that only closes a port or describes it again follows the app's usual approval.
- At most 16 ports per app, no ranges. The drawer's list is the whole list and a change replaces it, so the console takes no second port change while one waits. A port is reserved once per cell and protocol.
- An app cannot take the ports of the cell's own services (TCP 25, 80, 443, 465, 993 and 3478; UDP 3478, 41478 and 49152 to 49407) or of the machines (30000 to 32767, SSH, the cluster). Ports a manifest declares are checked before anyone approves them.
- An app that needs an extra name instead of a port (a second web name, a TLS stream) gets up to 4 under **Addresses**, each with a certificate and approved by an admin. An app behind the cell's sign-in has none. Each can have a name of your own ([Put an app on your own domains](https://get.eigen-platform.com/docs/guide/app-domain.md)).
- The app's certificate is mounted read-only at `/etc/cell/tls` (`tls.crt` and `tls.key`). A personal app has none.
- The TURN server answers at `turn.cell.example.com` on 443 (TLS), on 3478, and relays on UDP 49152 to 49407. It relays only to peers on the internet and to the cell's own address, never to the cell's other machines or private networks, and has no TCP relay. Each app gets a key of its own that dies with the app, and hands its people short-lived credentials. Keep no unencrypted UDP service on the cell's address: the provider's firewall no longer shields it from relayed callers.
- Behind a router that forwards ports one to one, the cell announces its public address for calls and on a port's row.
- An app's call server is LiveKit. Browsers reach it at `wss://sfu-<app>.cell.example.com`, the media on the cell's address, TCP and UDP on one port number of its own, the first free one from 7881 on. It hands callers credentials for the cell's TURN server and posts room and participant events to the app. It keeps no data, so it has no backup; an update that does not come up goes back to the version that ran.
