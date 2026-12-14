<script lang="ts">
  // What changed in an app's files since a night (E-570), as a file tree:
  // the folder they share on top, folders to open, each file with its
  // type's icon, whether it was changed or deleted since, and what one
  // can do with it on the right.
  import type { Snippet } from "svelte";
  import { treeOf, type Node } from "../../lib/files";
  import { fileMark } from "../../lib/logos";
  import Icon from "../../lib/ui/Icon.svelte";
  import Mark from "../../lib/ui/Mark.svelte";
  import { commonFolder } from "../../pages/backups/backups";

  type File = { path: string; shown: string; change: "changed" | "deleted" };
  let { files, trail }: { files: File[]; trail: Snippet<[File]> } = $props();

  const top = $derived(commonFolder(files.map((f) => f.shown)));
  const byRel = $derived(new Map(files.map((f) => [f.shown.slice(top.length).replace(/^\//, ""), f])));
  const tree = $derived(treeOf([...byRel.keys()].map((path) => ({ path, kind: "file" as const }))));
  // Few files: every folder open; many: the first level. flip holds the
  // folders the person opened or closed against that.
  let flip = $state<Set<string>>(new Set());
  const open = (n: Node, depth: number) => (files.length <= 40 || depth === 0) !== flip.has(n.path);
  function toggle(n: Node) {
    const next = new Set(flip);
    if (!next.delete(n.path)) next.add(n.path);
    flip = next;
  }
  type Line = { node: Node; depth: number };
  const lines = $derived.by(() => {
    const out: Line[] = [];
    const walk = (n: Node, depth: number) => {
      for (const c of n.children) {
        out.push({ node: c, depth });
        if (c.kind === "folder" && open(c, depth)) walk(c, depth + 1);
      }
    };
    walk(tree, 0);
    return out;
  });
  const ext = (name: string) => (name.includes(".") && !name.startsWith(".") ? name.split(".").pop()!.slice(0, 4).toUpperCase() : "");
  const count = (n: Node): number => (n.kind === "folder" ? n.children.reduce((s, c) => s + count(c), 0) : 1);
</script>

<div class="cf">
  {#if top}<p class="top"><Icon name="folderOpen" size={14} /><span class="mono">{top}</span></p>{/if}
  <ul role="tree" aria-label="Files changed or deleted since that night">
    {#each lines as l, i (i)}
      {@const n = l.node}
      {#if n.kind === "folder"}
        <li role="treeitem" aria-level={l.depth + 1} aria-expanded={open(n, l.depth)} aria-selected="false" class="fo" style:--d={l.depth}>
          <button type="button" onclick={() => toggle(n)}>
            <span class="chev" class:on={open(n, l.depth)}><Icon name="right" size={12} stroke={2.2} /></span>
            <Icon name={open(n, l.depth) ? "folderOpen" : "folder"} size={15} />
            <span class="nm">{n.name}</span>
            <small>{count(n)}</small>
          </button>
        </li>
      {:else}
        {@const f = byRel.get(n.path)}
        {@const m = fileMark(n.name)}
        {#if f}
          <li role="treeitem" aria-level={l.depth + 1} aria-selected="false" class="fi" style:--d={l.depth}>
            <span class="ico">{#if m}<Mark mark={m} size={14} />{:else}<Icon name="file" size={15} />{/if}</span>
            <span class="nm" title={f.shown}>{n.name}{#if ext(n.name)}<em>{ext(n.name)}</em>{/if}</span>
            <span class="ch" class:del={f.change === "deleted"}>{f.change === "deleted" ? "deleted since" : "changed since"}</span>
            <span class="tr">{@render trail(f)}</span>
          </li>
        {/if}
      {/if}
    {/each}
  </ul>
</div>

<style>
  .cf {
    display: grid;
    gap: 6px;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
    min-width: 0;
  }
  .top span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mono {
    font-family: var(--mono);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    padding-left: calc(var(--d) * 18px);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
    color: var(--ink);
  }
  li.fo button {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: 1;
    min-width: 0;
    min-height: 40px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    cursor: pointer;
    text-align: left;
  }
  li.fo button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--r-sm);
  }
  .chev {
    display: inline-flex;
    color: var(--mute);
    transition: transform var(--d1) var(--ease);
  }
  .chev.on {
    transform: rotate(90deg);
  }
  li.fi {
    padding-left: calc(var(--d) * 18px + 20px);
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
  .nm em {
    margin-left: 8px;
    font-style: normal;
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    letter-spacing: var(--tr-c);
  }
  small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .ch {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .ch.del {
    color: var(--warn);
  }
  .tr {
    flex: none;
  }
  @media (max-width: 720px) {
    li {
      flex-wrap: wrap;
      padding-block: 6px;
    }
    .ch {
      order: 3;
      flex-basis: 100%;
      padding-left: 23px;
    }
  }
</style>
