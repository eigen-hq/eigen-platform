---
title: "Let people sign in to outside services"
summary: "Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account."
area: People and sign-in
order: 6
icon: external
page: /access
---

Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account. This is called single sign-on. Whoever is locked or removed in the cell loses access there too.

Before you start: you need an admin role, and the service's single sign-on settings (OIDC) open in another window. That is where you find its callback address and where the cell's values go.

## Add a service

1. Open Access, `https://console.{{domain}}/access`, and under **Other services** press **Add one**.
2. Enter a **Short name**, such as `crm`.
3. Enter the **Name people know**: how the service shows in the list.
4. Under **Where it sends people back**, enter the callback address the service names in its single sign-on settings. Several go one per line.
5. Under **Who may sign in there**, tap **Everyone**, or tap the groups.
6. Press **Add**.
7. Copy **Issuer**, **Client ID** and **Client secret** into the service's single sign-on settings.

Result: the people you let in sign in to the service with their cell account.

Note: the console shows the secret only once. To get another, remove the service and add it again.

## Change or remove a service

- **Change** next to a service changes its name, the addresses and who may sign in. Client ID and secret stay. A change ends the tokens the service got before: anyone it shuts out stays out, and anyone it keeps signs in again quietly.
- **Remove** in the same sheet asks once more with **Remove it for good**. After it, nobody signs in to the service with the cell.

## Good to know

- Taking a person out of a group, or moving a team out of its department, ends their tokens at services that let in that group, as an edit does.
- Support accounts from outside never open these services (Guide: Let outside support in).
- Auditors read the list. Agents and your own assistant cannot change it.

## If it does not work

- **Add** stays grey with nothing picked: tap **Everyone** or at least one group, so no one is let in by mistake.
- The name is refused: it is taken, or breaks the rules in Details.
- A redirect address is refused: it must start with `https`, without wildcards.
- The service says "nobody: its groups are gone": the groups it named no longer exist, so nobody may sign in. Press **Change** and tap others.
- A person in the right group is refused by the service: they must sign in to the service again. Check its groups under **Other services**.

## Details

- A name has up to 40 characters: lowercase letters, digits and hyphens, starting with a letter. The client ID becomes `cell-sso-<name>`.
- Redirect addresses: 1 to 20, `https`, one per line, no wildcards.
- Scripts use `listSSOClients`, `createSSOClient`, `updateSSOClient` and `removeSSOClient`.
