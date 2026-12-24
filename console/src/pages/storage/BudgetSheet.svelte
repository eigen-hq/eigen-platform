<script lang="ts">
  // The budget within which the cell books machines by itself (E-661): what
  // it means, how much of it is in use, and the host's page where somebody
  // who may order for the company sets it once. Ending it is one tap here.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Bar from "../../ds/viz/Bar.svelte";

  type S = components["schemas"];
  let { plan, booked, onclose, onchange }: { plan: NonNullable<S["Hosting"]["plan"]>; booked?: S["Bookings"]; onclose: () => void; onchange: () => unknown } = $props();

  const budget = $derived(booked?.budget);
  // svelte-ignore state_referenced_locally
  const before = booked?.budget?.limit;
  const set = $derived(!!budget && budget.limit !== before);

  // The page opens in a tab of its own: asked for with the tap, so that no
  // popup blocker holds it back.
  let link = $state<S["Booking"]>();
  let waits = $state(false);
  let refused = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  async function go() {
    refused = null;
    const tab = window.open("", "_blank");
    try {
      link = must(await api.POST("/v0/bookings/budget"));
      if (tab) {
        tab.opener = null;
        tab.location.href = link.url;
      }
      waits = true;
    } catch (error) {
      tab?.close();
      refused = { error, doing: `asking ${plan.name} for its page`, again: go };
    }
  }

  let ending = $state(false);
  async function end() {
    refused = null;
    ending = true;
    try {
      must(await api.DELETE("/v0/bookings/budget"));
      await onchange();
      onclose();
    } catch (error) {
      refused = { error, doing: "ending the budget", again: end };
    }
    ending = false;
  }
  const place = $derived(new URL(link?.url ?? plan.url).host);
</script>

<Sheet title="Machines I book by myself" icon="server" mid {onclose}>
  {#if set && budget}
    <div class="done"><Mascot mood="happy" size={44} /><p><b>Up to {money(budget.limit, budget.currency)} a month.</b> When it gets tight from now on, I book a machine and tell you. You have nothing to watch.</p></div>
    <div class="acts"><button class="b p" onclick={onclose}>Done</button></div>
  {:else}
    {#if budget}
      <p class="lead">When the cell runs short for an hour, I book the machine that fits. All booked machines together never cost more than this.</p>
      <Bar pct={(100 * budget.used) / budget.limit} label="{money(budget.used, budget.currency)} of {money(budget.limit, budget.currency)} in use" />
      <div class="ends"><span><b>{money(budget.used, budget.currency)}</b> a month in use</span><span>up to <b>{money(budget.limit, budget.currency)}</b></span></div>
      {#if budget.over}<p class="tight"><Icon name="warn" size={14} />The next machine is beyond it.</p>{/if}
    {:else}
      <p class="lead">You say once how much more machines may cost a month. When the cell runs short for an hour, I book the one that fits, it joins by itself, and you get a mail. Nobody has to notice first.</p>
      <ul class="points">
        <li><Icon name="check" size={14} />It costs nothing until a machine is really here{plan.machine ? `, from ${money(plan.machine.price, plan.machine.currency)} a month` : ""}.</li>
        <li><Icon name="check" size={14} />I never go past your budget.</li>
        <li><Icon name="check" size={14} />You can end it, or give a machine back, at any time.</li>
      </ul>
    {/if}
    {#if refused}<div class="tf"><Failure error={refused.error} doing={refused.doing} onretry={refused.again} /></div>{/if}
    <div class="acts">
      <button class="b p" onclick={go}>{budget ? "Change it" : "Set the budget"} at {plan.name}<Icon name="out" size={14} /></button>
      {#if budget}<button class="b" disabled={ending} onclick={end}>Stop booking by myself</button>{/if}
    </div>
    {#if waits && link}
      <div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">I look out for it …</b><small>It is open in another tab. If not: <a href={link.url} target="_blank" rel="noopener">{place}</a></small></span></div>
    {:else}
      <p class="sub">This leaves the console: {place} asks somebody who may order for your company.{budget ? " What is booked already stays when you stop." : ""}</p>
    {/if}
  {/if}
</Sheet>

<style>
  .lead {
    margin: 0 0 var(--s4);
    line-height: 1.5;
    color: var(--t2);
  }
  .points {
    display: grid;
    gap: 8px;
    margin: 0 0 var(--s5);
    padding: 0;
    list-style: none;
  }
  .points li,
  .tight {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .ends {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    margin: 8px 0 var(--s5);
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .ends b {
    color: var(--t1);
    font-weight: 600;
  }
  .tight {
    margin: 0 0 var(--s4);
    color: var(--warn-ink);
  }
  .acts,
  .wait,
  .done {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .wait,
  .done {
    flex-wrap: nowrap;
  }
  .acts .b {
    gap: 6px;
  }
  .wait {
    margin-top: var(--s4);
  }
  .done {
    margin-bottom: var(--s4);
    line-height: 1.5;
  }
  .done p {
    margin: 0;
  }
  .wait small,
  .sub {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .wait small {
    display: block;
    margin-top: 2px;
  }
  .sub {
    margin: var(--s3) 0 0;
  }
  .tf {
    margin-bottom: var(--s4);
  }
</style>
