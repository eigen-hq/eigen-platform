<script lang="ts">
  // One app of the catalog (E-552, E-577): what comes with it as a picture,
  // the room it takes out of what is left, what does the job already, and
  // Install. Once asked, the same sheet is the way: asked, set up, answers,
  // and a happy end with Open it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { purposeName } from "../../../lib/apps";
  import { alreadyHere } from "../../../lib/capabilities";
  import { EXTRAS } from "../../../lib/extras";
  import { waiting, type RoomCheck } from "../../../lib/fits";
  import { logoKeys, mark } from "../../../lib/logos";
  import { sizeOf } from "../../../lib/room";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Kit from "./Kit.svelte";
  import Way from "./Way.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";
  import { Grow } from "../../storage/grow.svelte";
  import GrowSheet from "../../storage/GrowSheet.svelte";
  import NoRoom from "../../storage/NoRoom.svelte";

  type S = components["schemas"];
  let {
    e,
    apps,
    cell,
    state: st,
    asked = false,
    error,
    oninstall,
    ondrop,
    onclose,
  }: {
    e: S["CatalogEntry"];
    apps: S["App"][];
    cell: string;
    /** waits: it is noted and starts once there is room. */
    state: "own" | "here" | "coming" | "waits" | "asked" | "free";
    /** It was installed from this sheet: the end is said here. */
    asked?: boolean;
    error?: unknown;
    /** whenRoom: note it where there is none, instead of a refusal. */
    oninstall: (whenRoom?: boolean) => void;
    /** Takes an install back that waits for room. */
    ondrop: () => void;
    onclose: () => void;
  } = $props();

  let full = $state<S["CatalogEntry"]>();
  let room = $state.raw<RoomCheck>();
  let people = $state<S["User"][]>([]);
  let failed = $state<unknown>(null);
  async function load() {
    failed = null;
    try {
      [full, people] = await Promise.all([api.GET("/v0/catalog/{name}", { params: { path: { name: e.name } } }).then(must), api.GET("/v0/users").then(must), st === "free" || st === "waits" ? weigh() : undefined]);
    } catch (x) {
      failed = x;
    }
  }
  // Said before the click: whether a machine has room for it.
  const weigh = async () => void (room = must(await api.POST("/v0/room", { body: { apps: [{ catalog: e.name }] } })));
  void load();
  const grow = new Grow(() => void weigh().catch((x: unknown) => (failed = x)));

  const logo = $derived(mark(logoKeys({ name: e.name, title: e.title, spec: full?.manifest })));
  const groups = $derived((full?.manifest as { access?: { groups?: string[] } } | undefined)?.access?.groups ?? []);
  const fit = $derived(room?.wishes[0]);
  const short = $derived((st === "free" && waiting(room).length > 0) || st === "waits");
  // The API looked again and found none: the message says it, not a failure.
  const roomless = $derived(["no-room", "no-machine"].includes((error as { problem?: { code?: string } } | undefined)?.problem?.code ?? ""));
  const app = $derived(apps.find((a) => a.name === e.name));
  const same = $derived(app ? [] : alreadyHere(apps, e.capabilities.map((j) => j.capability)));
  const way = $derived(st === "here" ? 2 : st === "coming" ? 1 : 0);
  const pct = (n: number) => (room?.size.memory ? (100 * n) / room.size.memory : 0);
  const used = $derived(room ? room.size.memory - room.free.memory : 0);
</script>

{#if grow.open}<GrowSheet {grow} />{:else}
<Sheet title={purposeName(e.capabilities, e.usedFor) || e.title} icon="apps" wide {onclose}>
  <div class="hd"><span><b>{e.title}</b><small>{e.version}</small></span><p>{e.description}</p></div>

  {#if st === "coming" || st === "asked" || (asked && st === "here")}
    <Way at={way} />
    {#if st === "here"}
      <div class="yay">
        <Mascot mood="happy" size={56} ring />
        <b>{e.title} is yours.</b>
        <span class="act">{#if app?.url}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open it<Icon name="go" size={14} /></a>{/if}<a class="b" href="/apps/{encodeURIComponent(e.name)}">Who may open it</a></span>
      </div>
    {/if}
  {/if}

  {#if room && short}
    <NoRoom {room} {grow} without={st === "waits" ? "It is noted and starts by itself once there is room." : "Everything that runs stays as it is."} onfreed={weigh} onwait={st === "free" ? () => oninstall(true) : undefined} ondrop={st === "waits" ? ondrop : undefined} />
  {/if}
  <Kit {e} {logo} {people} {groups} {cell} />
  {#if failed}<Failure error={failed} doing="reading what it needs" onretry={load} />{/if}

  {#if room && fit && !short && st === "free"}
    {#if fit.fits === "unknown"}
      <p class="lg">How much room it takes shows once it runs. If it gets tight, I say so.</p>
    {:else if fit.memory}
      <div class="rm">
        <Bar pct={pct(used + fit.memory)} mark={pct(used)} label="It asks for {sizeOf(fit.memory)} of memory; {sizeOf(room.free.memory)} are free" />
        <span class="lg"><b>{sizeOf(fit.memory)}</b> of {sizeOf(room.free.memory)} free memory{fit.stops?.length ? `. ${fit.stops.map((x) => EXTRAS[x as keyof typeof EXTRAS]?.title ?? x).join(" and ")} makes room for it.` : fit.tight ? ". It fits, with little to spare." : ""}{fit.why ? `${fit.stops?.length || fit.tight ? "" : "."} ${fit.why}` : ""}</span>
      </div>
    {/if}
  {/if}

  {#if same.length && st === "free"}
    <div class="same"><span>{#each same.slice(0, 4) as x (x.app.name)}<a href="/apps/{encodeURIComponent(x.app.name)}" aria-label="{x.app.title || x.app.name} does this already"><AppIcon title={x.app.title || x.app.name} mark={mark(logoKeys(x.app))} size={32} /></a>{/each}</span><b>You have this already</b>{#if ask.can}<button class="b" onclick={() => ask.open(`Do we need ${e.title} beside ${same.map((x) => x.app.title || x.app.name).join(" and ")}?`, "Catalog")}>Ask</button>{/if}</div>
  {/if}

  {#if error && !roomless}<Failure {error} doing="installing {e.title}" onretry={() => oninstall()} />{/if}
  {#if st === "own"}<div class="act end"><a class="b p" href="/assistant">Switch yours on</a></div>
  {:else if st === "free" && !short}<div class="act end"><button class="b p" onclick={() => oninstall()}>{error ? "Try again" : "Install"}</button></div>
  {:else if st === "here" && !asked}<div class="act end"><a class="b p" href="/apps/{encodeURIComponent(e.name)}">Open its page</a></div>{/if}
</Sheet>
{/if}

<style>
  .hd {
    margin-bottom: var(--s4);
  }
  .hd b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .hd small {
    margin-left: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .hd p {
    margin: 4px 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  .rm {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
  }
  .lg {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lg b {
    color: var(--ink);
  }
  .same {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .same span {
    display: flex;
    gap: 6px;
  }
  .same .b {
    margin-left: auto;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    justify-content: center;
  }
  .act .b {
    height: 36px;
    padding: 0 18px;
    text-decoration: none;
  }
  .end {
    margin-top: var(--s5);
    justify-content: flex-start;
  }
  .yay {
    display: grid;
    justify-items: center;
    gap: var(--s3);
    padding: var(--s5) 0;
    text-align: center;
  }
  .yay b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .hd ~ :global(.kit) {
    margin-top: var(--s5);
  }
  @media (prefers-reduced-motion: no-preference) {
    .yay {
      animation: popin 0.5s var(--ease) backwards;
    }
  }
</style>
