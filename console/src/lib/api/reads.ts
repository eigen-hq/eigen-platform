// What each page reads (E-584), as a full walk by an admin recorded it, so a
// browser that never opened a page knows what to ask early. From then on it
// learns by itself (memory.ts). * stands for the item. A read missing here
// only costs its page a moment; unit/memory.test.ts finds one that is gone.
export const READS: Record<string, string[]> = {
  "/": ["/v0/backups", "/v0/users", "/v0/agents", "/v0/databases", "/v0/capacity", "/v0/models/spend", "/v0/models/budget", "/v0/security", "/v0/mail", "/v0/context/graph", "/v0/tasks", "/v0/todos", "/v0/nodes", "/v0/quarantine", "/v0/protection", "/v0/alerts", "/v0/malware", "/v0/login-policy", "/v0/apps", "/v0/changes", "/v0/setup"],
  "/access": ["/v0/security", "/v0/login-policy", "/v0/agents", "/v0/actions?limit=200", "/v0/sso-clients", "/v0/users", "/v0/groups", "/v0/apps"],
  "/addresses": ["/v0/apps", "/v0/mail", "/v0/dns", "/v0/changes", "/v0/certificates"],
  "/agents": ["/v0/apps", "/v0/changes", "/v0/notes", "/v0/web-access", "/v0/actions?limit=200", "/v0/tasks", "/v0/agents"],
  "/ai": ["/v0/models/usage", "/v0/models/tokens", "/v0/models/offered", "/v0/models/cell", "/v0/assistants", "/v0/remote-agents", "/v0/mcp-servers", "/v0/apps", "/v0/actions?limit=200", "/v0/models", "/v0/models/spend", "/v0/models/budget", "/v0/duty"],
  "/apps": ["/v0/tasks", "/v0/capabilities", "/v0/deploys", "/v0/own-apps", "/v0/apps", "/v0/changes"],
  "/apps/*": ["/v0/apps/*", "/v0/apps/*/backups", "/v0/changes?app=*", "/v0/apps/*/pods", "/v0/apps/*/events", "/v0/deploys", "/v0/tasks", "/v0/nodes", "/v0/apps", "/v0/updates", "/v0/backup-target", "/v0/update-settings", "/v0/storage", "/v0/capabilities", "/v0/wiring?app=*&range=7d", "/v0/apps/*/usage?range=7d", "/v0/boundary", "/v0/sign-ins", "/v0/certificates", "/v0/protection", "/v0/apps/*/rules", "/v0/alerts?app=*", "/v0/notes", "/v0/promises"],
  "/backups": ["/v0/backup-target", "/v0/backup-settings", "/v0/backup-gaps", "/v0/changes", "/v0/exports", "/v0/apps", "/v0/backups"],
  "/catalog": ["/v0/catalog", "/v0/apps", "/v0/changes", "/v0/requests"],
  "/changes": ["/v0/changes", "/v0/apps", "/v0/tasks", "/v0/requests", "/v0/catalog", "/v0/update-settings", "/v0/updates", "/v0/nodes"],
  "/databases": ["/v0/databases/clients", "/v0/changes", "/v0/databases", "/v0/apps"],
  "/deploys": ["/v0/deploys"],
  "/in-and-out": ["/v0/apps", "/v0/changes", "/v0/boundary"],
  "/jobs": ["/v0/capabilities", "/v0/catalog", "/v0/apps"],
  "/knowledge": ["/v0/apps", "/v0/context/graph"],
  "/machines": ["/v0/nodes", "/v0/capacity", "/v0/extras", "/v0/trends?range=24h", "/v0/changes", "/v0/apps"],
  "/mail": ["/v0/users", "/v0/quarantine", "/v0/changes?app=cell-mail", "/v0/mail", "/v0/mailboxes", "/v0/mail/senders", "/v0/mail/backup", "/v0/protection"],
  "/malware": ["/v0/quarantine", "/v0/malware", "/v0/apps", "/v0/alerts", "/v0/users"],
  "/map": ["/v0/nodes", "/v0/capacity", "/v0/wiring?range=24h", "/v0/boundary", "/v0/context/graph", "/v0/apps"],
  "/me": ["/v0/notes", "/v0/users", "/v0/channels", "/v0/support", "/v0/company", "/v0/me/notes", "/v0/me/promises", "/v0/me/sign-in"],
  "/security": ["/v0/security", "/v0/users", "/v0/login-policy", "/v0/protection", "/v0/protection/bans", "/v0/alerts", "/v0/quarantine", "/v0/malware", "/v0/sign-ins", "/v0/apps", "/v0/changes", "/v0/actions?limit=200"],
  "/setup": ["/v0/setup", "/v0/catalog", "/v0/apps", "/v0/users", "/v0/groups", "/v0/company", "/v0/update-settings"],
  "/storage": ["/v0/nodes", "/v0/capacity", "/v0/storage", "/v0/changes", "/v0/apps"],
  "/team": ["/v0/security", "/v0/login-policy", "/v0/agents", "/v0/requests", "/v0/actions?limit=200", "/v0/company", "/v0/update-settings", "/v0/mailboxes", "/v0/mail/revoking", "/v0/users", "/v0/groups", "/v0/apps"],
  "/updates": ["/v0/changes", "/v0/apps", "/v0/update-settings", "/v0/updates", "/v0/platform-update"],
};
