// What a request's yes brings, as things for the picture (ds/viz/Kit). The
// API says each in a sentence and names it by an id (gains in
// requests_decide.go); what reaches past the app also keeps its sentence.
import type { Request } from "../../lib/request";
import { mark } from "../../lib/logos";
import type { IconName } from "@cell/ui/icons";
import type { Thing } from "../../ds/viz/Kit.svelte";

type Plan = NonNullable<Request["plan"]>;
type Gain = Plan["gets"][number];
const THINGS: Record<string, [IconName, string]> = {
  nologin: ["globe", "No sign-in"],
  port: ["net", "Open port"],
  host: ["globe", "Second address"],
  domain: ["globe", "Own address"],
  client: ["phone", "App on devices"],
  provisioning: ["team", "Names and addresses"],
  copy: ["copy", "Copied data"],
  datacopy: ["copy", "Copied data"],
  downloads: ["desktop", "Programs to install"],
  safeconfig: ["set", "Settings by agents"],
  sfu: ["phone", "Calls"],
  internet: ["globe", "Internet"],
  out: ["net", "Reaches outside"],
  bandwidth: ["up", "Much traffic"],
  mailboxes: ["mail", "People's mail"],
  api: ["ai", "Asks the platform"],
  events: ["bell", "Hears of requests"],
  apptools: ["apps", "Another app's data"],
  shareddb: ["db", "Shared database"],
  model: ["ai", "AI models"],
  speech: ["mic", "Speech"],
  context: ["know", "Knowledge"],
  bucketpublic: ["globe", "Public links"],
  mcp: ["robot", "Tools for assistants"],
  mail: ["mail", "Sends mail"],
  credential: ["key", "A key from you"],
  chart: ["cloud", "From outside"],
  image: ["cloud", "From outside"],
  source: ["cloud", "From outside"],
  network: ["lan", "Office network only"],
  database: ["db", "Database"],
  volumes: ["files", "Files"],
  bucket: ["files", "Uploads"],
  cache: ["spark", "Cache"],
  malwarescan: ["shield", "Virus check"],
  turn: ["phone", "Calls"],
};
const kind = (g: Gain) => g.id.split("/")[0]!;
/** An image the cell built itself, from what a person made. */
const ours = (g: Gain) => g.id.startsWith("image/registry.cell-system/");

export function thingsOf(plan: Plan): Thing[] {
  const seen = new Set<string>();
  return plan.gets.flatMap((g): Thing[] => {
    const k = kind(g);
    if (k === "login" || seen.has(k)) return [];
    seen.add(k);
    if (ours(g)) return [{ icon: "tools", name: "Made here" }];
    const [icon, name] = THINGS[k] ?? ([g.wide ? "globe" : "lock", g.says] as const);
    const size = k === "volumes" ? g.says.match(/[\d.,]+ [KMGT]B/)?.[0] : undefined;
    return [{ icon, name, size, mark: k === "database" ? mark(["postgresql"]) : undefined }];
  });
}

/** What reaches past the app and is not plain from its picture: said in full, as it is what one agrees to. */
export const reaches = (plan: Plan) => plan.gets.filter((g) => g.wide && kind(g) !== "mail" && !ours(g)).map((g) => g.says);

/** "512 MB of memory of 9.2 GB free", or "512 MB von 9,2 GB freiem Arbeitsspeicher": how much of what is free it takes, as bars. */
export function roomOf(says: string): { what: string; takes: string; free: string; share: number }[] {
  const n = (s: string) => {
    const [v, u] = s.replace(",", ".").split(" ");
    return Number(v) * 1024 ** "KMGT".indexOf(u![0]!);
  };
  return [...says.matchAll(/([\d.,]+ [KMGT]B) (?:of (\w+) of|von) ([\d.,]+ [KMGT]B)(?: freiem (\w+))?/g)].map(([, takes, what, free, was]) => ({ what: what ?? (was === "Speicherplatz" ? "disk" : "memory"), takes: takes!, free: free!, share: Math.min(1, n(takes!) / n(free!)) }));
}
