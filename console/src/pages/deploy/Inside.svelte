<script lang="ts">
  // What is inside an app a deploy brings (E-410), as the sections of the
  // page: its services, its source, how people reach it, what it keeps and
  // what it is for. Each says it in one sentence and a picture; all of it,
  // down to every variable and every file, sits in a sheet one click
  // deeper. Once it has a manifest, the services say what runs in the app,
  // what the cell gives it instead and what it runs without (E-414), each
  // left-out one with what people go without and a way to add or ask.
  import { andList, BLOCKS, CELL_GIVES, ENGINES, has, serviceGroups, uniqueServices, type AppService, type Deploy, type Setup } from "../../lib/deploy";
  import { basis } from "../../lib/capabilities";
  import type { Entry } from "../../lib/files";
  import { fileMark, imageKeys, mark, serviceKeys, stackOf, type Mark as M } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Mark from "../../lib/ui/Mark.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Files from "./Files.svelte";
  import { ic } from "./words";

  type Scan = NonNullable<NonNullable<Deploy["detected"]>["scan"]>;
  type Var = NonNullable<Scan["variables"]>[number];
  type Service = NonNullable<Scan["services"]>[number];

  // entries: the source's tree, once the API gave it; used: the files the
  // platform read, from the top of the source. onadd has the packer prepare
  // the app again with a left-out service; absent, only asking is offered.
  let {
    d,
    entries,
    truncated = false,
    used,
    domain,
    onadd,
  }: { d: Deploy; entries: Entry[] | null; truncated?: boolean; used: Map<string, string>; domain: string; onadd?: (s: AppService, helpers: AppService[]) => void } = $props();

  const scan = $derived(d.detected?.scan);
  const found = $derived<Setup | undefined>(d.found);
  const name = $derived(d.start?.name ?? d.proposedName ?? d.name);

  // The sheet open, and the file the files sheet opens with.
  let open = $state<"" | "services" | "settings" | "stack" | "files" | "reach">("");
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
  const built = $derived(services.filter((s) => !s.image && s.build));
  const g = $derived(serviceGroups(d.services));
  const grouped = $derived(!!d.services?.length);
  const keysOf = (s: { name: string; image?: string }) => serviceKeys(s);
  const engine = $derived(ENGINES.find(([k]) => k === (found?.database?.engine || "postgres"))?.[1] ?? "PostgreSQL");
  const gives = (s: AppService) => {
    const x = CELL_GIVES[s.by ?? "entrance"];
    return s.by === "database" ? { ...x, title: `The cell's ${engine}` } : x;
  };
  const builtFrom = (s: { build?: string }) => top(s.build && s.build !== "." ? `${s.build}/Dockerfile` : "Dockerfile");
  function askAbout(s: AppService) {
    ask.open(s.blocked ? `What does ${name} lose without ${s.name}, and what can I do about it?` : `What does ${name} lose without ${s.name}, and should I add it?`, name, true);
  }
  // The services for the picture: what runs first, then what is left out.
  const pictured = $derived(grouped ? [...g.app, ...g.cell, ...g.out].map((s) => ({ s, out: s.runs === "out" })) : services.map((s) => ({ s, out: false })));

  // Variables in groups a person acts on.
  const GROUPS: { key: string; title: string; text: string; classes: Var["class"][] }[] = [
    { key: "enter", title: "You enter", text: "Values only a person knows, such as another service's key. You enter them once it is installed; nobody reads them back.", classes: ["credential"] },
    { key: "made", title: "Made by the platform", text: "Passwords and keys the app needs for itself. The platform makes them and keeps them in the cell.", classes: ["secret"] },
    { key: "wired", title: "Wired by the cell", text: "Where the database, cache, files, mail and sign-in are: the cell fills them in.", classes: ["database", "cache", "bucket", "login", "mail", "url", "port"] },
    { key: "set", title: "Settings", text: "Plain values with an example, such as the time zone. They can change after the install.", classes: ["setting"] },
  ];
  const CLASS: Record<Var["class"], string> = { credential: "you enter it", secret: "made for it", database: "database", cache: "cache", bucket: "files", login: "sign-in", mail: "mail", url: "address", port: "port", setting: "setting" };
  const vars = $derived(scan?.variables ?? []);
  const groups = $derived(GROUPS.map((x) => ({ ...x, vars: vars.filter((v) => x.classes.includes(v.class)) })).filter((x) => x.vars.length));
  let only = $state("all");
  let find = $state("");
  const listed = $derived(
    groups
      .filter((x) => only === "all" || x.key === only)
      .map((x) => ({ ...x, vars: x.vars.filter((v) => !find.trim() || v.name.toLowerCase().includes(find.trim().toLowerCase())) }))
      .filter((x) => x.vars.length),
  );

  // What it is built with: the languages and frameworks its files show,
  // and the images its Dockerfiles start from.
  const paths = $derived(entries ? entries.map((e) => e.path) : [...used.keys()]);
  const stack = $derived(stackOf(paths));
  const bases = $derived((scan?.files ?? []).filter((f) => f.kind === "dockerfile").map((f) => ({ path: top(f.path), images: f.images ?? [] })));
  const fileCount = $derived(entries?.filter((e) => e.kind !== "folder").length ?? 0);
  // The files that say most about how it runs: each once.
  const keyFiles = $derived.by(() => {
    const all = [...used.entries()];
    const one = (k: string) => all.filter(([, x]) => x === k).map(([p]) => p);
    return [...one("manifest").slice(0, 1), ...one("compose").slice(0, 1), ...one("env").slice(0, 1)];
  });
  const READ: Record<string, string> = { manifest: "Its App manifest", compose: "How its services run together", env: "Its example settings" };

  // What the cell gives it, from the setup the platform found.
  const blocks = $derived(BLOCKS.filter((b) => b.key !== "internet" && found?.[b.key]?.use));
  const blockMark = (k: (typeof BLOCKS)[number]["key"]): M | undefined =>
    k === "database" ? mark([found?.database?.engine === "mariadb" ? "mariadb" : found?.database?.engine === "mysql" ? "mysql" : "postgresql"]) : k === "cache" ? mark(["redis"]) : k === "turn" ? mark(["webrtc"]) : undefined;
  const LOGIN: Record<string, { title: string; text: string }> = {
    oidc: { title: "One account for everything", text: "People sign in with their account of the cell. Leaving the company closes it everywhere." },
    proxy: { title: "Behind the cell's sign-in", text: "People sign in before they reach it. The app itself knows no accounts." },
    none: { title: "Open to anyone", text: "Anyone with the address opens it, without signing in." },
  };
  const login = $derived(LOGIN[found?.login ?? "proxy"]!);
  const gib = (q?: string) => {
    const m = /^(\d+(?:\.\d+)?)(Mi|Gi|Ti)?$/.exec(q ?? "1Gi");
    return m ? Number(m[1]) * (m[2] === "Mi" ? 1 / 1024 : m[2] === "Ti" ? 1024 : 1) : 1;
  };
  const kept = $derived((found?.storage ?? []).reduce((n, s) => n + gib(s.size), 0));
  const ports = $derived(found?.ports ?? []);
  const hosts = $derived(found?.hosts ?? []);
  const personal = $derived(d.start?.mode === "personal");
</script>

{#snippet more(label: string, what: typeof open)}<button class="lk" onclick={() => (open = what)}>{label} ›</button>{/snippet}

{#snippet face(s: Service | AppService, size = 32)}<AppIcon title={s.name} mark={mark(keysOf(s))} {size} />{/snippet}

{#if services.length}
  <Section
    icon="apps"
    title="Services"
    statement={grouped ? (g.out.length ? `Runs without ${andList(g.out.map((s) => s.name))}` : `All ${plural(g.app.length + g.cell.length, "service")} run`) : plural(services.length, "service")}
    caption={grouped
      ? [g.app.length ? `${g.app.length} in the app` : "", g.cell.length ? `${g.cell.length} from the cell` : "", g.out.length ? `${g.out.length} left out` : ""].filter(Boolean).join(", ") + "."
      : built.length
        ? `${built.length} built from its source, ${services.length - built.length} ready-made.`
        : "All ready-made."}
  >
    {#snippet link()}{@render more("All", "services")}{/snippet}
    <div class="svcs" role="img" aria-label="Its services: {andList(pictured.map((x) => x.s.name))}">
      {#each pictured.slice(0, 12) as x (x.s.name)}<span class="sv" class:out={x.out}>{@render face(x.s, 36)}<small>{x.s.name}</small></span>{/each}
      {#if pictured.length > 12}<span class="sv"><span class="pl">+{pictured.length - 12}</span></span>{/if}
    </div>
    {#if grouped}
      {#if g.app.length}<Row icon="apps" title="In the app" note={andList(g.app.map((s) => s.name))} />{/if}
      {#if g.cell.length}<Row icon="server" title="From the cell" note="{andList(g.cell.map((s) => s.name))}: the cell does their work instead" />{/if}
    {:else}
      {#if built.length}<Row icon="tools" title="Built from its source" note={andList(built.map((s) => s.name))} />{/if}
      {#if services.length > built.length}<Row icon="cloud" title="Ready-made" note={andList(services.filter((s) => !built.includes(s)).map((s) => s.name))} />{/if}
    {/if}
    {#each g.out.slice(0, 2) as s (s.name)}
      {@const w = g.helpers.get(s.name) ?? []}
      <Row title="Without {s.name}" note={s.loses ?? "I do not know yet what it does for the app."}>
        {#snippet lead()}{@render face(s)}{/snippet}
        {#snippet trail()}
          {#if onadd && !s.blocked}<button class="b" onclick={() => onadd(s, w)}>Add it</button>{/if}
          {#if ask.can}<button class="b" onclick={() => askAbout(s)}>Ask</button>{/if}
        {/snippet}
      </Row>
    {/each}
  </Section>
{/if}

{#if d.source || vars.length}
  <Section
    icon="files"
    title="Its source"
    statement={entries ? plural(fileCount, "file") : vars.length ? plural(vars.length, "setting") : "Its files"}
    caption={[stack.length ? `Written in ${andList(stack.slice(0, 3).map((x) => x.title))}.` : "", used.size ? `I read ${used.size} files to understand it.` : ""].filter(Boolean).join(" ")}
  >
    {#snippet link()}{#if d.source}{@render more("All files", "files")}{/if}{/snippet}
    {#if stack.length}
      <div class="chips">{#each stack.slice(0, 6) as x (x.key)}<span class="chip"><Mark mark={x.mark} size={14} />{x.title}</span>{/each}</div>
    {/if}
    {#each keyFiles as p (p)}
      {@const m = fileMark(p)}
      <button class="prow sr fr" onclick={() => openFile(p)}>
        <span class="mt neu">{#if m}<Mark mark={m} size={16} />{:else}<Icon name="files" />{/if}</span>
        <span class="nm">{READ[used.get(p) ?? ""] ?? "A file I read"}<small>{p.split("/").pop()}</small></span>
        <span class="tr"><span class="lk">Read ›</span></span>
      </button>
    {/each}
    {#if vars.length}
      <button class="prow sr fr" onclick={() => (open = "settings")}>
        <span class="mt neu"><Icon name="sliders" /></span>
        <span class="nm">{plural(vars.length, "setting")}<small>{groups.map((x) => `${x.vars.length} ${x.key === "set" ? "plain" : x.title.toLowerCase()}`).join(", ")}</small></span>
        <span class="tr"><span class="bar" aria-hidden="true">{#each groups as x (x.key)}<i class="s-{x.key}" style:flex-grow={x.vars.length}></i>{/each}</span></span>
      </button>
    {/if}
    {#if bases.length}
      <button class="prow sr fr" onclick={() => (open = "stack")}>
        <span class="mt neu"><Icon name="tools" /></span>
        <span class="nm">How it is built<small>{bases.length === 1 ? bases[0]!.path.split("/").pop() : `From ${plural(bases.length, "Dockerfile")}`}</small></span>
        <span class="tr"><span class="lk">Details ›</span></span>
      </button>
    {/if}
  </Section>
{/if}

{#if found}
  <Section icon="login" title="How people reach it" statement={personal ? "Only you" : login.title} caption={personal ? "Through the cell's sign-in, in a sandbox of its own." : login.text}>
    {#snippet link()}{#if ports.length || hosts.length}{@render more("Details", "reach")}{/if}{/snippet}
    <Row icon="globe" title="Its address" note={domain ? `${name}.${domain}` : name} />
    {#if ports.length || hosts.length}
      <Row icon="net" title={[ports.length ? plural(ports.length, "port") : "", hosts.length ? plural(hosts.length, "name") : ""].filter(Boolean).join(" and ") + " more"} note="For clients other than a browser. An admin opens each." />
    {/if}
  </Section>

  <Section icon="server" title="What it keeps" statement={found.storage?.length ? `${Math.round(kept * 10) / 10} GiB kept` : "Starts fresh each time"} caption={found.storage?.length ? `${plural(found.storage.length, "folder")} it keeps across restarts, backed up every night.` : "It keeps no files across restarts."}>
    {#each blocks as b (b.key)}
      {@const m = blockMark(b.key)}
      <Row title={b.key === "database" ? `A ${engine} database` : b.title} note="Run by the cell for it, backed up with it">
        {#snippet lead()}<span class="mt neu">{#if m}<Mark mark={m} size={16} />{:else}<Icon name={ic(b.icon)} />{/if}</span>{/snippet}
      </Row>
    {:else}
      <Row icon="check" title="Brings what it needs" note="Nothing of the cell runs for it" />
    {/each}
  </Section>
{/if}

{#if d.purpose}
  <Section icon="know" title="What it is for" statement={d.purpose.capabilities.length ? andList(d.purpose.capabilities.map((j) => j.title)) : "Nobody has said yet"} caption={basis(d.purpose)}>
    {#each d.purpose.gaps as x (x.what)}<Row icon="info" title="Not on the list of jobs" note={x.what} />{/each}
  </Section>
{/if}

{#if open === "services"}
  <Sheet title="Services" icon="apps" wide onclose={() => (open = "")}>
    {#if grouped}
      {#if g.out.length}
        <h3>Left out</h3>
        <p class="lead">{name} runs without these. Add one and I prepare it again with it; nothing changes until you install it.</p>
        {#each g.out as s (s.name)}
          {@const w = g.helpers.get(s.name) ?? []}
          <Row title={s.name} note={[s.loses ?? "I do not know yet what it does for the app. Ask, and I read its files.", s.blocked ?? "", w.length ? `With ${andList(w.map((x) => x.name))}.` : "", s.profiles?.length ? "Optional in its Compose file." : ""].filter(Boolean).join(" ")}>
            {#snippet lead()}{@render face(s)}{/snippet}
            {#snippet trail()}
              {#if onadd && !s.blocked}<button class="b p" onclick={() => onadd(s, w)}>Add it</button>{/if}
              {#if ask.can}<button class="b" onclick={() => askAbout(s)}>Ask</button>{/if}
            {/snippet}
          </Row>
        {/each}
      {/if}
      {#if g.app.length}
        <h3>In the app</h3>
        {#each g.app as s (s.name)}
          <Row title={s.name} note={s.image ? "A ready-made image" : `Built from ${builtFrom(s)}`}>{#snippet lead()}{@render face(s)}{/snippet}</Row>
        {/each}
      {/if}
      {#if g.cell.length}
        <h3>From the cell</h3>
        <p class="lead">The cell does their work for {name} instead: nothing of theirs runs in the app.</p>
        {#each g.cell as s (s.name)}
          {@const x = gives(s)}
          <Row title="{s.name}: {x.title.toLowerCase()}" note={x.text}>{#snippet lead()}{@render face(s)}{/snippet}</Row>
        {/each}
      {/if}
    {:else}
      {#each services as s (s.name)}
        <Row title={s.name} note={[s.image ? "A ready-made image" : `Built from ${builtFrom(s)}`, s.dependsOn?.length ? `needs ${andList(s.dependsOn)}` : ""].filter(Boolean).join(", ")}>{#snippet lead()}{@render face(s)}{/snippet}</Row>
      {/each}
    {/if}
    <h3>For technicians</h3>
    <div class="ap-t">
      {#each services as s (s.name)}<div><span>{s.name}</span><b class="tt">{s.image ?? builtFrom(s)}{s.ports?.length ? ` · ${s.ports.join(", ")}` : ""}</b></div>{/each}
    </div>
  </Sheet>
{:else if open === "settings"}
  <Sheet title="Settings" icon="sliders" wide onclose={() => (open = "")}>
    <p class="lead">{plural(vars.length, "value")} the app reads, found in its files. Who fills each in:</p>
    <div class="flt">
      <Seg bind:value={only} label="Show" options={[["all", "All"], ...groups.map((x) => [x.key, x.title] as [string, string])]} />
      <label class="find"><Icon name="search" size={14} /><input bind:value={find} placeholder="Find a name" aria-label="Find a value" autocomplete="off" spellcheck="false" /></label>
    </div>
    {#each listed as x (x.key)}
      <h3><i class="sq s-{x.key}"></i>{x.title} · {x.vars.length}</h3>
      <p class="lead">{x.text}</p>
      {#each x.vars as v (v.name)}
        <div class="vr">
          <b class="tt">{v.name}</b>
          <span>{CLASS[v.class]}{v.required ? ", needed" : ""}{v.example ? ` · ${v.example}` : ""}</span>
          <span class="vf">{#each v.from ?? [] as f (f)}<button class="lk" onclick={() => openFile(top(f))}>{f.split("/").pop()}</button>{/each}</span>
        </div>
      {/each}
    {:else}
      <p class="lead">No value matches.</p>
    {/each}
  </Sheet>
{:else if open === "stack"}
  <Sheet title="How it is built" icon="tools" onclose={() => (open = "")}>
    {#if stack.length}<div class="chips">{#each stack as x (x.key)}<span class="chip"><Mark mark={x.mark} size={14} />{x.title}</span>{/each}</div>{/if}
    <h3>What it starts from</h3>
    {#each bases as b (b.path)}
      <button class="prow sr fr" onclick={() => openFile(b.path)}>
        <span class="mt neu"><Mark mark={mark(["docker"])!} size={16} /></span>
        <span class="nm">{b.images.length ? andList(b.images.map((i) => i.split("/").pop() ?? i)) : "No image named"}<small class="tt">{b.path}</small></span>
        <span class="tr">{#each b.images.slice(0, 1) as i (i)}{@const m = mark(imageKeys(i))}{#if m}<Mark mark={m} size={16} />{/if}{/each}</span>
      </button>
    {/each}
  </Sheet>
{:else if open === "files" && entries}
  <Sheet title="Its files" icon="files" wide onclose={() => (open = "")}>
    <Files name={d.name} {entries} {truncated} {used} open={file} />
  </Sheet>
{:else if open === "reach" && found}
  <Sheet title="How people reach it" icon="login" onclose={() => (open = "")}>
    <Row icon="globe" title="Its address" note="https://{name}{domain ? `.${domain}` : ''}" />
    {#each ports as p (p.port + (p.protocol ?? ""))}<Row icon="net" title="Port {p.port}/{p.protocol ?? 'TCP'}" note={p.description || "An admin opens it"} />{/each}
    {#each hosts as h (h.subdomain)}<Row icon="globe" title="{h.subdomain}{domain ? `.${domain}` : ''}" note={h.kind === "tcp" ? `A TLS stream to port ${h.port}` : "A web address"} />{/each}
    <h3>Sign-in</h3>
    <Row icon="lock" title={login.title} note={login.text} />
    <h3>Building blocks</h3>
    {#each BLOCKS as b (b.key)}
      {@const on = has(found, b.key, personal)}
      <Row icon={ic(b.icon)} title={b.title} note={on ? b.text : "Not used"} off={!on} />
    {/each}
  </Sheet>
{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .svcs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3) var(--s2);
    margin-bottom: var(--s2);
  }
  .sv {
    width: 56px;
    display: grid;
    justify-items: center;
    gap: 4px;
  }
  .sv small {
    max-width: 100%;
    font-size: var(--t-micro);
    color: var(--mute);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sv.out {
    opacity: 0.4;
  }
  .pl {
    width: 36px;
    height: 36px;
    border-radius: var(--r-md);
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: var(--s2);
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 10px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
  }
  .fr {
    margin: 0 -12px;
    width: calc(100% + 24px) !important;
  }
  .bar {
    display: flex;
    gap: 2px;
    width: 72px;
    height: 8px;
  }
  .bar i,
  .sq {
    display: block;
    border-radius: 2px;
    min-width: 4px;
  }
  .sq {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-right: 8px;
  }
  .s-enter {
    background: var(--ink);
  }
  .s-made {
    background: color-mix(in oklch, var(--ink) 60%, transparent);
  }
  .s-wired {
    background: color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .s-set {
    background: color-mix(in oklch, var(--ink) 18%, transparent);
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
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  h3:first-child {
    margin-top: 0;
  }
  .lead {
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.4;
  }
  .flt {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    margin-bottom: var(--s2);
  }
  .find {
    flex: 1 1 160px;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    outline: 0;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .vr {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto;
    gap: 8px 12px;
    align-items: baseline;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-cap);
  }
  .vr b {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .vr span {
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .vf {
    display: flex;
    gap: 8px;
  }
  .ap-t b {
    overflow-wrap: anywhere;
    font-weight: 500;
  }
  @media (max-width: 560px) {
    .vr {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
  }
</style>
