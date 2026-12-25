<script lang="ts">
  // A deploy's source as an editor shows it (E-410, E-411): the whole
  // repository as a tree to click through, an icon per kind of file, the
  // files the platform read marked, and a file's text with its syntax
  // colored. The tree comes from the deploy page; a file's text when it is
  // opened.
  import { plural } from "../../lib/text";
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { parents, size, treeOf, type Entry, type Node } from "../../lib/files";
  import { fileMark } from "../../lib/logos";
  import Code from "../../lib/ui/Code.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../lib/ui/Icon.svelte";
  import Mark from "../../lib/ui/Mark.svelte";
  import DsIcon from "@cell/ui/Icon.svelte";

  type Files = components["schemas"]["DeployFiles"];

  // entries: the source's tree; used: the paths the platform read, from the
  // top of the source, with what it read them as; open: a file to show first.
  let { name, entries, truncated = false, used, open = "" }: { name: string; entries: Entry[]; truncated?: boolean; used: Map<string, string>; open?: string } = $props();

  const tree = $derived(treeOf(entries));
  // Read once: the person opens and closes folders from here on.
  let expanded = $state(untrack(() => new Set([...[...used.keys()].flatMap((p) => parents(p).slice(0, 1)), ...parents(open)])));
  let focused = $state(untrack(() => open));
  let filter = $state("");
  let shown = $state<{ path: string; file?: Files; failed?: unknown } | null>(null);
  $effect(() => {
    if (open) untrack(() => show(open));
  });

  // The folders that hold a file the platform read.
  const hot = $derived(new Set([...used.keys()].flatMap(parents)));

  type Line = { node: Node; depth: number };
  const lines = $derived.by(() => {
    const out: Line[] = [];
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
  const count = $derived(entries.filter((e) => e.kind !== "folder").length);

  const fileGuard = { n: 0 };
  async function show(path: string) {
    const mine = ++fileGuard.n;
    shown = { path };
    try {
      const f = must(await api.GET("/v0/deploys/{name}/files", { params: { path: { name }, query: { path } } }));
      if (mine === fileGuard.n) shown = { path, file: f };
    } catch (e) {
      if (mine === fileGuard.n) shown = { path, failed: e };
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
  // Opens a folder of the path in the tree.
  function reveal(path: string) {
    expanded = new Set([...expanded, ...parents(path), path]);
    filter = "";
    focused = path;
    shown = null;
  }

  // The tree's keys, as in an editor: up and down move, right opens or
  // enters a folder, left closes it or goes to its folder, Enter opens.
  const lineId = (path: string) => `f-${name}-${path}`.replace(/[^\w-]/g, "_");
  function key(e: KeyboardEvent, r: Line) {
    const i = lines.findIndex((x) => x.node.path === r.node.path);
    const go = (j: number) => {
      const t = lines[Math.max(0, Math.min(lines.length - 1, j))];
      if (!t) return;
      focused = t.node.path;
      document.getElementById(lineId(t.node.path))?.focus();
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
        go(lines.length - 1);
        break;
      case "ArrowRight":
        if (folder && !expanded.has(r.node.path)) toggle(r.node.path, true);
        else if (folder) go(i + 1);
        break;
      case "ArrowLeft":
        if (folder && expanded.has(r.node.path)) toggle(r.node.path, false);
        else {
          const up = parents(r.node.path).at(-1);
          if (up) go(lines.findIndex((x) => x.node.path === up));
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
  const readAs = (p: string) => READ[used.get(p) ?? ""] ?? used.get(p) ?? "";
  const crumbs = $derived(shown ? shown.path.split("/") : []);
</script>

{#if shown}
  <div class="fv">
    <div class="fh">
      <button type="button" class="bk" onclick={() => (shown = null)} aria-label="Back to the files"><DsIcon name="back" /></button>
      <nav class="crumbs tt" aria-label="Where the file is">
        {#each crumbs as c, i (i)}
          {#if i < crumbs.length - 1}<button type="button" onclick={() => reveal(crumbs.slice(0, i + 1).join("/"))}>{c}</button><i>/</i>
          {:else}<b>{c}</b>{/if}
        {/each}
      </nav>
      {#if shown.file?.text !== undefined}<span class="meta">{size(entries.find((x) => x.path === shown?.path)?.size)}</span>{/if}
    </div>
    {#if used.has(shown.path)}<p class="used"><i class="rd"></i>I read this file as {readAs(shown.path)}.</p>{/if}
    {#if shown.failed}
      <Failure error={shown.failed} doing="opening {shown.path}" onretry={() => show(shown!.path)} />
    {:else if !shown.file}
      <p class="wait">Opening it …</p>
    {:else}
      {#if shown.file.withheld}<p class="wait"><DsIcon name="lock" size={13} />{shown.file.withheld}</p>{/if}
      {#if shown.file.binary}
        <p class="wait">This file is no text, so it shows here no further.</p>
      {:else if shown.file.text !== undefined}
        <div class="code"><Code text={shown.file.text} path={shown.path} /></div>
        {#if shown.file.truncated}<p class="wait">The file goes on: here are its first 16 KB.</p>{/if}
      {/if}
    {/if}
  </div>
{:else}
  <div class="ft">
    <label class="find"><DsIcon name="search" size={14} /><input bind:value={filter} placeholder="Find a file" aria-label="Find a file" autocomplete="off" spellcheck="false" /></label>
    <p class="sum">{plural(count, "file")}{#if used.size} · <i class="rd"></i>{used.size} I read{/if}{#if truncated}; the source has more than listed{/if}</p>
    <ul class="tree" role="tree" aria-label="Files of the source">
      {#each lines as r (r.node.path)}
        {@const folder = r.node.kind === "folder"}
        {@const m = folder ? undefined : fileMark(r.node.path)}
        <li
          id={lineId(r.node.path)}
          role="treeitem"
          aria-level={r.depth + 1}
          aria-expanded={folder && !filter ? expanded.has(r.node.path) : undefined}
          aria-selected="false"
          tabindex={focused === r.node.path || (!focused && r === lines[0]) ? 0 : -1}
          style:--d={r.depth}
          onclick={() => pick(r.node)}
          onkeydown={(e) => key(e, r)}
        >
          <span class="chev" class:open={expanded.has(r.node.path)} aria-hidden="true">{#if folder && !filter}<Icon name="right" size={12} stroke={2.2} />{/if}</span>
          <span class="ico">
            {#if folder}<Icon name={expanded.has(r.node.path) && !filter ? "folderOpen" : "folder"} size={15} />
            {:else if m}<Mark mark={m} size={14} />
            {:else}<Icon name="file" size={14} />{/if}
          </span>
          <span class="nm" class:tt={!!filter}>{filter ? r.node.path : r.node.name}</span>
          {#if used.has(r.node.path)}<span class="rs" title="I read it as {readAs(r.node.path)}"><i class="rd"></i><span class="vh">, read by the platform</span></span>
          {:else if folder && hot.has(r.node.path) && !expanded.has(r.node.path)}<span class="rs faint" aria-hidden="true"><i class="rd"></i></span>{/if}
        </li>
      {:else}
        <li class="none">No file matches.</li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--h-m);
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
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
  .sum {
    margin: var(--s3) 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .rd {
    display: inline-block;
    width: 7px;
    height: 7px;
    margin-right: 4px;
    border-radius: 50%;
    background: var(--accent);
    vertical-align: 1px;
  }
  .tree {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .tree li {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 0 8px 0 calc(var(--d) * 16px + 4px);
    border-radius: var(--r-sm);
    font-size: var(--t-sm);
    cursor: pointer;
    outline: 0;
  }
  .tree li:hover,
  .tree li:focus-visible {
    background: var(--tint2);
  }
  .tree li:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .chev {
    width: 14px;
    display: inline-flex;
    color: var(--mute);
    transition: transform var(--d1) var(--ease);
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .ico {
    display: inline-flex;
    color: var(--mute);
  }
  .nm {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .rs.faint {
    opacity: 0.45;
  }
  .none {
    color: var(--mute);
    cursor: default;
  }
  .fh {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .bk {
    width: 32px;
    height: 32px;
    flex: none;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    cursor: pointer;
  }
  .bk:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .crumbs {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .crumbs button {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    cursor: pointer;
  }
  .crumbs button:hover {
    color: var(--ink);
  }
  .crumbs i {
    font-style: normal;
    opacity: 0.5;
  }
  .crumbs b {
    color: var(--ink);
    font-weight: 600;
  }
  .meta {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .used,
  .wait {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .code {
    margin-top: var(--s3);
    max-height: 60vh;
    overflow: auto;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
  }
</style>
