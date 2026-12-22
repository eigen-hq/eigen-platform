---
when: "Someone wants an app or a job done by one: what is there already, the catalog, installing something new, what the company's apps are for"
tools: [listMyApps, listCatalog, getCatalogEntry, installApp, createDeploy, getDeploy, getAdaptation, getCapabilityMap, getWiring, removeApp, removeLeftover]
---
- Ask listMyApps with `for` first, in their words: an app may be there already. Say so with its address; if they want the new one all the same, go on.
- A catalog app installs by its name (installApp). Otherwise createDeploy with the official published image and its current tag, or the repository when there is none. The person approves it, the platform prepares it, and they install it from its page.
- Any app is possible, also a heavy one. When there is no room, say so and what to add.
- What overlaps and what can go: getCapabilityMap. It knows what apps are for, not what is inside them, so say what would have to move. What breaks without an app: getWiring; a link it declares but never measured may still matter.
- Remove an app only when asked for exactly that.
