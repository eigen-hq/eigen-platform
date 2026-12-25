<script lang="ts" module>
  /** A file in a message: in the ask box with its upload's state, in a thread with its ID. */
  export type FileChip = { id?: string; name: string; mediaType?: string; size?: number; url?: string; busy?: boolean; error?: string };
</script>

<script lang="ts">
  // The files of a message (E-209). In the ask box they show while they
  // upload, with a way to take one out. In a thread, with task, they load
  // from the API as blob URLs, freed when the chips go: an image shows
  // itself, a PDF or text file opens in a new tab.
  import { untrack } from "svelte";
  import { fileSize, fileURL } from "../attach";
  import Icon from "./Icon.svelte";

  let { files, task, onremove }: { files: FileChip[]; task?: string; onremove?: (i: number) => void } = $props();

  let urls = $state<Record<string, string>>({});
  let failed = $state<Record<string, string>>({});
  // The same files load once, however often the thread is read again: the
  // effect reads only these derived strings, which change only with the files.
  const name = $derived(task);
  const ids = $derived(name ? files.flatMap((f) => (f.id ? [f.id] : [])).join(" ") : "");
  $effect(() => {
    const [t, want] = [name, ids ? ids.split(" ") : []];
    if (!t) return;
    let gone = false;
    const made: string[] = [];
    untrack(() => {
      for (const id of want)
        fileURL(t, id)
          .then((u) => (gone ? URL.revokeObjectURL(u) : (made.push(u), (urls[id] = u))))
          .catch((e: unknown) => gone || (failed[id] = e instanceof Error ? e.message : String(e)));
    });
    return () => {
      gone = true;
      made.forEach((u) => URL.revokeObjectURL(u));
      urls = {};
      failed = {};
    };
  });

  const label = (t = "") => (t.startsWith("image/") ? "Image" : t === "application/pdf" ? "PDF" : /zip$/.test(t) ? "Archive" : "Text");
</script>

<ul class="files" class:thread={!!task}>
  {#each files as f, i (i)}
    {@const url = f.url ?? (f.id ? urls[f.id] : undefined)}
    {@const error = f.error ?? (f.id ? failed[f.id] : undefined)}
    {@const image = f.mediaType?.startsWith("image/") ?? false}
    <li class:bad={!!error} class:busy={f.busy}>
      {#if task && image && url}
        <a class="shot" href={url} target="_blank" rel="noopener" title="Open {f.name}"><img src={url} alt={f.name} /></a>
      {:else if task && url}
        <a class="chip" href={url} target="_blank" rel="noopener" title="Open {f.name}">{@render body(f, url, image, error)}</a>
      {:else}
        <span class="chip" title={error}>{@render body(f, url, image, error)}</span>
      {/if}
      {#if onremove}
        <button type="button" class="x" onclick={() => onremove(i)} aria-label="Remove {f.name}" title="Remove"><Icon name="x" size={12} stroke={2.2} /></button>
      {/if}
    </li>
  {/each}
</ul>

{#snippet body(f: FileChip, url: string | undefined, image: boolean, error: string | undefined)}
  <span class="thumb" aria-hidden="true">
    {#if image && url}<img src={url} alt="" />{:else}<Icon name="file" size={14} stroke={1.9} />{/if}
  </span>
  <span class="text">
    <span class="name">{f.name}</span>
    <span class="meta">{error ? (task ? "Not readable" : "Not sent") : f.busy ? "Uploading" : [label(f.mediaType), f.size !== undefined ? fileSize(f.size) : ""].filter(Boolean).join(" · ")}</span>
  </span>
{/snippet}

<style>
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .thread {
    margin-top: 10px;
    align-items: flex-end;
  }
  li {
    position: relative;
    display: flex;
    min-width: 0;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    max-width: 260px;
    height: 44px;
    padding: 0 12px 0 6px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    text-decoration: none;
    transition: background-color 0.16s ease;
  }
  li:has(.x) .chip {
    padding-right: 30px;
  }
  a.chip:hover {
    background: color-mix(in oklch, var(--ink) 5%, var(--surface));
  }
  .thumb {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    overflow: hidden;
    border-radius: 7px;
    background: var(--raised);
    box-shadow: 0 0 0 1px var(--line);
    color: var(--mute);
  }
  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1.25;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 13px;
    font-weight: 500;
  }
  .meta {
    font-size: 11.5px;
    color: var(--mute);
  }
  .busy .meta {
    color: var(--link);
  }
  .bad .chip {
    border-color: color-mix(in oklch, var(--warn) 50%, transparent);
  }
  .bad .meta {
    color: var(--warn-ink);
  }
  .shot {
    display: block;
    border-radius: var(--r-md);
    overflow: hidden;
    border: 1px solid var(--line);
    background: var(--raised);
  }
  .shot img {
    display: block;
    max-width: 240px;
    max-height: 150px;
    object-fit: contain;
  }
  .shot:hover {
    border-color: var(--hl3);
  }
  .x {
    position: absolute;
    top: 50%;
    right: 6px;
    translate: 0 -50%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: 5px;
    background: transparent;
    color: var(--mute);
  }
  .x:hover {
    background: color-mix(in oklch, var(--ink) 5%, var(--surface));
    color: var(--ink);
  }
</style>
