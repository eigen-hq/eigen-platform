> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let people sign in to outside services

Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account.

Let a service outside the cell, such as a CRM or a chat, sign people in with their cell account. This is called single sign-on. Whoever is locked or removed in the cell loses access there too.

Before you start: you need an admin role, and the service's single sign-on settings (OIDC) open in another window. That is where you find its callback address and where the cell's values go.

## Add a service

1. Open Access, `https://console.cell.example.com/access`, press **Other services**, then **Add one**.
2. Enter the **Name people know**, such as CRM: how the service shows in the list. Its **Short name** follows from it; press **Technical** to set your own.
3. Under **Where it sends people back**, enter the callback address the service names in its single sign-on settings. Several go one per line.
4. Under **Who may sign in there**, tap **Everyone**, or tap the groups.
5. Press **Add**.
6. Copy **Issuer**, **Client ID** and **Client secret** into the service's single sign-on settings.

Result: the people you let in sign in to the service with their cell account.

Note: the console shows the secret only once. To get another, remove the service and add it again.

## Change or remove a service

- Press a service to change its name, its addresses and who may sign in. Client ID and secret stay. A change ends the tokens the service got before: anyone it shuts out stays out, and anyone it keeps signs in again quietly.
- **Remove** in the same sheet asks once more with **Remove it for good**. After it, nobody signs in to the service with the cell.

## Good to know

- Taking a person out of a group, or moving a team out of its department, ends their tokens at services that let in that group, as an edit does.
- Support accounts from outside never open these services ([Let outside support in](https://get.eigen-platform.com/docs/guide/support.md)).
- Auditors read the list. Your assistant and the agents change it when you ask. The secret of a new service goes to you alone, by a link.

## If it does not work

- **Add** stays grey with nothing picked: tap **Everyone** or at least one group, so no one is let in by mistake.
- The name is refused: it is taken, or breaks the rules in Details.
- A redirect address is refused: it must start with `https`, without wildcards.
- The service says "Nobody: its groups are gone": the groups it named no longer exist, so nobody may sign in. Press it and tap others.
- A person in the right group is refused by the service: they must sign in to the service again. Check its groups under **Other services**.

## Details

- A name has up to 40 characters: lowercase letters, digits and hyphens, starting with a letter. The client ID becomes `cell-sso-<name>`.
- Redirect addresses: 1 to 20, `https`, one per line, no wildcards.
- Scripts use `listSSOClients`, `createSSOClient`, `updateSSOClient` and `removeSSOClient`.
