> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Get a server ready

Pick a size, install Ubuntu, sign in once and open the ports.

## Pick a size

| | Recommended | At least |
|---|---|---|
| Memory | 16 GB | 8 GB |
| Processor | 4 cores, x86 | 2 cores, x86 |
| Disk | 80 GB | 40 GB |
| System | Ubuntu 26.04 LTS | Ubuntu 24.04 LTS |

With 8 GB there is little room for apps beside the platform. ARM is not supported yet. The server must be empty: Eigen needs it for itself.

You can add more servers later.

## Create it

1. Create the server at your provider with **Ubuntu 26.04** or **24.04** and a public IPv4 address.
2. Add your SSH key while you create it. No key yet? Run this on your computer, press Enter at each question, and copy the line the second command shows:

   ```bash
   ssh-keygen -t ed25519
   cat ~/.ssh/id_ed25519.pub
   ```

   The server exists already? Sign in with the root password from your provider's mail, or add the key from your computer with `ssh-copy-id root@203.0.113.10`.

3. Note the IPv4 address. It looks like `203.0.113.10`.
4. Sign in:

   ```bash
   ssh root@203.0.113.10
   ```

You see a prompt such as `root@server:~#`. Type `exit` to leave again.

> [!NOTE]
> Firewall and network settings missing in your provider's customer account? Some keep them in a panel of their own for the server. Its address is in the mail that came with the server.

## Open the ports

A firewall in front of your server decides who gets through. You find it at your provider on the server's page, as **Firewall**, **Security group** or **Policies**. No firewall there? Then everything is open already and you can go on.

Incoming, from anywhere (IPv4 and IPv6):

| Protocol | Port | For |
|---|---|---|
| TCP | 80, 443 | Every page and the certificates |
| TCP and UDP | 3478 | Calls |
| UDP | 49152-49407 | Calls |
| UDP | 41478 | Your devices in the company network |
| TCP | 25, 465, 993 | Mail, only with your own mailboxes |

Incoming, only from your own address:

| Protocol | Port | For |
|---|---|---|
| TCP | 22 | SSH |

Leave outgoing traffic open. Never open 6443 or 51820 to the internet.

Your own address changes, as at most homes? Then leave port 22 open to everyone and sign in with an SSH key only. Or open it for one machine of yours with a fixed address and go through that one: `ssh -J root@198.51.100.7 root@203.0.113.10`.

> [!NOTE]
> Some firewalls drop the answers to UDP requests (often called "stateless"). You notice it when `getent hosts ubuntu.com` on the server shows nothing. There, add two more rules for incoming UDP: one with **source** port 53 (DNS), one with **source** port 123 (time), both to any destination port. Without them the server finds no other server by name, and the installation stops.

Apps with ports of their own, such as large video calls or a game server, show them on their page once they are installed.

## Next

Should Eigen host your mailboxes? [Prepare mail](https://get.eigen-platform.com/docs/setup/mail.md). Otherwise [point your domain to it](https://get.eigen-platform.com/docs/setup/domain.md).
