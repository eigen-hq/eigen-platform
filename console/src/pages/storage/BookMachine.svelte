<script lang="ts">
  // One more machine from the cell's host (E-660): what the cell needs and
  // what the host asks for it, one button that leaves the console to buy it,
  // and then it arrives here by itself, step by step.
  import { onMount } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { sizeOf as big } from "../../lib/room";
  import { machineName } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Step from "../../ds/page/Step.svelte";

  type S = components["schemas"];
  let { plan, booked, failed, least, onclose, onshow }: { plan: NonNullable<S["Hosting"]["plan"]>; /** What it must bring at least, for an app without room (E-790). */ least?: { memory?: number; disk?: number }; booked?: S["Bookings"]; /** Why the page could not look how far it is. */ failed?: unknown; onclose: () => void; onshow: (name: string) => void } = $props();

  // One that is on its way already is what this sheet shows; else a new one
  // is asked for, which costs nothing until somebody buys it.
  let mine = $state<S["Booking"]>();
  let before = $state<string[]>([]);
  let refused = $state<unknown>(null);
  const moving = (x: S["Bookings"]["machines"][number]) => !["joined", "leaving", "left"].includes(x.state);
  const m = $derived(booked?.machines.find((x) => !before.includes(x.id)));
  async function begin() {
    refused = null;
    try {
      mine = must(await api.POST("/v0/bookings", least ? { body: least } : {}));
    } catch (e) {
      refused = e;
    }
  }
  onMount(() => {
    before = (booked?.machines ?? []).filter((x) => !moving(x)).map((x) => x.id);
    if (!booked?.machines.some(moving)) void begin();
  });

  const what = $derived(m ?? mine?.machine);
  const place = $derived(new URL(mine?.url ?? plan.url).host);
  let left = $state(false);
  const here = $derived(m?.state === "joined");
</script>

<Sheet title="One more machine" icon="server" mid {onclose}>
  {#if refused}
    <Failure error={refused} doing="asking {plan.name} for a machine" onretry={begin} />
  {:else}
    {#if m?.itself}<p class="why">It got tight, so I booked one within your budget. {m.why ?? ""}</p>{:else if mine?.why && !m}<p class="why">{mine.why}</p>{/if}
    <div class="card" class:hold={!what}>
      <span class="mt neu"><Icon name="server" /></span>
      <span class="spec"><b>{what ? `${big(what.memory)} of memory` : "Asking what fits …"}</b><small>{what ? `${what.cpu} cores, ${big(what.disk)} of disk` : plan.name}</small></span>
      {#if what}<span class="price"><b>{money(what.price, what.currency)}</b><small>a month</small></span>{/if}
    </div>

    <ol class="steps">
      <Step n={1} title={m ? "Booked" : `Book it at ${plan.name}`} note={m ? m.itself ? `By itself, within the budget, ${ago(m.since)}.` : `${m.by ? `Asked for by ${m.by}, ` : ""}ordered ${ago(m.since)}.` : "This leaves the console. You sign in there, and it costs nothing before you confirm."} state={m ? "done" : "now"}>
        {#if !m && mine}
          <div class="acts"><a class="b p" href={mine.url} target="_blank" rel="noopener" onclick={() => (left = true)}>Go on at {place}<Icon name="out" size={14} /></a></div>
          {#if left}<div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">I look out for your order …</b><small>You can close this; it shows up on the page.</small></span></div>{/if}
        {/if}
      </Step>
      <Step n={2} title={m && !["booked", "starting", "failed"].includes(m.state) ? "Set up" : `${plan.name} sets it up`} note={!m || ["booked", "starting"].includes(m.state) ? "About 10 minutes. Nobody has to do anything." : ""} state={!m ? "later" : m.state === "failed" || m.state === "booked" || m.state === "starting" ? "now" : "done"}>
        {#if m?.state === "failed"}
          <p class="stuck"><Icon name="warn" size={14} />{m.problem || "It did not start."}</p>
          <small class="sub">{plan.name} knows and looks after it; you pay nothing until it runs. Your cell goes on as before.</small>
        {:else if m && ["booked", "starting"].includes(m.state)}
          <div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">{m.state === "booked" ? "I let it in as soon as it starts …" : "It starts …"}</b><small>{m.problem || "You can close this; it shows up on the page."}</small></span></div>
        {/if}
      </Step>
      <Step n={3} title={here ? `${machineName(m!.name)} is here` : "It joins by itself"} note={here ? "Apps may run on it from now on." : ""} state={m && (here || m.state === "joining") ? "now" : "later"}>
        {#if here}
          <div class="acts"><Mascot mood="happy" size={36} /><button class="b p" onclick={() => onshow(m!.name)}>Show me</button><button class="b" onclick={onclose}>Done</button></div>
        {:else}
          <div class="wait"><Mascot mood="think" size={36} ring /><b class="agentv">It is joining …</b></div>
        {/if}
      </Step>
    </ol>
    {#if failed}<div class="tf"><Failure error={failed} doing="looking how far it is" /></div>{:else if booked?.problem}<p class="sub">{booked.problem}</p>{/if}
  {/if}
</Sheet>

<style>
  .why {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .card {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: var(--s5);
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .card .mt {
    flex: none;
    width: 40px;
    height: 40px;
  }
  .spec,
  .price {
    display: grid;
    gap: 2px;
  }
  .spec {
    flex: 1;
    min-width: 0;
  }
  .price {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .card b {
    font-weight: 600;
  }
  .card small,
  .sub {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .hold {
    opacity: 0.6;
  }
  .steps {
    margin: 0;
    padding: 0;
  }
  .acts,
  .wait {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .acts + .wait {
    margin-top: var(--s4);
  }
  .acts .b {
    gap: 6px;
  }
  .wait small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .stuck {
    display: flex;
    align-items: baseline;
    gap: 6px;
    margin: 0 0 4px;
    color: var(--warn-ink);
  }
  .tf {
    margin-top: var(--s3);
  }
</style>
