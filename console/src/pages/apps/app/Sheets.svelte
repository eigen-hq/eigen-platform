<script module lang="ts">
  import { Code } from "../../../shell/code.svelte";
  // One click deeper: its code comes once the page stands.
  const SHOWN = new Code(() => import("./Shown.svelte"));
</script>

<script lang="ts">
  // Everything one click deeper on the app page, one sheet at a time: a
  // card, a node of the picture or a tile names it, and it opens here.
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../../../ds/Sheet.svelte";
  import { soon } from "../../../shell/code.svelte";
  import Part from "../../../shell/Part.svelte";
  import type { AppPage, Peek } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const t = $derived(s.title);
  // A container keeps the last state of a pod that ended.
  const inside = $derived.by(() => {
    if (!s.inspect) return null;
    const p = s.pods?.find((x) => x.name === s.inspect!.pod.name);
    const c = p?.containers.find((x) => x.name === s.inspect!.c.name);
    return p && c ? { pod: p, c, gone: false } : { ...s.inspect, gone: true };
  });
  const git = $derived(app.adapted ? "" : s.source?.input.kind === "git" ? (s.source.input.url ?? "") : "");
  type Width = "" | "mid" | "wide";
  const heads = $derived<Partial<Record<Peek, [string, IconName, Width]>>>({
    access: [`Who can use ${t}`, "team", ""],
    address: [`Addresses of ${t}`, "globe", "wide"],
    devices: [`${t} on your devices`, "phone", "mid"],
    update: [`Version of ${t}`, "up", "mid"],
    usedFor: [`What ${t} is for`, "know", ""],
    keys: [`Keys of ${t}`, "key", ""],
    models: [`AI of ${t}`, "ai", "wide"],
    acts: [`${t} in people's name`, "robot", "wide"],
    wiring: [`What ${t} works with`, "map", "wide"],
    outside: [`What ${t} reaches outside`, "lan", ""],
    way: [`A place ${t} goes to`, "globe", "mid"],
    door: [`Who gets in to ${t}, and from where`, "lock", "wide"],
    purpose: [`What ${t} is for`, "know", "wide"],
    knowledge: [`${t} in Knowledge`, "know", "wide"],
    placement: [`Where ${t} runs`, "server", "wide"],
    store: [`Where ${t} keeps its data`, "server", "mid"],
    setup: [`Setup of ${t}`, "sliders", "wide"],
    datacopy: [`Data into ${t}`, "files", ""],
    database: [`Database of ${t}`, "db", ""],
    signin: [`Signing in to ${t}`, "login", "wide"],
    events: [`Events of ${t}`, "bell", "wide"],
    history: [`${t} over time`, "log", "wide"],
    backups: [`Backups of ${t}`, "backup", "mid"],
    mail: [`Mail of ${t}`, "mail", ""],
    calls: [`Calls of ${t}`, "phone", "wide"],
    source: [`Where ${t} comes from`, "files", "mid"],
    repo: [`${t} from its repository`, "log", "mid"],
    change: [`Change what ${t} can do`, "wrench", "wide"],
    notes: [`What I know about ${t}`, "book", "mid"],
    picture: [`What belongs to ${t}`, "map", "wide"],
    holes: [`Known vulnerabilities in ${t}`, "bug", "mid"],
    container: [inside ? (inside.c.name === s.name ? `Inside ${t}` : `${inside.c.name} of ${t}`) : t, "server", "wide"],
  });
  const head = $derived(s.peek && heads[s.peek]);
  soon(() => s.app, SHOWN);
</script>

{#if head}
  {#key s.peek}
    <Sheet title={head[0]} icon={head[1]} wide={head[2] === "wide"} mid={head[2] === "mid"} asks={s.peek !== "door"} onclose={s.close}>
      <Part of={SHOWN} height={220}>{#snippet children(P)}<P {s} {inside} {git} />{/snippet}</Part>
    </Sheet>
  {/key}
{/if}
