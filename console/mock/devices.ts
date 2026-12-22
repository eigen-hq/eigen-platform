// People's computers (E-623): the list, the switch, and one that joins
// twelve seconds after its line was made. MOCK_DEVICES=off starts as a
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

let on = process.env.MOCK_DEVICES !== "off";
const made: { person: string; at: number }[] = [];
let devices: S["Device"][] = [
  { id: "d1", person: "anna", state: "good", issues: [], joined: at(90 * DAY), seen: at(4 * 60_000), name: "anna-xps", vendor: "Dell Inc.", model: "XPS 13 9340", serial: "7XK2P04", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: true, updated: at(2 * DAY), restart: false, size: 512 * GB, free: 301 * GB },
  { id: "d2", person: "jonas", state: "attention", issues: [{ key: "updates", say: "No system update since 17 October 2026", do: "Open the system's updates and install what is there." }, { key: "restart", say: "An update waits for a restart", do: "Restart the computer." }], joined: at(80 * DAY), seen: at(8 * 60_000), name: "jonas-thinkpad", vendor: "LENOVO", model: "ThinkPad X1 Carbon Gen 12", serial: "PF4XW9QT", os: "Fedora Linux", version: "43 (Workstation Edition)", encrypted: true, updated: "2026-10-17T08:00:00Z", restart: true, size: 1000 * GB, free: 640 * GB },
  { id: "d3", person: "mira", state: "good", issues: [], joined: at(60 * DAY), seen: at(60_000), name: "mira-framework", vendor: "Framework", model: "Laptop 13", serial: "FRANDGCP06", os: "Debian GNU/Linux", version: "13 (trixie)", encrypted: true, updated: at(DAY), restart: false, size: 1000 * GB, free: 412 * GB },
  { id: "d4", person: "lea", state: "unknown", issues: [], joined: at(20 * DAY), seen: at(9 * 60_000), name: "lea-book", vendor: "HP", model: "EliteBook 840 G11", serial: "5CG4330ZQT", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", updated: at(5 * DAY), restart: false, size: 512 * GB, free: 220 * GB },
  { id: "d5", person: "paul", state: "quiet", issues: [], joined: at(120 * DAY), seen: at(31 * DAY), name: "paul-latitude", vendor: "Dell Inc.", model: "Latitude 7450", serial: "9QW1R73", os: "Ubuntu", version: "22.04.5 LTS (Jammy Jellyfish)", encrypted: true, updated: at(33 * DAY), restart: false, size: 256 * GB, free: 90 * GB },
];

if (process.env.MOCK_DEVICES) devices = [];

/** A computer comes in and tells about itself a little later. */
function arrive() {
  for (const m of made.filter((x) => Date.now() - x.at > 12_000)) {
    made.splice(made.indexOf(m), 1);
    devices.push({ id: `d${Date.now()}`, person: m.person, state: "waiting", issues: [], joined: at(0), seen: at(0) });
  }
  devices = devices.map((d) => (d.state === "waiting" && Date.now() - Date.parse(d.joined) > 8_000 ? { ...d, state: "attention", issues: [{ key: "encryption", say: "The disk is not encrypted", do: "Linux encrypts the disk only while it is installed: save the files, then install it again with encryption switched on." }], name: "new-laptop", vendor: "Framework", model: "Laptop 13", serial: "FRANDGCP99", os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)", encrypted: false, updated: at(DAY), restart: false, size: 512 * GB, free: 470 * GB, seen: at(0) } : d));
}

const view = (own?: string): S["Devices"] => ({
  enabled: on,
  devices: devices.filter((d) => !own || d.person === own),
  reports: REPORTS,
  removeCommand: "curl -fsSL https://api.example.com/v0/devices/join.sh | bash -s remove",
});

/** Answers the devices' paths; undefined for any other. */
export function computers(role: string, me: string, refused: Refuse, method: string, [a, b, d, e]: (string | undefined)[], body: Record<string, unknown>): { answer: unknown } | undefined {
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
  if (own && method === "POST" && d === "codes" && !e) {
    if (!on) throw refused(409, "devices are switched off; an admin switches them on");
    made.push({ person: me, at: Date.now() });
    return { answer: { command: "curl -fsSL https://api.example.com/v0/devices/join.sh | CELL_DEVICE_CODE=7f3k9q2m4x8c1v6b5n0p bash", expiresAt: at(-3_600_000) } };
  }
  if (method === "DELETE" && id) {
    if (!devices.some((x) => x.id === id && (!own || x.person === me))) throw refused(404, "This computer is not in the list.");
    devices = devices.filter((x) => x.id !== id);
    return { answer: undefined };
  }
  throw refused(404, `No route ${method}.`);
}

