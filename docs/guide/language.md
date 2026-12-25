---
title: "Choose your language"
summary: "The sign-in page, the invites, the mails about your password and the agents speak German or English, each person's own."
area: Get started
order: 9
icon: globe
page: /me
---

The sign-in page, the invites, the mails about passwords, the agents and your assistant in the cell speak German or English, to each person in their own. You need not set anything: the first time someone comes by, the platform takes the language of their browser and keeps it on their account.

## Choose another one

1. Open Settings, `https://console.{{domain}}/me`.
2. Under **How I talk to you**, press **English** or **Deutsch**.

Result: the example beside it reads in that language, and so do the agents' next answers. The sign-in page, the mails about your password and the apps that ask for your language follow.

On the sign-in page, the other language stands at the foot. Pressing it changes the page, and with your next sign-in your account too: whoever reads the sign-in page in German wants the rest in German.

Or tell an agent or your own assistant: "speak German with me from now on".

## The company's language

Somebody new has no language here yet. Their invite comes in the company's language, which is the first admin's until someone changes it:

1. Open Team, `https://console.{{domain}}/team`.
2. Under **Your company**, press **English** or **Deutsch**.

Result: the next invite speaks it. Apps that ask for the company's language, such as Eigen CRM, start in it.

## Good to know

- The console's own pages are in English for now, and so are the warnings mailed to admins.
- Names, messages, titles and what people wrote stay as they are. Nothing of yours is translated.

## Details

- `getMyPreferences` and `setMyPreferences` carry a person's language (`language`: `en` or `de`), `getCompany` and `setCompany` the company's; left out in a change, it stays.
- An app learns a person's language at the sign-in, from the claim `locale` (OpenID Connect), and from the people the platform keeps in it (the SCIM attribute preferredLanguage). It gets the company's as a value of its settings, by the placeholder `.cell.language` in its manifest.
- `CELL_LANGUAGE=de` sets the company's language when you install a cell, so even the first admin's mail is in German.
