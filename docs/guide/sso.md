---
title: "Let people sign in to outside services"
summary: "Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account."
area: People and sign-in
order: 6
icon: external
page: /organization
---

Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account. This is called single sign-on. Whoever is locked or removed in the cell loses access there too.

Before you start: you need an admin role, and the service's single sign-on settings (OIDC) open in another window. That is where you find its callback address and where the cell's values go.

## Add a service

1. Open Organization, `https://console.{{domain}}/organization`, and under **Single sign-on** press **Add a service**.
2. Enter a **Name**, such as `crm`.
3. Enter a **Title**: how the service shows in the list.
4. Under **Redirect addresses**, enter the callback address the service names in its single sign-on settings. Several go one per line.
5. Under **Who may sign in**, tick **Everyone with a cell account**, or tick the groups.
6. Press **Add**.
7. Copy **Issuer**, **Client ID** and **Client secret** into the service's single sign-on settings.

Result: the people you let in sign in to the service with their cell account.

Note: the console shows the secret only once. To get another, remove the service and add it again.

## Change or remove a service

- **Edit** changes the title, the addresses and who may sign in. Client ID and secret stay. An edit ends the tokens the service got before: anyone it shuts out stays out, and anyone it keeps signs in again quietly.
- **Remove** asks once more. After it, nobody signs in to the service with the cell.

## Good to know

- Taking a person out of a group, or moving a team out of its department, ends their tokens at services that let in that group, as an edit does.
- Support accounts from outside never open these services (Guide: Let outside support in).
- Auditors read the list. Agents and your own assistant cannot change it.

## If it does not work

- **Add** is refused with nothing ticked: tick **Everyone with a cell account** or at least one group, so no one is let in by mistake.
- The name is refused: it is taken, or breaks the rules in Details.
- A redirect address is refused: it must start with `https`, without wildcards.
- The row says its groups are gone: the groups it named no longer exist, so nobody may sign in. Press **Edit** and tick others.
- A person in the right group is refused by the service: they must sign in to the service again. Check its groups under **Single sign-on**.

## Details

- A name has up to 40 characters: lowercase letters, digits and hyphens, starting with a letter. The client ID becomes `cell-sso-<name>`.
- Redirect addresses: 1 to 20, `https`, one per line, no wildcards.
- A service whose groups no longer exist is tagged "Nobody: its groups are gone".
- Scripts use `listSSOClients`, `createSSOClient`, `updateSSOClient` and `removeSSOClient`.
