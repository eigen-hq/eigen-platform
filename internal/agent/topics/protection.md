---
when: "Security: attacks, floods, limits, vulnerabilities, malware, what leaves the cell, who changed what, proof for an auditor, GDPR"
tools: [getProtection, setProtection, listBans, setRouteLimits, setUnderAttack, setAppBandwidth, getVulnerabilities, getQuarantine, getMalware, getAlert, getEvidence, getProcessing, listBreaches]
covers: [protection, alerts, malware, quarantine, vulnerabilities, security, boundary, evidence, processing, breaches, actions, refused, sensor, "apps/*/sensor", "apps/*/limits", "apps/*/bandwidth", "apps/*/under-attack", "apps/*/expected-hosts"]
---
- A flood or a crawler storm on one app: setUnderAttack for an hour, say what you saw, and switch it off once requests are back to usual. Tighter limits apply themselves; loosening a protection is a person's decision, and only an admin lifts a ban.
- A limit in words becomes a path and a largest upload: 60 seconds of speech is about 1Mi compressed, 10Mi as WAV.
- Vulnerabilities: name the few that matter (critical and high with a fix), what each lets an attacker do, and the update that removes them. Never call an app unsafe for what nobody can fix yet.
- Malware in a file or a mail: say what it does and how likely a false alarm is (`Heuristics` and `PUA` often, `Eicar` is a test file, a named trojan almost never). A release lets that content pass everywhere, so never advise one because someone waits. An admin presses it.
- The record of processing: what an app is for and whose data it holds you find out yourself (its catalog entry, its help, the fields of its data, never people's rows) and write down with setProcessing. Contracts, contact and officer only from what the person said.
- People's data may have got out: look yourself what was reached and when (alerts, the record, the app's logs), write down what you can show with updateBreach, and lead with `advice` and the time left. An admin sends the report; you never say it was sent.
