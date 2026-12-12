<script lang="ts">
  // A deploy's source as an editor shows it (E-410, E-411): the whole repository as
  // a tree to click through, an icon per kind of file, the files the
  // platform read marked, and a file's text with its syntax colored. The
  // tree comes from the API at once; a file's text when it is opened.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { untrack } from "svelte";
  import { parents, size, treeOf, type Entry, type Node } from "../lib/files";
  import { fileMark } from "../lib/logos";
  import Code from "../lib/ui/Code.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Mark from "../lib/ui/Mark.svelte";

  type Files = components["schemas"]["DeployFiles"];

  // entries: the source's tree from the API (getDeployTree); used: the
  // paths the platform read, from the top of the source, with what it read
  // them as; open: a file to show first.
  let { name, entries, truncated = false, used, open = "" }: { name: string; entries: Entry[]; truncated?: boolean; used: Map<string, string>; open?: string } = $props();

  const tree = $derived(treeOf(entries));
  // Open the folders on the way to what the platform read, one level down,
  // and to the file asked for.
  // Read once: the person opens and closes folders from here on.
  let expanded = $state(untrack(() => new Set([...[...used.keys()].flatMap((p) => parents(p).slice(0, 1)), ...parents(open)])));
  let focused = $state(untrack(() => open));
  let filter = $state("");
  let shown = $state<{ path: string; file?: Files; failed?: string } | null>(null);
  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  $effect(() => {
    if (open) untrack(() => show(open));
  });

  // The folders that hold a file the platform read.
  const hot = $derived(new Set([...used.keys()].flatMap(parents)));

  // The rows on screen: the tree as far as it is open, or the files that match the filter.
  type Row = { node: Node; depth: number };
  const rows = $derived.by(() => {
    const out: Row[] = [];
    const q = filter.trim().toLowerCase();
    const walk = (n: Node, depth: number) => {
      for (const c of n.children) {
        if (q) {
          if (c.kind !== "folder" && c.path.toLowerCase().includes(q)) out.push({ node: c, depth: 0 });
          if (c.kind === "folder") walk(c, 0);
          continue;
        }
        out.push({ node: c, depth });
        if (c.kind === "folder" && expanded.has(c.path)) walk(c, depth + 1);
      }
    };
    walk(tree, 0);
    return out;
  });
  const count = $derived.by(() => {
    let n = 0;
    const walk = (x: Node) => x.children.forEach((c) => (c.kind === "folder" ? walk(c) : n++));
    walk(tree);
    return n;
  });

  const fileGuard = { n: 0 };
  async function show(path: string) {
    const mine = ++fileGuard.n;
    shown = { path };
    try {
      const f = must(await api.GET("/v0/deploys/{name}/files", { params: { path: { name }, query: { path } } }));
      if (mine === fileGuard.n) shown = { path, file: f };
    } catch (e) {
      if (mine === fileGuard.n) shown = { path, failed: why(e) };
    }
  }

  function toggle(path: string, to?: boolean) {
    const next = new Set(expanded);
    if (to ?? !next.has(path)) next.add(path);
    else next.delete(path);
    expanded = next;
  }
  function pick(n: Node) {
    focused = n.path;
    if (n.kind === "folder") toggle(n.path);
    else show(n.path);
  }
  // Opens a folder of the breadcrumb in the tree.
  function reveal(path: string) {
    expanded = new Set([...expanded, ...parents(path), path]);
    filter = "";
    focused = path;
    document.getElementById(rowId(path))?.focus();
  }

  // The tree's keys, as in an editor: up and down move, right opens or
  // enters a folder, left closes it or goes to its folder, Enter opens.
  const rowId = (path: string) => `f-${name}-${path}`.replace(/[^\w-]/g, "_");
  function key(e: KeyboardEvent, r: Row) {
    const i = rows.findIndex((x) => x.node.path === r.node.path);
    const go = (j: number) => {
      const t = rows[Math.max(0, Math.min(rows.length - 1, j))];
      if (!t) return;
      focused = t.node.path;
      document.getElementById(rowId(t.node.path))?.focus();
    };
    const folder = r.node.kind === "folder";
    switch (e.key) {
      case "ArrowDown":
        go(i + 1);
        break;
      case "ArrowUp":
        go(i - 1);
        break;
      case "Home":
        go(0);
        break;
      case "End":
        go(rows.length - 1);
        break;
      case "ArrowRight":
        if (folder && !expanded.has(r.node.path)) toggle(r.node.path, true);
        else if (folder) go(i + 1);
        break;
      case "ArrowLeft":
        if (folder && expanded.has(r.node.path)) toggle(r.node.path, false);
        else {
          const up = parents(r.node.path).at(-1);
          if (up) go(rows.findIndex((x) => x.node.path === up));
        }
        break;
      case "Enter":
      case " ":
        pick(r.node);
        break;
      default:
        return;
    }
    e.preventDefault();
  }

  // What the platform read a file as, in a person's words.
  const READ: Record<string, string> = {
    manifest: "the App manifest",
    compose: "the Compose file",
    dockerfile: "a Dockerfile",
    env: "example settings",
    appjson: "an app.json",
    blueprint: "a blueprint",
    procfile: "a Procfile",
    chart: "a Helm chart",
    config: "configuration",
    infra: "infrastructure code",
    kubernetes: "a deployment file",
    build: "a build file",
    proxy: "web server configuration",
    script: "a script",
    docs: "documentation",
    language: "the dependencies",
  };
  const crumbs = $derived(shown ? shown.path.split("/") : []);
</script>

{#if tree}
  <div class="explorer" class:reading={!!shown}>
    <div class="side">
      <label class="find">
        <Icon name="search" size={14} />
        <input bind:value={filter} placeholder="Find a file" aria-label="Find a file" autocomplete="off" spellcheck="false" />
      </label>
      <p class="sum">{count} files{#if used.size}<span aria-hidden="true">·</span><span class="dot" aria-hidden="true"></span>{used.size} read by the platform{/if}{#if truncated}; the source has more than listed{/if}</p>
      <ul class="tree" role="tree" aria-label="Files of the source">
        {#each rows as r (r.node.path)}
          {@const folder = r.node.kind === "folder"}
          {@const m = folder ? undefined : fileMark(r.node.path)}
          <li
            id={rowId(r.node.path)}
            role="treeitem"
            aria-level={r.depth + 1}
            aria-expanded={folder && !filter ? expanded.has(r.node.path) : undefined}
            aria-selected={shown?.path === r.node.path}
            tabindex={focused === r.node.path ? 0 : -1}
            class:on={shown?.path === r.node.path}
            style:--depth={r.depth}
            onclick={() => pick(r.node)}
            onkeydown={(e) => key(e, r)}
          >
            <span class="chev" class:open={expanded.has(r.node.path)} aria-hidden="true">{#if folder && !filter}<Icon name="right" size={12} stroke={2.2} />{/if}</span>
            <span class="ico" class:folder>
              {#if folder}<Icon name={expanded.has(r.node.path) && !filter ? "folderOpen" : "folder"} size={15} />
              {:else if m}<Mark mark={m} size={14} />
              {:else}<Icon name="file" size={14} />{/if}
            </span>
            <span class="nm" class:mono={!!filter}>{filter ? r.node.path : r.node.name}</span>
            {#if used.has(r.node.path)}<span class="read" title="The platform read it as {READ[used.get(r.node.path) ?? ''] ?? used.get(r.node.path)}"><span class="dot"></span><span class="vh">, read by the platform</span></span>
            {:else if folder && hot.has(r.node.path) && !expanded.has(r.node.path)}<span class="read faint" aria-hidden="true"><span class="dot"></span></span>{/if}
          </li>
        {:else}
          <li class="none">No file matches.</li>
        {/each}
      </ul>
    </div>

    <div class="view">
      {#if shown}
        <div class="head">
          <button type="button" class="back" onclick={() => (shown = null)} aria-label="Back to the files"><Icon name="right" size={14} stroke={2} /></button>
          <nav class="crumbs mono" aria-label="Where the file is">
            {#each crumbs as c, i (i)}
              {#if i < crumbs.length - 1}<button type="button" onclick={() => reveal(crumbs.slice(0, i + 1).join("/"))}>{c}</button><span aria-hidden="true">/</span>
              {:else}<strong>{c}</strong>{/if}
            {/each}
          </nav>
          {#if shown.file?.text !== undefined}<span class="meta">{size(entries.find((x) => x.path === shown?.path)?.size)}</span>{/if}
        </div>
        {#if used.has(shown.path)}<p class="used"><span class="dot" aria-hidden="true"></span>The platform read this file as {READ[used.get(shown.path) ?? ""] ?? used.get(shown.path)}.</p>{/if}
        {#if shown.failed}
          <p class="fail" role="alert">{shown.failed}</p>
        {:else if !shown.file}
          <p class="wait">Opening {shown.path}</p>
        {:else}
          {#if shown.file.withheld}<p class="held"><Icon name="lock" size={13} stroke={2} />{shown.file.withheld}</p>{/if}
          {#if shown.file.binary}
            <p class="wait">This file is no text, so it shows here no further.</p>
          {:else if shown.file.text !== undefined}
            <div class="scroll"><Code text={shown.file.text} path={shown.path} /></div>
            {#if shown.file.truncated}<p class="wait">The file goes on: the platform shows its first 16 KB.</p>{/if}
          {/if}
        {/if}
      {:else}
        <div class="blank">
          <Icon name="code" size={22} />
          <p>Pick a file to read it.{#if used.size}{" "}The ones with a dot are those the platform read to understand the app.{/if}</p>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .explorer {
    display: grid;
    grid-template-columns: minmax(220px, 300px) minmax(0, 1fr);
    height: 100%;
    min-height: 0;
    border-top: 1px solid var(--color-hairline);
  }
  .side {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-right: 1px solid var(--color-hairline);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 12px 12px 6px;
    padding: 0 10px;
    height: 32px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
    color: var(--color-muted);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    padding: 0;
    height: 30px;
    font-size: 13px;
    color: var(--color-ink);
    outline: none;
  }
  .find:focus-within {
    border-color: var(--color-line-strong);
  }
  .sum {
    display: flex;
    align-items: center;
    gap: 5px;
    margin: 0 16px 8px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .tree {
    flex: 1;
    overflow: auto;
    margin: 0;
    padding: 0 6px 12px;
    list-style: none;
  }
  .tree li[role="treeitem"] {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 8px 0 calc(6px + var(--depth) * 14px);
    border-radius: 7px;
    font-size: 13px;
    color: var(--color-text);
    cursor: pointer;
    outline: none;
    white-space: nowrap;
  }
  .tree li[role="treeitem"]:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .tree li[role="treeitem"]:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--color-line-strong);
  }
  .tree li.on {
    background: var(--color-tile);
    color: var(--color-ink);
  }
  .chev {
    display: inline-flex;
    width: 12px;
    color: var(--color-muted);
    transition: transform 0.12s ease;
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .ico {
    display: inline-flex;
    width: 16px;
    justify-content: center;
    color: var(--color-muted);
  }
  .ico.folder {
    color: var(--color-text);
  }
  .nm {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm.mono {
    font-size: 12px;
  }
  .none {
    padding: 10px;
    font-size: 13px;
    color: var(--color-muted);
  }
  /* The platform read it: one quiet dot, the agent's color is for live work only. */
  .dot {
    display: inline-block;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--color-ok);
  }
  .read {
    display: inline-flex;
  }
  .read.faint .dot {
    opacity: 0.45;
  }
  .view {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    padding: 0 16px;
    border-bottom: 1px solid var(--color-hairline);
  }
  .back {
    display: none;
    border: 0;
    background: none;
    padding: 4px;
    color: var(--color-text);
    transform: rotate(180deg);
  }
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
    min-width: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .crumbs button {
    border: 0;
    background: none;
    padding: 2px 3px;
    border-radius: 5px;
    font: inherit;
    color: var(--color-text);
  }
  .crumbs button:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .crumbs strong {
    font-weight: 600;
    color: var(--color-ink);
  }
  .meta {
    margin-left: auto;
    font-size: 12px;
    color: var(--color-muted);
  }
  .used,
  .held {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    padding: 8px 16px;
    border-bottom: 1px solid var(--color-hairline);
    font-size: 12.5px;
    color: var(--color-text);
  }
  .held {
    background: var(--color-surface-2);
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .wait {
    margin: 0;
    padding: 14px 16px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .fail {
    margin: 14px 16px;
  }
  .blank {
    display: grid;
    place-items: center;
    align-content: center;
    gap: 10px;
    flex: 1;
    padding: 40px;
    text-align: center;
    color: var(--color-muted);
  }
  .blank p {
    max-width: 320px;
    margin: 0;
    font-size: 13px;
  }
  @media (max-width: 760px) {
    .explorer {
      grid-template-columns: minmax(0, 1fr);
    }
    .explorer.reading .side,
    .explorer:not(.reading) .view {
      display: none;
    }
    .side {
      border-right: 0;
    }
    .back {
      display: inline-flex;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chev {
      transition: none;
    }
  }
</style>
