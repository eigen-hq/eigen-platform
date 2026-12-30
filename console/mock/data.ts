// A made-up cell for `npm run mock`: three machines, eight apps, agents at
// work and a change that waits. Typed from the API description, so a change
// to the API that the fixtures do not follow fails `npm run check`.
import type { components } from "../src/lib/api/schema";
import { closings, monthEnds } from "../src/lib/time.ts";
import type { Known } from "./knowledge.ts";
import { OFFICE_REPO, officeFound, officeScan, officeServices } from "./office.ts";
import { vulnScans, type Scan } from "./vulns.ts";

type S = components["schemas"];

// The x-agent operations of api/openapi.yaml, as GET /v0/agents spells out "*".
const agentTools = "appEvents appLogs appUsage askAgent callAppApi callAppTool callMCPTool cellHealth copyApp createNote deleteNote getAgentTask getApp getBackupTarget getCatalogEntry getChange getContextEntry getDeploy getModels getRemoteTask installApp listApps listAppTools listBackups listCatalog listChanges listDeployFiles listMCPServers listMCPTools listNodes listPods listRemoteAgents nodeUsage removeApp restartApp restoreApp searchEverything sendRemoteMessage setBackupTarget setDeployManifest setMail setModels updateApp updateNote".split(" ");

// A task keeps all its steps; the server shows them as the API does (E-245).
type MockTask = Omit<S["Task"], "stepCount" | "lastStep" | "steps"> & { steps: S["TaskStep"][] };

export type Cell = {
  // The design's states (mock/state.ts): no DNS record and no mail sender waits.
  quiet?: boolean;
  // The first setup (mock/setup.ts): what the platform keeps of it, and the app an install in an empty cell copies.
  setup?: Record<string, string>;
  sample?: S["App"];
  // People's own apps an admin ended, and who may start them (E-500).
  ended?: string[];
  ownPolicy?: { who: "admins" | "everyone"; missing: string[] };
  apps: S["App"][];
  catalog: S["CatalogEntry"][];
  changes: S["ChangeRequest"][];
  // What staff ask for (E-496); requests.ts fills it.
  requests: S["Request"][];
  backups: S["Backup"][];
  nodes: S["Node"][];
  tasks: MockTask[];
  deploys: S["Deploy"][];
  // The nightly check for malicious packages (E-463), by app.
  malware: Record<string, S["MalwareCheck"]>;
  // The nightly scan for known holes (E-606), by app; vulns.ts makes it.
  vulns: Record<string, Scan>;
  // What each app is for (E-464), by app; capabilities.ts fills it.
  purposes: Record<string, S["AppPurpose"]>;
  // The malware scanner for files and mail and its finds (E-470, E-471).
  quarantine: S["Quarantine"];
  // The sensor for apps that run and its alerts (E-515 to E-518); the
  // server counts the machines.
  sensor: S["Sensor"];
  items: Record<string, S["TranscriptEntry"][]>;
  notes: S["Note"][];
  users: S["User"][];
  groups: S["Group"][];
  pods: Record<string, S["Pod"][]>;
  events: Record<string, S["AppEvent"][]>;
  mail: S["Mail"];
  mailboxes: S["Mailboxes"];
  models: S["Models"];
  cellModels: S["CellModel"][];
  // What each machine offers pods, what they ask for, and the copies of each cell model there, in bytes (E-281).
  machineRoom: { name: string; memory: number; requested: number; open: boolean; models: Record<string, number> }[];
  modelKeys: S["ModelKey"][];
  databaseClients: S["DatabaseClient"][];
  // What the platform took over of each app's first sign-in (E-420).
  signIns: Record<string, { values: S["SignInValue"][]; problem?: string }>;
  channels: S["Channel"][];
  ping: S["Ping"];
  ssoClients: S["SSOClient"][];
  support: S["SupportAccount"][];
  modelsUsage: S["ModelsUsage"];
  modelsBudget: S["ModelsBudgetView"];
  modelPrices: S["ModelPriceList"];
  backupTarget: S["BackupTarget"];
  backupGaps: S["BackupGap"][];
  health: S["CellHealth"];
  backupSettings: S["BackupSettings"];
  updateSettings: S["UpdateSettings"];
  platformUpdate: S["PlatformUpdate"];
  company: S["Company"];
  mailBackup: S["MailBackup"];
  security: S["Security"];
  loginPolicy: S["LoginPolicy"];
  webAccess: S["WebAccess"];
  // How often the agent makes its round (E-891); its letter is the newest round among the tasks.
  roundsEvery: S["Rounds"]["every"];
  // What each provider lists that makes vectors: name and dollars per million
  // tokens (E-483).
  embedders: Record<string, [string, number][]>;
  // What each provider lists, the newest first, and the usual one suggested (E-485).
  offers: Record<string, { usual: string; models: S["OfferedModels"]["models"] }>;
  // How the knowledge is searched (E-483): what an admin chose, what it uses, and since when.
  knowledgeSearch: { by: string; with: string; since: number };
  actions: S["Action"][];
  context: Known[];
  remoteAgents: S["RemoteAgent"][];
  mcpServers: S["MCPServer"][];
  // What each outside MCP server's tools/list answers.
  mcpTools: Record<string, { name: string; description?: string; annotations?: { readOnlyHint?: boolean } }[]>;
  agents: S["Agent"][];
  // The files people sent to agents (E-209), with the task that has each.
  files: Record<string, S["TaskAttachment"] & { task?: string; data: Uint8Array }>;
};

/** A digest the mock registry gives an image: the same for the same name (E-417). */
export const mockDigest = (name: string) => {
  let h = 2166136261; // FNV-1a over the name, again for each digit
  const digit = (i: number) => {
    for (const ch of `${name}${i}`) h = Math.imul(h ^ ch.charCodeAt(0), 16777619);
    return ((h >>> 0) % 16).toString(16);
  };
  return "sha256:" + Array.from({ length: 64 }, (_, i) => digit(i)).join("");
};

const GB = 1024 ** 3;
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

// A screenshot of a wiki page with a table, 320 x 200.
const wikiShot = Uint8Array.from(
  atob("iVBORw0KGgoAAAANSUhEUgAAAUAAAADICAIAAAAWZq/8AAADMUlEQVR42u3csa3CMBRAUe9DwRQskzpFdmCILMMAqVgCKgokqDIAAhmBsc070umRnt/9kfAPabPdAZ1KRgACBgQMCBgEDAgYEDAgYIgX8Pl0aZDDAwGDgAUMAhYwCBgELGAQsIBBwAIG/8gBAgYEDAgYBAwIGBAwIGAQMNBwwPfbFeiUgEHAgIABAYOAAQEDAgYEDAIGBAwIGAQMCBgQMCBgEPAr0zjwA9YUAQsYAQtYwAgYASNgASNgAQsYASNgBIyAEbCAEbCABYyAETACFjB4mQEEDAgYEDAIGBAwIGBAwCDg547LAZoiYAEjYAGDgAUMAhYwAhYwIGBAwICAQcCAb6HxbTACRsACFjACFjACRsAIGN9Cg4ABAQMCBgEDAgYEDAgYBAwIGBAwIGAQMCBgQMAg4Hd56xXqvj79acD+BJoGFTdHwAJGwJgGAhYwNkfAAkbAVtY0iBnwNA7dKX0MPc6k5WkLWMACFrCABSxgAQtYwAIWsIAFLGABC1jAAnaN5BhAwALG5ghYwAjYypoGAnYMIGABI2ArK2DiBgz4TSxPYGyOgAWMgK2saSBgxwACFjA2R8ACRsC5Hxzqe/zMY3BT8t1pC1jAAhawgAUsYAELWMACFrCABSxgAQtYwAJ2jeQYQMACxuYIWMAI2MqaBgJ2DCBgASNgKytg4gYM+E0sT2BsjoAFjICtrGkgYMcAAhYwNkfAAkbAuR/sdcJH8375M8ITsIAFjIAFLGABC1jAAhawgAWMgAUsYAG7RnKNhICtrGkgYMcAAhYwNkfAAkbAVtY0ELBjwObUCRjwm1iewNgcAQsYAVtZ00DAjgEELGBsjoAFjIBzP9jrhK7cSk9bwAIWsIAFLGABC1jAAhawgAUsYAELWMACFrBrJMcAAhYwNkfAAkbAVtY0ELBjAAELGAFbWQETN2DAb2J5AmNzBCxgBGxlTQMBOwYQsICxOQIWMALO/WCvE7py8zqhgAUsYAELWMACFrCABSxgAQsYAQtYwAIWsGsk10gI2AGYBgIWMDZHwAJGwFbWNBCwYwABCxibUypgoOKtePL3D/olYBAwIGBAwCBgQMBAOSsWASAMqb9ZGgAAAABJRU5ErkJggg=="),
  (c) => c.charCodeAt(0),
);
const rota = new TextEncoder().encode("Week 49: Dana (backup: Sam)\nWeek 50: Sam (backup: Dana)\nWeek 51: Ivo (backup: Dana)\nWeek 52: no one, the office is closed\n");

/** The states of an app's way to Knowledge besides "up to date" (E-479). */
export function knowledgeStates(now: number): Record<string, Partial<S["AppKnowledge"]>> {
  const at = (ago: number) => new Date(now - ago).toISOString();
  return {
    reading: { total: 1043, entries: 240, since: at(4 * MIN) },
    away: { problem: "away", problemSince: at(25 * MIN), detail: 'the app does not answer: Get "http://bookstack.app-bookstack.svc.cluster.local:80/api/books?count=500": dial tcp 10.43.12.8:80: connect: connection refused' },
    refused: { problem: "refused", problemSince: at(3 * HOUR), detail: 'GET http://bookstack.app-bookstack.svc.cluster.local:80/api/books?count=500: 401 Unauthorized: {"error":{"message":"No matching API token was found for the provided authorization token","code":401}}' },
    failed: { problem: "failed", total: 13, problemSince: at(50 * MIN), detail: "POST http://cell-api.cell-system.svc.cluster.local:8080/v0/apps/bookstack/documents: 400 Bad Request: documents[0]: title: 1 to 200 characters on one line" },
    silent: { problem: "silent", problemSince: at(5 * HOUR), at: at(5 * HOUR) },
    starting: { entries: 0, total: undefined, since: undefined, at: undefined },
    off: { off: true, entries: 0, total: undefined, since: undefined, at: undefined },
  };
}

/** The cell as it stands at `now`, for the domain the console was opened on. */
// The model the cell runs for the search of the knowledge (E-482).
const chats = (of: [string, number, number][]) => of.map(([name, input, output]) => ({ name, kind: "chat" as const, input, output }));
export const searchModel = (ready: number): S["CellModel"] => ({ name: "bekko-embedding-v1-a25m", model: "cell-bekko-embedding-v1-a25m", file: "https://huggingface.co/hotchpotch/bekko-embedding-v1-a25m-GGUF/resolve/e66a79ccc629ecce20a9c54c55bf3d5a8d7a4b13/bekko-embedding-v1-a25m-Q8_0.gguf", replicas: 1, memory: "288Mi", storage: "1Gi", ready, apps: [], agents: [], embeddings: true, search: true });

/** Which machine an app's data lies on; the rest is on the first. */
const HOME: Record<string, string> = { huddle: "m2", outline: "m2", bookstack: "m2", meet: "m2", umami: "m2", etherpad: "m2", paperless: "m3", "paperless-hr": "m3", vaultwarden: "m3", hedgedoc: "m3" };

export function cell(now: number, domain: string): Cell {
  const at = (ago: number) => new Date(now - ago).toISOString();
  // A day from today, as a review-by date.
  const day = (n: number) => new Date(now + n * DAY).toISOString().slice(0, 10);
  const ready: S["Condition"][] = [{ type: "Ready", status: "True", reason: "Healthy" }];

  const tried = { at: at(4 * DAY), backup: "paperless-nightly-4", passed: true, message: "the copy came up healthy" };
  const app = (name: string, title: string, version: string, source: object, groups: string[] = [], more: Partial<S["App"]> = {}): S["App"] => ({
    name,
    uid: `uid-${name}`,
    title,
    version,
    runningVersion: version,
    commandRules: [],
    phase: "Ready",
    url: `https://${name}.${domain}`,
    groups,
    reach: "anyone",
    open: false,
    lastBackup: { name: `${name}-nightly-0`, at: at(5 * HOUR) },
    restoreTest: { at: at(2 * DAY), backup: `${name}-nightly-2`, passed: true, message: "the copy came up healthy" },
    conditions: ready,
    ports: [],
    hosts: [],
    clients: [],
    downloads: [],
    aliases: [],
    data: { size: "8Gi", volumes: 2, copied: 0, secondCopy: "Off", machines: [HOME[name] ?? "m1"] },
    spec: { title, version, source, access: { subdomain: name, auth: { mode: "oidc" } } },
    firstSignIn: { way: "", reset: false, pending: false },
    without: [],
    credentials: [],
    platformApi: [],
    appTools: [],
    usedBy: [],
    cutOff: false,
    ...more,
  });
  // What an app may ask the platform for the person signed in to it (E-445), as the API words it.
  const myApps: S["PlatformOperation"] = { operation: "listMyApps", method: "GET", path: "/v0/me/apps", says: "The apps the caller may open, each with its address." };
  const whoami: S["PlatformOperation"] = { operation: "whoami", method: "GET", path: "/v0/whoami", says: "Who the caller is: their account, role and groups." };

  // Ports besides the web address (E-214), one of each state; forgejo's
  // ssh port is declared but not yet handled by the operator.
  const meetSource = { image: { repository: "docker.io/livekit/livekit-server" } };
  const meetPorts = [
    { name: "media", description: "Calls from browsers and phones", port: 7882, protocol: "UDP" },
    { name: "rtc-tcp", description: "Calls where a network blocks UDP", port: 7881, protocol: "TCP" },
    { name: "turns", description: "TURN over TLS for strict networks", port: 5349, protocol: "TCP" },
    { name: "whip", description: "Streams from OBS and other encoders", port: 8085, protocol: "TCP", targetPort: 8080, service: "{{ .app.name }}-ingress" },
  ];
  // The vendor's apps, as the catalog's manifests list them (E-358).
  const nextcloudApps: S["Download"][] = [
    { name: "Nextcloud Files", platform: "desktop", url: "https://nextcloud.com/install/#desktop-files" },
    { name: "Nextcloud", platform: "ios", url: "https://apps.apple.com/app/nextcloud/id1125420102" },
    { name: "Nextcloud", platform: "android", url: "https://play.google.com/store/apps/details?id=com.nextcloud.client" },
  ];
  const nextcloudSource = { helm: { repo: "https://nextcloud.github.io/helm", chart: "nextcloud", version: "9.1.4" } };
  const forgejoSource = { helm: { repo: "oci://code.forgejo.org/forgejo-helm", chart: "forgejo", version: "17.3.2" } };

  const apps = [
    app("forgejo", "Forgejo", "15.0.11", forgejoSource, ["engineering"], {
      firstSignIn: { way: "cell", reset: false, pending: false },
      spec: {
        title: "Forgejo",
        version: "15.0.11",
        source: forgejoSource,
        access: { subdomain: "forgejo", auth: { mode: "oidc" }, ports: [{ name: "ssh", description: "Git over SSH", port: 2222, protocol: "TCP", service: "{{ .app.name }}-ssh" }] },
      },
    }),
    app("meet", "Meet", "1.9.4", meetSource, [], {
      // TURN over TLS rides port 443 on a name of its own (E-228), soon on
      // the company's own (E-442); the app ends TLS on its ports itself.
      spec: {
        title: "Meet",
        version: "1.9.4",
        source: meetSource,
        needs: { certificate: true },
        access: {
          subdomain: "meet",
          auth: { mode: "oidc" },
          ports: meetPorts,
          hosts: [
            { name: "turn", subdomain: "meet-turn", kind: "tcp", port: 5349, domain: "turn.example.com" },
            { name: "whip", subdomain: "meet-whip", kind: "http", port: 8080 },
          ],
        },
      },
      hosts: [
        {
          name: "turn",
          address: `meet-turn.${domain}:443`,
          domain: { name: "turn.example.com", state: "Waiting", message: "DNS has no record for turn.example.com yet", record: { type: "A", name: "turn.example.com", value: "203.0.113.7" } },
        },
        { name: "whip", address: `https://meet-whip.${domain}` },
      ],
      certificate: { secretName: "meet-cert", names: [`meet.${domain}`], ready: true },
      ports: [
        { name: "media", state: "Open", address: "203.0.113.7" },
        { name: "rtc-tcp", state: "Open", address: "203.0.113.7" },
        { name: "turns", state: "Blocked", message: "the cell's machine listens on port 5349/tcp itself: opened, the app would take its traffic; pick another port" },
        { name: "whip", state: "Waiting", message: "waiting for another part of the app" },
      ],
    }),
    // A second copy of its data on another machine (E-244).
    // On the company's own domains (E-330, E-441): its address live, the
    // other names live, waiting for DNS, failing to get a certificate.
    app("nextcloud", "Nextcloud", "33.0.2", nextcloudSource, [], {
      firstSignIn: { way: "password", reset: true, pending: false },
      commandRules: [
        { like: "/var/www/html/occ group:list --output=json", user: "www-data", effect: "read" },
        { like: "/var/www/html/occ group:adduser editors <any>", user: "www-data", effect: "change" },
        // A call an admin let run by itself (E-608).
        { like: "PUT /ocs/v2.php/cloud/users/<any>/enable", effect: "change", call: true },
      ],
      url: "https://files.example.com",
      downloads: nextcloudApps,
      spec: { title: "Nextcloud", version: "33.0.2", source: nextcloudSource, knowledge: { read: true, leaveOut: ["files:data/HR"] }, secondCopy: true, autoUpdate: true, needs: { volumes: [{ name: "data", size: "32Gi", mountPath: "/var/www/html/data" }], database: { engine: "postgres", size: "8Gi" }, bucket: true, mail: true, mailboxes: true, malwareScan: true, outbound: [{ address: "dc1.office.lan", port: 636, purpose: "Office directory" }, { address: "scans.office.lan", port: 445, purpose: "Scan inbox" }] }, access: { subdomain: "nextcloud", auth: { mode: "oidc" }, domain: "files.example.com", aliases: ["cloud.example.com", "random.foo.com", "shop.example.org", "files.example.net"] } },
      // Office devices by name (E-424): one resolves, one did not at the
      // last look and keeps its last address.
      officeNames: [
        { name: "dc1.office.lan", addresses: ["192.168.1.5"] },
        { name: "scans.office.lan", addresses: ["192.168.1.41"], message: "scans.office.lan cannot be found right now. The app keeps using the address it had last." },
      ],
      // Sends mail with a login of its own (E-341).
      mail: { address: "nextcloud@example.com", sends: true },
      // Its mail app opens each person's own mailbox (E-446).
      mailboxes: { host: `mail.${domain}` },
      // The platform reads what is in it (E-920).
      knowledge: {
        connector: true, data: true, off: false, entries: 1893, total: 1893, since: at(6 * DAY), at: at(3 * MIN), leaveOut: ["files:data/HR"],
        places: [
          { name: "files:data", kind: "files", title: "Files", found: 6410, read: 1204 },
          { name: "oc_calendarobjects", kind: "table", title: "Calendar", found: 412, read: 412 },
          { name: "oc_cards", kind: "table", title: "Contacts", found: 138, read: 138 },
          { name: "oc_comments", kind: "table", title: "Comments", found: 86, read: 86 },
          { name: "oc_deck_cards", kind: "table", title: "Deck cards", found: 41, read: 41 },
          { name: "oc_talk_rooms", kind: "table", title: "Talk rooms", found: 12, read: 12 },
          { name: "oc_deck_labels", kind: "table", title: "Deck labels", found: 9, read: 0, skipped: "names" },
          { name: "oc_deck_stacks", kind: "table", title: "Deck stacks", found: 14, read: 0, skipped: "names" },
        ],
      },
      // Its copies in two sites (E-350).
      data: { size: "40Gi", volumes: 3, copied: 3, secondCopy: "On", machines: ["m2", "m3"] },
      domain: { name: "files.example.com", state: "Live", record: { type: "A", name: "files.example.com", value: "203.0.113.7" }, record6: { type: "AAAA", name: "files.example.com", value: "2001:db8:1::17" } },
      aliases: [
        { name: "cloud.example.com", state: "Live", record: { type: "A", name: "cloud.example.com", value: "203.0.113.7" } },
        {
          name: "random.foo.com",
          state: "Waiting",
          message: "random.foo.com points at 198.51.100.23, not at the cell: set its record to 203.0.113.7",
          answers: ["198.51.100.23"],
          record: { type: "A", name: "random.foo.com", value: "203.0.113.7" },
          record6: { type: "AAAA", name: "random.foo.com", value: "2001:db8:1::17" },
        },
        {
          name: "shop.example.org",
          state: "Issuing",
          message: "Let's Encrypt could not reach the cell at shop.example.org on port 80: check that its DNS record points at the cell and that no router or firewall in front of the cell blocks port 80; the cell tries again by itself on " + at(-12 * MIN).slice(0, 16).replace("T", " ") + " UTC",
          detail: 'The certificate request has failed to complete and will be retried: Failed to wait for order resource "nextcloud-d3f1a2b4-tls-1-2207" to become ready: order is in "invalid" state: Error accepting authorization: acme: authorization error for shop.example.org: 400 urn:ietf:params:acme:error:connection: 203.0.113.7: Timeout during connect (likely firewall problem)',
          record: { type: "A", name: "shop.example.org", value: "203.0.113.7" },
        },
        { name: "files.example.net", state: "Waiting", message: "DNS has no record for files.example.net yet", record: { type: "A", name: "files.example.net", value: "203.0.113.7" } },
      ],
      // Its phone and desktop apps sign in with clients of their own (E-331).
      clients: [
        { name: "mobile", clientId: "nextcloud_mobile", issuer: `https://auth.${domain}/realms/cell` },
        { name: "desktop", clientId: "nextcloud_desktop", issuer: `https://auth.${domain}/realms/cell` },
      ],
    }),
    app("memos", "Memos", "0.28.1", { image: { repository: "ghcr.io/usememos/memos" } }, [], {
      firstSignIn: { way: "file", reset: true, pending: false },
      restoreTest: { at: at(26 * HOUR), backup: "memos-nightly-1", passed: false, message: "the data came back, but the app does not start with it Details: app stopped 16 times, last with exit code 1" },
      spec: { title: "Memos", version: "0.28.1", source: { image: { repository: "ghcr.io/usememos/memos" } }, needs: { volumes: [{ name: "data", size: "1Gi", mountPath: "/var/opt/memos" }], database: { engine: "postgres", size: "1Gi" } }, mcp: { path: "/mcp" }, access: { subdomain: "memos", auth: { mode: "oidc" }, domain: "notes.example.com", platformApi: ["listMyApps", "whoami"] } },
      platformApi: [myApps, whoami],
      // Its data stays out of Knowledge until an admin brings it in (E-920).
      knowledge: { connector: true, data: true, off: true, entries: 0 },
      // Paperless reads notes as the person, for finance (E-529).
      usedBy: [{ app: "paperless", title: "Paperless-ngx", groups: ["finance"], here: true, tools: true }],
      domain: { name: "notes.example.com", state: "Issuing", record: { type: "A", name: "notes.example.com", value: "203.0.113.7" } },
    }),
    app("paperless", "Paperless-ngx", "2.21.0", { image: { repository: "ghcr.io/paperless-ngx/paperless-ngx" } }, ["finance", "paperless-users"], {
      restoreTest: tried,
      // The platform made its admin with Django's createsuperuser (E-420).
      firstSignIn: { way: "command", reset: false, pending: false },
      spec: { title: "Paperless-ngx", version: "2.21.0", source: { image: { repository: "ghcr.io/paperless-ngx/paperless-ngx" } }, needs: { volumes: [{ name: "media", size: "15Gi", mountPath: "/usr/src/paperless/media" }], database: { engine: "postgres" }, models: [{ name: "default" }, { name: "fast", model: "anthropic/claude-haiku-4-5" }], speech: true }, placement: { site: "helsinki", sensitive: true }, access: { subdomain: "paperless", auth: { mode: "oidc" }, domain: "docs.example.com", appTools: [{ app: "memos", groups: ["finance"] }] } },
      knowledge: { connector: true, data: true, off: true, entries: 0, shared: true },
      appTools: [{ app: "memos", title: "Memos", groups: ["finance"], here: true, tools: true }, { app: "crm", title: "Eigen CRM", groups: [], here: false, tools: false }],
      domain: {
        name: "docs.example.com",
        state: "Waiting",
        message: "DNS has no record for docs.example.com yet",
        record: { type: "A", name: "docs.example.com", value: "203.0.113.7" },
        record6: { type: "AAAA", name: "docs.example.com", value: "2001:db8:1::17" },
      },
      // Stays in Helsinki, on trusted machines (E-350).
      data: { size: "8Gi", volumes: 2, copied: 0, secondCopy: "Off", machines: ["m3"] },
    }),
    // The same app a second time, under the same title and tried out on the
    // same day: a list that tells two apps apart by their title breaks (E-1246).
    app("paperless-hr", "Paperless-ngx", "2.21.0", { image: { repository: "ghcr.io/paperless-ngx/paperless-ngx" } }, ["finance"], {
      restoreTest: tried,
      spec: { title: "Paperless-ngx", version: "2.21.0", source: { image: { repository: "ghcr.io/paperless-ngx/paperless-ngx" } }, needs: { volumes: [{ name: "media", size: "5Gi", mountPath: "/usr/src/paperless/media" }], database: { engine: "postgres" } }, access: { subdomain: "paperless-hr", auth: { mode: "oidc" } } },
    }),
    // An app with a MariaDB of its own (E-301), opened to a laptop (E-418).
    // Its pages arrive in Knowledge (E-479); MOCK_KNOWLEDGE shows another
    // state of it (knowledgeStates).
    app("bookstack", "BookStack", "26.09.3", { image: { repository: "lscr.io/linuxserver/bookstack" } }, ["engineering"], {
      url: `https://wiki.${domain}`,
      firstSignIn: { way: "cell", reset: false, pending: false },
      restoreTest: { at: at(8 * DAY), backup: "bookstack-nightly-8", passed: true, message: "the copy came up healthy" },
      restoreTestHeld: { at: at(3 * HOUR), message: "a copy of it needs 14 GB of disk on one machine, and the most any has free for it is 9.2 GB." },
      spec: { title: "BookStack", version: "26.09.3", source: { image: { repository: "lscr.io/linuxserver/bookstack" } }, needs: { database: { engine: "mariadb", size: "2Gi" }, volumes: [{ name: "config", size: "2Gi", mountPath: "/config" }], context: true }, connector: { name: "bookstack", secret: "connector" }, mcp: { path: "/mcp" }, access: { subdomain: "wiki", auth: { mode: "oidc" } } },
      knowledge: { connector: true, off: false, entries: 12, total: 12, since: at(40 * DAY), at: at(2 * MIN) },
    }),
    // Installed while Let's Encrypt's limit is used up (E-477).
    app("hedgedoc", "HedgeDoc", "1.11.0", { image: { repository: "quay.io/hedgedoc/hedgedoc" } }, [], {
      phase: "NeedsAttention",
      lastBackup: null,
      restoreTest: undefined,
      conditions: [
        { type: "Ready", status: "False", reason: "CertificateWaits", message: `certificate: Let's Encrypt's limit of new certificates for this domain is used up for now. Nothing is wrong with the app or the cell, which asks again by itself on ${at(-3 * HOUR).slice(0, 16).replace("T", " ")} UTC` },
        { type: "ChangeSucceeded", status: "False", reason: "ChangeFailed", message: "change hedgedoc-install-4kq2p: Failed (unhealthy after 5m0s)" },
      ],
    }),
    // A MySQL of the cell on its own that no app uses yet (E-418).
    app("orders", "orders", "mysql", {}, [], {
      url: undefined,
      spec: { title: "orders", version: "mysql", source: {}, needs: { database: { engine: "mysql", size: "20Gi" } }, access: { subdomain: "db-orders", auth: { mode: "none" } } },
      data: { size: "20Gi", volumes: 1, copied: 0, secondCopy: "Off", machines: ["m2"] },
    }),
    // A database of the cell on its own, shared by Outline (E-372).
    app("reports", "reports", "postgres", {}, [], {
      url: undefined,
      spec: { title: "reports", version: "postgres", source: {}, needs: { database: { engine: "postgres", size: "5Gi" } }, access: { subdomain: "db-reports", auth: { mode: "none" } } },
      data: { size: "5Gi", volumes: 1, copied: 0, secondCopy: "Off", machines: ["m2"] },
    }),
    app("vaultwarden", "Vaultwarden", "1.36.0", { image: { repository: "ghcr.io/dani-garcia/vaultwarden" } }, [], {
      // Its first admin claims it at the web setup: admins only until done (E-420).
      firstSignIn: { way: "wizard", reset: false, pending: true },
      phase: "NeedsAttention",
      // Waits for its mail login (E-341).
      spec: { title: "Vaultwarden", version: "1.36.0", source: { image: { repository: "ghcr.io/dani-garcia/vaultwarden" } }, needs: { mail: true }, access: { subdomain: "vaultwarden", auth: { mode: "oidc" } } },
      conditions: [{ type: "Ready", status: "False", reason: "Unhealthy", message: "health check: HTTP 500 at /alive" }],
      trouble: { error: "Vaultwarden is down", detail: "Its program runs, but answers with an error. Its data stays where it is, and the cell keeps trying by itself.", raw: "HTTP 500 at /alive", since: at(2 * HOUR) },
    }),
    app("outline", "Outline", "1.4.0", { image: { repository: "docker.io/outlinewiki/outline" } }, [], {
      phase: "Updating",
      spec: { title: "Outline", version: "1.4.0", source: { image: { repository: "docker.io/outlinewiki/outline" } }, needs: { sharedDatabase: "reports" }, access: { subdomain: "outline", auth: { mode: "oidc" } } },
      runningVersion: "1.3.2",
      conditions: [{ type: "Ready", status: "True", reason: "Healthy" }, { type: "Progressing", status: "True", reason: "Updating" }],
    }),
    // A personal app: its owner's alone, removed when nobody opens it (E-189, E-192).
    app("standup", "standup", "a41f9c2", { image: { repository: `registry.cell-system/apps/standup` } }, [], { owner: "lea", expiresAt: at(-12 * DAY), lastBackup: null }),
    // The admin's own app with a database, which she opens to her laptop (E-431).
    // The sensor cut it off: it handed a command line to a connection (E-516).
    app("habits", "Habits", "9e2c41b", { image: { repository: `registry.cell-system/apps/habits` } }, [], {
      cutOff: true,
      owner: "anna",
      expiresAt: at(-3 * DAY),
      lastBackup: null,
      spec: { title: "Habits", version: "9e2c41b", owner: "anna", source: { image: { repository: `registry.cell-system/apps/habits` } }, needs: { database: { engine: "postgres" } }, access: { subdomain: "habits", auth: { mode: "proxy" } } },
    }),
    // An own build that prints a setup token, as eigen Office does (E-413),
    // and waits for its setup, as its manifest names no way (E-420).
    // An own build with calls of many people: a call server of its own
    // (needs.sfu, E-448), behind a router that has to forward its ports.
    app("huddle", "Huddle", "2.4.0", { image: { repository: `registry.cell-system/apps/huddle` } }, [], {
      spec: {
        title: "Huddle",
        version: "2.4.0",
        source: { image: { repository: `registry.cell-system/apps/huddle` } },
        needs: { turn: true, sfu: { webhookPath: "/api/calls/livekit" } },
        access: { subdomain: "huddle", auth: { mode: "oidc" } },
      },
      ports: [
        { name: "sfu-tcp", state: "Open", address: "203.0.113.7" },
        { name: "sfu-udp", state: "Open", address: "203.0.113.7" },
      ],
      sfu: {
        url: `wss://sfu-huddle.${domain}`,
        ready: true,
        image: "livekit/livekit-server:v1.14.0@sha256:b0d5e14b41154c43a4b0128f58f82be2aa2ed1eaddbc4bb9aec2913b4fc23df2",
        tcpPort: 7881,
        udpPort: 7881,
        address: "203.0.113.7",
        reach: "Router",
        message: "A router forwards 203.0.113.7 to the cell at 10.0.0.11. Forward TCP 7881 and UDP 7881 to 10.0.0.11 too, or callers from the internet do not get through.",
        webhook: "http://huddle.app-huddle.svc.cluster.local:8080/api/calls/livekit",
      },
    }),
    // Its mail, calls and stock photo keys are optional (E-444): on this
    // cell without its own mail server or address it runs without them.
    // Cut off last night for a malicious package (E-463); the name is made up.
    app("polls", "Polls", "c71d0e4", { image: { repository: `registry.cell-system/apps/polls` } }, [], {
      cutOff: true,
      credentials: [{ name: "CALENDAR_TOKEN", description: "API token of the company calendar.", set: true }],
      spec: { title: "Polls", version: "c71d0e4", source: { image: { repository: "registry.cell-system/apps/polls" } }, needs: { database: { engine: "postgres" }, credentials: [{ name: "CALENDAR_TOKEN", description: "API token of the company calendar." }] }, access: { subdomain: "polls", auth: { mode: "proxy" } } },
    }),
    // Paused between two surveys, so it takes no memory (E-569).
    app("survey", "LimeSurvey", "6.8.2", { image: { repository: "docker.io/martialblog/limesurvey" } }, [], {
      usedFor: "Surveys",
      phase: "Paused",
      conditions: [{ type: "Ready", status: "True", reason: "Paused", message: "paused: nothing of it runs, its data stays" }],
      paused: { since: at(3 * DAY + 2 * HOUR), by: "jonas", reason: "No survey runs until spring." },
      lastBackup: { name: "survey-update-p4u5-pre", at: at(3 * DAY + 2 * HOUR) },
      spec: { title: "LimeSurvey", usedFor: "Surveys", version: "6.8.2", paused: true, source: { image: { repository: "docker.io/martialblog/limesurvey" } }, needs: { database: { engine: "postgres", size: "2Gi" } }, access: { subdomain: "survey", auth: { mode: "oidc" } } },
    }),
    // From elsewhere, open to anyone with a login of its own that printed
    // its admin's password as it started (E-420): the page shows it under
    // Sign-in (E-610).
    app("roster", "Roster", "b81c3d2", { image: { repository: `registry.cell-system/apps/roster` } }, [], {
      usedFor: "Shifts",
      firstSignIn: { way: "log", reset: false, pending: false },
      spec: { title: "Roster", usedFor: "Shifts", version: "b81c3d2", source: { image: { repository: `registry.cell-system/apps/roster` } }, access: { subdomain: "roster", auth: { mode: "none" } } },
    }),
    app("handbook", "Handbook", "3f7d2e1", { image: { repository: `registry.cell-system/apps/handbook` } }, ["people"], {
      firstSignIn: { way: "", reset: false, pending: true },
      // Until its setup is done, only admins would find what is in it (E-971).
      knowledge: { connector: true, data: true, off: true, entries: 0 },
      spec: {
        title: "Handbook",
        version: "3f7d2e1",
        source: { image: { repository: `registry.cell-system/apps/handbook` } },
        needs: {
          volumes: [{ name: "data", size: "1Gi", mountPath: "/data" }],
          mail: true,
          turn: true,
          optional: ["mail", "turn"],
          credentials: [
            { name: "UNSPLASH_ACCESS_KEY", description: "Access key of an Unsplash app, for stock photos in slides", optional: true, without: "No stock photos from Unsplash" },
            { name: "PEXELS_API_KEY", description: "API key from pexels.com/api, for stock photos in slides", optional: true, without: "No stock photos from Pexels" },
            { name: "BFL_API_KEY", description: "Black Forest Labs API key, for generated pictures", optional: true, without: "No generated pictures" },
          ],
        },
        access: { subdomain: "handbook", auth: { mode: "oidc" } },
      },
      without: [
        { need: "mail", message: "Sends no mail: this cell has no mail server of its own" },
        { need: "turn", message: "Calls may not connect for people outside the office. This cell has no address of its own on the internet, which a relay for calls needs." },
        { need: "credential", name: "UNSPLASH_ACCESS_KEY", message: "No stock photos from Unsplash: UNSPLASH_ACCESS_KEY is not set" },
        { need: "credential", name: "BFL_API_KEY", message: "No generated pictures: BFL_API_KEY is not set" },
      ],
      credentials: [
        { name: "UNSPLASH_ACCESS_KEY", description: "Access key of an Unsplash app, for stock photos in slides", optional: true, without: "No stock photos from Unsplash", set: false },
        { name: "PEXELS_API_KEY", description: "API key from pexels.com/api, for stock photos in slides", optional: true, without: "No stock photos from Pexels", set: true },
        { name: "BFL_API_KEY", description: "Black Forest Labs API key, for generated pictures", optional: true, without: "No generated pictures", set: false },
      ],
    }),
  ];

  // From where each opens (E-528), as the API derives it from the spec;
  // the password manager is open only in the company's network.
  for (const a of apps) {
    const spec = a.spec as { owner?: string; source: { image?: unknown; helm?: unknown }; access: { subdomain?: string; reach?: string; auth: { mode: string } } };
    if (a.name === "vaultwarden") spec.access.reach = "network";
    const mode = spec.access.auth.mode;
    const web = !!spec.access.subdomain && !!(spec.source.image || spec.source.helm);
    a.reach = (web ? (spec.access.reach ?? (mode === "proxy" ? "signedIn" : "anyone")) : "") as S["App"]["reach"];
    a.open = mode !== "oidc" && a.reach !== "signedIn" && !(a.reach === "network" && mode === "proxy");
  }

  // Image apps run as the digest their version was fixed to (E-417);
  // Vaultwarden was installed before and runs by its tag.
  for (const a of apps) {
    const spec = a.spec as { version: string; source: { image?: { repository: string } }; digests?: Record<string, string> };
    if (!spec.source.image || a.name === "vaultwarden") continue;
    spec.digests = { [spec.version]: mockDigest(`${spec.source.image.repository}:${spec.version}`) };
    a.digest = spec.digests[spec.version];
  }

  const entry = (name: string, title: string, category: string, description: string, version: string, subdomain: string, more: Partial<S["CatalogEntry"]> = {}): S["CatalogEntry"] => ({
    name, title, category, description, version, subdomain, source: "image", auth: "oidc", database: "postgres", downloads: [], capabilities: [], ...more,
  });
  const catalog: S["CatalogEntry"][] = [
    entry("crm", "Eigen CRM", "Customers", "Reads your mail with customers, keeps companies, deals and promises by itself, and lays the next step ready for your yes.", "0.7.4", "crm", { database: undefined, storage: "5Gi" }),
    entry("documenso", "Documenso", "Files and documents", "Send contracts and offers to sign, and get them back signed the same day. People sign in the browser, without an account, and you see who still has to.", "2.23.1", "sign", { storage: "1Gi" }),
    entry("erp", "Eigen ERP", "Finance", "Writes your quotes and invoices, reads your bills, matches the bank account and hands each month to the tax advisor. You look it over and say yes.", "0.13.5", "erp", { database: undefined, storage: "5Gi" }),
    entry("erpnext", "ERPNext", "Finance", "Run the whole business in one place, from the offer and the stock to the invoice, the payment and the books. For companies that buy, store or make things.", "16.63.0", "erpnext", { database: "mariadb", storage: "10Gi" }),
    entry("forgejo", "Forgejo", "Development", "Keep code in Git repositories, review changes together and run automated builds.", "15.0.12", "git", { source: "helm", bucket: true }),
    entry("hermes", "Hermes Agent", "AI assistant", "Your own AI assistant. It writes you by mail, remembers, learns your recurring work and does it in your apps, with your rights.", "1.0.2", "assistant", { auth: "proxy", database: undefined, storage: "2Gi", perPerson: true }),
    entry("hr", "Eigen HR", "People", "Staff files, leave, sick notes, working time and shift plans, contracts and applicants. It does the paperwork and asks only where a person has to decide.", "0.8.3", "hr", { database: undefined, storage: "5Gi" }),
    entry("kaneo", "Kaneo", "Teamwork", "Plan projects on boards, in lists and on a timeline, and see at a glance who does what and what is late. Your AI can work in it too.", "2.53.0", "projects", { bucket: true }),
    entry("langfuse", "Langfuse", "Development", "See what an AI did for each answer, step by step, score the answers and compare a new version with the old. The cell's own agents are in it from the start.", "4.103.0", "langfuse", { storage: "10Gi", bucket: true }),
    entry("listmonk", "listmonk", "Marketing", "Write newsletters, send them to your lists and see who opened them. People sign up and leave by themselves, and the addresses stay with you.", "6.2.0", "newsletter", { storage: "2Gi" }),
    entry("nextcloud", "Nextcloud", "Files and documents", "Store and share files, calendars and contacts, and reach them from every computer and phone.", "34.0.6", "cloud", { storage: "10Gi", downloads: nextcloudApps }),
    entry("paperless", "Paperless-ngx", "Files and documents", "Scan or drop in letters, invoices and contracts, and find any of them again by a word in it. It reads them, sorts them and answers questions about them.", "3.6.3", "archive", { storage: "12Gi" }),
    entry("penpot", "Penpot", "Marketing", "Design screens, flyers and logos together in the browser, click through them as if they were real, and hand them to whoever builds them. Your AI can read and draw along.", "2.20.0", "design", { storage: "10Gi" }),
    entry("service", "Eigen Service", "Customers", "Answers your customers' mail and questions by itself, shows where each fact in an answer comes from, and asks you when it is unsure.", "0.12.12", "service", { database: undefined, storage: "5Gi" }),
    entry("umami", "Umami", "Websites and IT", "See who visits your website or uses your product, where they come from and what they do, without cookies and without sending data to anyone.", "3.5.1", "insights", { auth: "none", storage: "256Mi" }),
    entry("uptime-kuma", "Uptime Kuma", "Websites and IT", "Watch your websites and services around the clock and see the moment one goes down.", "2.5.13", "status", { auth: "proxy", database: "mariadb", storage: "1Gi" }),
    entry("vaultwarden", "Vaultwarden", "Security", "Keep the company's passwords in one safe place and share them with the right people. Works with the Bitwarden apps for browsers, phones and computers.", "1.37.5", "passwords", { storage: "2Gi" }),
  ];

  // What the cell found at the registries of the images it runs (E-640).
  const follows: Record<string, S["CatalogEntry"]["follows"]> = {
    nextcloud: { rule: "patch", afterDays: 3, image: "docker.io/library/nextcloud", version: "34.0.6", newest: "35.0.4", lookedAt: at(20 * MIN) },
    paperless: { rule: "minor", afterDays: 3, image: "ghcr.io/paperless-ngx/paperless-ngx", version: "3.6.3", newest: "3.6.3", lookedAt: at(3 * HOUR), unread: "ghcr.io: too many requests, it answers again later (429)" },
    vaultwarden: { rule: "minor", afterDays: 3, image: "docker.io/vaultwarden/server", version: "1.37.5", waiting: "1.38.0", from: at(-2 * DAY), newest: "1.38.0", lookedAt: at(20 * MIN) },
    umami: { rule: "minor", afterDays: 3, image: "docker.io/umamisoftware/umami", version: "3.5.1" },
  };
  for (const e of catalog) if (follows[e.name]) e.follows = follows[e.name];
  // What the setup recommends for Knowledge (E-1672).
  for (const e of catalog) if (["forgejo", "kaneo", "nextcloud", "penpot"].includes(e.name)) e.readable = true;

  // The short word for what each app is for (E-562).
  const usedFor: Record<string, string> = { crm: "Customers and sales", hr: "People and hours", nextcloud: "Files", vaultwarden: "Passwords", bookstack: "Wiki", etherpad: "Shared text", forgejo: "Code", hedgedoc: "Shared notes", memos: "Notes", vikunja: "Tasks", "uptime-kuma": "Status checks", umami: "Visitor analytics", langfuse: "AI quality", paperless: "Letters and receipts", documenso: "Signatures", kaneo: "Projects", erp: "Invoices and expenses", listmonk: "Newsletters", penpot: "Design", erpnext: "Stock and books", service: "Customer service" };
  for (const x of [...apps, ...catalog]) if (usedFor[x.name]) x.usedFor = usedFor[x.name];
  // What an app says of people from outside (E-1163); the others say nothing.
  for (const x of apps) if (x.name === "paperless") x.guests = "Sees every document of the company and can change it, except those with the tag Private.";
  // A vault opens with the password of its person alone (E-627).
  for (const x of apps) if (x.name === "vaultwarden") x.sealed = true;

  const change = (name: string, a: string, action: S["ChangeRequest"]["action"], phase: S["ChangeRequest"]["phase"], ago: number, more: Partial<S["ChangeRequest"]> = {}): S["ChangeRequest"] => {
    const open = phase === "WaitingForApproval" || phase === "Running" || phase === "Pending";
    return {
      name,
      app: a,
      action,
      requester: { kind: "Human", name: "anna" },
      reason: "",
      risk: "low",
      patch: null,
      approval: { required: false, at: null },
      phase,
      createdAt: at(ago),
      startedAt: phase === "WaitingForApproval" ? null : at(ago - MIN),
      finishedAt: open ? null : at(ago - 4 * MIN),
      checks: [],
      mayDecide: phase === "WaitingForApproval",
      ...(phase === "WaitingForApproval" && action !== "install" ? { revision: `${a}-uid/1` } : {}),
      checkedFrom: null,
      rollback: action === "update" ? { kind: "restore", loses: ["database", "volume:data"] } : { kind: "none" },
      platformApi: [],
      editable: phase === "WaitingForApproval" && action === "update" && !more.replace && !!more.patch,
      ...more,
    };
  };

  // What a made-up malicious package looks like to a person (E-463).
  const badLogger = (files: string[], more: Partial<S["MalwareFind"]> = {}): S["MalwareFind"] => ({
    key: "npm/colour-logger-demo@2.1.4 MAL-0000-0001", id: "MAL-0000-0001", ecosystem: "npm", name: "colour-logger-demo", version: "2.1.4",
    does: "It steals passwords, keys or other secrets from the place it runs in.", files, accepted: false, ...more,
  });
  const checked = (packages: number, more: Partial<S["MalwareCheck"]> = {}): S["MalwareCheck"] => ({ at: at(6 * HOUR), index: at(7 * HOUR), packages, unread: [], found: [], open: 0, ...more });

  const changes = [
    // Its new version works with Nextcloud too: that waits for a yes, and
    // Paperless-ngx runs on without it meanwhile (E-1170).
    change("rights-paperless-4f1c2a9b7d", "paperless", "update", "WaitingForApproval", 7 * HOUR, {
      requester: { kind: "Operator", name: "cell-operator" },
      catalog: "rights",
      reason: "The version of Paperless-ngx that runs now could do more if you allow it: it uses Nextcloud in the name of the person who works with it.",
      whyYou: "only a person lets an app do more than before. Until you approve it, Paperless-ngx works on without it",
      approval: { required: true, at: null },
      risk: "medium",
      patch: { access: { appTools: [{ app: "memos", groups: ["finance"] }, { app: "crm" }, { app: "nextcloud" }] } },
    }),
    // People's own assistants are no apps of the list: the change says whose they are.
    change("assistant-jonas-quiet-3k1", "assistant-jonas", "update", "Succeeded", 90 * MIN, {
      requester: { kind: "Human", name: "jonas" },
      reason: "Quiet from 19:00.",
      assistantOf: "jonas",
      called: "Mika",
      patch: { assistant: { quietFrom: "19:00" } },
      approval: { required: true, decision: "Approved", by: "jonas", at: at(90 * MIN) },
      rollback: { kind: "none" },
    }),
    change("assistant-tilda-remove-8p2", "assistant-tilda", "remove", "Succeeded", 2 * HOUR, {
      requester: { kind: "Human", name: "anna" },
      reason: "Tilda left.",
      assistantOf: "tilda",
      deleteData: true,
      approval: { required: true, decision: "Approved", by: "anna", at: at(2 * HOUR) },
      rollback: { kind: "none" },
    }),
    // Jonas paused the survey app between two surveys (E-569).
    change("survey-update-p4u5", "survey", "update", "Succeeded", 3 * DAY + 2 * HOUR + 5 * MIN, {
      requester: { kind: "Human", name: "jonas" },
      reason: "No survey runs until spring.",
      patch: { paused: true },
      approval: { required: true, decision: "Approved", by: "jonas", at: at(3 * DAY + 2 * HOUR + 5 * MIN) },
      backup: "survey-update-p4u5-pre",
      rollback: { kind: "none" },
    }),
    change("habits-sensor-1797041520", "habits", "isolate", "Succeeded", 47 * MIN, {
      requester: { kind: "Operator", name: "sensor" },
      reason: "The app handed a command line to a connection: a command line reached from outside lets someone run anything in the app",
      approval: { required: true, decision: "Approved", by: "policy:sensor", at: at(47 * MIN) },
      risk: "high",
      backup: "none",
    }),
    change("polls-cut-off-1", "polls", "isolate", "Succeeded", 6 * HOUR, {
      requester: { kind: "Operator", name: "malware-check" },
      reason: "It brings the known malicious package colour-logger-demo 2.1.4 (npm).",
      approval: { required: true, decision: "Approved", by: "policy:malware", at: at(6 * HOUR) },
      backup: "polls-cut-off-1-pre",
    }),
    // eigen Office: one install waits for its look, one rolled back (its deploy failed).
    change("office-r5t8-r0", "office", "install", "WaitingForApproval", 19 * MIN, {
      reason: "Deploy office-r5t8",
      approval: { required: true, at: null },
      mayDecide: true,
      risk: "medium",
      // What the packer's manifest gives it, as the deploy page lists it.
      platformApi: [myApps],
      patch: {
        version: "0.9.2",
        access: { subdomain: "office", port: 8080, auth: { mode: "oidc" }, platformApi: ["listMyApps"] },
        needs: {
          // Its mail app opens each person's own mailbox (E-446).
          mailboxes: true,
          database: { engine: "postgres", size: "10Gi" },
          volumes: [{ name: "documents", size: "20Gi", mountPath: "/data" }],
          secrets: ["jwt"],
          cache: { memory: "256Mi" },
          outbound: [
            { port: 993, purpose: "IMAP of the company's mail provider" },
            { port: 587, purpose: "Mail delivery" },
            { address: "nas.office.lan", port: 445, purpose: "Office file server" },
          ],
        },
        mcp: { path: "/mcp" },
      },
    }),
    change("office-f4k2-r0", "office", "install", "RolledBack", 41 * MIN, {
      reason: "Deploy office-f4k2",
      approval: { required: true, decision: "Approved", by: "anna", at: at(39 * MIN) },
      message:
        "The install of office stopped after 10 minutes: the cell's mail server refused the app's mail login, so the app could not start. The app is removed again; nothing else changed. The packer works on a new manifest. Details: mail server: Account: invalidPatch: Invalid key for object ().",
    }),
    // Ops repaired BookStack's MariaDB directly, the last resort (E-536,
    // E-603): a step of its update made a table and stopped before it noted
    // that, so every start failed on it. The read first, then the repair.
    change("bookstack-direct-read-5f2a", "bookstack", "direct", "Succeeded", 3 * HOUR + 20 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      task: "diagnose-bookstack-k3v9",
      reason: "BookStack does not start: each start stops on the table sort_rules, which already exists. Its command line runs only in its container, which ends before it, so only its database shows what the update left.",
      approval: { required: true, decision: "Approved", by: "anna", at: at(3 * HOUR + 19 * MIN) },
      backup: "none",
      direct: { kind: "query", sql: "SELECT (SELECT COUNT(*) FROM sort_rules) AS rules, (SELECT COUNT(*) FROM migrations WHERE migration LIKE '%create_sort_rules_table') AS noted" },
      output: " rules | noted\n-------+-------\n 0     | 0\n(1 row)\n",
    }),
    change("bookstack-direct-fix-8c1d", "bookstack", "direct", "Succeeded", 3 * HOUR + 5 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      task: "diagnose-bookstack-k3v9",
      reason: "The update made the table sort_rules, empty, and stopped before it noted that. Once the table is gone, BookStack's next start makes it again and notes it.",
      risk: "high",
      approval: { required: true, decision: "Approved", by: "anna", at: at(3 * HOUR + 4 * MIN) },
      backup: "bookstack-direct-fix-8c1d-pre",
      direct: { kind: "sql", sql: "DROP TABLE sort_rules" },
      output: "ran: 0 rows changed\n",
    }),
    // A call a rule let run by itself (E-608), backed up first (E-618): the platform sent it as the task's person.
    change("nextcloud-call-p3v7", "nextcloud", "call", "Succeeded", 26 * HOUR, {
      requester: { kind: "Agent", name: "ops" },
      task: "ask-nextcloud-enable-w2rk",
      reason: "In Nextcloud, call PUT /ocs/v2.php/cloud/users/mia/enable (an admin let calls like `PUT /ocs/v2.php/cloud/users/<any>/enable` run by themselves)",
      risk: "low",
      approval: { required: true, decision: "Approved", by: "policy:autonomy", at: at(26 * HOUR) },
      call: { method: "PUT", path: "/ocs/v2.php/cloud/users/mia/enable", headers: { "OCS-APIRequest": "true" } },
      backup: "nextcloud-call-p3v7-pre",
      message: "nextcloud answered 200 and stayed healthy; backup nextcloud-call-p3v7-pre holds it from right before the call",
    }),
    change("nextcloud-command-q8w2", "nextcloud", "command", "WaitingForApproval", 9 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "it runs a command in the app that nobody asked for",
      task: "ask-departments-q4ms",
      reason: "Anna is to edit the shared documents, so she joins the group that may",
      risk: "high",
      approval: { required: true, at: null },
      command: { argv: ["/var/www/html/occ", "group:adduser", "editors", "anna"], user: "www-data", effect: "change", says: "Let Anna edit the shared documents" },
      ruleOffer: { openable: [1, 2, 3] },
    }),
    change("memos-remove-h4dc", "memos", "remove", "WaitingForApproval", 12 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "it deletes the app's data for good",
      askedFor: "Delete Memos with all its data, we don't use it any more.",
      reason: "Nobody has opened Memos for two months, and you asked to delete it with its data.",
      risk: "high",
      deleteData: true,
      removal: { says: "Memos and its files are deleted from the cell for good. Right before, the platform makes one more backup, and removes nothing if that fails. The backups stay.", lastBackup: at(9 * HOUR) },
      approval: { required: true, at: null },
    }),
    change("nextcloud-memory-7k2p", "nextcloud", "update", "WaitingForApproval", 18 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "a person set how much memory and processor it gets",
      reason: "It ran out of memory four times since yesterday, each time while making previews. Without more it keeps stopping while people work. m2 has 9 GB free.",
      patch: { source: { helm: { values: { resources: { limits: { memory: "1Gi" }, requests: { memory: "640Mi" } } } } } },
      memory: { before: "512 MB", after: "1 GB" },
      approval: { required: true, at: null },
      task: "diagnose-nextcloud-x4mq",
      rollback: { kind: "restore", loses: ["database", "chart"] },
      tried: {
        change: "nextcloud-copy-update-r2d4",
        phase: "Succeeded",
        checks: [
          { kind: "noRestarts", for: 3600, state: "Passed", observed: 0, before: 4, at: at(25 * MIN) },
          { kind: "memoryBelow", max: 900 * 1024 * 1024, for: 3600, state: "Passed", observed: 702 * 1024 * 1024, before: 512 * 1024 * 1024, at: at(25 * MIN) },
        ],
      },
    }),
    // The cell stopped Forgejo's runner when m1 ran short (E-601).
    change("forgejo-room-5w3k", "forgejo", "update", "WaitingForApproval", 7 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "a person set how much memory and processor it gets",
      risk: "low",
      reason: "Its build runner used 1.8 GB while it asked for 256 MB, so the cell stopped it first when m1 ran short. Asking for what it uses keeps it on a machine with room; without it, the next build stops again.",
      patch: { source: { helm: { values: { runner: { resources: { requests: { memory: "2Gi" }, limits: { memory: "3Gi" } } } } } } },
      approval: { required: true, at: null },
      task: "diagnose-forgejo-evicted-2c7d",
      rollback: { kind: "spec" },
    }),
    // The scan found serious holes with a fix, and Vaultwarden holds its
    // version: the agent recommends the update (E-606).
    change("vaultwarden-update-3h9p", "vaultwarden", "update", "WaitingForApproval", 4 * HOUR, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "a person set the version it stays at",
      risk: "low",
      reason: "Vaultwarden 1.36.0 runs OpenSSL 3.5.1, in which a crafted certificate lets an attacker run code during the handshake (CVE-2026-44120, critical), and three serious holes more that newer packages fix. Version 1.36.1 is built on newer packages. The update backs up first and goes back by itself if it fails; tonight's scan shows whether the holes are gone.",
      patch: { version: "1.36.1" },
      approval: { required: true, at: null },
      task: "diagnose-vaultwarden-vulns-3h9p",
      rollback: { kind: "spec" },
    }),
    // An agent's fix that applied itself overnight (E-460).
    change("bookstack-memory-2m8x", "bookstack", "update", "Succeeded", 6 * HOUR - 2 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      risk: "low",
      reason: "BookStack was ended 31 times at its start for using more than 256 MB (OOMKilled, step 2). This raises the limit to 512 MB; m1 has 10 GB free.",
      patch: { source: { image: { resources: { limits: { memory: "512Mi" } } } } },
      memory: { before: "256 MB", after: "512 MB" },
      approval: { required: true, decision: "Approved", by: "policy:autonomy", at: at(6 * HOUR - 2 * MIN) },
      task: "bookstack-diagnose-9b33d1e0",
      rollback: { kind: "spec" },
    }),
    // It ran out of room at night and got more before it stopped (E-942).
    change("room-paperless-20261213-0210", "paperless", "update", "Succeeded", 9 * HOUR, {
      requester: { kind: "Operator", name: "cell-operator" },
      reason: "Paperless-ngx was running out of room, so it got more before it stopped: its files (media) filled 86 % of 10 GB and have 15 GB now.",
      risk: "low",
      patch: { needs: { volumes: [{ name: "media", size: "15Gi", mountPath: "/usr/src/paperless/media" }] } },
      approval: { required: true, decision: "Approved", by: "policy:room", at: at(9 * HOUR) },
      rollback: { kind: "stays", keeps: ["volume media from 10Gi to 15Gi"] },
    }),
    // Ops found the NAS the scanner app cannot reach (E-419).
    change("paperless-nas-7h3c", "paperless", "update", "WaitingForApproval", 3 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "nobody asked to change what the app reaches outside",
      reason: "It reads your scans from there, and no app reaches a device in your network until you agree. Without it, new scans keep waiting on the file server. It reaches only this address, on port 445.",
      patch: { needs: { outbound: [{ address: "192.168.1.20", port: 445, purpose: "Office file server" }] } },
      approval: { required: true, at: null },
      task: "ask-scans-nas-7h3c",
      rollback: { kind: "spec" },
    }),
    // A version fixed to its image when it was asked for (E-417).
    change("paperless-update-8b3e", "paperless", "update", "WaitingForApproval", 10 * MIN, {
      requester: { kind: "Human", name: "jonas" },
      risk: "medium",
      reason: "version 2.21.1 from the console",
      patch: { version: "2.21.1", digests: { "2.21.1": mockDigest("ghcr.io/paperless-ngx/paperless-ngx:2.21.1") } },
      approval: { required: true, at: null },
    }),
    change("meet-ports-4hd2", "meet", "update", "WaitingForApproval", 9 * MIN, {
      reason: "Opens UDP 5060 (sip), from the console",
      rollback: { kind: "spec" },
      patch: { access: { ports: [...meetPorts, { name: "sip", description: "Phone calls through a SIP trunk", port: 5060, protocol: "UDP" }] } },
      approval: { required: true, at: null },
    }),
    change("n8n-install-2k8w", "n8n", "install", "WaitingForApproval", 4 * MIN, {
      reason: "Finance asked for invoice workflows; n8n from the catalog, open to finance only.",
      patch: {
        title: "n8n", version: "1.82.1", source: { image: { repository: "n8nio/n8n" } },
        access: { subdomain: "n8n", port: 5678, auth: { mode: "proxy" }, groups: ["finance"] },
        needs: { database: { engine: "postgres", size: "2Gi" }, volumes: [{ name: "data", size: "5Gi" }], credentials: [{ name: "SMTP_PASSWORD" }], models: [{ name: "default" }] },
      },
      approval: { required: true, at: null },
    }),
    // An own manifest an agent installs straight through the API, placed
    // by its images: they run on amd64 only (E-417).
    change("timesheet-install-3k9d", "timesheet", "install", "WaitingForApproval", 3 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      risk: "high",
      reason: "install timesheet, which is not in the catalog",
      patch: {
        title: "Timesheet", version: "4.1.0", digests: { "4.1.0": mockDigest("ghcr.io/acme/timesheet:4.1.0") }, architectures: ["amd64"],
        source: { image: { repository: "ghcr.io/acme/timesheet" } },
        access: { subdomain: "timesheet", port: 8080, auth: { mode: "proxy" } },
        needs: { database: { engine: "postgres", size: "1Gi" } },
      },
      approval: { required: true, at: null },
    }),
    change("outline-update-9c1d", "outline", "update", "Running", 6 * MIN, {
      reason: "New release with the fix for shared links.",
      patch: { version: "1.4.0" },
      approval: { required: true, decision: "Approved", by: "anna", at: at(5 * MIN) },
      backup: "outline-pre-update-9c1d",
    }),
    change("forgejo-update-3fd8", "forgejo", "update", "Succeeded", 26 * HOUR, {
      patch: { version: "15.0.11" },
      reason: "Security release.",
      approval: { required: true, decision: "Approved", by: "anna", at: at(26 * HOUR - 30_000) },
      backup: "forgejo-pre-update-3fd8",
      checks: [
        { kind: "memoryBelow", max: GB, for: 900, state: "Passed", observed: 0.6 * GB, before: 0.58 * GB, at: at(26 * HOUR - 19 * MIN) },
        { kind: "noRestarts", for: 900, state: "Passed", observed: 0, before: 0, at: at(26 * HOUR - 19 * MIN) },
      ],
      checkedFrom: at(26 * HOUR - 4 * MIN),
    }),
    // What an admin asked for applied itself, with their words (E-690).
    change("bookstack-access-6n4d", "bookstack", "update", "Succeeded", 2 * HOUR, {
      requester: { kind: "Agent", name: "ops" },
      reason: "Marketing writes its campaign plans in the wiki from now on.",
      patch: { access: { groups: ["sales", "marketing"] } },
      askedFor: "Please open BookStack to marketing too, they plan their campaigns there",
      approval: { required: true, decision: "Approved", by: "policy:autonomy", at: at(2 * HOUR) },
      rollback: { kind: "spec" },
    }),
    change("nextcloud-update-3f8a", "nextcloud", "update", "Succeeded", 4 * DAY, {
      patch: { version: "33.0.2" },
      reason: "Maintenance release.",
      approval: { required: true, decision: "Approved", by: "anna", at: at(4 * DAY - 30_000) },
      backup: "nextcloud-pre-update-3f8a",
    }),
    change("paperless-restart-b7aa", "paperless", "restart", "Succeeded", 2 * DAY, { requester: { kind: "Operator", name: "operator" }, reason: "The consumer stopped taking files; a restart clears it." }),
    change("memos-restart-9d2e", "memos", "restart", "Succeeded", DAY, {
      requester: { kind: "Agent", name: "ops" },
      task: "memos-diagnose-r7k1",
      reason: "Memos stopped answering; a restart clears it.",
      approval: { required: true, decision: "Approved", by: "policy:autonomy", at: at(DAY - 10_000) },
    }),
    // The agent's restart did not help; it says so and proposes the real fix (E-109).
    change("memos-memory-4c2a", "memos", "update", "WaitingForApproval", DAY - 40 * MIN, {
      requester: { kind: "Agent", name: "ops" },
      whyYou: "a person set how much memory and processor it gets",
      task: "memos-diagnose-r7k1",
      reason: "Memos stops answering when its 128 MB run out while it indexes attachments. This raises the limit to 256 MB; m1 has 10 GB free.",
      patch: { source: { image: { resources: { limits: { memory: "256Mi" } } } } },
      approval: { required: true, at: null },
      rollback: { kind: "spec" },
    }),
    change("nextcloud-memory-3v8d", "nextcloud", "update", "Rejected", 2 * DAY, {
      requester: { kind: "Agent", name: "ops" },
      reason: "Its health checks failed, and more memory would let it start again.",
      patch: { source: { helm: { values: { resources: { limits: { memory: "2Gi" } } } } } },
      approval: { required: true, decision: "Rejected", by: "policy:settled", at: at(DAY), reason: "the app has been healthy since 2026-12-21 09:12 UTC" },
      message: "Nothing was changed. The problem this was for is gone: the app has been healthy since 2026-12-21 09:12 UTC.",
    }),
    change("memos-access-51ce", "memos", "update", "Rejected", 3 * DAY, {
      requester: { kind: "Agent", name: "ops" },
      risk: "medium",
      reason: "An ask wanted Memos open to everyone without sign-in.",
      patch: { access: { auth: { mode: "none" } } },
      approval: { required: true, decision: "Rejected", by: "anna", at: at(3 * DAY - 20 * MIN), reason: "Memos holds private notes: it stays behind sign-in." },
      startedAt: null,
    }),
    change("vaultwarden-update-0e4b", "vaultwarden", "update", "RolledBack", 5 * DAY, {
      patch: { version: "1.36.1" },
      message:
        "The update of vaultwarden to 1.36.1 stopped after 5 minutes: the new version did not answer its health check. The app is back on 1.35.4, with its data as it was. Ask an agent why the new version does not start. Details: workload: deployment rolling out: 1 updated, 0 available.",
      approval: { required: true, decision: "Approved", by: "jonas", at: at(5 * DAY - MIN) },
      backup: "vaultwarden-pre-update-0e4b",
      restore: "vaultwarden-rollback-0e4b",
    }),
    change("outline-install-77a0", "outline", "install", "Succeeded", 9 * DAY, { requester: { kind: "Agent", name: "packer" }, reason: "Packaged from the project's Compose file.", approval: { required: true, decision: "Approved", by: "anna", at: at(9 * DAY - 5 * MIN) } }),
    change("paperless-access-2d19", "paperless", "update", "Succeeded", 12 * DAY, { patch: { access: { groups: ["finance"] } }, reason: "Only finance reads the invoices." }),
    change("nextcloud-restore-c0de", "nextcloud", "restore", "Succeeded", 17 * DAY, { restores: "nextcloud-nightly-3", reason: "A folder was removed by mistake.", approval: { required: true, decision: "Approved", by: "anna", at: at(17 * DAY - 2 * MIN) } }),
    change("memos-install-a1f3", "memos", "install", "Succeeded", 24 * DAY),
    // Over for so long that the lists no longer carry it (E-1057).
    change("nextcloud-memory-1x4d", "nextcloud", "update", "Succeeded", 41 * DAY, { requester: { kind: "Agent", name: "ops" }, reason: "It ran out of memory twice on one morning.", patch: { size: { maxMemory: "2Gi" } } }),
    change("nextcloud-install-3e8b", "nextcloud", "install", "Succeeded", 76 * DAY),
    // A busy day: the agents tuned every app at once, so the chart must scale.
    ...Array.from({ length: 48 }, (_, i) =>
      change(`tune-${i}`, apps[i % apps.length]!.name, "update", i % 9 === 4 ? "RolledBack" : i % 13 === 7 ? "Rejected" : "Succeeded", 6 * DAY + i * 7 * MIN, {
        requester: { kind: "Agent", name: "ops" },
        reason: "Resource limits follow the last week of use.",
      }),
    ),
    ...Array.from({ length: 14 }, (_, i) => change(`restart-${i}`, apps[i % apps.length]!.name, "restart", i === 5 ? "Failed" : "Succeeded", 2 * DAY + 3 * HOUR + i * 11 * MIN, { requester: { kind: "Operator", name: "operator" } })),
  ];

  // A backup the watchdog stopped (E-520): the sentence, then its evidence.
  const MEMOS_STOPPED =
    "The backup of Memos stopped after 31 minutes: the copy to the backup target made no progress for 10 minutes. Nothing in the app changed. Try again, or ask Ops. " +
    "Details: Last lines of restic: Save(<data/7c1e9a4b2f>) returned error, retrying after 8.2s: Put \"http://cell-backup-gateway.cell-system:8333/volumes/data/7c/7c1e9a4b2f\": dial tcp 10.43.12.9:8333: i/o timeout " +
    "Save(<data/7c1e9a4b2f>) returned error, retrying after 13.9s: dial tcp 10.43.12.9:8333: i/o timeout";
  const backups = apps.flatMap((a) =>
    // A night each for two weeks; Outline came nine days ago.
    Array.from({ length: a.name === "outline" ? 9 : 14 }, (_, d): S["Backup"] => ({
      name: `${a.name}-nightly-${d}`,
      app: a.name,
      reason: "scheduled",
      phase: (a.name === "paperless" && d === 2) || (a.name === "memos" && d === 0) ? "Failed" : "Completed",
      message:
        a.name === "paperless" && d === 2
          ? "The backup of paperless stopped after 30 minutes: the backup target did not answer. The app runs as before; the backup from the night before holds its data. The platform tries again by itself."
          : a.name === "memos" && d === 0
            ? MEMOS_STOPPED
            : undefined,
      createdAt: at(5 * HOUR + d * DAY + 4 * MIN),
      completedAt: at(5 * HOUR + d * DAY),
      // Vaultwarden's copies are from before backups held an app's keys (E-501).
      holds: ["files", ...(a.name === "memos" || a.name === "vaultwarden" ? [] : (["database"] as const)), ...(a.name === "vaultwarden" ? [] : (["keys"] as const))],
      // Kept before an update (E-403); one still being marked in the target.
      ...(a.name === "nextcloud" && d === 6 ? { reason: "before the update to 31", keep: true, kept: true } : {}),
      ...(a.name === "outline" && d === 1 ? { keep: true } : {}),
    })),
  );
  // Paperless worked when it was tried again, hours after that night (E-633).
  const missed = backups.findIndex((b) => b.name === "paperless-nightly-2");
  backups.splice(missed, 0, { ...backups[missed]!, name: "paperless-retry-2", reason: "retry", phase: "Completed", message: undefined, createdAt: at(2 * DAY + 2 * HOUR), completedAt: at(2 * DAY + 2 * HOUR - 6 * MIN) });

  const node = (name: string, more: Partial<S["Node"]>): S["Node"] => ({
    name,
    role: "agent",
    ready: true,
    since: at(21 * DAY),
    address: "10.0.0.1",
    cpu: 8,
    memory: 32 * GB,
    disk: 480 * GB,
    cpuUsed: 1.4,
    memoryUsed: 13 * GB,
    diskUsed: 168 * GB,
    apps: [],
    calls: [],
    parts: [],
    system: false,
    os: "Ubuntu 24.04.3 LTS",
    arch: "amd64",
    version: "v1.34.2+k3s1",
    joined: at(40 * DAY),
    ...more,
  });
  const nodes = [
    node("m1", { role: "server", site: "frankfurt", trusted: true, system: true, address: "10.0.0.11", address6: "2001:db8:1::11", apps: ["forgejo", "memos", "outline"], parts: ["outline"], assistants: { count: 3, memory: 2.6 * GB }, cpuUsed: 2.1, memoryUsed: 29 * GB, diskUsed: 202 * GB, diskGrowth: 180 * 1024 ** 2 }),
    // Its system updates itself (unattended-upgrades): planned work its
    // watchdog saw (E-421).
    node("m2", { site: "frankfurt", address: "10.0.0.12", address6: "2001:db8:1::12", apps: ["huddle", "nextcloud", "outline"], calls: ["huddle"], cpuUsed: 3.3, memoryUsed: 23 * GB, diskUsed: 317 * GB, diskGrowth: 1.4 * GB, planned: { kind: "packages", since: at(4 * MIN) } }),
    node("m3", { planned: { kind: "window", until: at(-2 * HOUR), by: "anna" }, site: "helsinki", trusted: true, arch: "arm64", address: "10.0.0.13", address6: "2001:db8:1::13", ownApps: { count: 2, memory: 0.5 * GB }, apps: ["paperless", "vaultwarden"], cpu: 4, memory: 16 * GB, disk: 240 * GB, cpuUsed: 0.6, memoryUsed: 6 * GB, diskUsed: 209 * GB, diskShort: true, joined: at(12 * DAY), since: at(12 * DAY) }),
    // Away for two hours: an admin may declare it gone (E-229).
    node("m4", { address: "10.0.0.14", address6: "2001:db8:1::14", ready: false, apps: [], cpuUsed: undefined, memoryUsed: undefined, diskUsed: undefined, cpu: 4, memory: 16 * GB, disk: 240 * GB, joined: at(20 * DAY), since: at(2 * 3600_000) }),
  ];

  const task = (name: string, kind: S["Task"]["kind"], a: string, phase: S["Task"]["phase"], ago: number, more: Partial<Cell["tasks"][number]> = {}): Cell["tasks"][number] => ({
    name,
    kind,
    app: a,
    input: "",
    requester: { kind: "Human", name: "anna" },
    phase,
    assignee: `cell-agent-${kind === "package" ? "packer" : "ops"}.mock`,
    createdAt: at(ago),
    startedAt: at(ago - 5_000),
    finishedAt: phase === "Running" || phase === "Pending" ? null : at(ago - 3 * MIN),
    result: "",
    answer: null,
    reply: null,
    queued: [],
    proposal: null,
    todos: [],
    rights: [],
    stopped: null,
    steps: [],
    attempt: 0,
    ...more,
  });
  // What Ops makes of the sensor's alerts (E-517).
  const habitsSorted =
    "Habits is a habit tracker built from your own code, and nothing in it or in its last deploy starts a command line. A second before, its log shows a request to /api/import with a long encoded body, from an address outside the company. The connection went to 203.0.113.77, which no setting of the app names. I checked whether the import feature runs programs (it does not) and whether an update was under way (none). Someone most likely used a hole in the import to take over the app. Habits keeps no backups: deploy it again with the package that reads imports updated, or remove it.";
  const huddleSorted =
    "Huddle's image does not contain /tmp/.cache/kworkerd: the app wrote it a minute before it ran, and the name imitates one of the system's own. Its logs show a plugin download at that time, which may be the reason, but I found no setting that names this plugin. I cannot tell from here whether it belongs to the app.";
  const sorted = { requester: { kind: "Operator" as const, name: "sensor" }, assignee: "cell-agent-ops.mock" };
  const tasks = [
    task("habits-reverse-shell-6b0d2f1a-1797041520", "alert", "habits", "Succeeded", 46 * MIN, {
      ...sorted,
      input: "Alert habits-reverse-shell-6b0d2f1a-1797041520, rule reverse-shell: The app started a command line whose input and output go to a network connection.",
      result: habitsSorted,
      steps: [
        { at: at(46 * MIN), call: "GET /v0/alerts/habits-reverse-shell-6b0d2f1a-1797041520" },
        { at: at(45 * MIN), call: "GET /v0/apps/habits" },
        { at: at(45 * MIN), call: "GET /v0/apps/habits/logs" },
        { at: at(44 * MIN), call: "GET /v0/changes?app=habits" },
        { at: at(43 * MIN), call: "POST /v0/alerts/habits-reverse-shell-6b0d2f1a-1797041520/sort" },
      ],
    }),
    task("huddle-new-program-91c2e7d4-1797039000", "alert", "huddle", "Succeeded", 3 * HOUR, {
      ...sorted,
      input: "Alert huddle-new-program-91c2e7d4-1797039000, rule new-program: The app ran a program that is not part of what it was installed with.",
      result: huddleSorted,
      steps: [
        { at: at(3 * HOUR), call: "GET /v0/alerts/huddle-new-program-91c2e7d4-1797039000" },
        { at: at(3 * HOUR - MIN), call: "GET /v0/apps/huddle/logs" },
        { at: at(3 * HOUR - 2 * MIN), call: "POST /v0/alerts/huddle-new-program-91c2e7d4-1797039000/sort" },
      ],
    }),
    task("paperless-shell-2a7c9e10-1797043980", "alert", "paperless", "Running", 2 * MIN, {
      ...sorted,
      input: "Alert paperless-shell-2a7c9e10-1797043980, rule shell: The app started a command line.",
      steps: [{ at: at(MIN), call: "GET /v0/alerts/paperless-shell-2a7c9e10-1797043980" }],
    }),
    // The round nobody asked for (E-891): what was found, done and recommended.
    task("round-20261221", "round", "", "Succeeded", 5 * HOUR, {
      requester: { kind: "Operator", name: "cell-operator" },
      input: "This is the first round in this cell.",
      finishedAt: at(5 * HOUR - 14 * MIN),
      result: "Your apps run, and every one of them has a backup from last night. One thing will not wait: the disk of machine m3 is full in about three weeks, as Paperless-ngx grows by 2 GB a week.",
      answer: {
        summary: "Your apps run, and every one of them has a backup from last night. One thing will not wait: **the disk of machine m3 is full in about three weeks**, as Paperless-ngx grows by 2 GB a week.",
        findings: [
          { claim: "BookStack stopped three times this month, each time in the night after an update. It ran out of memory while it rebuilt its search. I gave it more, and it has run through since.", status: "confirmed", steps: [4, 7] },
          { claim: "Paperless-ngx fills 2 GB a week, most of it old versions of scans.", status: "confirmed", steps: [2, 3] },
          { claim: "Two people have not signed in since September: Ben Okafor and Mia Lang.", status: "confirmed", steps: [6] },
        ],
        options: [
          { title: "Move Paperless-ngx to machine m2", why: "There is room for two years. Without it, Paperless-ngx takes no new scans from mid-January. It is away for about ten minutes, at night.", recommended: true },
          { title: "Lock the accounts of Ben Okafor and Mia Lang", why: "If they left, nobody needs these doors. You can unlock them at any time; nothing of theirs is deleted." },
        ],
        followUps: ["Why did BookStack stop?", "What fills m3 besides Paperless-ngx?"],
        unchecked: ["Whether the office router lets anything else in: I cannot see it from here"],
      },
      steps: [
        { at: at(5 * HOUR - MIN), call: "GET /v0/health" },
        { at: at(5 * HOUR - 2 * MIN), call: "GET /v0/trends" },
        { at: at(5 * HOUR - 3 * MIN), call: "GET /v0/storage" },
        { at: at(5 * HOUR - 4 * MIN), call: "GET /v0/changes" },
        { at: at(5 * HOUR - 5 * MIN), call: "GET /v0/backups" },
        { at: at(5 * HOUR - 7 * MIN), call: "GET /v0/sign-ins" },
        { at: at(5 * HOUR - 9 * MIN), call: "PATCH /v0/apps/bookstack" },
      ],
    }),
    // The one of a week before: Jonas took up one thing, and what followed is between him and the agent (E-1039).
    task("round-20261214", "round", "", "Succeeded", 7 * DAY + 5 * HOUR, {
      requester: { kind: "Human", name: "jonas" },
      private: true,
      finishedAt: at(7 * DAY + 3 * HOUR),
      letter: {
        at: at(7 * DAY + 5 * HOUR - 11 * MIN),
        answer: {
          summary: "Your apps run, and nobody got in who should not. Two things would make next week easier.",
          findings: [{ claim: "The certificate of your shop would have run out on Friday. I renewed it.", status: "confirmed" }],
          options: [
            { title: "Ask the bank for the new statement format by mail", why: "From February on it sends no other, and Kasse reads it already.", recommended: true },
            { title: "Pause Kanboard", why: "Nobody opened it for ten weeks. It keeps everything and starts again within a minute." },
          ],
        },
        taken: [1],
      },
      result: "I wrote to the bank.",
      answer: { summary: "I wrote to Ms Wagner at the bank from your mailbox. She answers within two days." },
    }),
    task("diagnose-cell-1764756000", "diagnose", "", "Running", 4 * MIN, {
      requester: { kind: "Operator", name: "cell-operator" },
      input: "Cause: the cell is degraded since 2026-12-03T10:00:00Z: m3: app-paperless/paperless-7d9f4 does not stop\n\nThe findings of the cell's health checks then (cellHealth has them as they are now):\nfail runtime/m3 (machine, m3 since 2026-12-03T09:50:00Z): app-paperless/paperless-7d9f4 does not stop",
      steps: [{ at: at(3 * MIN), call: "GET /v0/health" }],
    }),
    task("ask-m3-disk-p9wn", "ask", "", "Running", 2 * MIN, {
      input: "What fills m3?",
      steps: [
        { at: at(110_000), call: "GET /v0/nodes" },
        { at: at(95_000), call: "GET /v0/nodes/m3/usage?range=7d" },
        { at: at(70_000), call: "GET /v0/apps/paperless/pods" },
        { at: at(20_000), call: "GET /v0/apps/paperless/backups" },
      ],
    }),
    // Ops asked another agent, which asks Ops back (E-170): not a question for a person.
    task("ask-paperless-backups-r2kd", "ask", "paperless", "WaitingForInput", MIN, {
      input: "Which Paperless backups can go to free disk on m3?",
      requester: { kind: "Human", name: "anna" },
      assignee: "cell-agent-backups.mock",
      agent: "backups",
      parent: "ask-m3-disk-p9wn",
      result: "Keep the last 7 nights or the last 14?",
    }),
    // Ops proposes a setting only a person applies, with its password (E-202).
    // Another admin and support looked at the conversation: its person sees who (E-1080).
    task("ask-mail-setup-k7vb", "ask", "", "WaitingForInput", 6 * MIN, {
      lookedBy: [
        { who: "support", at: at(2 * HOUR) },
        { who: "jonas", at: at(5 * HOUR) },
      ],
      input: "Set up mail so the apps can send invites. Our server is smtp.mailbox.org.",
      result: "I propose **mailbox.org** as the cell's mail server. Approve it and enter the password of cell@example.com.",
      steps: [
        { at: at(5 * MIN), call: "GET /v0/mail" },
        { at: at(4 * MIN), call: "PUT /v0/mail" },
      ],
      proposal: {
        operation: "setMail",
        values: { host: "smtp.mailbox.org", port: 465, username: "cell@example.com", from: "cell@example.com", tls: true },
        credentials: ["password"],
        step: 2,
        at: at(4 * MIN),
      },
    }),
    // Ops proposes a whole job as one plan; an admin approves it once (E-531).
    task("ask-departments-q4ms", "ask", "", "WaitingForInput", 2 * MIN, {
      input: "Set up the departments Sales, Support and Finance. Sales gets the CRM and the invoice app, Finance the accounting app. Anna moves to Finance and edits in Nextcloud.",
      result: "I propose one plan of 7 steps: the three departments, Anna into Finance and out of Sales, who opens the three apps, and Anna into Nextcloud's editors.",
      steps: [
        { at: at(2 * MIN), call: "GET /v0/groups" },
        { at: at(2 * MIN), call: "GET /v0/users" },
        { at: at(MIN + 50_000), call: "GET /v0/apps/nextcloud/commands" },
        { at: at(MIN + 40_000), call: "POST /v0/apps/nextcloud/help" },
        { at: at(MIN), call: "POST /v0/plans" },
      ],
      proposal: {
        operation: "runPlan",
        values: {
          summary: "Sales, Support and Finance as departments with their apps; Anna moves to Finance.",
          steps: [
            { group: { name: "Sales", kind: "department" }, says: "Make Sales a department" },
            { group: { name: "Support", kind: "department" }, says: "Create Support as a department" },
            { group: { name: "Finance", kind: "department" }, says: "Create Finance as a department" },
            { members: { group: "Finance", add: ["anna"] }, says: "Add Anna Weber to Finance", why: "Anna moves from Sales to Finance" },
            { members: { group: "Sales", remove: ["anna"] }, says: "Take Anna Weber out of Sales" },
            { access: { app: "crm", groups: ["Sales"] }, says: "Open CRM to Sales (now: everyone)" },
            {
              command: { app: "nextcloud", argv: ["/var/www/html/occ", "group:adduser", "editors", "anna"], user: "www-data", effect: "change", says: "Let Anna edit the shared documents" },
              says: "Nextcloud: Let Anna edit the shared documents",
              why: "Anna is to edit the shared documents, so she joins the group that may",
            },
          ],
        },
        credentials: [],
        step: 4,
        at: at(MIN),
      },
    }),
    // A few steps: the start page shows each before the yes (E-1035).
    task("ask-mia-starts-n8wd", "ask", "", "WaitingForInput", 7 * MIN, {
      input: "Mia Krüger starts on Monday in accounting. Get everything ready, and Paul's old exports can go",
      result: "Everything is ready for Mia's first day. She gets her invite on Sunday evening.",
      steps: [
        { at: at(7 * MIN), call: "GET /v0/users" },
        { at: at(6 * MIN), call: "POST /v0/plans" },
      ],
      proposal: {
        operation: "runPlan",
        values: {
          steps: [
            { person: { username: "mia", name: "Mia Krüger", email: "mia@example.com", invite: true }, says: "Create an account for Mia Krüger (mia, mia@example.com) and mail an invite" },
            { members: { group: "finance", add: ["mia"] }, says: "Add Mia Krüger to Finance" },
            { operation: { operation: "setSharedMailboxPerson", path: { name: "invoices", user: "mia" }, body: { sends: true } }, says: "Let Mia Krüger read the shared mailbox invoices", with: [{ name: "Writes from it too", value: true }] },
            { operation: { operation: "deleteExport", path: { folder: "example.com-2026-05-04-080000" } }, says: "Delete the export of 2026-05-04 08:00 UTC", means: "It is gone from the backup storage for good.", why: "Paul left, and nobody has fetched it" },
          ],
        },
        credentials: [],
        step: 2,
        at: at(6 * MIN),
      },
    }),
    // What nothing takes back: the card says it before the yes.
    task("ask-tom-mailbox-z4hn", "ask", "", "WaitingForInput", 9 * MIN, {
      input: "Tom left in May. Clean up what he left behind",
      result: "Tom's mailbox is the last thing left. Nobody has opened it since June, and his open invoices are with Lea.",
      steps: [
        { at: at(9 * MIN), call: "GET /v0/mail/boxes" },
        { at: at(8 * MIN), call: "POST /v0/operations/removeMailbox" },
      ],
      proposal: {
        operation: "runPlan",
        values: {
          steps: [{ operation: { operation: "removeMailbox", path: { name: "tom" } }, says: "Delete the mailbox of Tom Brandt with all its mail", means: "Nothing restores it, and mail to it bounces from then on." }],
        },
        credentials: [],
        step: 2,
        at: at(8 * MIN),
      },
    }),
    // A plan nobody answered before its app was removed: the platform took it back.
    // Someone who is no admin told of a problem, and what came of it (E-892).
    task("ask-wiki-lea-c5tn", "ask", "bookstack", "Succeeded", 3 * HOUR, {
      requester: { kind: "Human", name: "lea" },
      input: "The wiki loads forever when I open the page with the travel costs",
      finishedAt: at(2 * HOUR),
      result: "The page with the travel costs opens again.",
      answer: {
        summary: "The page with the travel costs opens again. A picture on it was too large for the wiki, so it got more room. Try it once, and tell me if it still takes long.",
        understood: "One page of the wiki does not finish loading.",
        followUps: ["It still takes long"],
      },
    }),
    // Read what only Lea reads, so nobody else reads the conversation (E-892).
    task("ask-lea-mail-k7wd", "ask", "", "Succeeded", 5 * HOUR, {
      requester: { kind: "Human", name: "lea" },
      input: "Find the mail with my contract and tell me my notice period",
      private: true,
      finishedAt: at(5 * HOUR - 2 * MIN),
      result: "Four weeks to the 15th or the end of a month.",
      answer: { summary: "Your notice period is four weeks, to the 15th or to the end of a month. It stands in the contract attached to the mail of March 3.", understood: "You want to know your notice period." },
    }),
    task("wiki-diagnose-h2vq", "diagnose", "bookstack", "Succeeded", 3 * HOUR - MIN, {
      requester: { kind: "Operator", name: "cell-api" },
      reportedBy: "Lea Hoffmann",
      input: "Cause: Lea Hoffmann needs help with BookStack: one page loads forever",
      finishedAt: at(2 * HOUR + 5 * MIN),
      result: "The wiki ran out of memory on one page.",
      answer: {
        summary: "The page opens again. A picture of 41 MB on it took all the memory the wiki had, so I gave it more.",
        understood: "One page of the wiki does not finish loading.",
        findings: [{ claim: "The wiki was ended for its memory each time somebody opened the page.", status: "confirmed", quote: "OOMKilled" }],
      },
    }),
    task("ask-kanboard-groups-d3nx", "ask", "kanboard", "Succeeded", 6 * DAY, {
      input: "Let the marketing team see our board.",
      result: "I propose to open **kanboard** to Marketing.",
      steps: [{ at: at(6 * DAY), call: "POST /v0/plans" }],
      proposal: {
        operation: "runPlan",
        values: { summary: "Marketing sees the board.", steps: [{ access: { app: "kanboard", groups: ["Marketing"] }, says: "Open Kanboard to Marketing (now: nobody)" }] },
        credentials: [],
        step: 1,
        at: at(6 * DAY),
        ended: "the app kanboard was removed",
      },
    }),
    // A weekly fix inside an app, approved as a plan; the admin may let calls like it run by themselves (E-608).
    task("ask-nextcloud-enable-w2rk", "ask", "nextcloud", "WaitingForInput", 6 * MIN, {
      input: "Jonas and Mia can't get into Nextcloud again after the weekend's sync. Please fix it.",
      result: "Nextcloud's directory sync locked **jonas** and **mia** again on Saturday, as it did the last two weekends. I propose to enable their accounts and clear the warning it left.",
      steps: [
        { at: at(6 * MIN), call: "GET /v0/apps/nextcloud/api" },
        { at: at(5 * MIN), call: "POST /v0/apps/nextcloud/api" },
        { at: at(4 * MIN), call: "POST /v0/plans" },
      ],
      proposal: {
        operation: "runPlan",
        values: {
          summary: "Jonas and Mia get into Nextcloud again.",
          steps: [
            {
              call: { app: "nextcloud", method: "PUT", path: "/ocs/v2.php/cloud/users/jonas/enable", headers: { "OCS-APIRequest": "true" } },
              says: "In Nextcloud, call PUT /ocs/v2.php/cloud/users/jonas/enable",
              why: "The sync disabled him on Saturday at 02:10",
              // One offer for the plan's alike steps, the part they differ in open (E-614).
              offer: { template: "/ocs/v2.php/cloud/users/{userid}/enable", openable: ["path/4"], open: ["path/4"], covers: [2] },
            },
            {
              call: { app: "nextcloud", method: "PUT", path: "/ocs/v2.php/cloud/users/mia/enable", headers: { "OCS-APIRequest": "true" } },
              says: "In Nextcloud, call PUT /ocs/v2.php/cloud/users/mia/enable",
              why: "The same sync, the same night",
              offer: { by: 1 },
            },
            {
              call: { app: "nextcloud", method: "DELETE", path: "/ocs/v2.php/apps/notifications/api/v2/notifications/41", headers: { "OCS-APIRequest": "true" } },
              says: "In Nextcloud, call DELETE /ocs/v2.php/apps/notifications/api/v2/notifications/41",
              why: "The warning about their disabled accounts",
              offer: { never: "it deletes (DELETE), and a backup restores that only with the whole app" },
            },
          ],
        },
        credentials: [],
        step: 3,
        at: at(4 * MIN),
      },
    }),
    // Ops proposes a model the cell runs for an app; an admin approves it (E-282).
    task("ask-wiki-model-m8qe", "ask", "wiki", "WaitingForInput", 3 * MIN, {
      input: "Wiki should summarize pages with a model of our own, not a provider's.",
      result: "I propose to run Qwen3 8B in the cell as cell-qwen8, 7 GB a copy, two copies so two summaries run at once. Wiki then names cell-qwen8 in needs.models.",
      steps: [
        { at: at(3 * MIN), call: "GET /v0/models/room" },
        { at: at(2 * MIN), call: "PUT /v0/models/cell/qwen8" },
      ],
      proposal: {
        operation: "setCellModel",
        values: { name: "qwen8", file: "https://huggingface.co/Qwen/Qwen3-8B-GGUF/resolve/7c41481f57cb95916b40956ab2f0b9ef8fc5a2fe/Qwen3-8B-Q4_K_M.gguf", memory: "7Gi", replicas: 2 },
        credentials: [],
        step: 2,
        at: at(2 * MIN),
      },
    }),
    // A person asks why the scanner app cannot reach the NAS (E-419).
    task("ask-scans-nas-7h3c", "ask", "paperless", "Succeeded", 5 * MIN, {
      input: "The scanner app cannot reach our NAS. Scans should land in the Scans folder on 192.168.1.20.",
      result: "Paperless-ngx may not reach the NAS yet. I propose to let it reach 192.168.1.20 on port 445.",
      answer: {
        summary: "Paperless-ngx cannot reach the NAS because **no app reaches a device in your network until an admin lets it**. I propose to let it reach **192.168.1.20 on port 445** (file sharing), nothing else.",
        understood: "Find out why Paperless-ngx does not file scans on the office NAS at 192.168.1.20, and make it work.",
        findings: [
          { claim: "Every connection from Paperless-ngx to 192.168.1.20 on port 445 times out after 30 seconds, since it was set up.", status: "confirmed", steps: [2], quote: "smb: connect 192.168.1.20:445: i/o timeout" },
          { claim: "Paperless-ngx declares no device in the company's network, so the cell keeps that address closed for it.", status: "confirmed", steps: [1] },
          { claim: "The app itself works: it reads scans and answers its health check.", status: "ruledOut", steps: [1] },
        ],
        affected: ["Paperless-ngx", "Scans for the Scans folder"],
        healthy: [{ what: "Paperless-ngx, which reads and stores scans", steps: [1] }],
        unchecked: ["Whether the NAS accepts Paperless-ngx's login: the cell cannot see the NAS until the change applies"],
        options: [
          { title: "Let Paperless-ngx reach the NAS on port 445", why: "Opens only that address and port for this app; every other device in the network stays closed.", change: "paperless-nas-7h3c", recommended: true, risk: "low", effort: "A minute, no restart", done: "A test scan lands in the Scans folder" },
        ],
      },
      steps: [
        { at: at(5 * MIN), call: "GET /v0/apps/paperless" },
        { at: at(4 * MIN + 30_000), call: "GET /v0/apps/paperless/logs" },
        { at: at(4 * MIN), call: "PATCH /v0/apps/paperless" },
      ],
      changes: ["paperless-nas-7h3c"],
    }),
    // Ops proposes a call of a tool not marked read-only; it goes once (E-203).
    task("ask-jonas-moves-h4td", "ask", "", "Succeeded", 26 * HOUR, {
      input: "Jonas moves from Engineering to Finance.",
      result: "Jonas is in Finance now and no longer in Engineering. He opens Paperless from his next sign-in on.",
    }),
    // An app that asks first shows all that goes out (E-1205, E-1161).
    task("ask-invoice-linde-w5tc", "ask", "erp", "WaitingForInput", 4 * MIN, {
      input: "Send Gasthof Linde the invoice for the terrace.",
      result: "The invoice for the terrace is ready: 571.20 euros, due on 8 January. It goes to the address Gasthof Linde gave for invoices.",
      steps: [
        { at: at(4 * MIN), call: "POST /v0/apps/erp/tools/getPartner" },
        { at: at(3 * MIN), call: "POST /v0/plans" },
      ],
      proposal: {
        operation: "runPlan",
        values: {
          summary: "Gasthof Linde gets the invoice for the terrace.",
          steps: [
            {
              tool: { app: "erp", tool: "sendDocument", arguments: { id: 31 } },
              says: "Eigen ERP: Send invoice 2026-0031 to Gasthof Linde for €571.20 (mail to wirt@linde.example)\n\nInvoice 2026-0031 from Berger Carpentry\n\nDear Ms Linde,\n\nthank you for the order. Attached is our invoice 2026-0031 of 25 December 2026 for the new boards on your terrace.\n\nPlease pay €571.20 by 8 January 2027 to the account on the invoice. The code on it fills in your banking app.\n\nThe wood needs oil once a year, best in spring. If you like, we come by in April and do it for you.\n\nKind regards\nAnna Berger",
            },
          ],
        },
        credentials: [],
        step: 2,
        at: at(3 * MIN),
      },
    }),
    task("ask-wiki-edit-r2dn", "ask", "", "WaitingForInput", 9 * MIN, {
      input: "Put the new on-call rota on the wiki page On call.",
      attachments: [
        { id: "f-wiki-shot", name: "on-call-page.png", mediaType: "image/png", size: wikiShot.length },
        { id: "f-rota", name: "rota-december.txt", mediaType: "text/plain", size: rota.length },
      ],
      result: "I propose to replace the rota on the wiki page On call. Approve it and I check the page.",
      steps: [
        { at: at(8 * MIN), call: "POST /v0/mcp-servers/wiki/tools/read_page" },
        { at: at(7 * MIN), call: "POST /v0/mcp-servers/wiki/tools/edit_page" },
      ],
      proposal: {
        operation: "callMCPTool",
        values: { server: "wiki", tool: "edit_page", arguments: '{"page":"On call","text":"Week 49: Dana. Week 50: Sam."}', endpoint: "k3v9q2" },
        credentials: [],
        step: 2,
        at: at(7 * MIN),
      },
    }),
    task("package-plane-h3tz", "package", "plane", "WaitingForInput", 40 * MIN, {
      input: "services:\n  web:\n    image: makeplane/plane-frontend:v1.2.0\n  api:\n    image: makeplane/plane-backend:v1.2.0\n  redis:\n    image: valkey/valkey:8\n",
      result: "**The Compose file brings its own Valkey.** Shall Plane use the one the platform runs, which is backed up with the cell, or keep its own?",
      steps: [
        { at: at(39 * MIN), call: "GET /v0/catalog" },
        { at: at(38 * MIN), call: "GET /v0/catalog/outline" },
      ],
    }),
    // The packer at work on eigen Office in each state a person meets.
    task("package-office-b7m1", "package", "office", "Running", 4 * MIN, {
      input: "compose.yaml of https://github.com/eigen-hq/office",
      finishedAt: null,
      steps: [
        { at: at(3 * MIN + 40_000), call: "GET /v0/deploys/office-b7m1" },
        { at: at(3 * MIN + 10_000), call: "GET /v0/deploys/office-b7m1/files?path=compose.yaml" },
        { at: at(2 * MIN + 30_000), call: "GET /v0/deploys/office-b7m1/files?path=.env.example" },
        { at: at(MIN + 20_000), call: "GET /v0/deploys/office-b7m1/files?path=deploy/livekit.yaml" },
      ],
    }),
    task("package-board-k2m1", "package", "board", "Running", 35 * MIN, {
      input: "compose.yaml with one service",
      finishedAt: null,
      steps: [{ at: at(34 * MIN), call: "GET /v0/deploys/board-q8r1" }],
    }),
    task("package-office-q2w9", "package", "office", "WaitingForInput", 9 * MIN, {
      input: "compose.yaml of https://github.com/eigen-hq/office",
      result: "**eigen Office brings its own mail server, Stalwart.** Shall it keep Stalwart for the company's mailboxes, or use the cell's mail server, which already holds them?",
      steps: [
        { at: at(8 * MIN + 30_000), call: "GET /v0/deploys/office-q2w9" },
        { at: at(8 * MIN), call: "GET /v0/deploys/office-q2w9/files?path=compose.yaml" },
        { at: at(7 * MIN + 20_000), call: "GET /v0/deploys/office-q2w9/files?path=apps/api/cmd/server/main.go" },
        { at: at(7 * MIN), call: "GET /v0/mail" },
      ],
    }),
    task("package-office-r5t8", "package", "office", "Succeeded", 22 * MIN, {
      input: "compose.yaml of https://github.com/eigen-hq/office",
      result: "The manifest runs web, api and collab from the repository's Dockerfiles, Stalwart and LiveKit as they are, and the cell's Postgres, cache and bucket.",
      answer: {
        summary: "eigen Office is ready to install. It runs **web**, **api** and **collab** from the repository's Dockerfiles, Stalwart and LiveKit as they come, and the cell's Postgres, cache and bucket in place of its own. Caddy goes: the cell's proxy serves it.",
        understood: "Package eigen Office from its repository as a company app.",
      },
      steps: [
        { at: at(21 * MIN + 30_000), call: "GET /v0/deploys/office-r5t8" },
        { at: at(21 * MIN), call: "GET /v0/deploys/office-r5t8/files?path=compose.yaml" },
        { at: at(20 * MIN + 10_000), call: "PUT /v0/deploys/office-r5t8/manifest" },
      ],
    }),
    task("package-office-f4k2", "package", "office", "Succeeded", 56 * MIN, {
      input: "compose.yaml of https://github.com/eigen-hq/office",
      finishedAt: at(12 * MIN),
      result: "eigen Office's api stops at its start: mail server: account office: invalid patch: invalid key for object {}. I can't make Stalwart take the account with a manifest alone.",
      answer: {
        summary: "eigen Office's **api stops right after it starts**: it creates the company's mail account through Stalwart's management API, and Stalwart 0.13 refuses the request (`invalid patch: invalid key for object {}`). No manifest changes that: the account has to come another way.",
        understood: "Package eigen Office from its repository as a company app, and install it.",
        findings: [
          { claim: "The api exits a few seconds after each start, every time with the same answer of the mail server.", status: "confirmed", steps: [5], quote: "mail server: account office: invalid patch: invalid key for object {}" },
          { claim: "The api sends the account's addresses in a form Stalwart 0.13 no longer takes when it creates an account.", status: "confirmed", steps: [6] },
          { claim: "The database, the cache and the bucket are not the cause: the api reached all three before it stopped.", status: "ruledOut", steps: [5] },
          { claim: "Stalwart 0.12 may still take the request as the api sends it.", status: "suspected" },
        ],
        options: [
          { title: "Use the cell's mail server for the office's mail", why: "The cell runs a mail server already. The office reads and sends through it, and the api does not make an account in Stalwart at its start.", recommended: true, risk: "low", effort: "Runs again in about 5 minutes", done: "The api starts and the office sends a test mail" },
          { title: "Pin Stalwart to 0.12", why: "The api's request fits the older version's management API. An older mail server gets fewer fixes.", risk: "medium", effort: "Runs again in about 5 minutes", done: "The api starts and creates the account" },
          { title: "Fix the api's request in the repository", why: "The lasting fix: send the addresses as Stalwart 0.13 expects. Needs a commit to eigen-hq/office, then run it again.", risk: "low", effort: "A change in the office's code" },
        ],
      },
      steps: [
        { at: at(55 * MIN), call: "GET /v0/deploys/office-f4k2" },
        { at: at(54 * MIN + 30_000), call: "GET /v0/deploys/office-f4k2/files?path=compose.yaml" },
        { at: at(54 * MIN), call: "GET /v0/deploys/office-f4k2/files?path=.env.example" },
        { at: at(42 * MIN), call: "PUT /v0/deploys/office-f4k2/manifest" },
        { at: at(32 * MIN), call: "GET /v0/apps/office/logs?container=api&previous=true" },
        { at: at(31 * MIN), call: "GET /v0/deploys/office-f4k2/files?path=apps/api/internal/mail/stalwart.go" },
        { at: at(30 * MIN), call: "GET /v0/deploys/office-f4k2/files?path=deploy/stalwart/config.toml" },
      ],
    }),
    task("diagnose-bookstack-k3v9", "diagnose", "bookstack", "Succeeded", 3 * HOUR + 30 * MIN, {
      requester: { kind: "Operator", name: "operator" },
      input: "BookStack does not start since its update to 26.09.3",
      result: "A step of the update had made the table sort_rules and stopped before it noted that, so every start failed on it. I removed the empty table; BookStack made it again and runs.",
      answer: {
        summary: "BookStack did not start because a step of its update stopped halfway: it had made the table **sort_rules** without noting it, so each start tried again and failed. The table was empty. I removed it, the next start made it whole, and BookStack has run for 3 hours since.",
        understood: "Find out why BookStack does not start since its update and make it start again.",
        findings: [
          { claim: "Each start stops on the table sort_rules, which already exists.", status: "confirmed", steps: [2], quote: "SQLSTATE[42S01]: Base table or view already exists: 1050 Table 'sort_rules' already exists" },
          { claim: "The update's step made the table and stopped before it noted itself: the table is empty, and the step is missing from the list of steps done.", status: "confirmed", steps: [4] },
          { claim: "A full volume is not the cause: config holds 310 MB of its 2 GB.", status: "ruledOut", steps: [3] },
        ],
        affected: ["BookStack"],
        healthy: [{ what: "The pages, books and shelves: the repair touched only the empty table", steps: [4] }],
        options: [
          { title: "Remove the empty table sort_rules", why: "Its own next start then makes it again, whole. The backup from before comes back by itself if BookStack is not healthy after it.", change: "bookstack-direct-fix-8c1d", recommended: true, risk: "medium", effort: "About 2 minutes, a backup first", done: "it starts and stays up" },
        ],
        receipt: { change: "bookstack-direct-fix-8c1d", outcome: "worked" },
        blocks: [
          { id: "crash", component: "LogExcerpt", step: 2, find: "already exists", title: "The end of the last start", read: { operation: "appLogs", params: { name: "bookstack", previous: "true" }, at: at(3 * HOUR + 28 * MIN) } },
          { id: "fix", component: "Change", subject: "bookstack-direct-fix-8c1d" },
        ],
      },
      steps: [
        { at: at(3 * HOUR + 29 * MIN), call: "GET /v0/apps/bookstack" },
        { at: at(3 * HOUR + 28 * MIN), call: "GET /v0/apps/bookstack/logs?previous=true" },
        { at: at(3 * HOUR + 27 * MIN), call: "GET /v0/apps/bookstack/usage" },
        { at: at(3 * HOUR + 21 * MIN), call: "POST /v0/apps/bookstack/database/sql" },
        { at: at(3 * HOUR + 6 * MIN), call: "POST /v0/apps/bookstack/database/sql" },
      ],
      changes: ["bookstack-direct-read-5f2a", "bookstack-direct-fix-8c1d"],
    }),
    task("diagnose-nextcloud-x4mq", "diagnose", "nextcloud", "Succeeded", 22 * MIN, {
      finding: "memory/app-nextcloud",
      requester: { kind: "Operator", name: "operator" },
      input: "nextcloud restarted 4 times in 24 hours",
      result: "Nextcloud runs out of memory when it makes previews. I propose to raise its limit to 1 GB.",
      answer: {
        summary: "Nextcloud was ended four times because it needed more memory than its **512 MB** limit. Raising the limit to **1 GB** stops this; the machine has the room.",
        understood: "Find out why Nextcloud restarted four times since yesterday and what stops it.",
        findings: [
          { claim: "The container was ended for using more than its 512 MB limit (OOMKilled), each time while the preview generator ran.", status: "confirmed", steps: [2, 4], quote: "Last State: Terminated, Reason: OOMKilled, Exit Code: 137" },
          { claim: "The database is not the cause: it answered in under 5 ms during all four restarts.", status: "ruledOut", steps: [5] },
          { claim: "The last update is not the cause: the restarts began two days after it.", status: "ruledOut", steps: [3] },
          { claim: "A user uploaded a few thousand photos on Monday, which the previews are still working through.", status: "suspected" },
        ],
        affected: ["Nextcloud", "Previews of new photos"],
        healthy: [{ what: "Machine m2, with 9 GB of memory free", steps: [6] }, { what: "The other apps on m2" }],
        unchecked: ["The sync clients on people's phones"],
        options: [
          { title: "Raise the memory limit to 1 GB", why: "Covers the measured peak of 700 MB with room to spare. m2 has 9 GB free. Rolls back by itself if the health check fails.", change: "nextcloud-memory-7k2p", recommended: true, risk: "low", effort: "About 2 minutes, Nextcloud restarts once", done: "No restart for a day while previews run" },
          { title: "Make previews at night only", why: "Keeps the limit, but people see no previews of new files until the next morning.", risk: "low", effort: "A minute, no restart", done: "The preview job runs only between 1 and 5 at night" },
        ],
        // The API adds read to each block from its step (E-126).
        blocks: [
          { id: "state", component: "AppState", step: 1, read: { operation: "getApp", params: { name: "nextcloud" }, at: at(21 * MIN + 50_000) } },
          { id: "memory", component: "UsageChart", step: 5, figure: "memory", title: "Memory this week", read: { operation: "appUsage", params: { name: "nextcloud", range: "7d" }, at: at(20 * MIN + 30_000) } },
          { id: "crash", component: "LogExcerpt", step: 4, find: "SIGKILL", title: "The end of the run before", read: { operation: "appLogs", params: { name: "nextcloud", previous: "true" }, at: at(21 * MIN) } },
          { id: "oom", component: "Events", step: 8, find: "out of memory", read: { operation: "appEvents", params: { name: "nextcloud" }, at: at(19 * MIN) } },
          { id: "box", component: "Containers", step: 2, container: "nextcloud", read: { operation: "listPods", params: { name: "nextcloud" }, at: at(21 * MIN + 40_000) } },
        ],
      },
      steps: [
        { at: at(21 * MIN + 50_000), call: "GET /v0/apps/nextcloud" },
        { at: at(21 * MIN + 40_000), call: "GET /v0/apps/nextcloud/pods" },
        { at: at(21 * MIN + 25_000), call: "GET /v0/changes?app=nextcloud" },
        { at: at(21 * MIN), call: "GET /v0/apps/nextcloud/logs?previous=true" },
        { at: at(20 * MIN + 30_000), call: "GET /v0/apps/nextcloud/usage?range=7d" },
        { at: at(20 * MIN), call: "GET /v0/nodes" },
        { at: at(19 * MIN + 30_000), call: "PATCH /v0/apps/nextcloud" },
        { at: at(19 * MIN), call: "GET /v0/apps/nextcloud/events" },
      ],
      changes: ["nextcloud-memory-7k2p"],
    }),
    // A machine ran short of memory: the cell stopped the app that used the
    // most past its request, and the agent recommends one fix (E-601).
    task("diagnose-forgejo-evicted-2c7d", "diagnose", "forgejo", "Succeeded", 9 * MIN, {
      finding: "evicted/app-forgejo",
      requester: { kind: "Operator", name: "cell-operator" },
      input: "Cause: Forgejo was stopped: its machine ran short, found 2026-12-20T09:12:00Z\n\nforgejo-runner-7c9d-k2x8 stopped on m1 at 2026-12-20 09:12 UTC: the machine ran short of memory; runner used 1.8 GB and asked for 256 MB",
      result: "The cell stopped Forgejo's build runner when m1 ran short of memory; it runs again on m2. I propose that it asks for what it uses.",
      answer: {
        summary: "m1 ran short of memory while Forgejo's runner built an image. The runner used **1.8 GB** but asked for **256 MB**, so the cell stopped it first and kept everything else running. It runs again on m2. I propose it asks for **2 GB** and may use up to **3 GB**, so the cell counts it.",
        understood: "Find out why Forgejo was stopped and keep it from happening again.",
        findings: [
          { claim: "The runner used 1.8 GB against the 256 MB it asked for when m1 ran short.", status: "confirmed", steps: [1], quote: "runner used 1.8 GB and asked for 256 MB" },
          { claim: "Forgejo itself, its database and the other apps on m1 kept running.", status: "confirmed", steps: [2] },
          { claim: "A leak is not the cause: its memory falls back after each build.", status: "ruledOut", steps: [3] },
        ],
        affected: ["Builds of Forgejo's repositories, for 4 minutes"],
        healthy: [{ what: "Sign-in, the console and the other apps", steps: [2] }, { what: "m2, with 6 GB unreserved", steps: [4] }],
        options: [
          { title: "Let the runner ask for 2 GB, up to 3 GB", why: "Matches what it used over a week. m2 has 6 GB unreserved, so it fits without a new machine.", change: "forgejo-room-5w3k", recommended: true, risk: "low", effort: "A minute, the runner restarts once", done: "No stop for lack of memory for a week" },
          { title: "Add a machine", why: "Only needed once the cell has no room left for builds.", risk: "low", effort: "A new machine of 8 GB" },
        ],
        blocks: [
          { id: "memory", component: "UsageChart", step: 3, figure: "memory", title: "Memory this week", read: { operation: "appUsage", params: { name: "forgejo", range: "7d" }, at: at(8 * MIN) } },
        ],
      },
      steps: [
        { at: at(9 * MIN), call: "GET /v0/health" },
        { at: at(8 * MIN + 40_000), call: "GET /v0/apps/forgejo" },
        { at: at(8 * MIN), call: "GET /v0/apps/forgejo/usage?range=7d" },
        { at: at(7 * MIN + 30_000), call: "GET /v0/capacity" },
        { at: at(7 * MIN), call: "PATCH /v0/apps/forgejo" },
      ],
      changes: ["forgejo-room-5w3k"],
    }),
    task("diagnose-vaultwarden-vulns-3h9p", "diagnose", "vaultwarden", "Succeeded", 4 * HOUR, {
      finding: "vulns/vaultwarden",
      requester: { kind: "Operator", name: "cell-operator" },
      input: "Cause: Vaultwarden has known vulnerabilities, and an update waits\n\n4 known vulnerabilities, critical or high, have a fix in a newer package; the catalog has version 1.36.1, which the app does not take by itself. getVulnerabilities lists them",
      result: "Vaultwarden runs four serious holes that newer packages fix; version 1.36.1 waits. I propose the update.",
      answer: {
        summary: "Vaultwarden runs **4 serious holes** that newer packages fix, among them one in OpenSSL that lets an attacker **run code during the handshake**. Version **1.36.1** is built on newer packages. I propose the update: it backs up first and goes back by itself if it fails.",
        understood: "Close the serious holes the nightly scan found in Vaultwarden.",
        findings: [
          { claim: "OpenSSL 3.5.1 in the image lets a crafted certificate run code (CVE-2026-44120, critical); 3.5.4 fixes it.", status: "confirmed", steps: [1] },
          { claim: "Vaultwarden 1.36.1 waits in the catalog; the app holds its version, so it does not come by itself.", status: "confirmed", steps: [2] },
          { claim: "Nothing in the log points to an attack so far.", status: "ruledOut", steps: [3] },
        ],
        affected: ["Vaultwarden, for a minute during the update"],
        healthy: [{ what: "The other apps, which do not share its image", steps: [1] }],
        options: [
          { title: "Update Vaultwarden to 1.36.1", why: "A newer version on newer packages; tonight's scan shows whether the holes are gone.", change: "vaultwarden-update-3h9p", recommended: true, risk: "low", effort: "A minute, with a backup first", done: "The next scan shows no critical hole" },
        ],
      },
      steps: [
        { at: at(4 * HOUR + 3 * MIN), call: "GET /v0/vulnerabilities?app=vaultwarden" },
        { at: at(4 * HOUR + 2 * MIN), call: "GET /v0/updates" },
        { at: at(4 * HOUR + MIN), call: "GET /v0/apps/vaultwarden/logs" },
        { at: at(4 * HOUR), call: "PATCH /v0/apps/vaultwarden" },
      ],
      changes: ["vaultwarden-update-3h9p"],
    }),
    // What agents looked into by themselves (E-460): solved overnight, still
    // there, and one at work.
    task("bookstack-diagnose-9b33d1e0", "diagnose", "bookstack", "Succeeded", 6 * HOUR, {
      requester: { kind: "Operator", name: "cell-operator" },
      finding: "restarts/app-bookstack",
      input: "Cause: BookStack restarts again and again, found 2026-12-11T01:40:00Z\n\nbookstack-5c8b9d7f4-q7wzn/bookstack, 31 restarts",
      result: "BookStack ran out of memory while it started. I raised its limit to 512 MB; it has run without a restart since.",
      answer: {
        summary: "BookStack ran out of memory while it started, 31 times. I raised its limit from 256 MB to **512 MB**; it has run without a restart for 5 hours.",
        understood: "Find out why BookStack restarts again and again and stop it.",
        findings: [{ claim: "Each start was ended for using more than its 256 MB limit.", status: "confirmed", steps: [2], quote: "Reason: OOMKilled" }],
        receipt: { change: "bookstack-memory-2m8x", outcome: "worked" },
      },
      steps: [
        { at: at(6 * HOUR - 20_000), call: "GET /v0/apps/bookstack" },
        { at: at(6 * HOUR - 40_000), call: "GET /v0/apps/bookstack/pods" },
        { at: at(6 * HOUR - 60_000), call: "PATCH /v0/apps/bookstack" },
      ],
      changes: ["bookstack-memory-2m8x"],
    }),
    task("memos-diagnose-r7k1", "diagnose", "memos", "Succeeded", DAY + 5 * MIN, {
      requester: { kind: "Operator", name: "cell-operator" },
      input: "Memos does not answer its health check.",
      result: "The restart did not help for long: Memos stopped answering again 20 minutes later. It runs out of memory while it indexes attachments; I proposed a higher limit.",
      answer: {
        summary: "Memos stopped answering again 20 minutes after my restart, so the restart was the wrong fix. It runs out of its 128 MB while it indexes attachments; I proposed 256 MB.",
        understood: "Find out why Memos stops answering and make it answer again.",
        receipt: { change: "memos-restart-9d2e", outcome: "didNotWork" },
      },
      changes: ["memos-restart-9d2e", "memos-memory-4c2a"],
    }),
    task("diagnose-disk-1765411200", "diagnose", "", "Succeeded", 9 * HOUR, {
      requester: { kind: "Operator", name: "cell-operator" },
      finding: "disk/m3",
      input: "Cause: The disk of machine m3 fills up, found 2026-12-10T22:00:00Z\n\nThe disk of machine m3 fills up: 87% of 240 GB used",
      result: "The disk of m3 is 87 % full and has stopped growing. Paperless' documents take most of it.",
      answer: {
        summary: "The disk of m3 is **87 % full** and has stopped growing: Paperless' documents take most of it. Nothing is at risk today. I recommend moving Paperless to m2, which has room.",
        understood: "Find out what fills the disk of m3 and how long the room lasts.",
        findings: [{ claim: "Paperless' volume takes 131 of the 209 GB used.", status: "confirmed", steps: [1] }],
      },
      steps: [{ at: at(9 * HOUR - 20_000), call: "GET /v0/nodes" }, { at: at(9 * HOUR - 40_000), call: "GET /v0/nodes/m3/usage" }],
    }),
    task("outline-diagnose-4c1d77e0", "diagnose", "outline", "Succeeded", 3 * DAY, {
      requester: { kind: "Operator", name: "cell-operator" },
      finding: "cert/app-outline/outline-tls",
      input: "Cause: Certificate outline-tls is not renewed, found 2026-12-08T08:00:00Z\n\noutline-tls expires 2026-12-19 08:12 UTC, in 13 days; cert-manager has not renewed it: no valid A records found for outline.example.com",
      result: "The name outline.example.com has no address any more, so the certificate cannot renew.",
      answer: {
        summary: "The name **outline.example.com** has no address any more, so its certificate cannot renew; people lose the app on 19 December. Only you can set the record at your domain provider: the to-do says how. The cell then renews by itself.",
        understood: "Find out why the certificate of Outline does not renew.",
        findings: [{ claim: "The certificate authority finds no address for outline.example.com.", status: "confirmed", steps: [1], quote: "no valid A records found for outline.example.com" }],
      },
      steps: [{ at: at(3 * DAY - 20_000), call: "GET /v0/health" }, { at: at(3 * DAY - 40_000), call: "GET /v0/apps/outline" }, { at: at(3 * DAY - 50_000), call: "POST /v0/todos" }],
      // What only a person can do (E-461).
      todos: [
        {
          task: "outline-diagnose-4c1d77e0",
          id: 1,
          app: "outline",
          agent: "ops",
          title: "Set the address of outline.example.com",
          why: "Its name leads nowhere, so the certificate cannot renew. On 19 December browsers start to refuse Outline.",
          who: "whoever manages the domain example.com",
          steps: [
            "Sign in at your domain provider and open the DNS settings of `example.com`.",
            "Add a record of type A with the name `outline` and the value `203.0.113.10`.",
            "Save it. It can take an hour until it is known everywhere.",
          ],
          page: "/guide/addresses",
          state: "open",
          note: "outline.example.com still has no address.",
          by: "ops",
          at: at(5 * HOUR),
          createdAt: at(3 * DAY - 50_000),
          checkAt: at(-19 * HOUR),
        },
      ],
    }),
    // It needs to look past its app and asks (E-462).
    task("paperless-ask-scans-k7w2", "ask", "paperless", "Succeeded", 50 * MIN, {
      input: "New scans do not show up in Paperless since this morning.",
      result: "Paperless gets no answer from Nextcloud, where it fetches new scans. I asked for the right to look there.",
      answer: {
        summary: "Paperless itself is fine: it fetches new scans from **Nextcloud** and gets no answer there since 08:40. The cause is in Nextcloud, which I may not read in a task about Paperless, so I asked for that right. I go on once you answered.",
        understood: "Find out why new scans no longer show up in Paperless.",
        findings: [
          { claim: "Paperless runs and takes a scan uploaded by hand.", status: "confirmed", steps: [1] },
          { claim: "Its fetch from Nextcloud times out every five minutes.", status: "confirmed", steps: [2], quote: "nextcloud: read timeout" },
        ],
      },
      steps: [{ at: at(49 * MIN), call: "GET /v0/apps/paperless" }, { at: at(48 * MIN), call: "GET /v0/apps/paperless/logs" }, { at: at(48 * MIN - 9_000), call: "GET /v0/apps/nextcloud/logs" }, { at: at(48 * MIN - 20_000), call: "POST /v0/rights" }],
      rights: [
        {
          task: "paperless-ask-scans-k7w2",
          id: 1,
          agent: "ops",
          tool: "appLogs",
          app: "nextcloud",
          taskApp: "paperless",
          what: "Read the logs of Nextcloud",
          why: "Paperless fetches new scans from Nextcloud and gets no answer since 08:40. Without a look there I can only guess.",
          state: "open",
          askedAt: at(48 * MIN - 20_000),
        },
      ],
    }),
    task("memos-diagnose-77aa10b2", "diagnose", "memos", "Running", 3 * MIN, {
      requester: { kind: "Operator", name: "cell-operator" },
      finding: "backup/app-memos",
      input: "Cause: Memos has no working backup, found 2026-12-11T04:00:00Z\n\nthe last backup failed: volumes: restic: unable to create lock in backend: context deadline exceeded",
      steps: [{ at: at(2 * MIN), call: "GET /v0/apps/memos/backups" }, { at: at(MIN), call: "GET /v0/backup-target" }],
    }),
    task("ask-week-b2rs", "ask", "", "Succeeded", 7 * HOUR, {
      input: "What changed this week?",
      result: "Five changes ran this week. Four went through; the Vaultwarden update rolled back by itself.",
      answer: {
        summary: "Five changes ran this week and four went through. The Vaultwarden update to `1.36.1` **failed its health check and rolled back by itself**; nothing was lost.\n\n- Forgejo: updated to `15.0.11`, healthy since [step 4]\n- Paperless-ngx: restarted once, healthy\n- vaultwarden-update-0e4b: rolled back, `1.36.0` runs again [step 3]",
        understood: "List the changes of the last seven days and say which need a look.",
        findings: [
          { claim: "Forgejo was updated to 15.0.11 and Paperless-ngx restarted; both passed their health checks.", status: "confirmed", steps: [1, 4] },
          { claim: "Vaultwarden 1.36.1 did not pass its health check; version 1.36.0 is back.", status: "confirmed", steps: [1, 3] },
        ],
        blocks: [
          { id: "rollback", component: "Change", step: 3, title: "The update that rolled back", read: { operation: "getChange", params: { name: "vaultwarden-update-0e4b" }, at: at(7 * HOUR - 40_000) } },
          { id: "forgejo", component: "Change", step: 4, read: { operation: "getChange", params: { name: "forgejo-update-3fd8" }, at: at(7 * HOUR - 50_000) } },
        ],
      },
      steps: [
        { at: at(7 * HOUR - 10_000), call: "GET /v0/changes" },
        { at: at(7 * HOUR - 25_000), call: "GET /v0/apps/bookstack" },
        { at: at(7 * HOUR - 40_000), call: "GET /v0/changes/vaultwarden-update-0e4b" },
        { at: at(7 * HOUR - 50_000), call: "GET /v0/changes/forgejo-update-3fd8" },
      ],
    }),
    // Answers that name things of the cell (E-560): the console reads each
    // with the person's rights, and its buttons act as the pages do.
    task("ask-lea-wiki-k2p7", "ask", "", "Succeeded", 20 * MIN, {
      input: "Can Lea get into the wiki?",
      result: "Not yet: BookStack is open to Engineering, and Lea is in Finance.",
      answer: {
        summary: "Not yet. The wiki, BookStack, opens to Engineering, and Lea is in Finance. You can give her access right here.",
        understood: "Check whether Lea Hoffmann can open the wiki.",
        findings: [{ claim: "BookStack is open to the group engineering only; Lea is in finance.", status: "confirmed", steps: [1, 2] }],
        blocks: [
          { id: "lea", component: "Access", subject: "bookstack", person: "lea" },
          { id: "wiki", component: "App", subject: "bookstack" },
        ],
      },
      steps: [
        { at: at(20 * MIN - 10_000), call: "GET /v0/users" },
        { at: at(20 * MIN - 20_000), call: "GET /v0/apps/bookstack/access" },
      ],
    }),
    task("ask-erik-signin-9fqa", "ask", "", "Succeeded", 40 * MIN, {
      input: "Erik says he never got in. Can you help?",
      result: "Erik's invite link ran out before he used it. A new link fixes it.",
      answer: {
        summary: "Erik's invite ran out before he used it, so he never set a password. Send him a new link; it works for a week.",
        understood: "Find out why Erik Sommer cannot sign in and get him in.",
        findings: [{ claim: "Erik's invite expired unused; he has never signed in.", status: "confirmed", steps: [1] }],
        blocks: [
          { id: "link", component: "Password", subject: "erik" },
          { id: "team", component: "People", subject: "engineering" },
        ],
      },
      steps: [{ at: at(40 * MIN - 10_000), call: "GET /v0/users" }],
    }),
    // An auditor's question, answered with the proof to download (E-607).
    task("ask-audit-proof-8kd2", "ask", "", "Succeeded", 70 * MIN, {
      input: "Our customer's auditor wants proof of how we control changes, access and backups for the last quarter.",
      result: "The proof of the quarter is ready to download; fourteen things are worth fixing first.",
      answer: {
        summary: "The quarter's proof is ready: every change with who approved it, the audit log, backups with their restore tests, what broke and when it was over, the access review and the updates. Before you hand it over, fix the failed backup of Memos and turn on a second factor for the two people without one. Download makes the package with a fingerprint the cell keeps.",
        understood: "Gather the audit evidence of the last 90 days for a customer's auditor.",
        findings: [{ claim: "Three of seven parts are complete: the changes, the audit log and the updates. The other four have something to fix first.", status: "confirmed", steps: [1] }],
        blocks: [{ id: "proof", component: "Proof", subject: at(90 * DAY), title: "The last quarter" }],
      },
      steps: [{ at: at(70 * MIN - 10_000), call: `GET /v0/evidence?since=${encodeURIComponent(at(90 * DAY))}` }],
    }),
    task("ask-since-yesterday-4tzc", "ask", "", "Succeeded", 90 * MIN, {
      input: "What changed since yesterday?",
      result: "Forgejo took 15.0.11 overnight and runs well.",
      answer: {
        summary: "One change ran since yesterday: Forgejo took 15.0.11 and passed its checks. If something in it bothers you, Undo puts the old version back.",
        understood: "List what changed in the cell since yesterday.",
        findings: [{ claim: "Forgejo was updated to 15.0.11 and passed its health check.", status: "confirmed", steps: [1] }],
        blocks: [
          { id: "since", component: "Changes", subject: at(30 * HOUR), title: "Since yesterday" },
          { id: "forgejo", component: "Change", subject: "forgejo-update-3fd8" },
          { id: "disk", component: "Storage" },
          { id: "copies", component: "Copies" },
        ],
      },
      steps: [{ at: at(90 * MIN - 10_000), call: "GET /v0/changes" }],
    }),
    // The week before: what each agent did, so a week reads as one.
    ...(
      [
        ["ask", "nextcloud", "How much room do our photos take?", "214 GB, 1.4 GB more each day.", 26, "ops"],
        ["package", "umami", "compose.yaml of the Umami project", "Umami is ready to install.", 28, "packer"],
        ["ask", "", "Did every backup run last night?", "Yes, all of them, and the copy at the second place holds them too.", 31, "backups"],
        ["diagnose", "paperless", "Paperless-ngx answers slowly.", "It indexed 400 new documents. It is fast again since 10:20.", 50, "ops"],
        ["ask", "", "Try a restore of the wiki, please.", "It came up healthy from last night's backup in 4 minutes.", 53, "backups"],
        ["ask", "forgejo", "Who can open Forgejo?", "Engineering, seven people.", 57, "ops"],
        ["ask", "", "Which apps got slower this week?", "None. Outline takes 80 ms longer, which nobody notices.", 74, "ops"],
        ["package", "etherpad", "compose.yaml of the Etherpad project", "Etherpad is ready to install.", 77, "packer"],
        ["diagnose", "forgejo", "Forgejo restarted twice.", "The machine took its updates. Nothing to do.", 98, "ops"],
        ["ask", "memos", "Can we export all memos?", "Yes: under Settings, Export, as Markdown.", 101, "ops"],
        ["ask", "", "How old is the oldest backup?", "14 days. Older ones are gone, as your settings say.", 104, "backups"],
        ["request", "", "Design asks for a whiteboard.", "Excalidraw from the catalog fits and costs nothing.", 122, "ops"],
        ["diagnose", "nextcloud", "Uploads fail on the phone.", "Files over 512 MB were refused. I raised the limit; they go through.", 126, "ops"],
        ["ask", "", "What does our AI cost?", "42 EUR this month, most of it my own work.", 146, "ops"],
      ] as [S["Task"]["kind"], string, string, string, number, string][]
    ).map(([kind, app, input, result, hours, agent], i) =>
      task(`week-${i}`, kind, app, i === 8 ? "Failed" : "Succeeded", hours * HOUR, {
        input,
        result: i === 8 ? "The logs of that night are gone, so I cannot say why." : result,
        assignee: `cell-agent-${agent}.mock`,
        ...(kind === "diagnose" ? { requester: { kind: "Operator" as const, name: "cell-operator" } } : {}),
        answer: i === 8 ? null : { summary: result },
      }),
    ),
    // An agent sets up mail on the company's own domain (E-343).
    task("ask-mail-domain-7hq2", "ask", "", "Succeeded", 3 * HOUR, {
      input: "Our mail should come from newco.example, not the cell's address.",
      result: "Three records are missing at the DNS provider of newco.example; the DKIM record comes first.",
      answer: {
        summary: "The cell's mail server can take **newco.example** once its DNS proves the domain is yours. Add these at your DNS provider, the DKIM record first:\n\n- TXT `mail._domainkey.newco.example`: the DKIM key [step 2]\n- TXT `_dmarc.newco.example`: `v=DMARC1; p=quarantine`\n- MX `newco.example`: `10 mail.localhost`, last\n\nReply once they are set: I check them and propose the switch.",
        understood: "Move the mailboxes and the cell's sender from the cell's domain to newco.example.",
        findings: [
          { claim: "The cell sends from its own mail server today, as cell@localhost.", status: "confirmed", steps: [1] },
          { claim: "DNS does not answer with the DKIM record of newco.example yet, so the switch would be refused.", status: "confirmed", steps: [2], quote: "\"proven\": false" },
        ],
        blocks: [
          { id: "domain", component: "MailServer", step: 2, read: { operation: "getMailDomain", params: { name: "newco.example" }, at: at(3 * HOUR - 20_000) } },
          { id: "now", component: "MailServer", step: 1, read: { operation: "getMail", params: {}, at: at(3 * HOUR - 10_000) } },
        ],
      },
      steps: [
        { at: at(3 * HOUR - 10_000), call: "GET /v0/mail" },
        { at: at(3 * HOUR - 20_000), call: "GET /v0/mail/domain?name=newco.example" },
      ],
    }),
    // Looked up on the web: the pages it read are linked below (E-945).
    task("ask-nextcloud-new-h6tz", "ask", "", "Succeeded", 55 * MIN, {
      input: "What does the new Nextcloud change for us?",
      result: "Mostly faster files and a calmer calendar; nothing you use goes away.",
      answer: {
        summary: "Folders with many files open faster, and the calendar shows shared rooms in one place. Nothing your people use goes away. The update comes tonight by itself, and I look at it afterwards.",
        understood: "You want to know what the next version of Nextcloud changes for your people.",
        sources: [
          { url: "https://docs.nextcloud.com/server/latest/admin_manual/release_notes/index.html", title: "Release notes: Nextcloud administration manual" },
          { url: "https://nextcloud.com/changelog/", title: "Nextcloud changelog" },
        ],
      },
      steps: [
        { at: at(55 * MIN - 10_000), call: "GET /v0/web/search?q=nextcloud+changelog" },
        { at: at(55 * MIN - 20_000), call: "GET /v0/web/page?url=https%3A%2F%2Fnextcloud.com%2Fchangelog%2F" },
      ],
    }),
    // A how-to answered from the guide (E-412): the section as the answer's block.
    task("ask-claude-code-w4nt", "ask", "", "Succeeded", 50 * MIN, {
      input: "How do I connect Claude Code to the cell?",
      result: "Claude Code connects with one command and signs in with your cell account.",
      answer: {
        summary: "Claude Code connects with **one command** in a terminal, then signs in with your cell account in the browser: no key or password to copy. The steps with this cell's address are below. No assistant is signed in with your account yet; this shows it as soon as one is.",
        understood: "Explain how to connect Claude Code to this cell.",
        findings: [
          { claim: "The guide's section Connect your own assistant covers Claude Code, with this cell's address.", status: "confirmed", steps: [1, 2] },
          { claim: "No assistant is signed in with your account yet.", status: "confirmed", steps: [3], quote: '[]' },
        ],
        blocks: [{ id: "guide", component: "Guide", step: 2, read: { operation: "getContextEntry", params: { id: "guide-assistant" }, at: at(50 * MIN - 20_000) } }],
      },
      steps: [
        { at: at(50 * MIN - 10_000), call: "GET /v0/context?q=guide+claude+code" },
        { at: at(50 * MIN - 20_000), call: "GET /v0/context/guide-assistant" },
        { at: at(50 * MIN - 30_000), call: "GET /v0/me/assistants" },
      ],
    }),
    task("ask-nextcloud-slow-2k7v", "ask", "nextcloud", "Succeeded", 41 * DAY, {
      input: "Nextcloud is slow this morning. What is going on?",
      result: "It ran out of memory twice since eight, so it started again each time. I gave it more room, and it has been quick since.",
      changes: ["nextcloud-memory-1x4d"],
      readOnly: true,
      readOnlyWhy: "It ended more than a month ago. You can still read all of it here, but it no longer goes on.",
      replyClosed: true,
    }),
    task("diagnose-paperless-m0vc", "diagnose", "paperless", "Failed", 2 * DAY, {
      requester: { kind: "Operator", name: "operator" },
      input: "paperless does not take new files",
      result: "",
      stopped: { by: "jonas", at: at(2 * DAY - 2 * MIN) },
      steps: [{ at: at(2 * DAY - 30_000), call: "GET /v0/apps/paperless/pods" }],
    }),
    // An agent that went in circles (E-890).
    task("diagnose-outline-q7r2", "diagnose", "outline", "Failed", 3 * HOUR, {
      requester: { kind: "Operator", name: "operator" },
      input: "outline answers slowly since its update",
      result:
        "I stopped because I was going in circles: the same step brought nothing new 8 times in a row. What I found so far is in the steps. Reply with anything that could help me on, or just ask me to try another way.",
      steps: [
        { at: at(3 * HOUR - 30_000), call: "GET /v0/apps/outline" },
        { at: at(3 * HOUR - 60_000), call: "GET /v0/apps/outline/usage" },
      ],
    }),
  ];

  const text = (t: string) => [{ mediaType: "text/plain" as const, text: t }];
  const items: Cell["items"] = {
    "round-20261221": (
      [
        { type: "message", role: "user", parts: text("Task round-20261221: your round through the whole cell. This is the first round in this cell.") },
        { type: "function_call", callId: "w1", name: "listChanges", arguments: "{}" },
        { type: "function_call_output", callId: "w1", output: "[step 4] [14 changes]" },
        { type: "function_call", callId: "w2", name: "answer", arguments: JSON.stringify({ summary: "Your apps run, and every one of them has a backup from last night. One thing will not wait: **the disk of machine m3 is full in about three weeks**, as Paperless-ngx grows by 2 GB a week." }) },
        { type: "function_call_output", callId: "w2", output: "Recorded." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(5 * HOUR - (seq + 1) * 2 * MIN), item })),
    "ask-wiki-lea-c5tn": [
      { seq: 0, at: at(3 * HOUR), item: { type: "message", role: "user", parts: [{ mediaType: "text/plain", text: "Someone who works here asks about wiki." }] } },
      { seq: 1, at: at(3 * HOUR - MIN), item: { type: "function_call", callId: "l1", name: "answer", arguments: JSON.stringify({ summary: "I passed it on, and someone is looking into it right now. I write to you here and by mail as soon as I know more." }) } },
      { seq: 2, at: at(3 * HOUR - MIN), item: { type: "function_call_output", callId: "l1", output: "Recorded." } },
      { seq: 3, at: at(2 * HOUR + MIN), item: { type: "message", role: "user", name: "cell-operator", parts: [{ mediaType: "text/plain", text: "The problem with BookStack: this is what the agent who looked into it says.\n\n<<<\nThe page opens again.\n>>>\n\nTell the person what this means for them." }] } },
      { seq: 4, at: at(2 * HOUR), item: { type: "function_call", callId: "l2", name: "answer", arguments: JSON.stringify({ summary: "The page with the travel costs opens again." }) } },
      { seq: 5, at: at(2 * HOUR), item: { type: "function_call_output", callId: "l2", output: "Recorded." } },
    ],
    "diagnose-nextcloud-x4mq": (
      [
        { type: "message", role: "user", parts: text("Diagnose the app nextcloud. The operator saw: nextcloud restarted 4 times in 24 hours.") },
        { type: "reasoning", text: "Restarts without a change usually mean a failing probe or the memory limit. The pods say which." },
        { type: "function_call", callId: "c1", name: "get_app", arguments: '{"name":"nextcloud"}' },
        { type: "function_call_output", callId: "c1", output: '[step 1] {"name":"nextcloud","phase":"Ready","version":"33.0.2"}' },
        { type: "function_call", callId: "c2", name: "list_pods", arguments: '{"name":"nextcloud"}' },
        { type: "function_call_output", callId: "c2", output: '[step 2] [{"name":"nextcloud-6d9f7c5b8-xk2lp","containers":[{"name":"nextcloud","restarts":4,"lastExit":{"reason":"OOMKilled","exitCode":137}}]}]' },
        { type: "function_call", callId: "c3", name: "list_changes", arguments: '{"app":"nextcloud"}' },
        { type: "function_call_output", callId: "c3", output: "[step 3] [] in the last 14 days" },
        { type: "function_call", callId: "c4", name: "get_logs", arguments: '{"name":"nextcloud","previous":true}' },
        { type: "function_call_output", callId: "c4", output: "[step 4] ... preview:generate-all: 1840 of 3912 files\nKilled" },
        { type: "message", role: "assistant", parts: text("Nextcloud runs out of memory when it makes previews. I propose to raise its limit to 1 GB.") },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(21 * MIN - seq * 9_000), item })),
    "ask-scans-nas-7h3c": (
      [
        { type: "message", role: "user", parts: text("The scanner app cannot reach our NAS. Scans should land in the Scans folder on 192.168.1.20.") },
        { type: "function_call", callId: "n1", name: "getApp", arguments: '{"name":"paperless"}' },
        { type: "function_call_output", callId: "n1", output: '[step 1] {"name":"paperless","phase":"Ready","spec":{"needs":{}}}' },
        { type: "function_call", callId: "n2", name: "appLogs", arguments: '{"name":"paperless"}' },
        { type: "function_call_output", callId: "n2", output: "[step 2] consumer: moving scan_0412.pdf to //192.168.1.20/Scans\nsmb: connect 192.168.1.20:445: i/o timeout" },
        { type: "function_call", callId: "n3", name: "updateApp", arguments: '{"name":"paperless","patch":{"needs":{"outbound":[{"address":"192.168.1.20","port":445,"purpose":"Office file server"}]}}}' },
        { type: "function_call_output", callId: "n3", output: "[step 3] change paperless-nas-7h3c waits for approval" },
        { type: "message", role: "assistant", parts: text("Paperless-ngx may not reach the NAS yet. I propose to let it reach 192.168.1.20 on port 445.") },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(5 * MIN - seq * 20_000), item })),
    "ask-wiki-edit-r2dn": (
      [
        {
          type: "message",
          role: "user",
          parts: [
            ...text("Put the new on-call rota on the wiki page On call."),
            { mediaType: "image/png", text: "", attachment: "f-wiki-shot", name: "on-call-page.png" },
            { mediaType: "text/plain", text: "", attachment: "f-rota", name: "rota-december.txt" },
          ],
        },
        { type: "function_call", callId: "w1", name: "read_page", arguments: '{"server":"wiki","page":"On call"}' },
        { type: "function_call_output", callId: "w1", output: "[step 1] On call: a table of weeks and names, last edited in October." },
        { type: "message", role: "assistant", parts: text("I propose to replace the rota on the wiki page On call. Approve it and I check the page.") },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(9 * MIN - seq * 20_000), item })),
    // Two turns: a question answered with one click, then the next question.
    // The packer on eigen Office: at work, asking, and after a rollback.
    "package-board-k2m1": (
      [
        { type: "message", role: "user", parts: text("Deploy board-q8r1: package app board (a company app) from a pasted Compose file. Write the manifest with setDeployManifest; the platform installs it and tells you how it went.") },
        { type: "message", role: "assistant", parts: text("One service on port 8080. I look for where it keeps its data.") },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(35 * MIN - seq * 15_000), item })),
    "package-office-b7m1": (
      [
        { type: "message", role: "user", parts: text("Deploy office-b7m1: package app office (a company app) from the Compose file compose.yaml of https://github.com/eigen-hq/office. Write the manifest with setDeployManifest; the platform installs it and tells you how it went.") },
        { type: "reasoning", text: "Nine services. Postgres, Valkey and MinIO can become the cell's building blocks; Stalwart, LiveKit and Caddy need a closer look." },
        { type: "function_call", callId: "b1", name: "getDeploy", arguments: '{"name":"office-b7m1"}' },
        { type: "function_call_output", callId: "b1", output: '[step 1] {"name":"office-b7m1","stage":"Build","detected":{"kind":"compose","path":"compose.yaml"}}' },
        { type: "function_call", callId: "b2", name: "listDeployFiles", arguments: '{"name":"office-b7m1","path":"compose.yaml"}' },
        { type: "function_call_output", callId: "b2", output: "[step 2] name: eigen-office\nservices:\n  web:\n    build: ./apps/web\n  ..." },
        { type: "function_call", callId: "b3", name: "listDeployFiles", arguments: '{"name":"office-b7m1","path":".env.example"}' },
        { type: "function_call_output", callId: "b3", output: "[step 3] PUBLIC_URL=\nTZ=\nPOSTGRES_PASSWORD=\n..." },
        { type: "message", role: "assistant", parts: text("The Compose file runs nine services. Postgres, Valkey and MinIO become the cell's database, cache and bucket; Caddy goes, because the cell's proxy serves the app.") },
        { type: "function_call", callId: "b4", name: "listDeployFiles", arguments: '{"name":"office-b7m1","path":"deploy/livekit.yaml"}' },
        { type: "function_call_output", callId: "b4", output: "[step 4] port: 7880\nrtc:\n  tcp_port: 7881\n  udp_port: 7882\n..." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(3 * MIN + 50_000 - seq * 15_000), item })),
    "package-office-q2w9": (
      [
        { type: "message", role: "user", parts: text("Deploy office-q2w9: package app office (a company app) from the Compose file compose.yaml of https://github.com/eigen-hq/office. Write the manifest with setDeployManifest; the platform installs it and tells you how it went.") },
        { type: "reasoning", text: "The api makes the company's mailboxes in Stalwart at its start. The cell has a mail server of its own; two would compete for the domain." },
        { type: "function_call", callId: "q1", name: "getDeploy", arguments: '{"name":"office-q2w9"}' },
        { type: "function_call_output", callId: "q1", output: '[step 1] {"name":"office-q2w9","stage":"Build"}' },
        { type: "function_call", callId: "q2", name: "listDeployFiles", arguments: '{"name":"office-q2w9","path":"compose.yaml"}' },
        { type: "function_call_output", callId: "q2", output: "[step 2] name: eigen-office\nservices: ..." },
        { type: "function_call", callId: "q3", name: "listDeployFiles", arguments: '{"name":"office-q2w9","path":"apps/api/cmd/server/main.go"}' },
        { type: "function_call_output", callId: "q3", output: "[step 3] // The company's mailboxes come from Stalwart's management API. ..." },
        { type: "function_call", callId: "q4", name: "getMail", arguments: "{}" },
        { type: "function_call_output", callId: "q4", output: '[step 4] {"configured":true,"own":true,"domain":"localhost"}' },
        {
          type: "function_call",
          callId: "q5",
          name: "ask",
          arguments: JSON.stringify({
            question: "**eigen Office brings its own mail server, Stalwart.** Shall it keep Stalwart for the company's mailboxes, or use the cell's mail server, which already holds them?",
            options: ["Use the cell's mail server", "Keep its own Stalwart"],
          }),
        },
        { type: "function_call_output", callId: "q5", output: "Asked. The task waits for the reply." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(8 * MIN + 50_000 - seq * 12_000), item })),
    "package-office-r5t8": (
      [
        { type: "message", role: "user", parts: text("Deploy office-r5t8: package app office (a company app) from the Compose file compose.yaml of https://github.com/eigen-hq/office. Write the manifest with setDeployManifest; the platform installs it and tells you how it went.") },
        { type: "function_call", callId: "r1", name: "getDeploy", arguments: '{"name":"office-r5t8"}' },
        { type: "function_call_output", callId: "r1", output: '[step 1] {"name":"office-r5t8","stage":"Build"}' },
        { type: "function_call", callId: "r2", name: "listDeployFiles", arguments: '{"name":"office-r5t8","path":"compose.yaml"}' },
        { type: "function_call_output", callId: "r2", output: "[step 2] name: eigen-office\nservices: ..." },
        { type: "function_call", callId: "r3", name: "setDeployManifest", arguments: '{"name":"office-r5t8","manifest":{"...":"..."}}' },
        { type: "function_call_output", callId: "r3", output: "[step 3] Recorded manifest 1 as change office-r5t8-r0." },
        { type: "function_call", callId: "r4", name: "answer", arguments: JSON.stringify({ summary: "eigen Office is ready to install." }) },
        { type: "function_call_output", callId: "r4", output: "Answered." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(21 * MIN + 40_000 - seq * 10_000), item })),
    "package-office-f4k2": (
      [
        { type: "message", role: "user", parts: text("Deploy office-f4k2: package app office (a company app) from the Compose file compose.yaml of https://github.com/eigen-hq/office. Write the manifest with setDeployManifest; the platform installs it and tells you how it went.") },
        { type: "reasoning", text: "Nine services. The cell's Postgres, cache and bucket replace three of them; Caddy goes." },
        { type: "function_call", callId: "f1", name: "getDeploy", arguments: '{"name":"office-f4k2"}' },
        { type: "function_call_output", callId: "f1", output: '[step 1] {"name":"office-f4k2","stage":"Build"}' },
        { type: "function_call", callId: "f2", name: "listDeployFiles", arguments: '{"name":"office-f4k2","path":"compose.yaml"}' },
        { type: "function_call_output", callId: "f2", output: "[step 2] name: eigen-office\nservices: ..." },
        { type: "function_call", callId: "f3", name: "listDeployFiles", arguments: '{"name":"office-f4k2","path":".env.example"}' },
        { type: "function_call_output", callId: "f3", output: "[step 3] PUBLIC_URL=\n..." },
        { type: "function_call", callId: "f4", name: "setDeployManifest", arguments: '{"name":"office-f4k2","manifest":{"...":"..."}}' },
        { type: "function_call_output", callId: "f4", output: "[step 4] Recorded manifest 1 as change office-f4k2-r0." },
        { type: "message", role: "assistant", parts: text("I wrote the manifest: web, api and collab from the Dockerfiles and Stalwart as it is, with the cell's Postgres, cache, bucket and TURN server. I left out LiveKit, since the cell cannot run a call server of an app's own yet (calls run between the browsers), and the optional rembg and rspamd. It waits for its install.") },
        { type: "message", role: "user", name: "cell-operator", parts: text("Change office-f4k2-r0 rolled back: container api of app office exited with code 1, 4 s after its start, three times.") },
        { type: "reasoning", text: "The api exits at once. Its log says why." },
        { type: "function_call", callId: "f5", name: "appLogs", arguments: '{"name":"office","container":"api","previous":true}' },
        { type: "function_call_output", callId: "f5", output: "[step 5] connected to postgres\nconnected to valkey\nbucket office ready\nmail server: account office: invalid patch: invalid key for object {}\nexit status 1" },
        { type: "function_call", callId: "f6", name: "listDeployFiles", arguments: '{"name":"office-f4k2","path":"apps/api/internal/mail/stalwart.go"}' },
        { type: "function_call_output", callId: "f6", output: '[step 6] body, _ := json.Marshal(map[string]any{"type": "individual", "name": "office", "emails": []string{db.Sender()}}) ...' },
        { type: "function_call", callId: "f7", name: "listDeployFiles", arguments: '{"name":"office-f4k2","path":"deploy/stalwart/config.toml"}' },
        { type: "function_call_output", callId: "f7", output: "[step 7] [authentication.fallback-admin]\nuser = \"admin\" ..." },
        { type: "function_call", callId: "f8", name: "answer", arguments: JSON.stringify({ summary: "eigen Office's api stops right after it starts." }) },
        { type: "function_call_output", callId: "f8", output: "Answered." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(56 * MIN - seq * 130_000), item })),
    "package-plane-h3tz": (
      [
        { type: "message", role: "user", parts: text("Package this Compose file as an app named plane.") },
        { type: "reasoning", text: "Plane needs Postgres, Valkey and object storage. The catalog may already have a package to start from." },
        { type: "function_call", callId: "p1", name: "list_catalog", arguments: "{}" },
        { type: "function_call_output", callId: "p1", output: '[step 1] [{"name":"outline"},{"name":"nextcloud"},{"name":"forgejo"}]' },
        {
          type: "function_call",
          callId: "p2",
          name: "ask",
          arguments: JSON.stringify({ question: "Plane stores its files in object storage. Shall it use the cell's storage, which is backed up, or a folder on its machine?", options: ["The cell's storage", "A folder on its machine"] }),
        },
        { type: "function_call_output", callId: "p2", output: "Asked. The task waits for the reply." },
        { type: "message", role: "user", name: "anna", parts: text("The cell's storage") },
        { type: "function_call", callId: "p3", name: "get_catalog_app", arguments: '{"name":"outline"}' },
        { type: "function_call_output", callId: "p3", output: '[step 2] {"name":"outline","uses":["postgres","valkey","s3"]}' },
        {
          type: "function_call",
          callId: "p4",
          name: "ask",
          arguments: JSON.stringify({
            question: "**The Compose file brings its own Valkey.** Shall Plane use the one the platform runs, which is backed up with the cell, or keep its own?",
            options: ["Use the platform's Valkey", "Keep its own"],
          }),
        },
        { type: "function_call_output", callId: "p4", output: "Asked. The task waits for the reply." },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(40 * MIN - seq * 25_000), item })),
    "ask-jonas-moves-h4td": (
      [
        { type: "message", role: "user", name: "anna", parts: text("Jonas moves from Engineering to Finance.") },
        { type: "function_call", callId: "j1", name: "callOperation", arguments: '{"operation":"changeGroupMembers","path":{"name":"finance"},"body":{"add":["jonas"]}}' },
        { type: "function_call_output", callId: "j1", output: '[step 1] {"steps":[{"outcome":"done","says":"Puts Jonas Keller into Finance"}],"undo":"45"}' },
        { type: "function_call", callId: "j2", name: "callOperation", arguments: '{"operation":"changeGroupMembers","path":{"name":"engineering"},"body":{"remove":["jonas"]}}' },
        { type: "function_call_output", callId: "j2", output: '[step 2] {"steps":[{"outcome":"done","says":"Takes Jonas Keller out of Engineering"}],"undo":"46"}' },
        { type: "message", role: "assistant", parts: text("Jonas is in Finance now and no longer in Engineering. He opens Paperless from his next sign-in on.") },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(26 * HOUR - seq * 12_000), item })),
    // A follow-up the agent works on now.
    "ask-m3-disk-p9wn": (
      [
        { type: "message", role: "user", parts: text("What fills m3?") },
        { type: "function_call", callId: "m1", name: "list_nodes", arguments: "{}" },
        { type: "function_call_output", callId: "m1", output: '[step 1] [{"name":"m3","disk":"91% used"}]' },
        { type: "function_call", callId: "m2", name: "get_node_usage", arguments: '{"node":"m3","range":"7d"}' },
        { type: "function_call_output", callId: "m2", output: "[step 2] app-paperless 38 GB, growing 2 GB a day" },
        {
          type: "function_call",
          callId: "m3",
          name: "answer",
          arguments: JSON.stringify({ summary: "Paperless fills m3: its local backups take 38 GB and grow by 2 GB a day." }),
        },
        { type: "function_call_output", callId: "m3", output: "Answered." },
        { type: "message", role: "user", name: "anna", parts: text("Can you keep only the last 7 backups?") },
        { type: "reasoning", text: "The backup schedule lives on the app. Read it before proposing a retention." },
        { type: "function_call", callId: "m4", name: "get_app", arguments: '{"name":"paperless"}' },
        { type: "function_call_output", callId: "m4", output: '[step 3] {"name":"paperless","backup":{"schedule":"0 2 * * *","keep":0}}' },
        { type: "function_call", callId: "m5", name: "list_backups", arguments: '{"name":"paperless"}' },
      ] satisfies S["TranscriptItem"][]
    ).map((item, seq) => ({ seq, at: at(110_000 - seq * 8_000), item })),
  };

  const notes: S["Note"][] = [
    { id: "n-01", scope: { kind: "cell", name: "" }, kind: "rule", text: "Updates run after 18:00 only; the team works in the apps until then (anna, 2026-11-20).", writerKind: "person", writer: "anna", createdAt: at(9 * DAY) },
    { id: "n-02", scope: { kind: "app", name: "nextcloud" }, kind: "fact", text: "The preview generator peaks near 700 MB (usage of 7 days, step 5 of diagnose-nextcloud-x4mq).", writerKind: "agent", writer: "ops", task: "diagnose-nextcloud-x4mq", createdAt: at(20 * MIN) },
    { id: "n-03", scope: { kind: "app", name: "vaultwarden" }, kind: "fact", text: "1.36.1 fails its health check on this cell: the admin page answers 500 until the config is migrated.", writerKind: "agent", writer: "ops", createdAt: at(5 * DAY) },
    { id: "n-04", scope: { kind: "cell", name: "" }, kind: "fact", text: "m3 is the small machine; do not place new apps there.", writerKind: "person", writer: "jonas", createdAt: at(11 * DAY), retiredAt: at(2 * DAY), retiredBy: "anna" },
    // The company's own words and rules, and what the agents keep about each person (E-558).
    { id: "n-05", scope: { kind: "cell", name: "" }, kind: "word", text: "\"The cloud\" means Files (Nextcloud).", writerKind: "agent", writer: "ops", task: "ask-wiki-edit-r2dn", createdAt: at(6 * DAY) },
    { id: "n-06", scope: { kind: "cell", name: "" }, kind: "rule", text: "Scans in Paperless are never deleted, not even when tidying up.", writerKind: "person", writer: "lea", createdAt: at(16 * DAY) },
    ...(["anna", "paul", "ida", "lea"] as const).flatMap((u, i): S["Note"][] => {
      const n = u[0]!.toUpperCase() + u.slice(1), scope = { kind: "person" as const, name: `id-${u}` }, id = (k: number) => `n-${10 + i * 10 + k}`;
      return [
        { id: id(1), scope, kind: "fact", text: `${n} decides on costs, Jonas on technology.`, writerKind: "person", writer: u, createdAt: at(12 * DAY) },
        { id: id(2), scope, kind: "fact", text: `${n} wants to see what it costs before anything starts.`, writerKind: "agent", writer: "ops", task: "diagnose-nextcloud-x4mq", createdAt: at(4 * DAY) },
        { id: id(3), scope, kind: "fact", text: `${n} reads short answers; details only when asked.`, writerKind: "agent", writer: "ops", createdAt: at(20 * DAY), retiredAt: at(2 * DAY), retiredBy: u },
        { id: id(4), scope, kind: "word", text: `When ${n} says "the basement", it is the machine in the office (m3).`, writerKind: "agent", writer: "ops", task: "ask-wiki-edit-r2dn", createdAt: at(6 * DAY) },
        { id: id(5), scope, kind: "rule", text: `Access to the finance apps is never given without asking ${n} first.`, writerKind: "person", writer: u, createdAt: at(3 * DAY) },
      ];
    }),
  ];

  // What people shared (E-147), newest first; anna is the one signed in.
  const context: Cell["context"] = [
    { id: "7", title: "Restarting Nextcloud during work hours", app: "nextcloud", owner: "anna", readers: ["*"], body: "Restarts only after 18:00: the team edits documents in Nextcloud all day.\nIf it must restart earlier, say so in the team chat ten minutes before.", createdAt: at(2 * HOUR), updatedAt: at(2 * HOUR) },
    { id: "6", title: "Onboarding a new colleague", owner: "jonas", readers: ["*"], reviewBy: day(60), body: "Create the account in Organization, add the department, then send the welcome mail from the template.", ref: `https://outline.${domain}/doc/onboarding`, createdAt: at(3 * DAY), updatedAt: at(DAY) },
    { id: "5", title: "Release checklist for Forgejo", app: "forgejo", owner: "mira", readers: ["group:engineering"], reviewBy: day(-3), body: "Tag from main only. Wait for the backup of the night before. Announce the release in #engineering.", createdAt: at(4 * DAY), updatedAt: at(4 * DAY) },
    { id: "4", title: "Restoring a Paperless document", app: "paperless", owner: "anna", readers: ["group:cell-admins", "user:id-jonas"], body: "Restore the nightly backup next to the app, copy the one document over, then delete the copy.", createdAt: at(6 * DAY), updatedAt: at(6 * DAY) },
    { id: "3", title: "Brand guidelines", owner: "lea", readers: ["*"], ref: `https://outline.${domain}/doc/brand`, createdAt: at(12 * DAY), updatedAt: at(12 * DAY) },
    { id: "2", title: "My notes on the office VPN", owner: "anna", readers: [], body: "The VPN profile lives in Vaultwarden under Office VPN.", createdAt: at(20 * DAY), updatedAt: at(20 * DAY) },
    { id: "1", title: "Travel expenses", app: "outline", owner: "anna", readers: ["*"], externalId: "doc-91", kind: "document", body: "Book trains over flights below 600 km. Hand in receipts within 30 days.", ref: `https://outline.${domain}/doc/doc-91`, createdAt: at(25 * DAY), updatedAt: at(25 * DAY) },
  ];

  const users: S["User"][] = [
    { username: "anna", name: "Anna Weber", email: "anna@example.com", groups: ["cell-admins", "engineering"], active: true, lastLogin: at(2 * HOUR) },
    { username: "jonas", name: "Jonas Keller", email: "jonas@example.com", groups: ["cell-admins", "finance"], active: true, lastLogin: at(DAY) },
    { username: "mira", name: "Mira Schulz", email: "mira@example.com", groups: ["engineering", "paperless-users"], active: true, lastLogin: at(3 * HOUR) },
    { username: "tom", name: "Tom Brandt", email: "tom@example.com", groups: ["engineering"], active: false, lastLogin: at(40 * DAY), deleteAt: at(-12 * DAY) },
    { username: "lea", name: "Lea Hoffmann", email: "lea@example.com", groups: ["finance"], active: true, lastLogin: at(5 * HOUR), leave: { at: new Date(closings().at(-1)!).toISOString(), mailbox: "shared", reader: "mira", by: "jonas" } },
    { username: "paul", name: "Paul Richter", groups: ["cell-viewers"], active: true },
    { username: "nina", name: "Nina Koch", email: "nina@example.com", groups: ["finance"], active: true, invite: { state: "pending", sentAt: at(2 * DAY), expires: at(-5 * DAY), by: "anna" } },
    { username: "erik", name: "Erik Sommer", email: "erik@example.com", groups: ["engineering"], active: true, invite: { state: "expired", sentAt: at(9 * DAY), expires: at(2 * DAY), by: "jonas" } },
    // From outside (E-939): the tax adviser until the books are done, and a designer who has not come yet.
    { username: "carla.neumann", name: "Carla Neumann", email: "carla@neumann-tax.example", groups: ["cell-guests"], guest: true, apps: ["paperless", "nextcloud"], active: true, lastLogin: at(6 * HOUR), leave: { at: new Date(monthEnds().at(-1)!).toISOString(), mailbox: "stays", by: "anna" }, invite: { state: "accepted", sentAt: at(21 * DAY), by: "anna" } },
    { username: "omar.haddad", name: "Omar Haddad", email: "omar@haddad.example", groups: ["cell-guests"], guest: true, apps: ["outline"], active: true, invite: { state: "pending", sentAt: at(DAY), expires: at(-6 * DAY), by: "jonas" } },
    { username: "nightly-export", name: "Nightly export", groups: ["cell-admins"], active: true, machine: true },
  ];
  const groups: S["Group"][] = ["cell-admins", "cell-viewers", "engineering", "finance"].map((name) => ({
    name,
    title: name.replace("cell-", "").replace(/^./, (x) => x.toUpperCase()),
    members: users.filter((u) => u.groups.includes(name)).map((u) => u.username),
    kind: name.startsWith("cell-") ? "group" : "department",
    ...(name.startsWith("cell-") ? { platform: true } : {}),
  }));
  // Mira opens Paperless beside Finance: one person, no group for them (E-1137).
  groups.push({ name: "paperless-users", title: "Mira Schulz", members: ["mira"], kind: "group", app: "paperless" });

  // One healthy pod per app; Nextcloud runs close to its memory limit,
  // Vaultwarden crashes in a loop, Forgejo has two pods, one with a sidecar.
  type Box = S["Pod"]["containers"][number];
  const box = (name: string, image: string, more: Partial<Box> = {}): Box => ({
    name,
    image,
    ready: true,
    restarts: 0,
    state: "running",
    lastExit: null,
    cpuUsed: 0.06,
    memoryUsed: 180 * 1024 ** 2,
    cpuRequest: 0.1,
    cpuLimit: 1,
    memoryRequest: 256 * 1024 ** 2,
    memoryLimit: 512 * 1024 ** 2,
    ...more,
  });
  const pod = (name: string, age: number, containers: Box[], more: Partial<S["Pod"]> = {}): S["Pod"] => ({ name, phase: "Running", createdAt: at(age), containers, ...more });
  const pods: Cell["pods"] = Object.fromEntries(apps.map((a) => [a.name, [pod(`${a.name}-6d9f7c5b8-xk2lp`, 6 * DAY, [box(a.name, `registry.example/${a.name}:${a.version}`)])]]));
  pods.nextcloud = [
    pod("nextcloud-6d9f7c5b8-xk2lp", 3 * HOUR, [
      box("nextcloud", "registry.example/nextcloud:33.0.2", { restarts: 4, lastExit: { reason: "OOMKilled", exitCode: 137, at: at(3 * HOUR) }, cpuUsed: 0.42, memoryUsed: 470 * 1024 ** 2 }),
    ]),
  ];
  pods.vaultwarden = [
    pod("vaultwarden-5c8b9d7f4-q7wzn", 2 * HOUR, [
      box("vaultwarden", "ghcr.io/dani-garcia/vaultwarden:1.36.0", {
        ready: false,
        restarts: 12,
        state: "waiting",
        reason: "CrashLoopBackOff",
        message: "back-off 5m0s restarting failed container=vaultwarden pod=vaultwarden-5c8b9d7f4-q7wzn",
        lastExit: { reason: "Error", exitCode: 1, message: "Error loading config: ADMIN_TOKEN is plain text", at: at(4 * MIN) },
        cpuUsed: undefined,
        memoryUsed: undefined,
      }),
    ]),
  ];
  pods.forgejo = [
    pod("forgejo-7f6d8c9b5-m4trs", 6 * DAY, [
      box("forgejo", "code.forgejo.org/forgejo/forgejo:15.0.11", { cpuUsed: 0.18, memoryUsed: 310 * 1024 ** 2, memoryLimit: 1024 ** 3 }),
      box("metrics", "registry.example/forgejo-exporter:0.4.2", { cpuUsed: 0.004, memoryUsed: 22 * 1024 ** 2, cpuLimit: 0.1, memoryLimit: 64 * 1024 ** 2, memoryRequest: 32 * 1024 ** 2 }),
    ]),
    pod("forgejo-postgresql-0", 6 * DAY, [box("postgresql", "docker.io/bitnami/postgresql:17.6.0", { cpuUsed: 0.03, memoryUsed: 96 * 1024 ** 2, memoryLimit: 256 * 1024 ** 2 })]),
    pod("forgejo-backup-29441205-w8kzt", 5 * HOUR, [box("backup", "registry.example/cell-backup:1.4.0", { ready: false, state: "terminated", reason: "Completed", cpuUsed: undefined, memoryUsed: undefined })], { phase: "Succeeded" }),
  ];

  const events: Cell["events"] = {
    vaultwarden: [
      { type: "Warning", reason: "BackOff", object: "Pod/vaultwarden-5c8b9d7f4-q7wzn", message: "Back-off restarting failed container vaultwarden in pod vaultwarden-5c8b9d7f4-q7wzn_app-vaultwarden(3f1c2b7e-9a41-4c55-8d2f-6b0e1a7c9d33)", count: 48, last: at(40_000) },
      { type: "Warning", reason: "Unhealthy", object: "Pod/vaultwarden-5c8b9d7f4-q7wzn", message: "Readiness probe failed: HTTP probe failed with statuscode: 500", count: 31, last: at(4 * MIN) },
      { type: "Normal", reason: "Pulled", object: "Pod/vaultwarden-5c8b9d7f4-q7wzn", message: 'Container image "ghcr.io/dani-garcia/vaultwarden:1.36.0" already present on machine', count: 13, last: at(4 * MIN + 5_000) },
      { type: "Normal", reason: "Scheduled", object: "Pod/vaultwarden-5c8b9d7f4-q7wzn", message: "Successfully assigned app-vaultwarden/vaultwarden-5c8b9d7f4-q7wzn to m2", count: 1, last: at(2 * HOUR) },
    ],
    forgejo: [{ type: "Normal", reason: "Pulled", object: "Pod/forgejo-7f6d8c9b5-m4trs", message: 'Container image "code.forgejo.org/forgejo/forgejo:15.0.11" already present on machine', count: 1, last: at(6 * DAY) }],
    nextcloud: [
      { type: "Warning", reason: "OOMKilling", object: "Pod/nextcloud-6d9f7c5b8-xk2lp", message: "Memory cgroup out of memory: killed process 2211 (php-fpm)", count: 4, last: at(3 * HOUR) },
      { type: "Normal", reason: "Started", object: "Pod/nextcloud-6d9f7c5b8-xk2lp", message: "Started container nextcloud", count: 5, last: at(3 * HOUR - 20_000) },
    ],
  };

  // Deploys, newest first: one at each point a person meets (E-186).
  const deploy = (name: string, input: S["Deploy"]["input"], stage: S["Deploy"]["stage"], ago: number, steps: [S["Deploy"]["stage"], number, string?][], more: Partial<S["Deploy"]> = {}): S["Deploy"] => ({
    name,
    input,
    requester: { kind: "Human", name: "anna" },
    cancelled: stage === "Cancelled",
    revision: 0,
    stage,
    summary: "",
    manifest: null,
    history: steps.map(([s, a, note]) => ({ stage: s, at: at(a), ...(note ? { note } : {}) })),
    createdAt: at(ago),
    credentials: [],
    ...more,
  });
  const office = { kind: "git" as const, url: OFFICE_REPO, ref: "main" };
  const officeRead = (name: string): Partial<S["Deploy"]> => ({
    proposedName: "office",
    detected: { kind: "compose", path: "compose.yaml", services: (officeScan.services ?? []).map((x) => x.name), platforms: ["linux/amd64", "linux/arm64"], scan: officeScan },
    commit: "e41c09b7a2",
    source: `sources/${name}@sha256:9e1c44d0`,
    found: officeFound,
  });
  const started = (name: string, ago: number, mode: "company" | "personal" = "company") => ({ by: "anna", at: at(ago), name, mode, ...(mode === "personal" ? { owner: "lea" } : {}) });
  const deploys = [
    // Lea's own app, started from the office: what it reaches waits for her (E-500).
    deploy("campaign-p4z8", { kind: "git", url: "https://github.com/lea-tools/campaign-board", ref: "main" }, "WaitingForYou", 4 * MIN, [["Reading", 4 * MIN], ["Understood", 3 * MIN], ["Build", 3 * MIN - 10_000], ["WaitingForYou", MIN, "App campaign-board wants to reach the internet and the company's AI models."]], {
      requester: { kind: "Human", name: "lea" },
      summary: "App campaign-board wants to reach the internet and the company's AI models.",
      question: "It wants to reach the internet and the company's AI models. Allow it?",
      asks: [
        { key: "internet", text: "the internet (\"posts the campaign plan to our newsletter tool\")" },
        { key: "models", text: "the company's AI models" },
      ],
      proposedName: "campaign-board",
      detected: { kind: "language", path: "package.json", port: 3000 },
      start: { by: "lea", at: at(3 * MIN), name: "campaign-board", mode: "personal", owner: "lea", assistant: true },
    }),
    // Two more of Lea's: one waits for a key only she knows, one failed.
    deploy("mood-k3d9", { kind: "git", url: "https://github.com/lea-tools/mood-board", ref: "main" }, "WaitingForYou", 9 * MIN, [["Reading", 9 * MIN], ["Understood", 8 * MIN], ["Build", 8 * MIN - 10_000], ["WaitingForYou", 2 * MIN, "App mood-board needs credentials only you know."]], {
      requester: { kind: "Human", name: "lea" },
      summary: "App mood-board needs credentials only you know.",
      question: "Enter the credentials app mood-board needs: UNSPLASH_KEY.",
      credentials: [{ name: "UNSPLASH_KEY", description: "Access key of your Unsplash account, for the pictures on the board" }],
      proposedName: "mood-board",
      detected: { kind: "language", path: "package.json", port: 3000 },
      start: { by: "lea", at: at(8 * MIN), name: "mood-board", mode: "personal", owner: "lea", assistant: true },
    }),
    deploy("tally-q8n2", { kind: "git", url: "https://github.com/lea-tools/tally", ref: "main" }, "Failed", 3 * HOUR, [["Reading", 3 * HOUR], ["Understood", 3 * HOUR - MIN], ["Build", 3 * HOUR - 2 * MIN], ["Failed", 3 * HOUR - 6 * MIN, "The build failed."]], {
      requester: { kind: "Human", name: "lea" },
      summary: "The build of tally failed. Its install step could not find package left-pad-ui 9.0.0 on npm. Fix the version in package.json, push it, then try again.",
      proposedName: "tally",
      detected: { kind: "language", path: "package.json", port: 3000 },
      start: { by: "lea", at: at(3 * HOUR - MIN), name: "tally", mode: "personal", owner: "lea", assistant: true },
    }),
    // Stopped at a malicious package before its build (E-463).
    deploy("tickets-m4w2", { kind: "git", url: "https://github.com/example/tickets", ref: "main" }, "WaitingForYou", 7 * MIN, [["Reading", 7 * MIN], ["Understood", 6 * MIN], ["WaitingForYou", 6 * MIN - 5_000, "Stopped before it is installed: it brings the known malicious package colour-logger-demo 2.1.4 (npm)."]], {
      summary: "Stopped before it is installed: it brings the known malicious package colour-logger-demo 2.1.4 (npm).",
      proposedName: "tickets",
      detected: {
        kind: "dockerfile", path: "Dockerfile", port: 3000,
        scan: { files: [{ path: "Dockerfile", kind: "dockerfile", images: ["node:24-alpine"] }, { path: "package.json", kind: "language" }, { path: "package-lock.json", kind: "language" }, { path: "src/log.js", kind: "language" }] },
      },
      commit: "4be19c07d2",
      source: "sources/tickets-m4w2@sha256:1c9a",
      start: started("tickets", 6 * MIN),
      malware: checked(412, { at: at(6 * MIN), index: at(7 * HOUR), found: [badLogger(["package.json", "package-lock.json"])], open: 1, held: true }),
    }),
    deploy("polls-h2v7", { kind: "git", url: "https://github.com/example/polls", ref: "main" }, "Ready", 12 * DAY, [["Reading", 12 * DAY], ["Understood", 12 * DAY - MIN], ["Build", 12 * DAY - 2 * MIN], ["Start", 12 * DAY - 4 * MIN], ["Check", 12 * DAY - 5 * MIN], ["Ready", 12 * DAY - 6 * MIN]], {
      summary: "A Dockerfile that listens on port 3000.",
      detected: { kind: "dockerfile", path: "Dockerfile", port: 3000 },
      commit: "c71d0e4a11",
      image: "registry.cell-system/apps/polls@sha256:c71d0e4",
      start: started("polls", 12 * DAY - MIN),
      app: "polls",
      appUID: "uid-polls",
      url: `https://polls.${domain}`,
      revision: 1,
      malware: checked(388, { at: at(12 * DAY), index: at(12 * DAY + 5 * HOUR) }),
    }),
    // Its next release, tagged before its image was built (E-637).
    deploy("polls-r8k1", { kind: "git", url: "https://github.com/example/polls", ref: "v1.4.0" }, "Reading", 6 * MIN, [["Reading", 6 * MIN]], {
      summary: "Waits for the image ghcr.io/example/polls:1.4.0 to be built: its registry does not have it yet.",
      awaitsImage: "ghcr.io/example/polls:1.4.0",
      requester: { kind: "Operator", name: "commit watch" },
      commit: "5be1f09c22",
      start: { ...started("polls", 6 * MIN), follows: "polls-h2v7", appUID: "uid-polls" },
      updates: { follow: "releases", since: "v1.4.0" },
    }),
    // Its build waits for memory on the first machine (E-912).
    deploy("survey-n5c2", { kind: "git", url: "https://github.com/example/survey", ref: "main" }, "Build", 14 * MIN, [["Reading", 14 * MIN], ["Understood", 13 * MIN], ["Build", 13 * MIN - 10_000, "The platform builds the image of survey."]], {
      summary: "It waits for memory: this step needs 512 MB for a while on the first machine, which has less than that free. It goes on by itself as soon as there is room; pausing an app nobody needs right now makes some.",
      waitsFor: "no-room",
      proposedName: "survey",
      detected: { kind: "dockerfile", path: "Dockerfile", port: 3000 },
      commit: "71fa03bd15",
      source: "sources/survey-n5c2@sha256:71fa",
      start: started("survey", 13 * MIN),
    }),
    // eigen Office, the company's own office suite, at each point a person meets.
    deploy("office-b7m1", office, "Build", 5 * MIN, [["Reading", 5 * MIN], ["Understood", 5 * MIN - 20_000], ["Build", 4 * MIN, "The packer reads the Compose file."]], {
      ...officeRead("office-b7m1"),
      start: started("office", 4 * MIN + 10_000),
      task: "package-office-b7m1",
      summary: "The packer works on it.",
    }),
    deploy("office-q2w9", office, "WaitingForYou", 10 * MIN, [["Reading", 10 * MIN], ["Understood", 10 * MIN - 20_000], ["Build", 9 * MIN, "The packer reads the Compose file."], ["WaitingForYou", 6 * MIN, "The packer asks you something."]], {
      ...officeRead("office-q2w9"),
      start: started("office", 9 * MIN + 10_000),
      task: "package-office-q2w9",
      summary: "The packer asks you something.",
      question: "**eigen Office brings its own mail server, Stalwart.** Shall it keep Stalwart for the company's mailboxes, or use the cell's mail server, which already holds them?",
    }),
    deploy("office-r5t8", office, "WaitingForApproval", 24 * MIN, [["Reading", 24 * MIN], ["Understood", 24 * MIN - 20_000], ["Build", 23 * MIN, "The packer reads the Compose file."], ["WaitingForApproval", 19 * MIN, "App office is ready to install."]], {
      ...officeRead("office-r5t8"),
      start: started("office", 23 * MIN + 10_000),
      task: "package-office-r5t8",
      change: "office-r5t8-r0",
      revision: 1,
      services: officeServices,
      malware: checked(2318, { at: at(20 * MIN), index: at(7 * HOUR) }),
      summary: "App office is ready to install: look at what it gets, then install it.",
    }),
    deploy("office-f4k2", office, "Failed", 58 * MIN, [
      ["Reading", 58 * MIN],
      ["Understood", 57 * MIN],
      ["Build", 56 * MIN, "The packer reads the Compose file."],
      ["WaitingForApproval", 42 * MIN, "App office is ready to install."],
      ["Start", 39 * MIN, "Change office-f4k2-r0 installs it."],
      ["Check", 37 * MIN, "The platform waits for the app to answer."],
      ["Build", 33 * MIN, "Change office-f4k2-r0 ended RolledBack: the packer works on the next manifest."],
      ["Failed", 12 * MIN, "The packer found no way to make it run: eigen Office's api stops at its start: mail server: account office: invalid patch: invalid key for object {}. I can't make Stalwart take the account with a manifest alone."],
    ], {
      ...officeRead("office-f4k2"),
      start: started("office", 57 * MIN),
      task: "package-office-f4k2",
      change: "office-f4k2-r0",
      revision: 1,
      services: officeServices,
      image: "registry.cell-system/apps/office-api@sha256:7c2e91f0",
      summary: "The packer found no way to make it run: eigen Office's api stops at its start: mail server: account office: invalid patch: invalid key for object {}. I can't make Stalwart take the account with a manifest alone.",
    }),
    deploy("crm-p4d9", { kind: "upload", file: "crm.zip" }, "Understood", 3 * MIN, [["Reading", 3 * MIN], ["Understood", 2 * MIN]], {
      summary: "A Node.js app with a Dockerfile that listens on port 3000.",
      proposedName: "crm",
      detected: {
        kind: "dockerfile",
        path: "Dockerfile",
        port: 3000,
        platforms: ["linux/amd64", "linux/arm64"],
        scan: {
          files: [
            { path: ".env.example", kind: "env" },
            { path: "AGENTS.md", kind: "docs" },
            { path: "Dockerfile", kind: "dockerfile" },
            { path: "README.md", kind: "docs" },
            { path: "apps/api/package.json", kind: "language" },
            { path: "deploy/docker-compose.yml", kind: "compose" },
            { path: "deploy/docker-compose.proxy.yml", kind: "compose" },
          ],
          services: [
            { file: "deploy/docker-compose.yml", name: "crm", build: ".", ports: ["3000"], volumes: ["crm-data:/data"], dependsOn: ["postgres"] },
            { file: "deploy/docker-compose.yml", name: "livekit", image: "livekit/livekit-server:v1.13.11", ports: ["7881", "7882/udp"] },
            { file: "deploy/docker-compose.yml", name: "postgres", image: "postgres:17-bookworm", volumes: ["postgres-data:/var/lib/postgresql/data"] },
            // A variant behind a proxy names crm again (E-410: one service each).
            { file: "deploy/docker-compose.proxy.yml", name: "caddy", image: "caddy:2", ports: ["80", "443"], dependsOn: ["crm"] },
            { file: "deploy/docker-compose.proxy.yml", name: "crm", build: ".", dependsOn: ["postgres", "livekit"] },
          ],
          variables: [
            { name: "CRM_SECRET", class: "secret", from: [".env.example"] },
            { name: "CRM_URL", class: "url", example: "http://localhost:3000", from: [".env.example"] },
            { name: "DATA_DIR", class: "setting", example: "/data", from: [".env.example"] },
            { name: "GOOGLE_CLIENT_ID", class: "credential", from: [".env.example"] },
            { name: "GOOGLE_CLIENT_SECRET", class: "credential", from: [".env.example"] },
            { name: "OIDC_ISSUER", class: "login", from: [".env.example"] },
            { name: "PORT", class: "port", example: "3000", from: [".env.example"] },
            { name: "DATABASE_URL", class: "database", from: ["deploy/docker-compose.yml"] },
            { name: "LIVEKIT_API_KEY", class: "secret", from: ["deploy/docker-compose.yml"] },
            { name: "POSTGRES_PASSWORD", class: "database", required: true, from: ["deploy/docker-compose.yml"] },
          ],
          needs: ["oidc", "postgres"],
        },
      },
      source: "sources/crm-p4d9@sha256:5e1a",
    }),
    deploy("huddle-c3n8", { kind: "image", url: "ghcr.io/example/huddle:3.1" }, "Understood", 6 * MIN, [["Reading", 6 * MIN], ["Understood", 5 * MIN]], {
      summary: "An image for video calls that listens on port 8080 and on UDP 3478 for its media.",
      proposedName: "huddle",
      detected: { kind: "image", port: 8080, platforms: ["linux/amd64", "linux/arm64"] },
      image: "ghcr.io/example/huddle@sha256:3c1e",
      found: {
        database: { use: true },
        cache: { use: false },
        turn: { use: true },
        models: { use: false },
        login: "proxy",
        ports: [{ port: 7882, protocol: "UDP", description: "Media of the calls" }],
        storage: [{ path: "/data", size: "5Gi" }],
        settings: [{ name: "TZ", value: "Europe/Berlin" }],
      },
    }),
    deploy("wiki-x7k2", { kind: "git", url: "https://codeberg.org/team/wiki", ref: "main" }, "WaitingForYou", 25 * MIN, [["Reading", 25 * MIN], ["Understood", 24 * MIN], ["Build", 22 * MIN], ["WaitingForYou", 14 * MIN, "The manifest asks for 2 credentials."]], {
      summary: "A Go wiki with a manifest in the repository; it sends mail and reads an issue tracker.",
      question: "Enter the credentials app wiki needs: MAIL_PASSWORD, TRACKER_TOKEN.",
      proposedName: "wiki",
      detected: { kind: "manifest", path: "deploy/app.yaml", port: 8080 },
      commit: "9c4e2a1f7b",
      image: "registry.cell-system/apps/wiki@sha256:0b7d",
      start: started("wiki", 23 * MIN),
      revision: 1,
      credentials: [
        { name: "MAIL_PASSWORD", description: "Password of the mailbox the wiki sends from.", set: false },
        { name: "TRACKER_TOKEN", description: "API token of the issue tracker, read only.", set: false },
        { name: "SIGNING_KEY", set: true },
      ],
    }),
    deploy("shop-k1w5", { kind: "compose", text: "services:\n  shop:\n    image: ghcr.io/example/shop:1.9\n  db:\n    image: postgres:17\n  worker:\n    image: ghcr.io/example/shop:1.9\n" }, "Understood", 9 * MIN, [["Reading", 9 * MIN], ["Understood", 8 * MIN]], {
      summary: "A Compose file with a web service, a worker and its own Postgres; Packer turns it into a manifest.",
      proposedName: "shop",
      detected: { kind: "compose", path: "compose.yaml", services: ["shop", "db", "worker"] },
    }),
    deploy("board-q8r1", { kind: "compose", text: "services:\n  board:\n    image: ghcr.io/example/board:2.4\n    ports: [\"8080:8080\"]\n" }, "Build", 40 * MIN, [["Reading", 40 * MIN], ["Understood", 39 * MIN], ["Build", 35 * MIN]], {
      summary: "A Compose file with one service; Packer turns it into a manifest.",
      detected: { kind: "compose", path: "compose.yaml", services: ["board"] },
      start: started("board", 36 * MIN),
      task: "package-board-k2m1",
    }),
    deploy("notes-z9v3", { kind: "git", url: "https://github.com/example/notes" }, "Failed", 3 * HOUR, [["Reading", 3 * HOUR], ["Understood", 3 * HOUR - MIN], ["Build", 3 * HOUR - 2 * MIN], ["Failed", 3 * HOUR - 6 * MIN, "npm ci needs a package-lock.json; the repository has none."]], {
      summary: "The build failed: npm ci needs a package-lock.json; the repository has none.",
      detected: { kind: "language", path: "package.json" },
      commit: "51b0d3e2aa",
      start: started("notes", 3 * HOUR - MIN),
    }),
    // A person's own tool that asks for the internet before it runs (E-491).
    deploy("campaign-w2h6", { kind: "upload", file: "campaign-planner.zip" }, "WaitingForYou", 4 * MIN, [["Reading", 4 * MIN], ["Understood", 4 * MIN], ["Build", 3 * MIN], ["WaitingForYou", MIN]], {
      summary: "App campaign wants to reach the internet, the company's AI models and any server on the internet on port 993.",
      question: "It wants to reach the internet, the company's AI models and any server on the internet on port 993. Allow it?",
      asks: [
        { key: "internet", text: "the internet" },
        { key: "models", text: "the company's AI models" },
        { key: "outbound:993/TCP", text: 'any server on the internet on port 993 (it says: "the mailbox of the newsletter")' },
      ],
      detected: { kind: "language", path: "package.json", port: 3000 },
      image: "registry.cell-system/apps/campaign@sha256:51aa",
      start: started("campaign", 4 * MIN, "personal"),
      revision: 1,
    }),
    deploy("filebox-p4d7", { kind: "git", url: "https://github.com/example/filebox" }, "Failed", 50 * MIN, [["Reading", 50 * MIN], ["Understood", 49 * MIN], ["Build", 48 * MIN], ["Start", 46 * MIN], ["Check", 45 * MIN], ["Failed", 42 * MIN, "The app needs something of the machine that own apps do not get, as they run in a sandbox (\"/dev/fuse: not permitted\"). An admin can run this one as a company app."]], {
      summary: "The app needs something of the machine that own apps do not get, as they run in a sandbox (\"/dev/fuse: not permitted\"). An admin can run this one as a company app.",
      detected: { kind: "dockerfile", path: "Dockerfile", port: 8080 },
      commit: "7be20c114d",
      image: "registry.cell-system/apps/filebox@sha256:77c1",
      start: started("filebox", 49 * MIN, "personal"),
      app: "filebox",
      appUID: "uid-filebox",
      revision: 1,
    }),
    deploy("standup-a1b2", { kind: "git", url: "https://github.com/lea/standup", ref: "main" }, "Ready", 2 * DAY, [["Reading", 2 * DAY], ["Understood", 2 * DAY - MIN], ["Build", 2 * DAY - 2 * MIN], ["Start", 2 * DAY - 3 * MIN], ["Check", 2 * DAY - 4 * MIN], ["Ready", 2 * DAY - 5 * MIN]], {
      summary: "A Dockerfile that listens on port 8000.",
      detected: { kind: "dockerfile", path: "Dockerfile", port: 8000 },
      commit: "9c1e4a7b20",
      image: "registry.cell-system/lea/standup@sha256:a41f9c2",
      updates: { follow: "releases", since: "v1.3.0" },
      start: started("standup", 2 * DAY - MIN, "personal"),
      app: "standup",
      appUID: "uid-standup",
      url: `https://standup.${domain}`,
      revision: 1,
    }),
    deploy("handbook-k3m9", { kind: "git", url: "https://codeberg.org/team/handbook", ref: "main" }, "Ready", 3 * HOUR, [["Reading", 3 * HOUR], ["Understood", 3 * HOUR - MIN], ["Build", 3 * HOUR - 2 * MIN], ["Start", 3 * HOUR - 4 * MIN], ["Check", 3 * HOUR - 5 * MIN], ["Ready", 3 * HOUR - 6 * MIN]], {
      summary: "A Dockerfile that listens on port 3000.",
      detected: {
        kind: "dockerfile",
        path: "Dockerfile",
        port: 3000,
        scan: {
          files: [{ path: "Dockerfile", kind: "dockerfile", images: ["node:24-alpine"] }, { path: "compose.yaml", kind: "compose" }],
          services: [
            { file: "compose.yaml", name: "caddy", image: "caddy:2", ports: ["80:80", "443:443"], dependsOn: ["handbook"] },
            { file: "compose.yaml", name: "handbook", build: ".", dependsOn: ["postgres"] },
            { file: "compose.yaml", name: "postgres", image: "postgres:17", volumes: ["db:/var/lib/postgresql/data"] },
          ],
        },
      },
      // All of it runs (E-414): the build in the app, the rest from the cell.
      services: [
        { name: "caddy", image: "caddy:2", runs: "cell", by: "entrance" },
        { name: "handbook", build: ".", runs: "app" },
        { name: "postgres", image: "postgres:17", runs: "cell", by: "database" },
      ],
      commit: "3f7d2e1a90",
      image: "registry.cell-system/apps/handbook@sha256:3f7d2e1",
      updates: { follow: "commits", apply: "apply" },
      start: started("handbook", 3 * HOUR - MIN),
      app: "handbook",
      appUID: "uid-handbook",
      url: `https://handbook.${domain}`,
      revision: 1,
    }),
    deploy("outline-r5t1", { kind: "image", url: "docker.io/outlinewiki/outline:1.4.0" }, "Ready", 9 * DAY, [["Reading", 9 * DAY], ["Understood", 9 * DAY - MIN], ["WaitingForApproval", 9 * DAY - 2 * MIN], ["Start", 8 * DAY], ["Check", 8 * DAY - MIN], ["Ready", 8 * DAY - 2 * MIN]], {
      summary: "An image that listens on port 3000.",
      detected: { kind: "image", port: 3000, platforms: ["linux/amd64", "linux/arm64"] },
      image: "docker.io/outlinewiki/outline@sha256:77c2",
      start: started("outline", 9 * DAY - MIN),
      app: "outline",
      appUID: "uid-outline",
      url: `https://outline.${domain}`,
      revision: 1,
    }),
  ];

  // What the sensor saw the apps do while they ran (E-516): one cut off,
  // one Ops could not judge, one it looks at now, and some sorted out.
  const alert = (name: string, a: string, title: string, rule: S["SensorRule"], ago: number, more: Partial<S["Alert"]>): S["Alert"] => ({
    name, app: a, title, rule, text: sensorText[rule], program: "/bin/sh", sandboxed: false, count: 1, firstAt: at(ago), lastAt: at(ago), state: "sorting", task: name, ...more,
  });
  const sensorText: Record<S["SensorRule"], S["Alert"]["text"]> = {
    miner: { short: "mined a cryptocurrency", did: "The app ran a cryptocurrency miner, or a program with a mining pool's address in its command line.", why: "No app mines for its work: someone who got into it uses the cell's machines for their own profit." },
    "reverse-shell": { short: "handed a command line to a connection", did: "The app started a command line whose input and output go to a network connection.", why: "That is how someone outside takes over an app: a command line reached from outside lets them run anything in it." },
    secrets: { short: "read the system's password file", did: "A program in the app read the file of the system's password hashes.", why: "No app reads it for its work: someone who got in looks for passwords to reach further." },
    shell: { short: "started a command line", did: "The app started a command line.", why: "Many apps start one for their work, and someone who got into an app does too. Ops sorts it out first." },
    "fan-out": { short: "reached very many servers at once", did: "The app reached more servers on the internet within a minute than the cell allows.", why: "An app at its work talks to a handful. So many at once are a scan or an attack on others, which someone who got into it runs from here." },
    "new-program": { short: "ran a program it did not bring", did: "The app ran a program that is not part of what it was installed with: one written while it ran.", why: "Some apps download plugins, and someone who got into an app brings their tools the same way. Ops sorts it out first." },
  };
  const sensor: S["Sensor"] = {
    machines: 0,
    watched: 0,
    alerts: [
      alert("paperless-shell-2a7c9e10-1797043980", "paperless", "Paperless-ngx", "shell", MIN, { command: "sh -c unpaper --overwrite /tmp/ocr/page-3.pnm", parent: "celery", pod: "paperless-6c8f9d7b5-k2x8q" }),
      alert("habits-reverse-shell-6b0d2f1a-1797041520", "habits", "Habits", "reverse-shell", 47 * MIN, {
        command: "sh -i", parent: "node", connection: "203.0.113.77:4444", sandboxed: true, pod: "habits-7f6d8c9b4-q8r2m", state: "cut", verdict: "malicious", reason: habitsSorted,
        sortedAt: at(43 * MIN), cut: "habits-sensor-1797041520", toldAt: at(43 * MIN),
      }),
      alert("huddle-new-program-91c2e7d4-1797039000", "huddle", "Huddle", "new-program", 3 * HOUR, {
        program: "/tmp/.cache/kworkerd", command: "/tmp/.cache/kworkerd -B --quiet", parent: "sh", sandboxed: true, pod: "huddle-5b9c7d6f8-x4n7p", count: 4, firstAt: at(3 * HOUR), lastAt: at(2 * HOUR),
        state: "unsure", verdict: "unsure", reason: huddleSorted, sortedAt: at(3 * HOUR - 2 * MIN), toldAt: at(3 * HOUR - 2 * MIN),
      }),
      alert("nextcloud-shell-8d3e5a71-1797010000", "nextcloud", "Nextcloud", "shell", 9 * HOUR, {
        command: "sh -c php -f /var/www/html/cron.php", parent: "busybox", pod: "nextcloud-7c9d8f6b5-m3k8w", count: 106, firstAt: at(9 * HOUR), lastAt: at(4 * MIN),
        state: "harmless", verdict: "harmless", reason: "Nextcloud runs its background jobs through a shell every five minutes, as its documentation describes; this is the same cron.php each time.", sortedAt: at(9 * HOUR - 3 * MIN),
      }),
      alert("bookstack-secrets-c41f0b29-1796980000", "bookstack", "BookStack", "secrets", 2 * DAY, {
        program: "/bin/cat", command: "cat /etc/shadow", parent: "bash", file: "/etc/shadow", pod: "bookstack-6d8c7b9f4-p2w6t",
        state: "back", verdict: "harmless", reason: "The command came from an admin's debugging session in the app's container, at the time of the change that fixed its mail settings.", sortedAt: at(2 * DAY - 4 * MIN), cut: "bookstack-sensor-1796980000", toldAt: at(2 * DAY - 10 * MIN),
      }),
      alert("forgejo-shell-5e2b8c40-1796900000", "forgejo", "Forgejo", "shell", 3 * DAY, {
        command: "sh -c git-receive-pack '/data/git/repositories/lea/site.git'", parent: "forgejo", pod: "forgejo-0", count: 31, lastAt: at(25 * MIN),
        state: "allowed", verdict: "harmless", reason: "Forgejo runs git through a shell for every push; this push went to the repository lea/site.", sortedAt: at(3 * DAY - 2 * MIN),
      }),
    ],
    allowed: [{ app: "forgejo", title: "Forgejo", rules: ["shell"] }],
  };
  // Two apps removed since: one left its data in the cell, one took it along.
  sensor.alerts.push(
    alert("kanboard-shell-3c9a1d77-1796800000", "kanboard", "kanboard", "shell", 5 * DAY, { command: "sh -c id; uname -a", parent: "php-fpm", state: "left", verdict: "unsure", reason: "The command only asks who it runs as, which attackers do first and some health checks do too. Nothing in the log tells which it was.", sortedAt: at(5 * DAY - 2 * MIN), toldAt: at(5 * DAY - 2 * MIN) }),
    alert("ghost-new-program-77d0e2b1-1796700000", "ghost", "ghost", "new-program", 7 * DAY, { program: "/tmp/convert", parent: "node", state: "removed", verdict: "unsure", reason: "The program is not part of the app's image and nothing says where it came from.", sortedAt: at(7 * DAY - 2 * MIN), toldAt: at(7 * DAY - 2 * MIN) }),
  );

  return {
    purposes: {},
    sensor,
    quarantine: {
      scanner: {
        mode: "auto", phase: "on", since: at(9 * DAY), checking: true, apps: [{ app: "nextcloud", title: "Nextcloud" }], mail: true, need: 1132 * 1024 ** 2,
        engine: "ClamAV 1.5.5", signatures: "28208", signaturesAt: at(5 * HOUR), old: false, maxBytes: 100 * 1024 ** 2,
      },
      // Made-up names: the fingerprints are no real malware's.
      finds: [
        {
          id: "k3v9", kind: "file", app: "nextcloud", title: "Nextcloud", source: "10.42.1.17", path: "Offers 2026/price-list-calculator.xlsm", user: "lea", size: 214_512, state: "held", at: at(38 * MIN), last: at(31 * MIN), times: 3, kept: true, engine: "ClamAV 1.5.5/28208",
          files: [{ name: "price-list-calculator.xlsm", sha256: "5f1d7c0e9a3b4c62d8e1f07a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1e0f9a8b7c", threat: "Xls.Downloader.MadeUp-1001-0" }],
        },
        {
          id: "p7x2", kind: "mail", source: "10.42.0.9", from: "billing@parcel-desk.example", to: [`anna@${domain}`], subject: "Your invoice 20871", size: 88_410, state: "held", at: at(5 * HOUR), last: at(5 * HOUR), times: 1, kept: true, engine: "ClamAV 1.5.5/28208",
          files: [{ name: "invoice-20871.pdf.exe", sha256: "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90", threat: "Win.Trojan.MadeUp-2002-0" }],
        },
        {
          id: "r5m8", kind: "file", app: "nextcloud", title: "Nextcloud", source: "10.42.1.17", path: "Tools/label-printer-setup.exe", user: "mira", size: 4_812_330, state: "released", by: "anna", decided: at(6 * DAY), at: at(6 * DAY + HOUR), last: at(6 * DAY + HOUR), times: 1, kept: true, engine: "ClamAV 1.5.5/28201",
          files: [{ name: "label-printer-setup.exe", sha256: "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0", threat: "PUA.Win.Packer.MadeUp-1" }],
        },
        {
          id: "t4c1", kind: "mail", source: "10.42.0.9", from: `paul@${domain}`, user: "paul", to: ["orders@supplier.example"], subject: "Signed order form", sent: true, size: 152_004, state: "deleted", by: "anna", decided: at(11 * DAY), at: at(11 * DAY + 2 * HOUR), last: at(11 * DAY + 2 * HOUR), times: 1, kept: false, engine: "ClamAV 1.5.5/28196",
          files: [{ name: "order-form.docm", sha256: "9c8b7a6f5e4d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d9c8b", threat: "Doc.Dropper.MadeUp-3003-0" }],
        },
      ],
    },
    vulns: vulnScans(),
    malware: {
      ...Object.fromEntries(apps.filter((a) => !["orders", "reports", "handbook"].includes(a.name)).map((a, i) => [a.name, checked(240 + ((i * 337) % 1400))])),
      paperless: checked(903, { unread: [{ what: "ghcr.io/paperless-ngx/paperless-ngx", why: "It holds more than the 4096 MB the check reads." }] }),
      polls: checked(1106, {
        found: [badLogger(["app/node_modules/colour-logger-demo/package.json"], { image: "registry.cell-system/apps/polls@sha256:c71d0e4" })],
        open: 1,
        exposed: [
          { what: "CALENDAR_TOKEN (API token of the company calendar)", do: "Make a new one where it is from and enter it on the app's page; then revoke the old one." },
          { what: "Passwords and keys people saved in the app", do: "It could read all it stores: change each one where it is used." },
        ],
      }),
    },
    files: {
      "f-wiki-shot": { id: "f-wiki-shot", name: "on-call-page.png", mediaType: "image/png", size: wikiShot.length, task: "ask-wiki-edit-r2dn", data: wikiShot },
      "f-rota": { id: "f-rota", name: "rota-december.txt", mediaType: "text/plain", size: rota.length, task: "ask-wiki-edit-r2dn", data: rota },
    },
    agents: [
      { name: "ops", kinds: ["diagnose", "ask", "request", "alert"], apps: ["*"], tools: ["*"], allTools: agentTools, withoutTools: ["removeApp", "setModels"], rights: [{ tool: "appLogs", app: "forgejo", by: "anna", at: at(6 * DAY) }], instructions: "", card: `https://api.${domain}/v0/agents/ops/a2a/.well-known/agent-card.json` },
      { name: "packer", kinds: ["package"], apps: ["*"], tools: ["*"], allTools: agentTools, instructions: "", maxTasks: 3, model: "claude-sonnet-5-5" },
      { name: "backups", kinds: ["ask"], apps: ["*"], tools: ["*"], allTools: agentTools, withoutKinds: [], instructions: "", askFirst: ["restart"] },
    ],
    mcpServers: [
      { name: "wiki", url: "https://wiki.example.com/mcp", description: "The company wiki: search and read pages.", agents: ["ops"], readOnly: ["search", "read_page"], credential: true, version: "1", lastCall: { ok: true, at: at(7 * MIN) } },
      { name: "tickets", url: "https://help.example.com/mcp", description: "", agents: ["*"], readOnly: [], credential: false, version: "1", lastCall: { ok: false, at: at(42 * MIN), error: "MCP server tickets answered HTTP 401: check its token" } },
    ],
    mcpTools: {
      wiki: [
        { name: "search", description: "Finds pages by words in them.", annotations: { readOnlyHint: true } },
        { name: "read_page", description: "Reads one page." },
        { name: "edit_page", description: "Changes a page and keeps its history." },
      ],
      tickets: [
        { name: "list_tickets", description: "Open tickets, newest first.", annotations: { readOnlyHint: true } },
        { name: "close_ticket", description: "Closes a ticket with a note." },
      ],
    },
    remoteAgents: [{ name: "supplier-desk", url: "https://agents.supplier.example/a2a", description: "The supplier's order desk: stock, delivery dates and order status.", agents: ["ops"], credential: true }],
    apps,
    catalog,
    requests: [],
    changes,
    backups,
    nodes,
    tasks,
    deploys,
    items,
    notes,
    context,
    users,
    groups,
    pods,
    events,
    security: { dormantAfterDays: 30, admins: ["anna", "jonas"], adminScripts: ["nightly-export"], noSecondFactor: ["lea", "paul"], dormant: ["tom"] },
    loginPolicy: { secondFactorRequired: true, passwordMinLength: 12 },
    // On until an admin turns it off (E-359, E-1614).
    webAccess: { enabled: true },
    roundsEvery: "week",
    offers: {
      anthropic: { usual: "claude-sonnet-5-6", models: chats([["claude-haiku-5-5", 0.1, 0.5], ["claude-opus-5-6", 4, 20], ["claude-sonnet-5-6", 2, 10], ["claude-fable-5-2", 8, 40], ["claude-haiku-4-5-20251001", 1, 5]]) },
      openai: { usual: "gpt-6-sol", models: [...chats([["gpt-6-luna", 0.1, 0.5], ["gpt-6-sol", 2, 10], ["gpt-6-astra", 10, 50]]), { name: "text-embedding-3-small", kind: "embedding" as const, input: 0.02, output: 0 }, { name: "gpt-image-2.6-sunburst", kind: "image" as const, picture: 0.17 }, { name: "gpt-image-2.6-flare", kind: "image" as const, picture: 0.02 }, { name: "gpt-transcribe", kind: "transcription" as const, minute: 0.0045 }] },
      openrouter: { usual: "", models: chats([["openai/gpt-6-luna", 0.1, 0.5], ["openai/gpt-6-sol", 2, 10], ["anthropic/claude-haiku-5-5", 0.1, 0.5], ["anthropic/claude-opus-5-5", 4, 20], ["google/gemini-3-flash", 0.3, 2.5], ["google/gemini-3-pro", 2, 12], ["mistralai/mistral-small-4", 0.1, 0.3], ["mistralai/mistral-large-3", 0.5, 1.5]]).concat([["google/nano-banana-3-pro", "image", 0.12], ["google/nano-banana-3", "image", 0.04], ["bytedance/seedream-5", "image", 0.03], ["black-forest-labs/flux-3-pro", "image", 0.05], ["bytedance/seedance-2.5", "video"], ["minimax/hailuo-3", "video"], ["kwaivgi/kling-3.5", "video"], ["google/veo-4", "video"], ["mistralai/voxtral-small-transcribe-3-1", "transcription", , 0.004], ["mistralai/voxtral-mini-tts-3-1", "speech", , 0.0117, ["Marie", "Paul", "Oliver"]], ["inworld/inworld-tts-2", "speech", , 0.018, ["Aanya", "Abby", "Ada"]]].map(([name, kind, picture, minute, voices]) => ({ name, kind, picture, minute, voices }) as never)) },
    },
    embedders: { openrouter: [["perplexity/pplx-embed-v1-0.6b", 0.004], ["baai/bge-m3", 0.01], ["qwen/qwen3-embedding-8b", 0.01], ["openai/text-embedding-3-small", 0.02], ["mistralai/mistral-embed-2312", 0.1]] },
    knowledgeSearch: { by: "", with: "cell", since: 0 },
    actions: [
      // What broke, as the cell noticed it (E-1038): without an end while it lasts.
      { id: "52", actorKind: "operator", actor: "cell-operator", action: "noticeOutage", targets: ["node/m4"], task: "diagnose-cell-1764756000", detail: "Machine m4 does not answer as it should.", startedAt: at(2 * HOUR) },
      { id: "51", actorKind: "operator", actor: "cell-operator", action: "noticeAttack", targets: ["app/habits"], task: "habits-reverse-shell-6b0d2f1a-1797041520", detail: "Habits handed a command line to a connection. The cell disconnected the app: it reaches nothing, and nobody reaches it.", startedAt: at(47 * MIN) },
      { id: "50", actorKind: "operator", actor: "cell-operator", action: "noticeProblem", targets: ["app/bookstack"], task: "bookstack-diagnose-9b33d1e0", detail: "BookStack restarts again and again.", outcome: "succeeded", startedAt: at(7 * HOUR), endedAt: at(5 * HOUR) },
      // A change made in the identity's own console, imported and mailed (E-264).
      { id: "19", actorKind: "person", actor: "admin", action: "grantIdentityRights", targets: ["user/jonas"], detail: "realm-admin, in the identity's own admin console", outcome: "succeeded", startedAt: at(12 * MIN), endedAt: at(12 * MIN), security: "Rights to administer the identity granted to jonas by a person" },
      // A security event and the mail that told the admins (E-261).
      { id: "9", actorKind: "operator", actor: "cell-operator", action: "warnAdmins", targets: ["user/jonas", "group/cell-admins"], detail: "mailed 2 admins: Admin role changed by an agent (added jonas)", outcome: "succeeded", startedAt: at(40 * MIN), endedAt: at(40 * MIN) },
      { id: "8", actorKind: "agent", actor: "cell-agent-ops.4f1c7a02-93de-4b1c-8d0f-1f7c55b0a9e3", action: "changeGroupMembers", targets: ["group/cell-admins", "user/jonas"], task: "people-onboard-r2k8", detail: "added jonas", outcome: "succeeded", startedAt: at(41 * MIN), endedAt: at(41 * MIN), security: "Admin role changed by an agent (added jonas)" },
      { id: "6", actorKind: "agent", actor: "cell-agent-ops.4f1c7a02-93de-4b1c-8d0f-1f7c55b0a9e3", action: "restartApp", targets: ["app/nextcloud"], task: "diagnose-nextcloud-x4mq", outcome: "succeeded", startedAt: at(40 * MIN), endedAt: at(39 * MIN) },
      { id: "5", actorKind: "operator", actor: "cell-operator", action: "update", targets: ["app/nextcloud", "change/nextcloud-update-3f8a"], outcome: "succeeded", startedAt: at(3 * HOUR - 2 * MIN), endedAt: at(3 * HOUR - 6 * MIN) },
      { id: "7", actorKind: "machine", actor: "m3", action: "join", targets: ["node/m3"], outcome: "succeeded", startedAt: at(5 * HOUR), endedAt: at(5 * HOUR) },
      { id: "30", actorKind: "person", actor: "anna", action: "lockUser", targets: ["user/tom"], outcome: "succeeded", startedAt: at(2 * DAY), endedAt: at(2 * DAY) },
      { id: "31", actorKind: "person", actor: "jonas", action: "unlockUser", targets: ["user/lea"], outcome: "succeeded", startedAt: at(4 * DAY + 3 * HOUR), endedAt: at(4 * DAY + 3 * HOUR) },
      // What her own assistant did in her name (E-141): the record marks it.
      { id: "43", actorKind: "person", actor: "anna", action: "createTask", targets: ["app/paperless"], detail: "via assistant", outcome: "succeeded", startedAt: at(2 * HOUR), endedAt: at(2 * HOUR) },
      { id: "42", actorKind: "person", actor: "anna", action: "approveChange", targets: ["change/paperless-egress-9c1d", "app/paperless"], detail: "via assistant: not open to an assistant", outcome: "failed", startedAt: at(2 * HOUR - MIN), endedAt: at(2 * HOUR - MIN) },
      // An agent that took a call for each step: one go all the same (E-1040).
      ...([["45", "changeGroupMembers", "joinGroup", "finance"], ["46", "changeGroupMembers", "leaveGroup", "engineering"]] as const).map(([id, operation, did, group], i): S["Action"] => ({
        id, actorKind: "agent", actor: "cell-agent-ops.4f1c7a02-93de-4b1c-8d0f-1f7c55b0a9e3", action: "callOperation", targets: [`operation/${operation}`, `group/${group}`, "user/jonas"], task: "ask-jonas-moves-h4td",
        parts: [{ action: did, targets: [`group/${group}`, "user/jonas"] }], run: 1, undo: "open", outcome: "succeeded", startedAt: at(26 * HOUR - (i + 1) * 20_000), endedAt: at(26 * HOUR - (i + 1) * 20_000),
      })),
      ...([["47", "createUser", [{ action: "createUser", targets: ["user/mira"] }, { action: "inviteUser", targets: ["user/mira"] }]], ["48", "changeGroupMembers", [{ action: "joinGroup", targets: ["group/engineering", "user/mira"] }]]] as const).map(([id, operation, parts], i): S["Action"] => ({
        id, actorKind: "agent", actor: "cell-agent-ops.4f1c7a02-93de-4b1c-8d0f-1f7c55b0a9e3", action: "callOperation", targets: [`operation/${operation}`, ...new Set(parts.flatMap((p) => p.targets))], task: "ask-mira-starts-8c2v",
        parts: parts.map((p) => ({ action: p.action, targets: [...p.targets] })), run: 1, undo: "open", outcome: "succeeded", startedAt: at(6 * DAY - (i + 1) * 20_000), endedAt: at(6 * DAY - (i + 1) * 20_000),
      })),
      { id: "41", actorKind: "person", actor: "anna", action: "createDeploy", targets: ["deploy/campaign-board"], detail: "via assistant", outcome: "succeeded", startedAt: at(4 * DAY), endedAt: at(4 * DAY) },
      { id: "4", actorKind: "person", actor: "anna", action: "approveChange", targets: ["change/nextcloud-update-3f8a", "app/nextcloud"], outcome: "succeeded", startedAt: at(3 * HOUR), endedAt: at(3 * HOUR) },
      { id: "3", actorKind: "operator", actor: "cell-operator", action: "backup", targets: ["app/nextcloud"], outcome: "succeeded", startedAt: at(9 * HOUR), endedAt: at(9 * HOUR - 4 * MIN) },
      { id: "2", actorKind: "agent", actor: "cell-agent-ops.4f1c7a02-93de-4b1c-8d0f-1f7c55b0a9e3", action: "updateApp", targets: ["change/nextcloud-memory-7k2p", "app/nextcloud"], task: "diagnose-nextcloud-x4mq", outcome: "accepted", startedAt: at(18 * MIN), endedAt: at(18 * MIN) },
      { id: "1", actorKind: "person", actor: "paul", action: "restartApp", targets: ["app/outline"], detail: "viewers read only", outcome: "failed", startedAt: at(DAY), endedAt: at(DAY) },
      { id: "0", actorKind: "operator", actor: "cell-operator", action: "endSupport", targets: ["user/lee"], detail: "support access ended at 2026-12-06 18:00 UTC", outcome: "succeeded", startedAt: at(2 * DAY), endedAt: at(2 * DAY) },
      { id: "21", actorKind: "person", actor: "anna", action: "setModelsBudget", targets: ["cell"], outcome: "succeeded", startedAt: at(2 * DAY + 3 * HOUR), endedAt: at(2 * DAY + 3 * HOUR) },
      { id: "20", actorKind: "person", actor: "anna", action: "updateAgent", targets: ["agent/packer"], detail: "maxTasks 3", outcome: "succeeded", startedAt: at(3 * DAY), endedAt: at(3 * DAY) },
    ],
    mail: {
      configured: true,
      own: true,
      tls: false,
      from: `cell@${domain}`,
      ownServer: {
        from: `cell@${domain}`,
        domain,
        cellDomain: domain,
        host: `mail.${domain}`,
        proven: true,
        health: {
          checked: at(9 * HOUR),
          blocklists: [
            { list: "Spamhaus ZEN (Data Query Service)", zone: "zen.dq.spamhaus.net", of: "203.0.113.11", state: "clear", lookup: "https://check.spamhaus.org/results/?query=203.0.113.11" },
            { list: "SpamCop", zone: "bl.spamcop.net", of: "203.0.113.11", state: "listed", code: "127.0.0.2", lookup: "https://www.spamcop.net/bl.shtml?203.0.113.11" },
            { list: "Spamhaus DBL (Data Query Service)", zone: "dbl.dq.spamhaus.net", of: domain, state: "unknown", code: "127.255.255.254", lookup: `https://check.spamhaus.org/results/?query=${domain}` },
          ],
          policy: { state: "elsewhere", mode: "enforce", mx: ["aspmx.l.google.com", "*.aspmx.l.google.com"] },
          certificate: at(-62 * DAY),
        },
        records: [
          { type: "A", name: `mail.${domain}`, value: "203.0.113.11", set: true },
          { type: "MX", name: domain, value: `10 mail.${domain}`, set: true },
          { type: "TXT", name: domain, value: "v=spf1 a:mail." + domain + " -all", set: true },
          { type: "TXT", name: `cell._domainkey.${domain}`, value: "v=DKIM1; k=rsa; p=MIIBIjANBgkq...", set: true },
          { type: "PTR", name: "203.0.113.11", value: `mail.${domain}`, set: false },
        ],
      },
    },
    mailboxes: {
      domain,
      host: `mail.${domain}`,
      imapPort: 993,
      smtpPort: 465,
      mailboxes: [
        { name: "anna", address: `anna@${domain}`, description: "Anna Weber", created: at(60 * DAY), used: 412 * 1024 ** 2, person: "active", apps: [{ name: "nextcloud", title: "Nextcloud" }], passwords: [{ id: "1", description: "Phone", created: at(60 * DAY) }, { id: "2", description: "Laptop", created: at(12 * DAY) }] },
        { name: "lea", address: `lea@${domain}`, description: "Lea Hoffmann", created: at(80 * DAY), used: 640 * 1024 ** 2, person: "active", apps: [{ name: "nextcloud", title: "Nextcloud" }], passwords: [] },
        { name: "mira", address: `mira@${domain}`, description: "Mira Schulz", created: at(2 * DAY), used: 0, person: "active", apps: [{ name: "nextcloud", title: "Nextcloud" }], passwords: [] },
        { name: "tom", address: `tom@${domain}`, description: "Tom Brandt", created: at(90 * DAY), used: 1.7 * GB, person: "locked", apps: [], passwords: [] },
      ],
      adminMail: { postmaster: [`anna@${domain}`], abuse: [`anna@${domain}`, "jonas@example.com"] },
      shared: [
        { name: "contact", address: `contact@${domain}`, description: "Contact", created: at(40 * DAY), used: 96 * 1024 ** 2,
          people: [{ username: "anna", name: "Anna Weber", sends: true, state: "reads" }, { username: "mira", name: "Mira Schulz", sends: false, state: "reads" }, { username: "tom", name: "Tom Brandt", sends: true, state: "locked" }], apps: [] },
        { name: "invoices", address: `invoices@${domain}`, description: "Invoices", created: at(5 * DAY), used: 3 * 1024 ** 2, people: [], apps: [] },
      ],
      mailApps: [{ name: "helpdesk", title: "Help desk" }],
    },
    models: {
      configured: true,
      model: "anthropic/claude-opus-5-5",
      providers: [
        { name: "anthropic", provider: "anthropic", baseUrl: "https://api.anthropic.com", model: "claude-opus-5-5" },
        { name: "openrouter", provider: "openai", baseUrl: "https://openrouter.ai/api/v1", model: "openai/gpt-6-sol" },
      ],
      tokensPerHour: 2_000_000,
      longContext: { model: "openrouter/google/gemini-3-pro", tokens: 1_000_000 },
    },
    cellModels: [
      searchModel(1),
      { name: "qwen", model: "cell-qwen", file: "https://huggingface.co/Qwen/Qwen3-4B-Instruct-2507-GGUF/resolve/main/Qwen3-4B-Instruct-2507-Q4_K_M.gguf", replicas: 1, memory: "6Gi", storage: "8Gi", ready: 1, apps: ["wiki"], agents: [] },
      { name: "coder", model: "cell-coder", file: "https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct-GGUF/resolve/main/Qwen3-Coder-30B-A3B-Instruct-Q4_K_M.gguf", replicas: 1, memory: "24Gi", storage: "24Gi", ready: 0, waiting: "0/3 nodes are available: 3 Insufficient memory.", room: "a copy needs 24.0 GB; the most a machine has free is 9.4 GB (worker-1)", apps: [], agents: [] },
    ],
    machineRoom: [
      { name: "cell-1", memory: 15.6 * 2 ** 30, requested: 11.2 * 2 ** 30, open: true, models: { "cell-qwen": 6 * 2 ** 30 } },
      { name: "worker-1", memory: 31.2 * 2 ** 30, requested: 21.8 * 2 ** 30, open: true, models: {} },
      { name: "worker-2", memory: 7.6 * 2 ** 30, requested: 1.4 * 2 ** 30, open: false, models: {} },
    ],
    support: [
      { username: "dana", name: "Dana from Support", email: "dana@support.example", open: false },
      { username: "lee", name: "Lee from Support", open: true, level: "look", since: new Date(Date.now() - 3600e3).toISOString(), until: new Date(Date.now() + 3 * 3600e3).toISOString(), reason: "the wiki is slow since Monday", by: "maria" },
    ],
    ssoClients: [
      { name: "crm", title: "CRM", clientId: "cell-sso-crm", issuer: `https://auth.${domain}/realms/cell`, redirectUris: ["https://acme.crm.example.com/oidc/callback"], groups: ["engineering"], everyone: false },
      { name: "chat", title: "Team chat", clientId: "cell-sso-chat", issuer: `https://auth.${domain}/realms/cell`, redirectUris: ["https://acme.chat.example.com/auth/oidc/callback"], groups: [], everyone: true },
    ],
    channels: [
      { name: "on-call", service: "pagerduty" },
      { name: "ops-chat", service: "slack" },
      { name: "phones", service: "ntfy" },
    ],
    ping: { host: "hc-ping.com", at: new Date(Date.now() - 40e3).toISOString() },
    signIns: {
      nextcloud: { values: [{ label: "Password", value: "Hq4vN8tWz2mKc7Rx", login: "admin", source: "password", context: "" }] },
      paperless: { values: [{ label: "Password", value: "Lm9pT3xVq6sWd2Ny", login: "anna", source: "command", context: "" }] },
      handbook: {
        values: [
          {
            label: "Setup token",
            value: "q7Rk2mZx9LwT3vPb8NcY4hJd",
            source: "log",
            where: "handbook-6bd79dbcb7-sfxwl, container app",
            context: [" Handbook has no instance admin yet. Sign in at", "", "   https://handbook.example.org", "", " Handbook asks every account for the setup token below until someone", " enters it. Whoever does becomes the admin of this instance.", "", "   Setup token: q7Rk2mZx9LwT3vPb8NcY4hJd", "", " (Shown until an instance admin exists. Keep it private.)"].join("\n"),
          },
        ],
      },
      roster: { values: [{ label: "Password", value: "Wd5rP8kTn3vZq6Lc", login: "admin", source: "log", where: "roster-7c9f4d6b8-x2kqp, container app", context: "Created the admin account admin with password Wd5rP8kTn3vZq6Lc" }] },
      memos: { values: [], problem: "Could not read /var/opt/memos/initial-password in container app (cat: no such file or directory). The app may not have written it yet, or keeps it elsewhere: the platform reads again, and the agent can look into it." },
    },
    // A BI tool reads Paperless's database from the cell's network (E-370);
    // a laptop BookStack's MariaDB (E-418).
    databaseClients: [
      { app: "bookstack", engine: "mariadb", name: "dbeaver", user: "outside_dbeaver", database: "bookstack", write: false, public: false, created: at(1 * DAY), by: "anna", outside: { state: "Open", port: 3306, mesh: "cell.mesh.internal" } },
      { app: "paperless", engine: "postgres", name: "reports", user: "outside_reports", database: "paperless", write: false, public: false, created: at(3 * DAY), by: "anna", outside: { state: "Open", port: 5432, mesh: "cell.mesh.internal" } },
    ],
    modelKeys: [
      { name: "ci", created: at(9 * DAY), by: "anna", stopped: true },
      { name: "laptop", created: at(5 * DAY), by: "anna", stopped: false },
    ],
    modelsUsage: {
      accounts: [
        { account: "app-paperless", inputTokens: 184_200, outputTokens: 22_900, models: [
          { model: "claude-haiku-4-5", operation: "chat", requests: 1_204, inputTokens: 142_000, outputTokens: 9_100 },
          { model: "claude-opus-5-5", operation: "chat", requests: 38, inputTokens: 42_200, outputTokens: 13_800 },
          { model: "parakeet-tdt-0.6b-v3", operation: "transcription", requests: 57, inputTokens: 0, outputTokens: 0 },
          { model: "text-to-speech", operation: "speech", requests: 12, inputTokens: 0, outputTokens: 0 },
        ] },
        { account: "cell-agent-ops", inputTokens: 412_300, outputTokens: 38_900, models: [{ model: "claude-opus-5-5", operation: "chat", requests: 311, inputTokens: 412_300, outputTokens: 38_900 }] },
        { account: "cell-agent-packer", inputTokens: 96_100, outputTokens: 21_400, models: [{ model: "claude-opus-5-5", operation: "chat", requests: 74, inputTokens: 80_000, outputTokens: 20_100 }, { model: "cell-qwen", operation: "chat", requests: 22, inputTokens: 16_100, outputTokens: 1_300 }] },
        { account: "client-laptop", inputTokens: 58_200, outputTokens: 12_700, models: [{ model: "gpt-6-sol", operation: "chat", requests: 40, inputTokens: 58_200, outputTokens: 12_700 }] },
      ],
    },
    modelPrices: {
      source: "https://github.com/BerriAI/litellm",
      commit: "07cea9e2d4a1ef5b7bd9c981be824a7133718280",
      rates: { USD: 1, EUR: 1.028, GBP: 0.8596, CHF: 0.955, SEK: 11.59, PLN: 4.561 },
      prices: {
        anthropic: { "claude-opus-5-5": { input: 5, output: 25, cacheRead: 0.5, cacheWrite: 6.25 }, "claude-haiku-4-5": { input: 1, output: 5, cacheRead: 0.1, cacheWrite: 1.25 }, "claude-haiku-5-5": { input: 0.1, output: 0.5, cacheRead: 0.01, cacheWrite: 0.125 }, "claude-sonnet-5-5": { input: 2, output: 10, cacheRead: 0.1, cacheWrite: 2.5 } },
        openrouter: { "openai/gpt-6-sol": { input: 2, output: 10 }, "openai/gpt-6-luna": { input: 0.1, output: 0.5 } },
      },
    },
    modelsBudget: {
      currency: "USD",
      monthly: 250,
      agents: { ops: 120, packer: 40 },
      keys: { ci: 20, laptop: 50 },
      apps: { nextcloud: 15 },
      ownApps: 10,
      departments: { finance: 60 },
      knowledge: 0,
      prices: { "claude-opus-5-5": { input: 5, output: 25 } },
      spent: {
        // Midnight on the 1st in Berlin (winter time), kept in UTC (E-426).
        since: new Date(Date.UTC(new Date(now).getUTCFullYear(), new Date(now).getUTCMonth(), 1) - 3600e3).toISOString(),
        timeZone: "Europe/Berlin",
        all: 196.31,
        agents: { ops: 92.18, packer: 39.24 },
        keys: { ci: 20.04, laptop: 12.6 },
        apps: { nextcloud: 12.9 },
        people: { anna: 2.35, lea: 8.4 },
        peopleReached: [],
        peopleNearly: ["lea"],
        departments: { finance: 31.7 },
        unpriced: [],
        guess: { input: 3, output: 14 },
        enough: 250,
        reached: false,
        agentsReached: [],
        nearly: false,
        agentsNearly: ["packer"],
        keysReached: ["ci"],
        keysNearly: ["ci"],
        appsReached: [],
        appsNearly: ["nextcloud"],
        departmentsReached: [],
        departmentsNearly: [],
        knowledge: 0,
        knowledgeReached: false,
        knowledgeNearly: false,
      },
    },
    backupSettings: { retentionDays: 30, keepCopies: 3 },
    // No zone yet: the first admin's console sets it from the browser (E-416).
    updateSettings: { start: 1, hours: 4, timeZone: "", sourceUpdates: "apply", restarts: "apply" },
    platformUpdate: {
      version: "v0.6.1",
      latest: "v0.7.0",
      state: "window",
      says: "v0.7.0 comes by itself.",
      looked: at(20 * MIN),
      history: [
        { version: "v0.6.1", from: "v0.6.0", state: "updated", at: at(6 * DAY) },
        { version: "v0.6.0", from: "v0.5.0", state: "updated", at: at(19 * DAY) },
      ],
    },
    company: { name: "Mueller Bau GmbH" },
    mailBackup: (() => {
      const night = (d: number) => new Date(Math.floor((now - 3.5 * HOUR) / DAY) * DAY - d * DAY + 2.5 * HOUR);
      const copies = [0, 1, 2, 3, 4, 5, 6].map((d) => ({ name: `backup-${night(d).toISOString().replace(/[-:]/g, "").slice(0, 15)}Z`, taken: night(d).toISOString() }));
      return { at: at(now - Date.parse(copies[0]!.taken) - HOUR), copy: copies[0]!.name, tried: at(now - Date.parse(copies[0]!.taken) - HOUR), copies };
    })(),
    health: {
      says: "Not quite: the apps run, but the cell itself has a problem. 3 things need a look, this one first: Machine m3 has trouble running its apps.",
      fine: ["mail", "addresses"],
      state: "degraded",
      checked: at(20_000),
      since: at(4 * MIN),
      findings: [
        {
          id: "runtime/m3",
          layer: "machine",
          component: "m3",
          severity: "fail",
          detail: "app-paperless/paperless-7d9f4 does not stop",
          since: at(14 * MIN),
          confirmed: true,
        },
        { id: "workloads/longhorn-system/longhorn-manager", layer: "platform", component: "longhorn-system", severity: "fail", detail: "longhorn-manager 2/3 available", since: at(3 * MIN), confirmed: false },
        // The default warnings (E-260).
        { id: "evicted/app-forgejo", layer: "app", component: "forgejo", severity: "warn", detail: "forgejo-runner-7c9d-k2x8 stopped on m1 at 2026-12-20 09:12 UTC: the machine ran short of memory; runner used 1.8 GB and asked for 256 MB", since: at(10 * MIN), confirmed: false, task: "diagnose-forgejo-evicted-2c7d" },
        { id: "pressure/m1", layer: "machine", component: "m1", severity: "warn", detail: "28.1 GB of 31.3 GB in use for 10 minutes (90 %); it runs short now: the cell stops apps that use more than they asked for, the platform last; the most: forgejo 6.2 GB, the platform 5.1 GB, office 3.9 GB", since: at(12 * MIN), confirmed: false },
        { id: "disk/m3", layer: "machine", component: "m3", severity: "warn", level: 1, detail: "87% of 240 GB used; past 75% it takes no new app and gives none more room; volumes 131 GB, images 21.4 GB packed, the rest 56.6 GB (unpacked images, logs, the system, files outside the cell)", since: at(52 * MIN), confirmed: false, task: "diagnose-disk-1765411200" },
        { id: "reboot/m2", layer: "machine", component: "m2", severity: "warn", detail: "An update of its system has waited 16 days for a restart. Until then the old version runs, with holes that are known by now. Restart the machine at a quiet hour, with the restart button at its hosting provider or on the machine itself: its apps are away for a few minutes", since: at(2 * DAY), confirmed: false },
        { id: "memory/app-nextcloud", layer: "app", component: "nextcloud", severity: "warn", detail: "nextcloud-6f7c9d-x2k4p/nextcloud at 470 MB of 512 MB", since: at(25 * MIN), confirmed: false, task: "diagnose-nextcloud-x4mq", warned: at(18 * MIN) },
        { id: "vulns/vaultwarden", layer: "app", component: "vaultwarden", severity: "warn", detail: "4 known vulnerabilities, critical or high, have a fix in a newer package; the catalog has version 1.36.1, which the app does not take by itself. getVulnerabilities lists them", since: at(5 * HOUR), confirmed: false, task: "diagnose-vaultwarden-vulns-3h9p" },
        { id: "backup/app-memos", layer: "app", component: "memos", severity: "warn", detail: "the last backup failed: volumes: restic: unable to create lock in backend: context deadline exceeded", since: at(5 * HOUR), confirmed: false, task: "memos-diagnose-77aa10b2" },
        { id: "cert/app-outline/outline-tls", layer: "app", component: "outline", severity: "warn", detail: "outline-tls expires 2026-12-19 08:12 UTC, in 13 days; cert-manager has not renewed it", since: at(3 * DAY), confirmed: false, task: "outline-diagnose-4c1d77e0", warned: at(2 * DAY) },
      ],
    },
    backupGaps: [
      { app: "memos", state: "failed", schedule: "daily", lastCopy: at(DAY + 5 * HOUR), failedAt: at(5 * HOUR), message: "The backup of memos did not finish: the backup target did not answer in time. The app runs as before; the backup from the night before holds its data. Check the backup target, then try again. Details: volumes: restic: unable to create lock in backend: context deadline exceeded.", running: false },
      { app: "vaultwarden", state: "incomplete", schedule: "daily", lastCopy: at(5 * HOUR), running: false },
    ],
    backupTarget: {
      configured: true,
      kind: "s3",
      where: "bucket cell-backups at fsn1.your-objectstorage.com",
      endpoint: "https://fsn1.your-objectstorage.com",
      region: "fsn1",
      bucket: "cell-backups",
      prefix: domain,
      accessKey: "MOCKACCESSKEY",
      check: { state: "passed", target: "bucket cell-backups at fsn1.your-objectstorage.com", at: at(30 * DAY), by: "anna" },
      recheck: { state: "passed", target: "bucket cell-backups at fsn1.your-objectstorage.com", at: at(14 * MIN), by: "the cell" },
      // Nobody took the emergency sheet yet (E-905).
      sheet: { current: false },
      // Two places with a copy (E-565): a machine in the office and a second provider.
      places: [
        { name: "office-nas", title: "Office NAS", where: `http://192.168.1.20:3900/backups/${domain}`, endpoint: "http://192.168.1.20:3900", region: "garage", bucket: "backups", accessKey: "MOCKNASKEY", root: `backups/${domain}`, local: true, added: at(20 * DAY), by: "anna",
          copy: { state: "copied", started: at(8 * HOUR + 50 * MIN), ended: at(8 * HOUR + 46 * MIN), copied: at(8 * HOUR + 46 * MIN), holds: at(8 * HOUR + 50 * MIN), bytes: 41.2 * 2 ** 30, current: true } },
        { name: "helsinki", title: "Second provider, Helsinki", where: `https://hel1.your-objectstorage.com/cell-copies/${domain}`, endpoint: "https://hel1.your-objectstorage.com", region: "hel1", bucket: "cell-copies", accessKey: "MOCKHELKEY", root: `cell-copies/${domain}`, added: at(12 * DAY), by: "anna",
          // Its key expired three days ago (E-570): one copy fewer than set.
          copy: { state: "failed", started: at(40 * MIN), ended: at(38 * MIN), message: "the place refused the key", copied: at(3 * DAY + 8 * HOUR + 39 * MIN), holds: at(3 * DAY + 8 * HOUR + 49 * MIN), bytes: 41.2 * 2 ** 30, current: false, behind: at(2 * DAY + 5 * HOUR) },
          late: at(2 * DAY + 5 * HOUR) },
      ],
    },
  };
}

/** A load curve for the usage charts: a daily wave with a little noise. */
export function usage(now: number, range: string, cores: number, bytes: number): S["Usage"] {
  const span = range === "1h" ? HOUR : range === "7d" ? 7 * DAY : DAY;
  const n = 72;
  const step = span / n / 1000;
  const points = Array.from({ length: n }, (_, i) => {
    const t = now - span + (i + 1) * (span / n);
    const wave = 0.55 + 0.3 * Math.sin((t / DAY) * 2 * Math.PI) + 0.12 * Math.sin(i * 1.7);
    return { at: new Date(t).toISOString(), cpu: +(cores * wave).toFixed(3), memory: Math.round(bytes * (0.8 + 0.15 * wave)) };
  });
  return { step, points };
}

/** A machine's disk over the span (E-266): it grows by growth a day, a
 * little more by day, and ends at used. */
export function disk(u: S["Usage"], used: number, size: number, growth: number): S["Usage"] {
  const last = Date.parse(u.points[u.points.length - 1]!.at);
  return { ...u, points: u.points.map((p) => ({ ...p, disk: Math.round(used - (growth * (last - Date.parse(p.at))) / DAY), diskSize: size })) };
}

/** What the probes and the ingress saw of an app (E-310): reached all the
 * time but for one dip at the public address, slower and busier by day. */
export function reach(u: S["Usage"], fresh = false): S["Usage"] {
  const n = u.points.length;
  return {
    ...u,
    points: u.points.map((p, i) => {
      const day = 0.5 + 0.5 * Math.sin((Date.parse(p.at) / DAY) * 2 * Math.PI);
      const dip = !fresh && Math.abs(i - Math.round(n * 0.62)) <= 1;
      return {
        ...p,
        available: dip ? 0.75 : 1,
        availableInside: 1,
        responseTime: +(0.18 + 0.12 * day + 0.02 * Math.sin(i * 2.3)).toFixed(3),
        responseTimeInside: +(0.04 + 0.03 * day).toFixed(3),
        requests: +(0.2 + 1.4 * day).toFixed(3),
        errors: dip ? 0.08 : i % 17 === 0 ? 0.01 : 0,
        requestTime: +(0.06 + 0.05 * day).toFixed(3),
      };
    }),
  };
}
