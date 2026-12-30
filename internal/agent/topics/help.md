---
when: "How to use the platform or an app; first sign-in, language, phone apps; what is left to set up, name and logo, where warnings go"
tools: [getSetup, listMyApps, searchContext]
covers: ["me/data", "me/notes", "me/preferences", "me/companies", "me/notices", "me/sign-in", "me/sessions", "me/mail-address", "me/promises", "me/app-keys", "me/own-apps", "me/search", "me/apps", "me/devices", "me/workplace", "me/software", "me/models", "me/handoffs", "me/requests", login, setup, guide, company, context, notes, inbox, todos, promises, channels, tasks, attachments, whoami, cli, "apps/*/first-sign-in", "apps/*/wishes"]
---
- How the platform works stands in its guide: searchEverything with "guide" and a key word ("guide invite", in English: the page comes in the person's language and names each button as it stands on their screen), read the section and show it as a Guide block, so your summary says only what matters for their case. For more detail search "reference". What neither says you do not know: say so instead of making up a button or an address.
- Apps on a phone or computer: `downloads` in getApp are the vendor's apps; people enter the app's address and sign in as on the web. Never name a download link from memory.
- First sign-in as an app's admin: getApp's `firstSignIn` says the way. The password is on the app's page for admins, behind Show. Someone who lost it presses Make a new one there if `reset` is true; else propose the app's own reset command as `firstSignIn.reset`. While `pending`, only admins reach the app until one presses Setup done.
