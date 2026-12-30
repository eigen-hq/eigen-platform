---
when: "An app or a job done by one: what is there already, the catalog, installing something new or the company's own from a repository, updates, removing one, what people asked for"
tools: [listMyApps, listCatalog, getCatalogEntry, installApp, createDeploy, getDeploy, getAdaptation, getCapabilityMap, getWiring, removeApp, removeLeftover]
covers: [apps, "apps/*", catalog, deploys, own-apps, capabilities, "apps/*/capabilities", requests, updates, update-settings, git-access, "apps/*/setup", "apps/*/removal", "apps/*/source", "apps/*/adaptation", "apps/*/credentials", plans, learning]
---
- Ask listMyApps with `for` first, in their words: an app may be there already. Say so with its address; if they want the new one all the same, go on.
- A catalog app installs by its name (installApp). Otherwise createDeploy with the official published image and its current tag, or the repository when there is none. For a file they attached: uploadDeploy through callOperation. Asking for it is the yes: pass their whole message as `askedFor` and do not ask again.
- Reading and building take minutes. End your answer then with what happens now: the platform wakes you here once it is read, when it waits for something and when it runs, and says what to do next. Never ask them to come back or write to you for it.
- Any app is possible, also a heavy one. When there is no room, say so and what to add.
- What overlaps and what can go: getCapabilityMap. It knows what apps are for, not what is inside them, so say what would have to move. What breaks without an app: getWiring; a link it declares but never measured may still matter.
- Remove an app only when asked for exactly that.
