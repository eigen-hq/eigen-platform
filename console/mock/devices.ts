// People's computers (E-623, E-830): the list, what the company set for
// them, and one that joins twelve seconds after its file was made. MOCK_DEVICES=off starts as a
// fresh cell does, MOCK_DEVICES=new right after it was switched on.
import type { components } from "../src/lib/api/schema";

type S = components["schemas"];
type Refuse = (status: number, text: string) => Error;
const DAY = 86_400_000;
const at = (ago: number) => new Date(Date.now() - ago).toISOString();
const GB = 1e9;

// What a computer tells, in the API's words (internal/api/devices.go).
const REPORTS: S["Devices"]["reports"] = [
  { what: "The computer's name, maker, model and serial number", why: "to tell which one it is" },
  { what: "The system and its version", why: "to know what runs on it" },
  { what: "Whether the disk is encrypted", why: "so a lost computer gives nothing away" },
  { what: "When the system was last updated, and whether a restart waits", why: "so known holes are closed" },
  { what: "How much room the disk has left", why: "so updates still fit" },
];

const ACTS: S["Devices"]["acts"] = [
  { what: "Install the company's apps and the system's updates", why: "so everything is there and safe without anyone's work" },
  { what: "Lock the screen after a while and know the office Wi-Fi", why: "so nobody has to set that up" },
  { what: "Keep company apps closed on it while it is not safe", why: "after fair warning; everything else on it works on" },
  { what: "Lock it when it is reported lost or its person leaves, and erase it if it does not come back", why: "so nobody gets at what is on it" },
];

const STORE = [
  { id: "org.libreoffice.LibreOffice", name: "LibreOffice", what: "Documents, tables and slides" },
  { id: "org.mozilla.thunderbird", name: "Thunderbird", what: "Mail and calendar" },
  { id: "org.mozilla.firefox", name: "Firefox", what: "Browser" },
  { id: "org.keepassxc.KeePassXC", name: "KeePassXC", what: "Keeps passwords" },
  { id: "org.videolan.VLC", name: "VLC", what: "Plays every video" },
  { id: "org.gimp.GIMP", name: "GIMP", what: "Edits pictures" },
  { id: "org.inkscape.Inkscape", name: "Inkscape", what: "Draws graphics" },
  { id: "com.nextcloud.desktopclient.nextcloud", name: "Nextcloud", what: "Keeps files the same everywhere" },
  { id: "im.riot.Riot", name: "Element", what: "Chat" },
  { id: "org.signal.Signal", name: "Signal", what: "Private messages" },
];
const settings: S["DeviceSettings"] = { updates: true, screen: 10, keepOut: true, apps: [] };

type Pc = Omit<S["Device"], "apps" | "failed">;
let on = process.env.MOCK_DEVICES !== "off";
const made: { person: string; at: number }[] = [];
let devices: Pc[] = [
  { id: "d1", person: "anna", state: "good", issues: [], joined: at(90 * DAY), seen: at(4 * 60_000), name: "anna-xps", vendor: "Dell Inc.", model: "XPS 13 9340", serial: "7XK2P04", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: true, updated: at(2 * DAY), restart: false, size: 512 * GB, free: 301 * GB },
  { id: "d2", person: "jonas", state: "attention", closes: at(-9 * DAY), issues: [{ key: "updates", say: "No system update since 17 October 2026", do: "Open the system's updates and install what is there." }, { key: "restart", say: "An update waits for a restart", do: "Restart the computer." }], joined: at(80 * DAY), seen: at(8 * 60_000), name: "jonas-thinkpad", vendor: "LENOVO", model: "ThinkPad X1 Carbon Gen 12", serial: "PF4XW9QT", os: "Fedora Linux", version: "43 (Workstation Edition)", encrypted: true, updated: "2026-10-17T08:00:00Z", restart: true, size: 1000 * GB, free: 640 * GB },
  { id: "d3", person: "mira", state: "good", issues: [], joined: at(60 * DAY), seen: at(60_000), name: "mira-framework", vendor: "Framework", model: "Laptop 13", serial: "FRANDGCP06", os: "Debian GNU/Linux", version: "13 (trixie)", encrypted: true, updated: at(DAY), restart: false, size: 1000 * GB, free: 412 * GB },
  { id: "d4", person: "lea", state: "unknown", issues: [], joined: at(20 * DAY), seen: at(9 * 60_000), name: "lea-book", vendor: "HP", model: "EliteBook 840 G11", serial: "5CG4330ZQT", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", updated: at(5 * DAY), restart: false, size: 512 * GB, free: 220 * GB },
  { id: "d5", person: "paul", state: "quiet", issues: [], joined: at(120 * DAY), seen: at(31 * DAY), name: "paul-latitude", vendor: "Dell Inc.", model: "Latitude 7450", serial: "9QW1R73", os: "Ubuntu", version: "22.04.5 LTS (Jammy Jellyfish)", encrypted: true, updated: at(33 * DAY), restart: false, size: 256 * GB, free: 90 * GB },
  { id: "d6", person: "tom", state: "closed", closes: at(2 * DAY), issues: [{ key: "encryption", say: "The disk is not encrypted", do: "Linux encrypts the disk only while it is installed: save the files, then install it again with encryption switched on." }], joined: at(32 * DAY), seen: at(3 * 60_000), name: "tom-inspiron", vendor: "Dell Inc.", model: "Inspiron 16", serial: "3PL8V22", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: false, updated: at(DAY), restart: false, size: 512 * GB, free: 144 * GB },
  { id: "d7", person: "nina", state: "lost", lost: at(3 * 3_600_000), lostBy: "admin", issues: [], joined: at(200 * DAY), seen: at(5 * 3_600_000), name: "nina-t14", vendor: "LENOVO", model: "ThinkPad T14 Gen 5", serial: "PF5A11XR", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: true, updated: at(3 * DAY), restart: false, size: 512 * GB, free: 260 * GB },
];
if (!process.env.MOCK_DEVICES) settings.apps = STORE.slice(0, 4).map(({ id, name }, i) => ({ id, name, groups: i === 3 ? ["finance"] : [] }));

if (process.env.MOCK_DEVICES) devices = [];

/** Someone leaves, or is back: their computers lock with them (E-898). */
export function leaveComputers(person: string) {
  const own = devices.filter((x) => x.person === person && x.state !== "erased");
  for (const x of own) Object.assign(x, x.state === "lost" ? { left: at(0) } : { state: "left", left: at(0), issues: [], closes: undefined });
  return own.map((x) => x.name ?? "a new computer");
}
export function returnComputers(person: string) {
  for (const x of devices.filter((y) => y.person === person && y.left)) Object.assign(x, { left: undefined, back: undefined, locked: undefined, ...(x.state === "left" ? { state: "good" } : {}) });
}

/** A computer comes in and tells about itself a little later. */
function arrive() {
  for (const m of made.filter((x) => Date.now() - x.at > 12_000)) {
    made.splice(made.indexOf(m), 1);
    devices.push({ id: `d${Date.now()}`, person: m.person, state: "waiting", issues: [], joined: at(0), seen: at(0) });
  }
  devices = devices.map((d) => (d.state === "waiting" && Date.now() - Date.parse(d.joined) > 8_000 ? { ...d, state: "attention", issues: [{ key: "encryption", say: "The disk is not encrypted", do: "Linux encrypts the disk only while it is installed: save the files, then install it again with encryption switched on." }], name: "new-laptop", vendor: "Framework", model: "Laptop 13", serial: "FRANDGCP99", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: false, updated: at(DAY), restart: false, size: 512 * GB, free: 470 * GB, seen: at(0) } : d));
}

// One computer lags behind and one app does not install on it.
const full = (d: Pc): S["Device"] => ({ ...d, failed: [], apps: d.state === "waiting" || d.state === "erased" ? [] : settings.apps.filter((a) => !a.groups.length || d.person === "lea").map((a) => ({ id: a.id, name: a.name, ...(d.id === "d5" ? { state: "coming" as const } : d.id === "d2" && a.name === "Thunderbird" ? { state: "failed" as const, raw: "error: Unable to load summary from remote flathub: No space left on device" } : { state: "there" as const }) })) });
const view = (own?: string): S["Devices"] => ({
  enabled: on,
  devices: devices.filter((d) => !own || d.person === own).map(full),
  reports: REPORTS,
  acts: ACTS,
  settings,
  removeCommand: "sudo apt remove cell-device || sudo dnf remove cell-device",
});

/** Answers the devices' paths; undefined for any other. */
export function computers(role: string, me: string, refused: Refuse, method: string, [a, b, d, e]: (string | undefined)[], body: Record<string, unknown>, query?: URLSearchParams): { answer: unknown } | undefined {
  if (a === "device-apps") {
    if (role !== "admin") throw refused(403, "Only admins choose what computers get.");
    const q = query?.get("q")?.toLowerCase() ?? "";
    if (method === "GET") return { answer: { apps: STORE.filter((x) => `${x.name} ${x.what}`.toLowerCase().includes(q)) } };
    settings.apps = settings.apps.filter((x) => x.id !== b);
    if (method === "PUT") settings.apps.push({ id: b!, name: String(body.name), groups: (body.groups as string[] | undefined) ?? [] });
    return { answer: view() };
  }
  const own = a === "me" && b === "devices";
  if (a !== "devices" && !own) return undefined;
  arrive();
  const id = own ? d : b;
  if (!own && role !== "admin" && !(role === "auditor" && method === "GET")) throw refused(403, "Only admins and auditors see everyone's computers. Your own are under Your computers.");
  if (method === "GET" && !id) return { answer: view(own ? me : undefined) };
  if (method === "PUT" && id === "switch") {
    on = body.enabled === true;
    return { answer: view() };
  }
  if (method === "PUT" && id === "settings") return Object.assign(settings, body), { answer: view() };
  if (!own && id === "wifi") {
    if (method === "PUT") settings.wifi = String(body.name);
    else delete settings.wifi;
    return { answer: view() };
  }
  const act = own ? e : d;
  if (act) {
    const x = devices.find((y) => y.id === id && (!own || y.person === me));
    if (!x) throw refused(404, "This computer is not on the list.");
    if (act === "lost" && method === "PUT") Object.assign(x, { state: "lost", lost: at(0), lostBy: me, issues: [], closes: undefined });
    else if (act === "lost" && x.left) Object.assign(x, { state: "left", back: true, lost: undefined, lostBy: undefined, erasing: undefined });
    else if (act === "lost") Object.assign(x, { state: "good", lost: undefined, lostBy: undefined, locked: undefined, erasing: undefined });
    else if (act === "erase") {
      if (body.name !== x.name) throw refused(400, "That is not this computer's name.");
      x.erasing = true;
    } else if (act === "allowed") Object.assign(x, body.allowed ? { state: "attention", closes: undefined, allowedBy: me } : { closes: at(-30 * DAY), allowedBy: undefined });
    return { answer: full(x) };
  }
  if (own && method === "POST" && d === "codes" && !e) {
    if (!on) throw refused(409, "devices are switched off; an admin switches them on");
    made.push({ person: me, at: Date.now() });
    const packages = (["deb", "rpm"] as const).flatMap((kind) => (["amd64", "arm64"] as const).map((arch) => ({ kind, arch, url: `data:application/octet-stream,cell-device-${kind}-${arch}` })));
    return { answer: { packages, command: "curl -fsSL https://api.example.com/v0/devices/install.sh | CELL_DEVICE_CODE=7f3k9q2m4x8c1v6b5n0p bash", expiresAt: at(-3_600_000) } };
  }
  if (method === "DELETE" && id) {
    if (!devices.some((x) => x.id === id && (!own || x.person === me))) throw refused(404, "This computer is not in the list.");
    devices = devices.filter((x) => x.id !== id);
    return { answer: undefined };
  }
  throw refused(404, `No route ${method}.`);
}

