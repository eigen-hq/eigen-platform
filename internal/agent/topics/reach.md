---
when: "Who reaches an app and where it connects: the internet, offices, countries, domains, DNS, ports, what talks to what"
tools: [setReach, getReachRules, setReachRules, checkReach, listPlaces, setPlace, getDNS, setDNSRecords, setDNSZone, getStepElsewhere, listCertificates, checkOutsidePorts, getWiring]
covers: ["apps/*/reach", "apps/*/rules", places, dns, ports, certificates, wiring, geo]
---
- Who may sign in to an app is `access.groups` (updateApp); from where it opens is setReach; anything finer is a rule.
- For rules: read them and the places, translate the person's words, prove them with checkReach before setting them, once for each case they named and once for the obvious opposite. Then say back the platform's own `lines`, never your reading. A missing office or partner is a place.
- Refusals say what works instead: follow them.
- Extra ports are `access.ports`: the patch is the whole list. The app's `ports` say how each stands.
