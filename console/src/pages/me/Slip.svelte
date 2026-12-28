<script lang="ts">
  // A note the agents keep (E-105, E-555), as the slip of paper it is: what
  // it says, who wrote it and when. A tap picks it up: then it is corrected
  // or thrown away. Without a note it is an empty slip to write on.
  import type { Mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Note } from "./notes";

  let { n, app, bare = false, label = "", hint = "", me = "", sign, href, onsave, onforget, onrestore, onpurge }: {
    n?: Note;
    /** The app it is about. */
    app?: { title: string; mark?: Mark };
    /** Without who wrote it and when, where nobody knows. */
    bare?: boolean;
    /** What an empty slip is for, and an example of what stands on one. */
    label?: string;
    hint?: string;
    /** Who looks: their own notes are "you". */
    me?: string;
    /** Who reads it: the person's own conversations, or everyone's. */
    sign?: "you" | "all";
    /** The conversation it was noted in. */
    href?: string;
    /** Keeps the text: a correction, or what stands on an empty slip. */
    onsave?: (text: string) => Promise<unknown>;
    onforget?: () => Promise<unknown>;
    onrestore?: () => Promise<unknown>;
    /** Deletes a forgotten one for good. */
    onpurge?: () => Promise<unknown>;
  } = $props();
  const MAX = 500;

  let open = $state(false);
  let text = $state<string | null>(null);
  let sure = $state(false);
  let busy = $state(false);
  let failed = $state<{ doing: string; error: unknown; again: () => void } | null>(null);
  async function act(doing: string, run: () => Promise<unknown>) {
    busy = true;
    failed = null;
    try {
      await run();
      open = sure = false;
      text = null;
    } catch (error) {
      failed = { doing, error, again: () => act(doing, run) };
    } finally {
      busy = false;
    }
  }
  function save(e: SubmitEvent) {
    e.preventDefault();
    // "Remember that ..." is how people say it; the note is what follows.
    const said = (text ?? "").trim().replace(/^remember( that)?[,:]?\s*/i, "");
    if (said && !busy) act(n ? "correcting the note" : "keeping the note", () => onsave!(said[0]!.toUpperCase() + said.slice(1)));
  }
  const focus = (el: HTMLTextAreaElement) => (el.focus(), el.setSelectionRange(el.value.length, el.value.length));
  const stop = (e: KeyboardEvent) => e.key === "Escape" && (e.stopPropagation(), (text = null));

  const who = $derived(!n ? "" : n.writerKind === "agent" ? n.writer[0]!.toUpperCase() + n.writer.slice(1) : n.writer === me ? "you" : n.writer);
  const initials = $derived((n?.writer ?? "").split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2));
  // Paper never lies quite straight; the same note always lies the same way.
  const tilt = $derived(([...(n?.id ?? label)].reduce((s, c) => s + c.charCodeAt(0), 0) % 5) - 2);
</script>

<div class="sl" class:up={open || text !== null} class:gone={!!n?.retiredAt} class:new={!n && text === null} style:--r="{tilt * 0.4}deg">
  {#if text !== null}
    <form onsubmit={save}>
      <textarea bind:value={text} {@attach focus} onkeydown={stop} required maxlength={MAX} rows="3" placeholder={hint} aria-label={n ? "The note" : label}></textarea>
      <div class="acts"><button class="b p" disabled={busy || !text.trim()}>{n ? "Save" : "Keep it"}</button><button type="button" class="b" onclick={() => (text = null)}>Cancel</button></div>
    </form>
  {:else if !n}
    <button type="button" class="say" onclick={() => (text = "")}><Icon name="plus" size={16} /><span>{label}</span></button>
  {:else}
    <button type="button" class="say" aria-expanded={open} disabled={!!n.retiredAt && !onpurge} onclick={() => ((open = !open), (sure = false))}>{n.text}</button>
    {#if !bare || n.retiredAt}<div class="by">
      {#if app}<AppIcon title={app.title} mark={app.mark} size={20} />{/if}
      {#if !bare}<span class="w" role="img" aria-label="From {who}" title="From {who}">{#if n.writerKind === "agent"}<Mascot mood="neutral" size={20} />{:else}<i data-i={initials}></i>{/if}</span>{/if}
      {#if n.retiredAt}<span class="vh">Forgotten</span>{/if}<time>{open ? `From ${who}, ` : ""}{ago(n.retiredAt ?? n.createdAt)}</time>
      {#if sign}<span class="sg" role="img" aria-label={sign === "you" ? "Only your conversations read it" : "For everyone"} title={sign === "you" ? "Only your conversations read it" : "For everyone"}><Icon name={sign === "you" ? "lock" : "team"} size={13} /></span>{/if}
      {#if n.retiredAt && onrestore}<button type="button" class="b" disabled={busy} onclick={() => act("restoring the note", () => onrestore().then(() => say("It is back.")))}><Icon name="undo" size={12} />Restore</button>{/if}
    </div>{/if}
    {#if open}
      <div class="acts">
        {#if n.retiredAt}
          {#if sure}<button type="button" class="b bad" disabled={busy} onclick={() => act("deleting the note", onpurge!)}>Yes, delete for good</button><button type="button" class="b" onclick={() => (sure = false)}>Cancel</button>
          {:else}<button type="button" class="b" onclick={() => (sure = true)}>Delete for good</button>{/if}
        {:else}
          {#if onsave}<button type="button" class="b" onclick={() => (text = n.text)}>Correct</button>{/if}
          {#if onforget}<button type="button" class="b" disabled={busy} onclick={() => act("forgetting the note", onforget)}>Forget</button>{/if}
        {/if}
        {#if href}<a class="lk" {href}>Conversation ›</a>{/if}
      </div>
    {/if}
  {/if}
  {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
</div>

<style>
  .sl {
    position: relative;
    display: grid;
    align-content: space-between;
    gap: 10px;
    min-width: 0;
    padding: 14px 16px 12px;
    border-radius: 4px 12px 12px;
    background: var(--raised);
    rotate: var(--r);
    transition: rotate var(--d2) var(--ease), translate var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  .sl:is(:hover, :focus-within):not(.gone):not(.new) {
    rotate: 0deg;
    translate: 0 -2px;
    box-shadow: var(--shadow-sm);
  }
  .sl.up {
    z-index: 1;
    rotate: 0deg;
    translate: 0 -2px;
    box-shadow: var(--shadow-lg);
  }
  .say {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
    border-radius: 4px;
    font-size: var(--t-sm) !important;
    font-weight: 500 !important;
    line-height: 1.4 !important;
    text-align: left;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .say::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
  }
  .say:disabled {
    cursor: default;
  }
  .say:focus-visible {
    outline: 0;
  }
  .sl:has(.say:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .by {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 20px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .by time {
    white-space: nowrap;
  }
  .by .w {
    display: grid;
  }
  .by i {
    width: 20px;
    height: 20px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
    color: var(--ink);
    font-size: 8px;
    font-style: normal;
    font-weight: 700;
  }
  .by :is(.sg, .b) {
    margin-left: auto;
  }
  .sg + .b {
    margin-left: 0;
  }
  .sg {
    display: grid;
  }
  .b {
    position: relative;
    z-index: 1;
    height: var(--h-s) !important;
    gap: 6px;
  }
  .b:not(.p):not(.bad) {
    background: var(--surface);
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    animation: rise 0.2s var(--ease) both;
  }
  .acts .lk {
    position: relative;
    z-index: 1;
    margin-left: 6px;
    font-size: var(--t-sm);
  }
  form {
    display: grid;
    gap: 10px;
  }
  textarea {
    width: 100%;
    box-sizing: border-box;
    padding: 0;
    border: 0;
    outline: 0;
    resize: none;
    field-sizing: content;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.4;
  }
  textarea:focus-visible {
    outline: 0;
  }
  .sl:has(textarea) {
    box-shadow: inset 0 0 0 1.5px var(--ink), var(--shadow-lg);
  }
  textarea::placeholder {
    color: var(--mute);
  }
  /* Thrown away, and back within reach. */
  .gone {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .gone .say {
    color: var(--mute);
    text-decoration: line-through;
    text-decoration-color: var(--hl3);
  }
  /* An empty one. */
  .new {
    rotate: 0deg;
    align-content: center;
    background: none;
    border: 1.5px dashed var(--line);
    padding: 12px 14px;
    transition: border-color var(--d1) var(--ease);
  }
  .new:hover {
    border-color: var(--ink);
  }
  .new .say {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--mute);
  }
  .new:hover .say {
    color: var(--ink);
  }
</style>
