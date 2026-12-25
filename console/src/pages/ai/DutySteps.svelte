<script lang="ts">
  // The AI a person already pays for does the agents' work (E-893): three
  // steps, and the last one lights up by itself at the first visit.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { clientNamed, names } from "../../lib/clients";
  import { often, type Duty } from "../../lib/duty";
  import { ago } from "../../lib/time";
  import { visit } from "../../lib/visit";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Step from "../../ds/page/Step.svelte";
  import Copy from "../guide/Copy.svelte";

  let { away = false, onhere }: { /** The first setup: its links open beside it. */ away?: boolean; /** It came by for the first time. */ onhere?: (d: Duty) => void } = $props();

  let duty = $state<Duty | null>(null);
  let signed = $state<components["schemas"]["Assistant"][]>([]);
  let failed = $state<unknown>(null);
  async function load(from = api) {
    try {
      const [d, a] = await Promise.all([from.GET("/v0/duty").then(must), from.GET("/v0/me/assistants").then(must)]);
      const came = !!duty && !duty.yours && !!d.yours;
      [duty, signed, failed] = [d, a, null];
      if (came) onhere?.(d);
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = visit(load);
    reload.run();
    const t = setInterval(reload.run, 5000);
    return () => (clearInterval(t), reload.stop());
  });
  const here = $derived(!!duty?.yours && !duty.late);
  const linked = $derived(signed.length > 0 || here);
  const tools = $derived([...new Set(signed.map((a) => clientNamed(a.name)?.name ?? a.name))]);
  const who = $derived(names(tools));
  const target = $derived(away ? "_blank" : undefined);
</script>

{#if failed && !duty}
  <Failure error={failed} doing="reading who looks after the cell" onretry={() => load()} />
{:else if duty}
  <ol class="steps">
    <Step n={1} state={linked ? "done" : "now"} title="Connect your assistant" note={linked ? `${who || "It"} ${tools.length > 1 ? "are" : "is"} connected.` : "The one you already pay for. It signs in with your account here."}>
      {#if !linked}<a class="b p" href="/assistant" {target}>Show me how</a>{/if}
    </Step>
    <Step n={2} state={here ? "done" : linked ? "now" : "later"} title="Give it this as a task that repeats" note={here ? `It comes by ${often(duty.hours ?? 24)}.` : "Every hour is best, every morning is enough. Let it use the cell's tools without asking you each time."}>
      <Copy box prose value={duty.ask} />
      <a class="lk" href="/guide/duty" {target}>{here ? "How to change it ›" : "Where to set this up ›"}</a>
    </Step>
    <Step n={3} state={here ? "done" : "later"} title={here ? "It looks after your cell" : "It comes by"} note={here ? `Last here ${ago(duty.last!)}.` : 'Its first visit shows here by itself. To see one at once, tell it: “Look after our IT.”'} />
  </ol>
  <ul class="so">
    <li><Icon name="check" size={16} />It works by the rules of your agents. What needs your yes still waits for you.</li>
    <li><Icon name="cloud" size={16} />What it reads here while it works goes to its provider, as in your chats with it.</li>
    <li><Icon name="team" size={16} />Your colleagues' questions never go to it. For those, the cell needs an AI of its own.</li>
  </ul>
{/if}

<style>
  .steps {
    margin: 0;
    padding: 0;
  }
  .lk {
    display: inline-block;
    margin-top: var(--s3);
  }
  .so {
    display: grid;
    gap: var(--s2);
    margin: var(--s5) 0 0;
    padding: var(--s4) 0 0;
    border-top: 1px solid var(--hl);
    list-style: none;
    font-size: var(--t-sm);
    line-height: 20px;
    color: var(--mute);
  }
  .so li {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    gap: 8px;
  }
  .so :global(svg) {
    height: 20px;
  }
</style>
