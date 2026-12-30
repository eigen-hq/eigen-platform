<script lang="ts">
  // What is inside an app an install brings (E-410), as one open box: its
  // services in it, what the cell does for it wired up outside, what it runs
  // without as ghosts; under it its files, its settings, how it is built,
  // its ways in and what it is for, each a tile that opens all of it.
  import { basis } from "../../lib/capabilities";
  import { andList, BLOCKS, ENGINES, has, serviceGroups, uniqueServices, type AppService, type Deploy } from "../../lib/deploy";
  import type { Entry } from "../../lib/files";
  import { imageKeys, mark, serviceKeys, stackOf, type Mark as M } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Mark from "../../lib/ui/Mark.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Wires from "../../ds/viz/Wires.svelte";
  import Files from "./Files.svelte";
  import { blockMark, SHORT } from "./kit";
  import Reads, { byHand } from "./Reads.svelte";
  import Services from "./Services.svelte";
  import { ic } from "./words";
  import Fence from "../../ds/page/Fence.svelte";

  // entries: the source's tree, once the API gave it; used: the files the
  // platform read, from the top of the source. onadd has the packer prepare
  // the app again with a left-out service; absent, only asking is offered.
  let {
    d,
    shown,
    name,
    entries,
    truncated = false,
    used,
    domain,
    onadd,
  }: { d: Deploy; /** Its box stands on the page; its sheets open either way. */ shown: boolean; name: string; entries: Entry[] | null; truncated?: boolean; used: Map<string, string>; domain: string; onadd?: (s: AppService, helpers: AppService[]) => void } = $props();

  const scan = $derived(d.detected?.scan);
  const found = $derived(d.found);

  let open = $state<"" | "services" | "reads" | "stack" | "files" | "reach" | "job">("");
  let file = $state("");
  const openFile = (path = "") => {
    file = path;
    open = "files";
  };
  /** Opens the services, for the install's line on what is left out. */
  export function openServices() {
    open = "services";
  }
  /** Opens the files at path, from the top of the source: a find's own file (E-463). */
  export const showFile = (path: string) => openFile(path);
  // The scan's paths are from the app's folder; the tree's from the top.
  const top = (p: string) => [d.input.path, p].filter(Boolean).join("/");

  const services = $derived(uniqueServices(scan?.services));
  const g = $derived(serviceGroups(d.services));
  const grouped = $derived(!!d.services?.length);
  const inner = $derived<{ name: string; image?: string }[]>(grouped ? g.app : services);
  const vars = $derived(scan?.variables ?? []);
  const hands = $derived(byHand(vars));
  const stack = $derived(stackOf(entries ? entries.map((e) => e.path) : [...used.keys()]));
  const bases = $derived((scan?.files ?? []).filter((f) => f.kind === "dockerfile").map((f) => ({ path: top(f.path), images: f.images ?? [] })));
  const fileCount = $derived(entries?.filter((e) => e.kind !== "folder").length ?? 0);
  const personal = $derived(d.start?.mode === "personal");
  // What the cell gives it: from the sorted services, or from the setup the platform found.
  const engine = $derived(found?.database?.engine || "postgres");
  const cell = $derived<{ key: string; icon: IconName; mark?: M; name: string }[]>(
    BLOCKS.filter((b) => b.key !== "internet" && (found?.[b.key]?.use || g.cell.some((s) => s.by === b.key))).map((b) => ({ key: b.key, icon: ic(b.icon), mark: blockMark(b.key, engine), name: b.key === "database" ? (ENGINES.find(([k]) => k === engine)?.[1] ?? "Database") : SHORT[b.key] })),
  );
  const ports = $derived(found?.ports ?? []);
  const hosts = $derived(found?.hosts ?? []);
  const GATE = { oidc: ["Accounts", "People sign in with their account of the cell."], proxy: ["Cell's login", "People sign in before they reach it."], none: ["Open", "Anyone with the address opens it, without signing in."] } as const;
  const gate = $derived(GATE[found?.login ?? "proxy"]);
</script>

{#snippet face(s: { name: string; image?: string })}<span class="sv"><AppIcon title={s.name} mark={mark(serviceKeys(s))} size={44} /><small>{s.name}</small></span>{/snippet}

{#if shown}
<section class="dsec wide" aria-label="What is inside {name}"><Fence>
  <div class="ch"><span class="ct"><Icon name="apps" /><h2>What is inside</h2></span>{#if services.length}<button class="lk" onclick={() => (open = "services")}>{plural(services.length, "service")} ›</button>{/if}</div>
  {#if inner.length}
    <div class="pic">
      <Wires wires={[{ from: "cell", to: "app", both: true }]} />
      <div class="box" data-at="app">
        {#each inner.slice(0, 11) as s (s.name)}{@render face(s)}{/each}
        {#if inner.length > 11}<button class="sv more" onclick={() => (open = "services")}><b>+{inner.length - 11}</b><small>more</small></button>{/if}
      </div>
      {#if cell.length}
        <div class="cell" data-at="cell" aria-label="From the cell">
          <em>From the cell</em>
          {#each cell as b (b.key)}<span>{#if b.mark}<Mark mark={b.mark} size={18} />{:else}<Icon name={b.icon} size={18} />{/if}<b>{b.name}</b></span>{/each}
        </div>
      {/if}
    </div>
  {/if}
  {#if g.out.length && d.stage !== "WaitingForApproval"}
    <button class="out" onclick={() => (open = "services")} aria-label="{g.out.length} left out: {andList(g.out.map((s) => s.name))}. Add one">
      {#each g.out.slice(0, 6) as s (s.name)}<span class="gh"><AppIcon title={s.name} mark={mark(serviceKeys(s))} size={32} /></span>{/each}
      <b>{g.out.length} left out</b><span class="lk">Add one ›</span>
    </button>
  {/if}

  <div class="tiles">
    {#if d.source}
      <button onclick={() => openFile()} disabled={!entries}>
        <span class="tp">{#each stack.slice(0, 5) as x (x.key)}<Mark mark={x.mark} size={20} title={x.title} />{:else}<Icon name="files" size={20} />{/each}</span>
        <b>{entries ? plural(fileCount, "file") : "Its files"}</b>
      </button>
    {/if}
    {#if vars.length}
      <button onclick={() => (open = "reads")}>
        <span class="tp dots">{#each hands as x (x.key)}{#each x.vars as v}<i class="s-{x.key}"></i>{/each}{/each}</span>
        <b>{plural(vars.length, "setting")}</b>{#if hands[0]?.key === "enter"}<small>{hands[0].vars.length} from you</small>{/if}
      </button>
    {/if}
    {#if bases.length}
      <button onclick={() => (open = "stack")}>
        <span class="tp"><Mark mark={mark(["docker"])!} size={20} />{#each [...new Set(bases.flatMap((b) => b.images))].slice(0, 3) as i (i)}{@const m = mark(imageKeys(i))}{#if m}<Mark mark={m} size={20} />{/if}{/each}</span>
        <b>{plural(bases.length, "Dockerfile")}</b>
      </button>
    {/if}
    {#if found}
      <button onclick={() => (open = "reach")}>
        <span class="tp"><Icon name={!personal && found.login === "none" ? "globe" : "lock"} size={20} />{#each ports.slice(0, 3) as p}<em>{p.port}</em>{/each}</span>
        <b>Ways in</b><small>{[personal ? "Only you" : gate[0], ports.length ? plural(ports.length, "port") : "", hosts.length ? plural(hosts.length, "more name") : ""].filter(Boolean).join(", ")}</small>
      </button>
    {/if}
    {#if d.purpose}
      <button onclick={() => (open = "job")}>
        <span class="tp"><Icon name="know" size={20} /></span>
        <b>{d.purpose.capabilities[0]?.title ?? "Not said yet"}</b>{#if d.purpose.capabilities.length > 1}<small>+{d.purpose.capabilities.length - 1} more</small>{/if}
      </button>
    {/if}
  </div>
</Fence></section>
{/if}

{#if open === "services"}
  <Services {d} {name} {onadd} onclose={() => (open = "")} />
{:else if open === "reads"}
  <Reads {vars} onfile={(f) => openFile(top(f))} onclose={() => (open = "")} />
{:else if open === "stack"}
  <Sheet title="How it is built" icon="tools" onclose={() => (open = "")}>
    {#each bases as b (b.path)}
      <Row title={b.images.length ? andList(b.images.map((i) => i.split("/").pop() ?? i)) : "No image named"} note={b.path}>
        {#snippet lead()}<span class="mt neu"><Mark mark={mark([...b.images.flatMap(imageKeys), "docker"])!} size={16} /></span>{/snippet}
        {#snippet trail()}<button class="lk" onclick={() => openFile(b.path)}>Read ›</button>{/snippet}
      </Row>
    {/each}
  </Sheet>
{:else if open === "files" && entries}
  <Sheet title="Its files" icon="files" wide onclose={() => (open = "")}>
    <Files name={d.name} {entries} {truncated} {used} open={file} />
  </Sheet>
{:else if open === "reach" && found}
  <Sheet title="How people reach it" icon="login" onclose={() => (open = "")}>
    <Row icon="globe" title="{name}{domain ? `.${domain}` : ''}" note="Its address" />
    <Row icon="lock" title={personal ? "Only you" : gate[0]} note={personal ? "In a sandbox of its own" : gate[1]} />
    {#each ports as p}<Row icon="net" title="Port {p.port}/{p.protocol ?? 'TCP'}" note={p.description || "An admin opens it"} />{/each}
    {#each hosts as h (h.subdomain)}<Row icon="globe" title="{h.subdomain}{domain ? `.${domain}` : ''}" note={h.kind === "tcp" ? `A TLS stream to port ${h.port}` : "A web address"} />{/each}
    <h3>Building blocks</h3>
    {#each BLOCKS as b (b.key)}
      {@const on = has(found, b.key)}
      <Row icon={ic(b.icon)} title={b.title} note={on ? b.text : "Not used"} off={!on} />
    {/each}
  </Sheet>
{:else if open === "job" && d.purpose}
  <Sheet title="What it is for" icon="know" onclose={() => (open = "")}>
    {#each d.purpose.capabilities as j (j.capability)}<Row icon="check" title={j.title} />{/each}
    {#each d.purpose.gaps as x}<Row icon="info" title="Not on the list of jobs" note={x.what} />{/each}
    <p class="by">{basis(d.purpose)}</p>
  </Sheet>
{/if}

<style>
  .pic {
    position: relative;
    display: flex;
    align-items: center;
    gap: 56px;
    margin-top: var(--s4);
  }
  .box {
    flex: 1 1 0;
    display: grid;
    grid-template-columns: repeat(auto-fit, 88px);
    justify-content: center;
    gap: var(--s4) var(--s2);
    padding: var(--s5) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .sv {
    display: grid;
    justify-items: center;
    gap: 8px;
    min-width: 0;
    border: 0;
    padding: 0;
    background: none;
    color: inherit;
    font: inherit;
  }
  .sv small {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .more {
    cursor: pointer;
  }
  .more b {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 10px;
    background: var(--tint2);
    font-size: var(--t-sm);
  }
  .cell {
    position: relative;
    display: grid;
    gap: 6px;
  }
  .cell em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cell span {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 9px 14px;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .cell b {
    font-weight: 600;
    white-space: nowrap;
  }
  .out {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    margin-top: var(--s3);
    padding: 12px 16px;
    border: 0;
    border-radius: var(--r-md);
    background: color-mix(in oklch, var(--ink) 4%, transparent);
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
  }
  .out:hover {
    background: var(--tint2);
  }
  .out b {
    margin-left: 6px;
    font-weight: 600;
  }
  .out .lk {
    margin-left: auto;
  }
  .gh {
    opacity: 0.4;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: var(--s3);
    margin-top: var(--s3);
  }
  .tiles button {
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 2px;
    padding: 16px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .tiles button:hover {
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .tiles button:focus-visible,
  .out:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: 2px;
  }
  .tp {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 24px;
    margin-bottom: 10px;
  }
  .tp em {
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .tiles b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .tiles small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* A point for each, by who fills it in. */
  .dots {
    flex-wrap: wrap;
    align-content: center;
    overflow: hidden;
    gap: 4px;
  }
  .dots i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--c);
  }
  .s-enter {
    --c: var(--ink);
  }
  .s-made {
    --c: color-mix(in oklch, var(--ink) 60%, transparent);
  }
  .s-wired {
    --c: color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .s-set {
    --c: color-mix(in oklch, var(--ink) 18%, transparent);
  }
  :global(:root[data-lv]) .s-made {
    --c: var(--g2);
  }
  :global(:root[data-lv]) .s-wired {
    --c: var(--g1);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
    white-space: nowrap;
  }
  h3 {
    margin: var(--s5) 0 var(--s1);
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .by {
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @container sec (max-width: 620px) {
    .pic {
      flex-direction: column;
      align-items: stretch;
      gap: 32px;
    }
    .tiles {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .tp:not(.dots) {
      gap: 4px;
    }
  }
</style>
