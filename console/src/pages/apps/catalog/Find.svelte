<script lang="ts">
  // "What do you need?" (E-494, E-577): said in words, the platform's rule
  // shows at once which apps do it, the company's own first, each with the
  // job it fits by; the arrow hands the same words to the agent.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  type Software = components["schemas"]["Software"];
  let { ideas, onpick }: { /** Jobs the catalog covers and no app of the company does. */ ideas: string[]; onpick: (name: string) => void } = $props();

  let q = $state("");
  let hits = $state<Software[] | null>(null);
  let failed = $state<unknown>(null);
  const guard = newest();
  async function look(text: string) {
    try {
      const r = await guard(api.GET("/v0/me/software", { params: { query: { for: text } } }));
      if (r === STALE) return;
      hits = must(r).items;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const text = q.trim();
    if (text.length < 3) return void ((hits = null), (failed = null));
    const t = setTimeout(() => look(text), 250);
    return () => clearTimeout(t);
  });
  const send = () => q.trim() && ask.open(`We need: ${q.trim()}. Which app fits us, and why?`, "Catalog", true);
</script>

<search class="dsec wide find" class:on={q.trim()}>
  <form onsubmit={(e) => (e.preventDefault(), send())}>
    <Mascot mood={hits?.length ? "happy" : q.trim() ? "think" : "listen"} size={44} ring={!!q.trim()} />
    <input bind:value={q} aria-label="What do you need?" placeholder="What do you need?" autocomplete="off" maxlength="200" />
    {#if ask.can}<button type="submit" class="go" disabled={!q.trim()} aria-label="Ask the agent" title="Ask the agent"><Icon name="up" size={18} /></button>{/if}
  </form>
  {#if !q.trim() && ideas.length}
    <div class="ideas"><span>Nobody does this yet</span>{#each ideas.slice(0, 5) as i (i)}<button type="button" class="b" onclick={() => (q = i)}>{i}</button>{/each}</div>
  {/if}
  <div aria-live="polite">
    {#if failed}<Failure error={failed} doing="looking for {q.trim()}" onretry={() => look(q.trim())} />
    {:else if hits?.length}
      <ul class="hits">
        {#each hits.slice(0, 3) as h, i (h.name)}
          <li style:--i={i}>
            <AppIcon title={h.title} mark={mark(logoKeys({ name: h.name, title: h.title }))} size={56} />
            <span class="n"><b>{h.title}</b><span class="why">{#each h.capabilities.slice(0, 3) as j (j.capability)}<i><Icon name="check" size={11} />{j.title}</i>{/each}</span></span>
            {#if h.state === "available"}<button type="button" class="b p" onclick={() => onpick(h.name)}>Look at it</button>
            {:else}<a class="b" href="/apps/{encodeURIComponent(h.name)}">You have it</a>{/if}
          </li>
        {/each}
      </ul>
    {:else if hits}
      <p class="none"><b>Not on the shelf.</b>{#if ask.can}<button type="button" class="b p" onclick={send}>Find one for us</button>{/if}</p>
    {/if}
  </div>
</search>

<style>
  .find {
    display: grid;
    gap: var(--s4);
    padding: var(--s5);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  form {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4);
  }
  input {
    width: 100%;
    min-width: 0;
    height: 56px;
    border: 0;
    outline: 0;
    background: none;
    font-size: clamp(22px, 3cqi, 30px) !important;
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  input:focus-visible {
    outline: 0;
  }
  input::placeholder {
    color: var(--mute);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .go {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: var(--primary) !important;
    color: var(--on-primary) !important;
  }
  .go:disabled {
    opacity: 0.25;
  }
  .ideas {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding-left: 60px;
  }
  .ideas span {
    margin-right: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .hits {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: var(--s3);
  }
  .hits li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s3) var(--s4);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .hits .b {
    grid-column: 1 / -1;
    justify-content: center;
    text-decoration: none;
  }
  .hits a.b {
    background: var(--surface);
  }
  .n b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .why {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 10px;
    margin-top: 4px;
  }
  .why i {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .none {
    display: flex;
    align-items: center;
    gap: var(--s4);
    margin: 0 0 0 60px;
  }
  @media (prefers-reduced-motion: no-preference) {
    .hits li {
      animation: popin 0.35s calc(var(--i) * 70ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    form {
      gap: var(--s3);
    }
    .ideas,
    .none {
      padding-left: 0;
      margin-left: 0;
    }
    .ideas span {
      flex-basis: 100%;
    }
  }
</style>
