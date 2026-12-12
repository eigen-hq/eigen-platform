<script lang="ts">
  // What is inside an app a deploy brings, at a glance (E-410): its
  // services, settings, what it is built with, its files, and what the cell
  // gives it (ways in, sign-in, storage, building blocks). Each tile says
  // it in a few words and a picture; a click opens all of it one level
  // deeper, down to every variable and every file. Once it has a manifest,
  // the services say what runs in the app, what the cell gives it instead
  // and what it runs without (E-414), each left-out one with what people
  // go without and a way to add it or ask about it.
  import type { Snippet } from "svelte";
  import { andList, BLOCKS, CELL_GIVES, ENGINES, has, serviceGroups, uniqueServices, type AppService, type Deploy, type Setup } from "../lib/deploy";
  import type { Entry } from "../lib/files";
  import { imageKeys, mark, serviceKeys, stackOf, type Mark as M } from "../lib/logos";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Composer from "./Composer.svelte";
  import DeployFiles from "./DeployFiles.svelte";

  type Scan = NonNullable<NonNullable<Deploy["detected"]>["scan"]>;
  type Var = NonNullable<Scan["variables"]>[number];
  type Service = NonNullable<Scan["services"]>[number];

  // entries: the source's tree, once the API gave it; used: the files the
  // platform read, from the top of the source.
  // onadd: has the packer prepare the app again with a left-out service,
  // when the deploy can be prepared again; absent, only asking is offered.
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

  // Which drawer is open, and the file the files drawer opens with.
  let open = $state<"" | "services" | "settings" | "stack" | "files" | "setup">("");
  let section = $state("");
  let file = $state("");
  const openFile = (path = "") => {
    file = path;
    open = "files";
  };
  const openSetup = (s: string) => {
    section = s;
    open = "setup";
  };
  /** Opens the services, for the install card's line on what is left out. */
  export function openServices() {
    open = "services";
  }
  /** Opens the files at path, from the top of the source: a find's own file (E-463). */
  export const showFile = (path: string) => openFile(path);
  $effect(() => {
    if (open === "setup" && section) document.getElementById(`setup-${section}`)?.scrollIntoView({ block: "start" });
  });
  // The scan's paths are from the app's folder; the tree's from the top.
  const top = (p: string) => [d.input.path, p].filter(Boolean).join("/");

  // Services: a ready-made image's own logo, Docker's for one built here.
  const serviceMark = (s: Service): M | undefined => (s.image ? mark(imageKeys(s.image)) : mark(["docker"]));
  const services = $derived(uniqueServices(scan?.services));
  const composeFiles = $derived(new Set(scan?.services?.map((s) => s.file)).size);
  const built = $derived(services.filter((s) => !s.image && s.build));
  // What the app runs of them (E-414), once it has a manifest.
  const g = $derived(serviceGroups(d.services));
  const grouped = $derived(!!d.services?.length);
  const outOf = $derived(new Set(d.services?.filter((s) => s.runs === "out").map((s) => s.name)));
  const GROUP = [
    { key: "app", title: "In the app", text: "Runs as part of the app." },
    { key: "cell", title: "From the cell", text: "The cell does this for the app instead, kept and backed up with it." },
    { key: "out", title: "Left out", text: "The app runs without it." },
  ] as const;
  const engine = $derived(ENGINES.find(([k]) => k === (found?.database?.engine || "postgres"))?.[1] ?? "PostgreSQL");
  const gives = (s: AppService) => {
    const x = CELL_GIVES[s.by ?? "entrance"];
    return s.by === "database" ? { ...x, title: `The cell's ${engine}` } : x;
  };
  const givesMark = (s: AppService): M | undefined => (s.by === "database" || s.by === "cache" || s.by === "turn" ? blockMark(s.by) : undefined);
  const builtFrom = (s: { build?: string }) => top(s.build && s.build !== "." ? `${s.build}/Dockerfile` : "Dockerfile");
  // Asking about a service: the ask box below takes it as context, about
  // the installed app once there is one.
  let composer = $state<Composer>();
  let about = $state<AppService | null>(null);
  const askContext = $derived(
    about
      ? { label: about.name, note: `Asked from the console about the Compose service ${about.name}${about.image ? ` (${about.image})` : ""} of ${name}, deploy ${d.name}: ${about.runs === "out" ? `the app runs without it${about.blocked ? `; ${about.blocked}` : ""}` : about.runs === "cell" ? "the cell does its work instead" : "it runs in the app"}.` }
      : { label: `the services of ${name}`, note: `Asked from the console about the Compose services of ${name}, deploy ${d.name}.` },
  );
  function ask(s: AppService) {
    about = s;
    composer?.pick(s.blocked ? `What does ${name} lose without ${s.name}, and what can I do about it?` : `What does ${name} lose without ${s.name}, and should I add it?`);
  }
  // The services in columns by how they call each other: what nobody
  // depends on first (people reach it), then what those depend on.
  const layers = $derived.by(() => {
    const level = new Map<string, number>(services.map((s) => [s.name, 0]));
    for (let round = 0; round < services.length; round++) {
      for (const s of services) for (const dep of s.dependsOn ?? []) if (level.has(dep)) level.set(dep, Math.max(level.get(dep)!, level.get(s.name)! + 1));
    }
    const out: Service[][] = [];
    for (const s of services) (out[Math.min(level.get(s.name)!, 6)] ??= []).push(s);
    return out.filter(Boolean);
  });

  // Variables in groups a person acts on.
  const GROUPS: { key: string; title: string; text: string; classes: Var["class"][] }[] = [
    { key: "enter", title: "You enter", text: "Values only a person knows, such as another service's key. You enter them once it is installed; nobody reads them back.", classes: ["credential"] },
    { key: "made", title: "Made by the platform", text: "Passwords and keys the app needs for itself. The platform makes them and keeps them in the cell.", classes: ["secret"] },
    { key: "wired", title: "Wired by the cell", text: "Where the database, cache, files, mail and sign-in are: the cell fills them in.", classes: ["database", "cache", "bucket", "login", "mail", "url", "port"] },
    { key: "set", title: "Settings", text: "Plain values with an example, such as the time zone. They can change after the install.", classes: ["setting"] },
  ];
  const CLASS: Record<Var["class"], string> = { credential: "you enter", secret: "made for it", database: "database", cache: "cache", bucket: "files", login: "sign-in", mail: "mail", url: "address", port: "port", setting: "setting" };
  const vars = $derived(scan?.variables ?? []);
  const groups = $derived(GROUPS.map((g) => ({ ...g, vars: vars.filter((v) => g.classes.includes(v.class)) })).filter((g) => g.vars.length));
  let only = $state("all");
  let find = $state("");
  const listed = $derived(
    groups
      .filter((g) => only === "all" || g.key === only)
      .map((g) => ({ ...g, vars: g.vars.filter((v) => !find.trim() || v.name.toLowerCase().includes(find.trim().toLowerCase())) }))
      .filter((g) => g.vars.length),
  );

  // What it is built with: the languages and frameworks its files show,
  // and the images its Dockerfiles start from.
  const paths = $derived(entries ? entries.map((e) => e.path) : [...used.keys()]);
  const stack = $derived(stackOf(paths));
  const bases = $derived((scan?.files ?? []).filter((f) => f.kind === "dockerfile").map((f) => ({ path: top(f.path), images: f.images ?? [] })));
  const baseMarks = $derived.by(() => {
    const out = new Map<string, M>();
    for (const b of bases) for (const i of b.images) {
      const m = mark(imageKeys(i));
      if (m) out.set(("title" in m && m.title) || imageKeys(i)[0]!, m);
    }
    return [...out.entries()];
  });

  const fileCount = $derived(entries?.filter((e) => e.kind !== "folder").length ?? 0);
  // The files that say most about how it runs, first in the tile: each
  // once, Dockerfiles counted.
  const keyFiles = $derived.by(() => {
    const all = [...used.entries()];
    const one = (k: string) => all.filter(([, x]) => x === k).map(([p]) => p.split("/").pop()!);
    const docker = one("dockerfile");
    return [...one("manifest"), ...one("compose"), ...(docker.length > 1 ? [`${docker.length} Dockerfiles`] : docker), ...one("env")].slice(0, 4);
  });

  // What the cell gives it, from the setup the platform found.
  const blocks = $derived(BLOCKS.filter((b) => b.key !== "internet" && found?.[b.key]?.use));
  const blockMark = (k: (typeof BLOCKS)[number]["key"]): M | undefined =>
    k === "database" ? mark([found?.database?.engine === "mariadb" ? "mariadb" : found?.database?.engine === "mysql" ? "mysql" : "postgresql"]) : k === "cache" ? mark(["redis"]) : k === "turn" ? mark(["webrtc"]) : undefined;
  const LOGIN: Record<string, { title: string; text: string }> = {
    oidc: { title: "Cell accounts", text: "People sign in to it with their account of the cell (OpenID Connect): one login for every app, and leaving the company closes it everywhere." },
    proxy: { title: "Behind the cell's login", text: "The cell asks people to sign in before they reach the app. The app itself knows no accounts." },
    none: { title: "Open", text: "Anyone with the address opens it, without signing in." },
  };
  const login = $derived(LOGIN[found?.login ?? "proxy"]!);
  const gib = (q?: string) => {
    const m = /^(\d+(?:\.\d+)?)(Mi|Gi|Ti)?$/.exec(q ?? "1Gi");
    return m ? Number(m[1]) * (m[2] === "Mi" ? 1 / 1024 : m[2] === "Ti" ? 1024 : 1) : 1;
  };
  const kept = $derived((found?.storage ?? []).reduce((n, s) => n + gib(s.size), 0));
  const ports = $derived(found?.ports ?? []);
  const hosts = $derived(found?.hosts ?? []);

  const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
</script>

{#snippet tile(icon: IconName, title: string, onclick: () => void, body: Snippet, label: string)}
  <button type="button" class="tile" {onclick} aria-label={label}>
    <span class="th"><Icon name={icon} size={14} /><span>{title}</span><span class="more"><Icon name="right" size={13} stroke={2} /></span></span>
    {@render body()}
  </button>
{/snippet}

<div class="tiles">
  {#if grouped}
    {#snippet svc()}
      <strong class="big">{g.out.length ? `${g.out.length} left out` : "Runs complete"}</strong>
      <span class="rows3">
        {#each GROUP as k (k.key)}
          {#if g[k.key].length}
            <span class="r3" class:out={k.key === "out"}>
              <span class="r3t">{k.title}</span>
              <span class="logos">
                {#each g[k.key].slice(0, 4) as s (s.name)}<span class="lg" title={s.name}><Logo keys={serviceKeys(s)} title={s.name} size={22} /></span>{/each}
                {#if g[k.key].length > 4}<span class="plus">+{g[k.key].length - 4}</span>{/if}
              </span>
            </span>
          {/if}
        {/each}
      </span>
      <small>{g.out.length ? `Runs without ${andList(g.out.map((s) => s.name))}` : `All ${plural(g.app.length + g.cell.length, "service")} run, in the app or from the cell`}</small>
    {/snippet}
    {@render tile("layers", "Services", () => (open = "services"), svc, g.out.length ? `Services: ${g.out.length} left out, open all` : "Services: all run, open all")}
  {:else if services.length}
    {#snippet svc()}
      <strong class="big">{plural(services.length, "service")}</strong>
      <span class="logos">
        {#each services.slice(0, 7) as s (s.name)}
          <span class="lg" title="{s.name}: {s.image ?? `built from ${s.build}`}"><Logo keys={serviceKeys(s)} title={s.name} size={28} /></span>
        {/each}
        {#if services.length > 7}<span class="plus">+{services.length - 7}</span>{/if}
      </span>
      <small>{built.length ? `${built.length} built from this repository, ${services.length - built.length} ready-made` : "all ready-made images"}</small>
    {/snippet}
    {@render tile("layers", "Services", () => (open = "services"), svc, `Services: ${services.length}, open all`)}
  {/if}

  {#if vars.length}
    {#snippet set()}
      <strong class="big">{plural(vars.length, "setting")}</strong>
      <span class="bar" aria-hidden="true">
        {#each groups as g (g.key)}<span class="seg {g.key}" style:flex-grow={g.vars.length}></span>{/each}
      </span>
      <span class="legend">
        {#each groups as g (g.key)}<span><i class="sw {g.key}"></i>{g.vars.length} {g.title.toLowerCase()}</span>{/each}
      </span>
    {/snippet}
    {@render tile("wrench", "Settings and secrets", () => (open = "settings"), set, `Settings and secrets: ${vars.length}, open all`)}
  {/if}

  {#if stack.length || baseMarks.length}
    {#snippet st()}
      <span class="chips">
        {#each stack.slice(0, 6) as x (x.key)}<span class="chip"><Mark mark={x.mark} size={13} />{x.title}</span>{/each}
      </span>
      {#if baseMarks.length}<small>Starts from {baseMarks.map(([k]) => k).join(", ")}</small>{/if}
    {/snippet}
    {@render tile("code", "Built with", () => (open = "stack"), st, "Built with: open the details")}
  {/if}

  {#if d.source}
    {#snippet fl()}
      <strong class="big">{entries ? plural(fileCount, "file") : "Files"}</strong>
      <span class="chips">
        {#each keyFiles as p (p)}
          {@const m = /Dockerfile|compose/.test(p) ? mark(["docker"]) : /env/.test(p) ? mark(["dotenv"]) : undefined}
          <span class="chip mono">{#if m}<Mark mark={m} size={12} />{:else}<Icon name="file" size={12} />{/if}{p}</span>
        {/each}
      </span>
      <small><span class="dot" aria-hidden="true"></span>{plural(used.size, "file")} read by the platform</small>
    {/snippet}
    {@render tile("folder", "Files", () => openFile(), fl, "Files: open the file tree")}
  {/if}

  {#if found}
    {#snippet ways()}
      <strong class="big mono">{name}{#if domain}<span class="dim">.{domain}</span>{/if}</strong>
      {#if ports.length}
        <span class="chips">{#each ports.slice(0, 5) as p (p.port + (p.protocol ?? ""))}<span class="chip mono">{p.port}{p.protocol === "UDP" ? "/udp" : ""}</span>{/each}</span>
        <small>{plural(ports.length, "port")} for clients other than a browser{hosts.length ? `, ${plural(hosts.length, "name")} more` : ""}</small>
      {:else}
        <small>A web address, nothing else open</small>
      {/if}
    {/snippet}
    {@render tile("globe", "Ways in", () => openSetup("ways"), ways, "Ways in: open the details")}

    {#snippet sign()}
      <strong class="big">{login.title}</strong>
      <small>{found?.login === "none" ? "No sign-in" : "Only people of the company"}</small>
    {/snippet}
    {@render tile("lock", "Sign-in", () => openSetup("login"), sign, `Sign-in: ${login.title}`)}

    {#snippet store()}
      <strong class="big">{(found?.storage ?? []).length ? `${Math.round(kept * 10) / 10} GiB kept` : "Nothing kept"}</strong>
      <small>{(found?.storage ?? []).length ? `${plural(found?.storage?.length ?? 0, "folder")} it keeps across restarts, backed up` : "Everything starts fresh after a restart"}</small>
    {/snippet}
    {@render tile("disk", "Storage", () => openSetup("storage"), store, "Storage: open the details")}

    {#snippet bl()}
      {#if blocks.length}
        <span class="chips">
          {#each blocks as b (b.key)}
            {@const m = blockMark(b.key)}
            <span class="chip">{#if m}<Mark mark={m} size={13} />{:else}<Icon name={b.icon} size={13} />{/if}{b.key === "database" ? (ENGINES.find(([k]) => k === (found?.database?.engine || "postgres"))?.[1] ?? b.title) : b.title}</span>
          {/each}
        </span>
        <small>Run by the cell for it, backed up with it</small>
      {:else}
        <strong class="big">None</strong><small>It brings everything it needs</small>
      {/if}
    {/snippet}
    {@render tile("cell", "From the cell", () => openSetup("blocks"), bl, "Building blocks from the cell: open the details")}
  {/if}
</div>

{#snippet raw()}
  <div class="map" aria-label="How the services call each other">
    {#each layers as col, i (i)}
      {#if i}<span class="arrow" aria-hidden="true"><Icon name="right" size={16} stroke={1.6} /></span>{/if}
      <ul>
        {#each col as s (s.name)}
          <li class:out={outOf.has(s.name)} title={outOf.has(s.name) ? `${s.name}: left out` : s.name}><Logo keys={serviceKeys(s)} title={s.name} size={26} /><span>{s.name}</span></li>
        {/each}
      </ul>
    {/each}
  </div>
  <ul class="svc">
    {#each services as s (s.name)}
      {@const m = serviceMark(s)}
      <li>
        <Logo keys={serviceKeys(s)} title={s.name} size={36} />
        <div class="sd">
          <strong>{s.name}</strong>
          {#if s.image}
            <span class="mono img">{s.image}</span>
          {:else if s.build}
            <span class="img">Built here, from <button type="button" class="link mono" onclick={() => openFile(builtFrom(s))}>{#if m}<Mark mark={m} size={12} />{/if}{builtFrom(s)}</button></span>
          {/if}
          {#if s.ports?.length || s.volumes?.length || s.dependsOn?.length || s.profiles?.length}
            <dl>
              {#if s.ports?.length}<div><dt>Ports</dt><dd>{#each s.ports as p (p)}<span class="chip mono">{p}</span>{/each}</dd></div>{/if}
              {#if s.volumes?.length}<div><dt>Keeps</dt><dd>{#each s.volumes as v (v)}<span class="chip mono">{v.split(":")[1] ?? v}</span>{/each}</dd></div>{/if}
              {#if s.dependsOn?.length}<div><dt>Needs</dt><dd>{#each s.dependsOn as x (x)}<span class="chip">{x}</span>{/each}</dd></div>{/if}
              {#if s.profiles?.length}<div><dt>Profile</dt><dd>{#each s.profiles as x (x)}<span class="chip mono">{x}</span>{/each}</dd></div>{/if}
            </dl>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
{/snippet}

{#if open === "services" && grouped}
  <Drawer wide title="Services" subtitle={g.out.length ? `${name} runs without ${plural(g.out.length, "of its services", "of its services")}: what people go without, and how to add one.` : `${name} runs all of its services, in the app or from the cell.`} onclose={() => (open = "")}>
    <div class="groups three">
      {#each GROUP as k (k.key)}
        <div class="gs" class:warn={k.key === "out" && g.out.length}><strong>{g[k.key].length}</strong><span>{k.title}</span></div>
      {/each}
    </div>

    {#if g.out.length}
      <section class="sg" aria-labelledby="sg-out">
        <h3 id="sg-out"><span class="gd out" aria-hidden="true"></span>Left out<span>{g.out.length}</span></h3>
        <p>{name} runs without these. <strong>Add it</strong> has the packer prepare {name} again with it; nothing changes until you install it.</p>
        <ul class="outs">
          {#each g.out as s (s.name)}
            {@const w = g.helpers.get(s.name) ?? []}
            <li>
              <Logo keys={serviceKeys(s)} title={s.name} size={40} />
              <div class="od">
                <strong>{s.name}</strong>
                <span class="loses">{s.loses ?? "The platform does not know what it does for the app. Ask, and the agent reads its files."}</span>
                {#if s.blocked}<span class="blocked"><Icon name="alert" size={13} stroke={2} />{s.blocked}</span>{/if}
                {#if s.profiles?.length || w.length}
                  <span class="meta">
                    {#if s.profiles?.length}<span>Optional in its Compose file</span>{/if}
                    {#if w.length}<span>With {andList(w.map((x) => x.name))}</span>{/if}
                  </span>
                {/if}
              </div>
              <div class="oa">
                {#if onadd && !s.blocked}<Button size="sm" onclick={() => onadd(s, w)}><Icon name="plus" size={13} stroke={2} />Add it</Button>{/if}
                <Button size="sm" kind="outline" onclick={() => ask(s)}>Ask</Button>
              </div>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if g.app.length}
      <section class="sg" aria-labelledby="sg-app">
        <h3 id="sg-app"><span class="gd app" aria-hidden="true"></span>In the app<span>{g.app.length}</span></h3>
        <ul class="ins">
          {#each g.app as s (s.name)}
            <li>
              <Logo keys={serviceKeys(s)} title={s.name} size={28} />
              <strong>{s.name}</strong>
              {#if s.image}<span class="mono dim">{s.image}</span>{:else if s.build}<button type="button" class="link mono" onclick={() => openFile(builtFrom(s))}>Built from {builtFrom(s)}</button>{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if g.cell.length}
      <section class="sg" aria-labelledby="sg-cell">
        <h3 id="sg-cell"><span class="gd cell" aria-hidden="true"></span>From the cell<span>{g.cell.length}</span></h3>
        <p>The cell does their work for {name} instead: nothing of theirs runs in the app.</p>
        <ul class="ins">
          {#each g.cell as s (s.name)}
            {@const x = gives(s)}
            {@const m = givesMark(s)}
            <li>
              <Logo keys={serviceKeys(s)} title={s.name} size={28} />
              <strong>{s.name}</strong>
              <span class="arrow" aria-hidden="true"><Icon name="arrow" size={14} stroke={1.8} /></span>
              <span class="by"><span class="bym">{#if m}<Mark mark={m} size={14} />{:else}<Icon name={x.icon} size={14} />{/if}</span><span><b>{x.title}</b> {x.text}</span></span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    <details class="raw">
      <summary><Icon name="right" size={13} stroke={2} />How they call each other, and every detail</summary>
      {@render raw()}
    </details>

    <div class="ask">
      <Composer bind:this={composer} big={false} app={d.stage === "Ready" ? d.app : undefined} title={name} context={askContext} />
    </div>
  </Drawer>
{:else if open === "services"}
  <Drawer wide title="Services" subtitle="What runs for {name}: {plural(services.length, 'service')} from {composeFiles > 1 ? `${composeFiles} Compose files` : (scan?.services?.[0]?.file ?? 'the Compose file')}, in the order people reach them." onclose={() => (open = "")}>
    {@render raw()}
  </Drawer>
{:else if open === "settings"}
  <Drawer wide title="Settings and secrets" subtitle="{plural(vars.length, 'variable')} the app reads, found in its files. Who fills each in:" onclose={() => (open = "")}>
    <div class="groups">
      {#each groups as g (g.key)}
        <div class="gs"><i class="sw {g.key}"></i><strong>{g.vars.length}</strong><span>{g.title}</span></div>
      {/each}
    </div>
    <div class="filters">
      <Segmented bind:value={only} label="Show" options={[["all", "All"], ...groups.map((g) => [g.key, g.title] as [string, string])]} />
      <label class="find"><Icon name="search" size={14} /><input bind:value={find} placeholder="Find a name" aria-label="Find a variable" autocomplete="off" spellcheck="false" /></label>
    </div>
    {#each listed as g (g.key)}
      <section class="vg" aria-label={g.title}>
        <h3><i class="sw {g.key}"></i>{g.title}<span>{g.vars.length}</span></h3>
        <p>{g.text}</p>
        <ul class="vars">
          {#each g.vars as v (v.name)}
            <li>
              <span class="vn mono">{v.name}</span>
              <span class="vc">{CLASS[v.class]}{#if v.required}<span class="req">needed</span>{/if}</span>
              <span class="ve mono">{v.example ?? ""}</span>
              <span class="vf">{#each v.from ?? [] as f (f)}<button type="button" class="link mono" onclick={() => openFile(top(f))}>{f.split("/").pop()}</button>{/each}</span>
            </li>
          {/each}
        </ul>
      </section>
    {:else}
      <p class="none">No variable matches.</p>
    {/each}
  </Drawer>
{:else if open === "stack"}
  <Drawer title="Built with" subtitle="What {name} is written in and starts from, as its files show." onclose={() => (open = "")}>
    {#if stack.length}
      <ul class="stack">
        {#each stack as x (x.key)}<li><Logo keys={[x.key]} title={x.title} size={32} /><span>{x.title}</span></li>{/each}
      </ul>
    {/if}
    {#if bases.length}
      <h3 class="h">The images it starts from</h3>
      <ul class="bases">
        {#each bases as b (b.path)}
          <li>
            <button type="button" class="link mono" onclick={() => openFile(b.path)}><Mark mark={mark(["docker"])!} size={13} />{b.path}</button>
            <span class="imgs">
              {#each b.images as i (i)}<span class="chip mono"><Logo keys={imageKeys(i)} title={i} size={18} />{i}</span>{:else}<span class="dim">no image named</span>{/each}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  </Drawer>
{:else if open === "files" && entries}
  <Drawer fill title="Files" subtitle="{d.input.url?.replace(/^https:\/\//, '') ?? 'The source'}{d.commit ? ` at ${d.commit.slice(0, 7)}` : ''}" onclose={() => (open = "")}>
    <DeployFiles name={d.name} {entries} {truncated} {used} open={file} />
  </Drawer>
{:else if open === "setup" && found}
  <Drawer title="What the cell gives it" subtitle="The setup the platform found for {name}. Adjust it before the install." onclose={() => (open = "")}>
    <section id="setup-ways" class="ss">
      <h3 class="h">Ways in</h3>
      <p class="addr mono">https://{name}{domain ? `.${domain}` : ""}</p>
      {#if ports.length}
        <ul class="rows">
          {#each ports as p (p.port + (p.protocol ?? ""))}<li><span class="mono">{p.port}/{p.protocol ?? "TCP"}</span><span>{p.description || "An admin opens it"}</span></li>{/each}
        </ul>
      {/if}
      {#each hosts as h (h.subdomain)}<p class="note mono">{h.subdomain}{domain ? `.${domain}` : ""} <span class="dim">{h.kind === "tcp" ? `a TLS stream to port ${h.port}` : "a web address"}</span></p>{/each}
    </section>
    <section id="setup-login" class="ss">
      <h3 class="h">Sign-in</h3>
      <p class="note"><strong>{login.title}.</strong> {login.text}</p>
    </section>
    <section id="setup-storage" class="ss">
      <h3 class="h">Storage</h3>
      {#if found.storage?.length}
        <ul class="rows">{#each found.storage as s (s.path)}<li><span class="mono">{s.path}</span><span>{gib(s.size)} GiB, backed up</span></li>{/each}</ul>
      {:else}<p class="note">Nothing: everything starts fresh after a restart.</p>{/if}
    </section>
    <section id="setup-blocks" class="ss">
      <h3 class="h">Building blocks</h3>
      <ul class="rows">
        {#each BLOCKS as b (b.key)}
          {@const on = has(found, b.key, d.start?.mode === "personal")}
          {@const m = blockMark(b.key)}
          <li class:off={!on}><span class="bk">{#if m}<Mark mark={m} size={14} />{:else}<Icon name={b.icon} size={14} />{/if}{b.title}</span><span>{on ? b.text : "Not used"}{#if on}<small class="mono">{found[b.key]?.env || b.env}</small>{/if}</span></li>
        {/each}
      </ul>
    </section>
    {#if found.settings?.length || found.secrets?.length}
      <section class="ss">
        <h3 class="h">Values</h3>
        <ul class="rows">
          {#each found.settings ?? [] as s (s.name)}<li><span class="mono">{s.name}</span><span class="mono">{s.value}</span></li>{/each}
          {#each found.secrets ?? [] as s (s.name)}<li><span class="mono">{s.name}</span><span><Icon name="lock" size={12} stroke={2} /> you enter it after the install{#if s.description}: {s.description}{/if}</span></li>{/each}
        </ul>
      </section>
    {/if}
  </Drawer>
{/if}

<style>
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 12px;
  }
  .tile {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 10px;
    min-width: 0;
    min-height: 136px;
    padding: 16px 16px 15px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    color: inherit;
    text-align: left;
    transition:
      border-color 0.16s ease,
      background-color 0.16s ease;
  }
  .tile:hover {
    border-color: var(--color-line-strong);
    background: var(--color-surface);
  }
  .tile:focus-visible {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .th {
    display: flex;
    align-items: center;
    gap: 7px;
    width: 100%;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .more {
    margin-left: auto;
    opacity: 0;
    transition: opacity 0.16s ease;
  }
  .tile:hover .more,
  .tile:focus-visible .more {
    opacity: 1;
  }
  .big {
    font-size: 17px;
    font-weight: 600;
    letter-spacing: -0.01em;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .big.mono {
    font-size: 14.5px;
  }
  .dim {
    color: var(--color-muted);
    font-weight: 400;
  }
  .tile small {
    margin-top: auto;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .logos {
    display: flex;
    align-items: center;
  }
  .lg + .lg {
    margin-left: -6px;
  }
  .lg {
    display: inline-flex;
    border-radius: 9px;
    box-shadow: 0 0 0 2px var(--color-surface-2);
  }
  .tile:hover .lg {
    box-shadow: 0 0 0 2px var(--color-surface);
  }
  .plus {
    margin-left: 6px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 8px;
    border-radius: var(--radius-chip);
    background: var(--color-tile);
    color: var(--color-ink);
    font-size: 12px;
    white-space: nowrap;
  }
  .chip.mono {
    font-size: 11.5px;
  }
  .dot {
    display: inline-block;
    width: 6px;
    height: 6px;
    margin-right: 6px;
    border-radius: 50%;
    background: var(--color-ok);
    vertical-align: 1px;
  }
  /* Who fills a variable in: ink for what waits for a person, then lighter. */
  .bar {
    display: flex;
    gap: 2px;
    width: 100%;
    height: 8px;
    border-radius: 4px;
    overflow: hidden;
  }
  .seg {
    flex-basis: 0;
  }
  .enter {
    background: var(--color-ink);
  }
  .made {
    background: var(--color-text);
  }
  .wired {
    background: var(--color-muted);
    opacity: 0.55;
  }
  .set {
    background: var(--color-line-strong);
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    font-size: 12px;
    color: var(--color-text);
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sw {
    display: inline-block;
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 2px;
  }

  /* Drawers. */
  .h {
    margin: 0 0 10px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-muted);
  }
  .map {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 16px;
    overflow-x: auto;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .map ul {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .map li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px 6px 6px;
    border-radius: 10px;
    background: var(--color-surface);
    border: 1px solid var(--color-line);
    font-size: 13px;
    white-space: nowrap;
  }
  .arrow {
    flex: none;
    color: var(--color-muted);
  }
  .svc {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .svc li {
    display: flex;
    gap: 14px;
    padding: 14px 0;
  }
  .svc li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .sd {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .sd strong {
    font-size: 14px;
  }
  .img {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .sd dl {
    display: grid;
    gap: 6px;
    margin: 6px 0 0;
  }
  .sd dl div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .sd dt {
    width: 52px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .sd dd {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin: 0;
  }
  .link {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 0;
    padding: 0;
    background: none;
    color: var(--color-ink);
    font-size: 12px;
    text-decoration: underline;
    text-decoration-color: var(--color-line-strong);
    text-underline-offset: 3px;
  }
  .link:hover {
    text-decoration-color: currentColor;
  }
  .groups {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 8px;
  }
  .gs {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: center;
    gap: 2px 8px;
    padding: 12px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .gs strong {
    font-size: 20px;
  }
  .gs span {
    grid-column: 1 / -1;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: 1;
    min-width: 160px;
    height: 34px;
    padding: 0 10px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-line);
    color: var(--color-muted);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    padding: 0;
    background: none;
    font-size: 13px;
    color: var(--color-ink);
    outline: none;
  }
  .vg h3 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 14px;
  }
  .vg h3 span {
    font-weight: 400;
    color: var(--color-muted);
  }
  .vg > p {
    margin: 4px 0 10px;
    font-size: 13px;
    color: var(--color-text);
  }
  .vars {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
  }
  .vars li {
    display: grid;
    grid-template-columns: minmax(0, 1.3fr) minmax(0, 0.8fr) minmax(0, 1.1fr) minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 8px 12px;
    font-size: 12.5px;
  }
  .vars li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .vn {
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .vc {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 6px;
    color: var(--color-text);
  }
  .req {
    padding: 0 6px;
    border-radius: var(--radius-chip);
    background: var(--color-tile);
    color: var(--color-ink);
    font-size: 11px;
  }
  .ve {
    color: var(--color-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .vf {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 8px;
  }
  .none {
    margin: 0;
    color: var(--color-muted);
  }
  .stack {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .stack li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-line);
    font-size: 13.5px;
  }
  .bases {
    display: grid;
    gap: 12px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .bases li {
    display: grid;
    gap: 6px;
  }
  .imgs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .imgs .chip {
    height: 28px;
    padding-left: 4px;
  }
  .ss {
    display: grid;
    gap: 8px;
    scroll-margin-top: 20px;
  }
  .addr {
    margin: 0;
    font-size: 14px;
  }
  .rows {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
  }
  .rows li {
    display: grid;
    grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.4fr);
    gap: 12px;
    padding: 9px 12px;
    font-size: 13px;
  }
  .rows li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .rows li > span:last-child {
    display: grid;
    gap: 2px;
    color: var(--color-text);
  }
  .rows small {
    font-size: 11.5px;
    color: var(--color-muted);
  }
  .rows li.off {
    opacity: 0.55;
  }
  .bk {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-ink);
  }
  .note {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .note strong {
    color: var(--color-ink);
  }
  /* What the app runs of its services (E-414): ink for what runs, the
     surface for what the cell does, warn for what it runs without. */
  .rows3 {
    display: grid;
    gap: 6px;
    width: 100%;
  }
  .r3 {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .r3t {
    width: 86px;
    flex: none;
    font-size: 12px;
    color: var(--color-text);
  }
  .r3.out .r3t {
    color: var(--color-warn-text);
  }
  .r3.out .lg {
    box-shadow: 0 0 0 2px var(--color-surface-2), 0 0 0 3px var(--color-warn-edge);
  }
  .tile:hover .r3.out .lg {
    box-shadow: 0 0 0 2px var(--color-surface), 0 0 0 3px var(--color-warn-edge);
  }
  .r3 .lg + .lg {
    margin-left: -4px;
  }
  .groups.three {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .gs.warn {
    border-color: var(--color-warn-edge);
    background: var(--color-warn-bg);
  }
  .gs.warn strong,
  .gs.warn span {
    color: var(--color-warn-text);
  }
  .sg {
    display: grid;
    gap: 8px;
  }
  .sg h3 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 14px;
  }
  .sg h3 > span:last-child {
    font-weight: 400;
    color: var(--color-muted);
  }
  .sg > p {
    margin: 0 0 4px;
    font-size: 13px;
    color: var(--color-text);
  }
  .sg > p strong {
    color: var(--color-ink);
  }
  .gd {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }
  .gd.app {
    background: var(--color-ink);
  }
  .gd.cell {
    background: var(--color-muted);
  }
  .gd.out {
    background: var(--color-warn);
  }
  .outs,
  .ins {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
  }
  .outs {
    border-color: var(--color-warn-edge);
  }
  .outs li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: start;
    gap: 14px;
    padding: 14px;
  }
  .outs li + li,
  .ins li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .od {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .od strong {
    font-size: 14.5px;
  }
  .loses {
    font-size: 13.5px;
    color: var(--color-ink);
  }
  .blocked {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-warn-text);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .oa {
    display: flex;
    gap: 6px;
  }
  .ins li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
    padding: 9px 12px;
    font-size: 13px;
  }
  .ins strong {
    font-size: 13.5px;
  }
  .ins .dim {
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .ins .arrow {
    display: inline-flex;
  }
  .by {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
    color: var(--color-text);
  }
  .by b {
    font-weight: 500;
    color: var(--color-ink);
  }
  .bym {
    display: inline-flex;
    align-self: center;
    color: var(--color-ink);
  }
  .raw {
    border-top: 1px solid var(--color-hairline);
    padding-top: 12px;
  }
  .raw summary {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    font-size: 13px;
    color: var(--color-text);
    list-style: none;
  }
  .raw summary::-webkit-details-marker {
    display: none;
  }
  .raw summary :global(svg) {
    transition: transform 0.16s ease;
  }
  .raw[open] summary :global(svg) {
    transform: rotate(90deg);
  }
  .raw[open] summary {
    margin-bottom: 12px;
  }
  .raw summary:hover {
    color: var(--color-ink);
  }
  .map li.out {
    border-style: dashed;
    border-color: var(--color-warn-edge);
    color: var(--color-warn-text);
  }
  .map li.out :global(.logo) {
    opacity: 0.6;
  }
  @media (max-width: 640px) {
    .outs li {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .oa {
      grid-column: 2;
    }
    .r3t {
      width: 78px;
    }
  }
  @media (max-width: 640px) {
    .vars li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .ve,
    .vf {
      grid-column: 1 / -1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .tile,
    .more,
    .raw summary :global(svg) {
      transition: none;
    }
  }
</style>
