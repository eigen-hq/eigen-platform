<script lang="ts">
  // What the agents remember about the person (E-555): a notepad in three
  // groups, each note with where it came from and a way to forget it; an
  // admin also tells them something new right there.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { Word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  type Note = components["schemas"]["Note"];
  let { notes, cell, lost, admin, username, put, onretry }: { /** The person's own. */ notes?: Note[]; /** The company's, for an admin. */ cell?: Note[]; lost: unknown; admin: boolean; username: string; /** A note that is new or changed. */ put: (n: Note) => void; onretry: () => void } = $props();

  // Three of each group show, the rest folds out.
  const FOLD = 3;
  let all = $state<Record<string, boolean>>({});

  // What I remember, in the person's three groups; an admin also sees the company's words and rules.
  const GROUPS = [
    ["fact", "About you"],
    ["word", "Your words"],
    ["rule", "Your rules"],
  ] as const;
  const shown = $derived([...(notes ?? []), ...(cell ?? []).filter((n) => n.scope.kind === "cell" && n.kind !== "fact")]);
  const live = $derived(shown.filter((n) => !n.retiredAt).length);
  const writer = (n: Note) => (n.writerKind === "agent" ? `Noted by ${n.writer[0]!.toUpperCase()}${n.writer.slice(1)}` : n.writer === username ? "From you" : `From ${n.writer}`);
  let noteBusy = $state("");
  let noteFailed = $state<{ id: string; error: unknown; again: () => void }>();
  async function forget(n: Note, back: boolean) {
    noteBusy = n.id;
    noteFailed = undefined;
    try {
      const path = { params: { path: { id: n.id } } };
      const out =
        n.scope.kind === "person"
          ? must(back ? await api.POST("/v0/me/notes/{id}/restore", path) : await api.DELETE("/v0/me/notes/{id}", path))
          : back
            ? must(await api.POST("/v0/notes/{id}/restore", path))
            : // Forgetting a note of the cell answers 204, without the note.
              (must(await api.DELETE("/v0/notes/{id}", path)), { ...n, retiredAt: new Date().toISOString(), retiredBy: username });
      put(out);
    } catch (e) {
      noteFailed = { id: n.id, error: e, again: () => forget(n, back) };
    } finally {
      noteBusy = "";
    }
  }

  // "Remember something?": kept as the person says it, no agent needed.
  type Kind = "me" | "word" | "rule";
  const KINDS: [Kind, string, string][] = [
    ["me", "About me", "Remember: I decide on costs …"],
    ["word", "A word of ours", "Remember: the cloud means Files …"],
    ["rule", "A rule", "Remember: invoices always go to Lea …"],
  ];
  let kind = $state<Kind>("me");
  let text = $state("");
  let keeping = $state(false);
  let kept = $state("");
  let keepFailed = $state<unknown>(null);
  async function keep() {
    // "Remember that ..." is how people say it; the note is what follows.
    const said = text.trim().replace(/^remember( that)?[,:]?\s*/i, "");
    if (!said || keeping) return;
    const t = said[0]!.toUpperCase() + said.slice(1);
    keeping = true;
    keepFailed = null;
    try {
      const n = must(await api.POST("/v0/notes", { body: kind === "me" ? { text: t, kind: "fact", person: true } : { text: t, kind } }));
      put(n);
      kept = t;
      text = "";
    } catch (e) {
      keepFailed = e;
    } finally {
      keeping = false;
    }
  }
</script>

<div class="dsec">
  {#if !notes}
    <Failure error={lost} doing="reading what I remember about you" {onretry} />
  {:else}
    <div class="ds-b first">
      <b>{live === 1 ? "One thing" : live ? `${Word(live)} things` : "Nothing yet"} I remember{admin ? " about you and the company" : " about you"}</b>
      <span>Only what has to do with your IT. You can have any of it forgotten. Only your own conversations read what is about you.</span>
    </div>
    <div class="mzs">
      {#each GROUPS as [k, title] (k)}
        {@const list = shown.filter((n) => n.kind === k).sort((x, y) => Number(!!x.retiredAt) - Number(!!y.retiredAt))}
        <div class="mz-g">
          <div class="mz-h">{title}</div>
          {#each all[k] ? list : list.slice(0, FOLD) as n (n.id)}
            <div class="mz" class:gone={!!n.retiredAt}>
              <p class="mz-t">{n.text}</p>
              {#if !n.retiredAt}<button type="button" class="mz-x" aria-label="Forget: {n.text}" title="Forget" disabled={noteBusy === n.id} onclick={() => forget(n, false)}><Icon name="x" size={12} /></button>{/if}
              <div class="mz-f">
                <small>
                  {#if n.retiredAt}Forgotten {ago(n.retiredAt)}{:else}{writer(n)}{#if n.scope.kind === "cell"}, for everyone{/if}, {ago(n.createdAt)}{#if n.task && admin}, <a class="lk" href="/agents/{encodeURIComponent(n.task)}">in this conversation</a>{/if}{/if}
                </small>
                {#if n.retiredAt}<button type="button" class="b sm" disabled={noteBusy === n.id} onclick={() => forget(n, true)}>Bring back</button>{/if}
              </div>
              {#if noteFailed?.id === n.id}<Failure error={noteFailed.error} doing="forgetting a note" onretry={noteFailed.again} />{/if}
            </div>
          {:else}
            <p class="small none">{k === "fact" ? "Nothing about you yet." : k === "word" ? "No words of your own yet." : "No rules yet."}</p>
          {/each}
          {#if list.length > FOLD}<button type="button" class="lk fold" onclick={() => (all[k] = !all[k])}>{all[k] ? "Show fewer" : `${list.length - FOLD} more`}</button>{/if}
        </div>
      {/each}
    </div>
    {#if admin}
      <div class="keep">
        <b>Shall I remember something?</b>
        <div class="tk">
          <div class="tk-sug" role="radiogroup" aria-label="What it is">
            {#each KINDS as [k, label] (k)}<button type="button" role="radio" aria-checked={kind === k} class:on={kind === k} onclick={() => (kind = k)}>{label}</button>{/each}
          </div>
          <form class="tk-in" onsubmit={(e) => (e.preventDefault(), keep())}>
            <Mascot mood={keeping ? "think" : text ? "listen" : "neutral"} size={28} ring />
            <input bind:value={text} type="text" autocomplete="off" enterkeyhint="send" maxlength={500} placeholder={KINDS.find(([k]) => k === kind)![2]} aria-label="What I should remember" />
            <button type="submit" class="tk-b send" aria-label="Remember it" disabled={!text.trim() || keeping}><Icon name="up" /></button>
          </form>
          {#if keepFailed}<Failure error={keepFailed} doing="keeping a note" onretry={keep} />{:else if kept}<p class="small">Remembered: "{kept}". It is above now.</p>{/if}
        </div>
      </div>
    {/if}
  {/if}
</div>

<style>
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    margin: 0;
  }
  /* What I remember: a notepad in three groups. */
  .mzs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px 16px;
    margin-top: 16px;
  }
  .mz-g {
    display: grid;
    gap: 8px;
    align-content: start;
  }
  .mz-h {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    padding: 0 0 4px;
  }
  .mz {
    position: relative;
    display: grid;
    gap: 6px;
    padding: 12px 44px 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .mz-t {
    margin: 0;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.35;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .mz-f {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .mz-f small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .mz-f .lk {
    font-size: inherit;
  }
  .mz-x {
    position: absolute;
    right: 8px;
    top: 8px;
    width: var(--h-s);
    height: var(--h-s);
    padding: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: none;
    color: var(--mute);
    opacity: 0;
    transition: opacity var(--d1) var(--ease), background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .mz:hover .mz-x,
  .mz-x:focus-visible {
    opacity: 1;
  }
  .mz-x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  @media (hover: none) {
    .mz-x {
      opacity: 1;
    }
  }
  .mz.gone {
    padding-right: 16px;
  }
  .mz.gone .mz-t {
    color: var(--mute);
    text-decoration: line-through;
    text-decoration-color: var(--hl3);
  }
  .mz .b:not(.p) {
    background: var(--surface);
  }
  .none {
    padding: 4px 0;
  }

  .fold {
    justify-self: start;
    padding: 2px 0;
    font-size: var(--t-sm) !important;
  }

  /* Remember something: said the way one tells a new colleague. */
  .keep {
    display: grid;
    gap: 12px;
    margin-top: var(--s5);
    padding-top: var(--s5);
    border-top: 1px solid var(--hl);
  }
  .keep > b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .keep .tk {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .keep .tk-sug button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .keep .tk-in {
    padding-left: 6px;
  }

  @container sec (max-width: 619px) {
    .mzs {
      grid-template-columns: minmax(0, 1fr);
    }
    .mz-g {
      grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    }
    .mz-h {
      grid-column: 1 / -1;
    }
    .mz-g + .mz-g {
      margin-top: 8px;
    }
  }
</style>
