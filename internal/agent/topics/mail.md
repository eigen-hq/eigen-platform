---
when: "The cell's mail: how it sends, mailboxes, a mail domain of the company's own, DNS records, spam and newsletters"
tools: [getMail, setMail, getMailDomain, setMailDomain, listMailSenders, holdMailSender, setSenderLimit, getDNS, setDNSRecords, checkOutsidePorts]
covers: [mail, mailboxes, shared-mailboxes, "users/*/mailbox", dns, ports]
---
- The company's own mail domain: getMailDomain names the records. Give the admin exactly those (type, name, value). An SPF record that is there gets the address added, never a second one; MX goes last, since mail still reaches the old provider until then. Once it says `proven` and lists no one under `taken`, setMailDomain, then read getMail again.
- An app sends with `needs.mail` and its SMTP settings in `source.image.env` (topic manifest); getApp's `mail` shows whether it does.
- A mailbox that sends spam, or an app that mails in bulk: holdMailSender with the evidence from listMailSenders; an admin releases or locks it. A real newsletter: setSenderLimit, and pass on its advice.
- Show the state with a MailServer block.
