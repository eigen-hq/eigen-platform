---
title: "What your cell is"
summary: "Your company's own place for its apps: what is in it, who works in it, and what the platform does for you."
area: How it works
order: 1
icon: cell
picture: cell
---

Your cell is your company's own IT, in one place: the apps your people use, the accounts they sign in with, the backups of their data, and the machines it all runs on. It is yours alone; no other company shares it. The platform runs it for you, so you need no IT department.

## What is inside

- Apps: the software your company picked, from the catalog or your own. Each has its own address, such as `wiki.{{domain}}`.
- People: one account each, for every app. They sign in once on the cell's sign-in page, `https://auth.{{domain}}`, and need no second password per app (Guide: How people sign in).
- Machines: the servers the cell runs on, rented or in your office. More machines give the apps more room (Guide: Add a machine).
- Backups: copies of every app's data, kept outside the cell (Guide: How backups keep your data safe).
- Agents: helpers that work in the cell for you. Ops looks after the apps and answers your questions; Packer packages your own apps (Guide: Ask the agents).

## What the platform does for you

- Every app gets an address with a certificate the cell keeps renewing, the cell's sign-in, a fence around it, and room for what it needs, such as a database or mail.
- It checks that each app answers, restarts what hangs, and rolls back an update that breaks an app.
- It backs up every app with data, and keeps checking that the backups work.
- It keeps the apps up to date at night (Guide: Keep apps up to date).
- When something goes wrong, the ops agent looks into it, fixes what can be undone, and asks you for the rest (Guide: How changes happen).

## What stays with you

You decide what your company uses and who may open it: which apps, which people, who may do what (Guide: Who may do what). You approve what cannot be undone, what reaches outside the cell and what costs money. The console shows you everything and asks when it needs you: `https://console.{{domain}}`.
