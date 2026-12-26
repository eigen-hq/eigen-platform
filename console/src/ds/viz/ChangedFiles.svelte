<script lang="ts">
  // What changed in an app's files since a night (E-570), as a file tree:
  // below the folder they share, folders to open, each file with its
  // type's icon, whether it was changed or deleted since, and what one
  // can do with it on the right. A folder with something missing in it comes
  // there as one too, with a / at the end of its path (E-1032).
  import type { Snippet } from "svelte";
  import { treeOf, type Node } from "../../lib/files";
  import { fileMark } from "../../lib/logos";
  import Mark from "../../lib/ui/Mark.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { commonFolder } from "../../pages/backups/backups";

  type File = { path: string; shown: string; change: "changed" | "deleted" };
  let { files, trail }: { files: File[]; trail: Snippet<[File]> } = $props();

  const shared = $derived(commonFolder(files.map((f) => f.shown)));
  // Where all that is missing lay in one folder, that folder has a line too:
  // it may be what was deleted. A path starts with its volume, and a volume
  // comes back with its app alone.
  const lost = $derived(files.filter((f) => f.change === "deleted").length > 1 && commonFolder(files.map((f) => f.path)).includes("/"));
  const top = $derived(lost ? shared.slice(0, shared.lastIndexOf("/")) : shared);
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
  /** The first file that is gone below a folder. */
  const gone = (n: Node): Node | undefined => (n.kind === "folder" ? n.children.map(gone).find((x) => x) : byRel.get(n.path)?.change === "deleted" ? n : undefined);
  function folderOf(n: Node): File | undefined {
    const one = gone(n), f = one && byRel.get(one.path);
    if (!f) return undefined;
    const below = one.path.length - n.path.length - 1;
    return { path: f.path.slice(0, -below), shown: f.shown.slice(0, -below), change: "deleted" };
  }
  const count = (n: Node): number => (n.kind === "folder" ? n.children.reduce((s, c) => s + count(c), 0) : 1);
</script>

{#snippet folder(n: Node)}<span class="mt neu"><Icon name="files" /></span><span class="nm">{n.name}<small>{count(n) === 1 ? "1 file" : `${count(n)} files`}</small></span>{/snippet}
{#snippet caret(on: boolean)}<span class="chev" class:on><Icon name="caret" size={14} /></span>{/snippet}

<div class="cf">
  <ul role="tree" aria-label="Files changed or deleted since that night">
    {#each lines as l, i (i)}
      {@const n = l.node}
      {#if n.kind === "folder"}
        {@const back = folderOf(n)}
        <li class="fo" role="treeitem" aria-level={l.depth + 1} aria-expanded={open(n, l.depth)} aria-selected="false" style:--d={l.depth}>
          {#if back}
            <div class="prow ln">{@render folder(n)}</div>
            <button type="button" class="see" aria-label={open(n, l.depth) ? `Hide what lay in ${n.name}` : `Show what lay in ${n.name}`} onclick={() => toggle(n)}>{@render caret(open(n, l.depth))}</button>
            <span class="tr">{@render trail(back)}</span>
          {:else}<button type="button" class="prow ln" onclick={() => toggle(n)}>{@render folder(n)}<span class="tr">{@render caret(open(n, l.depth))}</span></button>{/if}
        </li>
      {:else}
        {@const f = byRel.get(n.path)}
        {@const m = fileMark(n.name)}
        {#if f}
          <li role="treeitem" aria-level={l.depth + 1} aria-selected="false" style:--d={l.depth}>
            <div class="prow ln">
              <span class="mt neu">{#if m}<Mark mark={m} size={16} />{:else if ext(n.name)}<b class="ext">{ext(n.name)}</b>{:else}<Icon name="files" />{/if}</span>
              <span class="nm" title={f.shown}>{n.name}<small class:del={f.change === "deleted"}>{f.change === "deleted" ? "deleted since" : "changed since"}</small></span>
              <span class="tr">{@render trail(f)}</span>
            </div>
          </li>
        {/if}
      {/if}
    {/each}
  </ul>
</div>

<style>
  .cf {
    display: grid;
    gap: 4px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    padding-left: calc(var(--d) * 24px);
  }
  /* What brings a line back is the whole line: pressing its name does what one came for. */
  li {
    position: relative;
  }
  li .tr :global(button)::after {
    content: "";
    position: absolute;
    inset: 0;
  }
  /* A button that moves while it is pressed or pointed at holds that area itself: it would shrink to the
     button under the finger, and letting go would hit the line (E-1361). */
  li .tr :global(button:is(:hover, :active)) {
    transform: none;
  }
  .see {
    position: relative;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border: 0;
    border-radius: 50%;
    background: none;
    cursor: pointer;
  }
  .see:hover {
    background: var(--tint-ink);
  }
  .fo {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 12px;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  button.prow:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--r-sm);
  }
  .nm {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm small.del {
    color: var(--warn-ink);
  }
  .ext {
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 0;
  }
  .chev {
    display: inline-grid;
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  .chev.on {
    rotate: 180deg;
  }
</style>
