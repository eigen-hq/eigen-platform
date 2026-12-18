<script lang="ts">
  // What an app used over a span of time, and how people reached it (E-126, E-310).
  import { api, must } from "../../../lib/api/client";
  import { marksOf } from "../../../lib/audit";
  import { cores, mb } from "../../../lib/container";
  import { roof, series, spanMs, spans, type Span, type Usage } from "../../../lib/usage";
  import Failure from "../../../lib/ui/Failure.svelte";
  import ReachCharts from "../../../lib/ui/ReachCharts.svelte";
  import Reserved from "../../../lib/ui/Reserved.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Trend from "../../../ds/viz/Trend.svelte";
  import Actions from "./Actions.svelte";

  let { app, title }: { app: string; title: string } = $props();
  let span = $state<Span>("24h");
  let got = $state<{ end: number; usage?: Usage; failed?: unknown } | null>(null);
  let tries = $state(0);
  $effect(() => {
    const range = span;
    void tries;
    let off = false;
    async function read() {
      const end = Date.now();
      try {
        const usage = must(await api.GET("/v0/apps/{name}/usage", { params: { path: { name: app }, query: { range } } }));
        if (!off) got = { end, usage };
      } catch (e) {
        if (!off) got = { end, failed: e };
      }
    }
    read();
    const t = setInterval(read, 60000);
    return () => ((off = true), clearInterval(t));
  });
</script>

<Seg bind:value={span} options={spans.map(([k, t]) => [k, t] as [Span, string])} label="Span" />
{#if got?.usage}
  {@const u = got.usage}
  {@const cpu = series(u, "cpu")}
  {@const memory = series(u, "memory")}
  {@const marks = marksOf(u.actions)}
  <div class="charts">
    <Trend label="Processor, all containers" points={cpu} step={u.step} end={got.end} span={spanMs(span)} max={roof(cpu)} format={(v) => `${cores(v)} cores`} {marks} />
    <Trend label="Memory, all containers" points={memory} step={u.step} end={got.end} span={spanMs(span)} max={roof(memory)} limit={u.memoryLimit || undefined} format={mb} {marks} />
    <Reserved usage={u} memory={memory.at(-1)?.v} cpu={cpu.at(-1)?.v} />
    <ReachCharts usage={u} end={got.end} span={spanMs(span)} {marks} />
  </div>
  <Actions actions={u.actions ?? []} target="app/{app}" />
{:else if got?.failed}
  <Failure error={got.failed} doing="reading the use of {title}" onretry={() => tries++} />
{:else}<p class="ax-note">Reading …</p>{/if}

<style>
  .charts {
    display: grid;
    gap: var(--s4);
    margin: var(--s4) 0;
  }
</style>
