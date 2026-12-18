<script lang="ts">
  // Everyone who uses the models, one click deeper on the AI page: their
  // last 30 days, and which model did what for them since the gateway last
  // started.
  import type { components } from "../../lib/api/schema";
  import { modelTitle, usageLine } from "../../lib/aimodels";
  import { who, whoKey } from "../../lib/spend";
  import Sheet from "../../ds/Sheet.svelte";
  import "../../ds/page/sheet.css";
  import { growth, UNUSUAL, type Asker } from "./askers";
  import Face from "./Face.svelte";
  import { keepEscape, pretty } from "./words";

  type S = components["schemas"];
  let { all, usage, apps, money, start = "", onclose }: { all: Asker[]; usage?: S["ModelsUsage"]; apps: S["App"][]; money: (n: number) => string; /** Whose details are open first. */ start?: string; onclose: () => void } = $props();

  // svelte-ignore state_referenced_locally
  let open = $state(start);
  const did = (u: Asker) => (usage?.accounts ?? []).filter((a) => whoKey(who(a.account)) === u.key).flatMap((a) => a.models);
  const day = (i: number, n: number) => new Date(Date.now() - (n - 1 - i) * 864e5).toLocaleDateString("en", { day: "numeric", month: "short" });
  const tokens = (n: number) => n.toLocaleString("en", { notation: "compact", maximumFractionDigits: 1 });
  let pick = $state<{ key: string; i: number } | null>(null);
</script>

<Sheet title="Who uses the models" icon="team" wide {onclose}>
  <div {@attach keepEscape}>
    <p class="sh-p">What each asked in the last 30 days. Open one to see which model did what for it.</p>
    {#each all as u (u.key)}
      {@const top = Math.max(1, ...u.days)}
      {@const p = pick?.key === u.key ? pick.i : -1}
      <article class="pcard">
        <button type="button" class="h" aria-expanded={open === u.key} onclick={() => (open = open === u.key ? "" : u.key)}>
          <Face who={u.who} title={u.title} {apps} size={36} />
          <span class="n"><b>{u.title}</b><small>{u.note}{u.cap ? `, limit ${money(u.cap)}` : ""}{u.flag ? `, ${u.flag === "stopped" ? "stopped at it" : "nearly there"}` : ""}</small></span>
          <span class="m"><b>{money(u.spent)}</b><small>this month</small></span>
        </button>
        {#if u.days.length}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="d" onpointerleave={() => (pick = null)}>
            {#each u.days as v, i (i)}<i class:on={i === p} class:hot={i === u.days.length - 1 && growth(u) >= UNUSUAL} onpointerenter={() => (pick = { key: u.key, i })}><em style:height="{Math.max(4, (v / top) * 100).toFixed(0)}%"></em></i>{/each}
          </div>
          <small class="s">{p >= 0 ? `${day(p, u.days.length)}: ${tokens(u.days[p]!)} tokens` : growth(u) >= UNUSUAL ? `${Math.round(growth(u))} times its usual day in the last 24 hours: ${tokens(u.last24h)} tokens, usually ${tokens(u.usualDay)}` : `${tokens(u.last24h)} tokens in the last 24 hours, usually ${tokens(u.usualDay)} a day`}</small>
        {/if}
        {#if open === u.key}
          <div class="w">
            {#each did(u) as m (m.model + m.operation)}<div><b>{modelTitle(m) === m.model ? pretty(m.model) : modelTitle(m)}</b><small>{usageLine(m)}</small></div>{:else}<small>It asked no model since the gateway last started.</small>{/each}
            {#if u.href}<a class="lk" href={u.href} onclick={onclose}>{u.who.kind === "app" ? "Open the app" : u.who.kind === "agent" ? "Meet the agents" : u.who.kind === "search" ? "Open Knowledge" : "Everyone's assistants"} ›</a>{/if}
          </div>
        {/if}
      </article>
    {:else}
      <p class="sh-said">Nobody has asked a model yet.</p>
    {/each}
  </div>
</Sheet>

<style>
  article {
    padding: 8px 16px 14px;
  }
  .h {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr) auto;
    gap: 14px;
    align-items: center;
    width: 100%;
    padding: 6px 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .h :global(.i) {
    background: var(--surface);
  }
  .n,
  .m {
    display: grid;
    min-width: 0;
  }
  .m {
    text-align: right;
  }
  .h b {
    font-size: var(--t-body);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .d {
    display: flex;
    align-items: stretch;
    height: 44px;
    margin-top: 8px;
  }
  .d i {
    flex: 1;
    display: flex;
    align-items: flex-end;
    padding: 0 1px;
  }
  .d em {
    width: 100%;
    border-radius: 2px;
    background: var(--viz);
    opacity: 0.4;
    transition: opacity var(--d1) var(--ease);
  }
  .d i:last-child em,
  .d i.on em {
    opacity: 1;
  }
  .d i.hot em {
    background: var(--warn);
  }
  .s {
    display: block;
    margin-top: 6px;
  }
  .w {
    display: grid;
    gap: 8px;
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .w div {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  .w b {
    font-weight: 600;
  }
</style>
