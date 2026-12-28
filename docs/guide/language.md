---
title: "Choose your language"
summary: "The console, the sign-in page, mails and the agents speak German or English, each person's own."
area: Get started
order: 10
icon: globe
page: /me
---

The console, the sign-in page, every mail, the agents and your assistant in the cell speak German or English, to each person in their own. You need not set anything: the first time someone comes by, the platform takes the language of their browser and keeps it on their account.

## Choose another one

1. Open Settings, `https://console.{{domain}}/me`.
2. Under **How I talk to you**, press **English** or **Deutsch**.

Result: the console turns to that language, and so do the agents' next answers. The sign-in page, your mails and the apps that ask for your language follow.

On the sign-in page, the other language stands at the foot. Pressing it changes the page, and with your next sign-in your account too: whoever reads the sign-in page in German wants the rest in German.

Or tell an agent or your own assistant: "speak German with me from now on".

## The company's language

Somebody new has no language here yet. Their invite comes in the company's language, which is the first admin's until someone changes it:

1. Open Team, `https://console.{{domain}}/team`.
2. Under **Your company**, press **English** or **Deutsch**.

Result: the next invite speaks it. Apps that ask for the company's language, such as Eigen CRM, start in it.

## Good to know

- Names, messages, titles and what people wrote stay as they are. Nothing of yours is translated.
- A warning comes to each admin in their own language, and in a channel in the company's.
- What you print or hand over from here is in English for now: the emergency sheet, the audit package and this guide. Ask an agent about it, and it answers in your language.

## Details

- `getMyPreferences` and `setMyPreferences` carry a person's language (`language`: `en` or `de`), `getCompany` and `setCompany` the company's; left out in a change, it stays.
- An app learns a person's language at the sign-in, from the claim `locale` (OpenID Connect), and from the people the platform keeps in it (the SCIM attribute preferredLanguage). It gets the company's as a value of its settings, by the placeholder `.cell.language` in its manifest.
- `CELL_LANGUAGE=de` sets the company's language when you install a cell, so even the first admin's mail is in German.
