<script lang="ts" module>
  import Fence from "./Fence.svelte";
  // What the agent proposes on a page (E-577): it says what it noticed and
  // why it matters, and one tap has it done. Each proposal is computed by a
  // rule from what the API answers; Yes makes the one call behind it.
  export type Offer = {
    /** Names it for "Not now": a new reason gets a new key. */
    key: string;
    /** In the agent's voice, about the person's goal: "Two people have no second factor." */
    say: string;
    /** What "Ask back" names to the agent instead, where say holds a title or a name somebody else chose: that is data, not words of ours. */
    ask?: string;
    /** Why it matters, and what Yes does: one or two sentences. */
    why: string;
    /** The button, as a verb: "Remind them". */
    yes: string;
    /** Does it; what it answers is the receipt ("Done. Both get a mail."), with a way back or on. */
    run?: () => Promise<{ said: string; undo?: () => Promise<unknown>; href?: string; label?: string }>;
    /** Where Yes leads instead, when it takes more than a tap. */
    href?: string;
    /** Opens something on the page instead, such as a sheet. */
    open?: () => void;
  };
</script>

<script lang="ts">
  import { slide } from "svelte/transition";
  import { signedIn } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { moves } from "../alive";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { phone } from "../phone.svelte";

  let { offers, about, max = 2 }: { offers: (Offer | null | undefined | false)[]; /** The page, for "Ask back". */ about: string; max?: number } = $props();

  // "Not now" holds a week on this device; after that it may say it again.
  const KEY = `cell.offers.${signedIn()?.username ?? ""}`;
  const WEEK = 7 * 864e5;
  function kept(): Record<string, number> {
    try {
      return Object.fromEntries(Object.entries(JSON.parse(localStorage.getItem(KEY) ?? "{}") as Record<string, number>).filter(([, at]) => Date.now() - at < WEEK));
    } catch {
      return {}; // what is stored is no list: start a new one
    }
  }
  let off = $state(kept());
  type State = { at: "doing" } | { at: "done"; said: string; undo?: () => Promise<unknown>; href?: string; label?: string } | { at: "failed"; error: unknown; doing: string; again: () => void };
  let now = $state<Record<string, State>>({});
  // On a phone one thing at a time: the next stands behind one press.
  let all = $state(false);
  const top = $derived(phone.current && !all ? 1 : max);
  const open = $derived(offers.filter((o) => !!o && !off[o.key]).length);
  // What was accepted stays as its receipt, also once the page no longer proposes it.
  let held = $state<Record<string, Offer>>({});

  const shown = $derived.by(() => {
    const list = offers.filter((o): o is Offer => !!o && (!off[o.key] || o.key in held));
    const gone = Object.values(held).filter((h) => !list.some((o) => o.key === h.key));
    return [...gone, ...list].slice(0, Math.max(top, gone.length));
  });

  function notNow(o: Offer) {
    off = { ...kept(), [o.key]: Date.now() };
    localStorage.setItem(KEY, JSON.stringify(off));
    say("All right, not now.");
  }
  async function yes(o: Offer) {
    if (o.open) return o.open();
    if (!o.run) return;
    held[o.key] = o;
    now[o.key] = { at: "doing" };
    try {
      const did = await o.run();
      now[o.key] = { at: "done", ...did };
      say(did.said);
      moment.show("happy");
    } catch (error) {
      now[o.key] = { at: "failed", error, doing: o.yes, again: () => yes(o) };
      moment.show("sorry");
    }
  }
  async function undo(o: Offer, back: () => Promise<unknown>) {
    now[o.key] = { at: "doing" };
    try {
      await back();
      close(o);
    } catch (error) {
      now[o.key] = { at: "failed", error, doing: "undo", again: () => undo(o, back) };
    }
  }
  function close(o: Offer) {
    delete now[o.key];
    delete held[o.key];
  }
</script>

{#if ask.can && shown.length}
  <div class="offers" class:two={shown.length > 1}>
    {#each shown as o (o.key)}
      {@const s = now[o.key]}
      <section class="dsec offer" class:doing={s?.at === "doing"} class:did={s?.at === "done"} role="group" aria-label={s?.at === "done" ? s.said : o.say} transition:slide={{ duration: moves() ? 260 : 0 }}><Fence>
        <Mascot mood={s?.at === "doing" ? "think" : s?.at === "done" ? "happy" : s?.at === "failed" ? "sorry" : "ask"} size={32} ring={!s || s.at === "doing"} />
        <div class="of-t">
          {#if s?.at === "done"}
            <h2>{s.said}</h2>
            <div class="of-b">
              {#if s.href}<a class="b p" href={s.href}>{s.label ?? "Show me"}</a>{/if}
              {#if s.undo}<button class="b" onclick={() => undo(o, s.undo!)}><Icon name="undo" size={14} />Undo</button>{/if}
              <button class="b q" onclick={() => close(o)}>Close</button>
            </div>
          {:else if s?.at === "failed"}
            <Failure error={s.error} doing={s.doing} onretry={s.again} />
            <div class="of-b"><button class="b q" onclick={() => close(o)}>Close</button></div>
          {:else}
            <h2>{o.say}</h2>
            <p>{s?.at === "doing" ? "I am on it …" : o.why}</p>
            {#if !s}
              <div class="of-b">
                {#if o.href}<a class="b p" href={o.href} target={o.href.startsWith("https:") ? "_blank" : undefined} rel="noreferrer">{o.yes}</a>{:else}<button class="b p" onclick={() => yes(o)}>{o.yes}</button>{/if}
                <button class="b" onclick={() => notNow(o)}>Not now</button>
                {#if ask.brain}<button class="b q back" onclick={() => ask.open("", `${about}, your proposal "${o.ask ?? o.say}"`, false, `${o.say} What do you want to know about it?`)}><Icon name="chat" size={14} /><span>Ask</span></button>{/if}
              </div>
            {/if}
          {/if}
        </div>
      </Fence></section>
    {/each}
    {#if phone.current && !all && Math.min(open, max) > shown.length}<button type="button" class="lk next" onclick={() => (all = true)}>{Math.min(open, max) - shown.length} more ›</button>{/if}
  </div>
{/if}

<style>
  .next {
    justify-self: start;
    min-height: 32px;
    margin-left: var(--s4);
  }
  .offers {
    grid-column: 1 / -1;
    display: grid;
    gap: var(--s3);
    container: offers / inline-size;
  }
  :global(.dgrid) > .offers {
    margin-bottom: 0;
  }
  .offer {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: var(--s4);
    align-items: start;
    align-content: start;
  }
  .of-t h2 {
    display: block;
    margin: 0;
    padding-top: 3px;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.35;
    text-wrap: balance;
  }
  .of-t p {
    margin: 4px 0 0;
    max-width: 64ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  .of-b {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s4);
  }
  .of-b .b {
    gap: 6px;
  }
  .of-b .b.q {
    background: transparent;
    color: var(--link);
  }
  /* On a phone the answers start under the face and share one line: yes, not now, and a sign to ask back. */
  @container offers (max-width: 480px) {
    .offer {
      gap: 0 12px;
    }
    .offer > :global(.m) {
      grid-row: 1 / span 2;
    }
    .of-t {
      display: contents;
    }
    .of-t > :global(*) {
      grid-column: 2;
    }
    .offer > :global(.m) {
      align-self: start;
    }
    .of-t > .of-b {
      grid-column: 1 / -1;
      flex-wrap: nowrap;
    }
    .of-b .b:not(.back) {
      flex: none;
    }
    .of-b .b.p:not(.back) {
      flex: 1 1 0;
      min-width: 0;
      white-space: normal;
      line-height: 1.2;
      text-align: center;
      justify-content: center;
    }
    .of-b .b.back {
      margin-left: auto;
      flex: none;
      width: var(--h-b);
      padding: 0;
      justify-content: center;
      background: var(--bg-page);
    }
    .back span {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  }
  /* Large letters: an answer takes a line of its own rather than two halves. */
  @media (max-width: 21.25em) {
    .of-t > .of-b {
      flex-wrap: wrap;
      align-items: center;
    }
  }
  /* While the agent does it, its gradient runs around the card. */
  :global(:root[data-lv]) .offers .offer.doing {
    border: 2px solid transparent;
    padding: calc(var(--s5) - 2px);
    background: linear-gradient(var(--surface), var(--surface)) padding-box, conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
    animation: ang 4s linear infinite;
    animation-play-state: var(--gplay, running);
  }
  @container offers (min-width: 860px) {
    .offer:not(:only-child) {
      min-height: 100%;
    }
  }
  @media (min-width: 1100px) {
    .offers.two {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
