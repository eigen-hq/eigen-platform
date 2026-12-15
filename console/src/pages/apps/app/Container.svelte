<script lang="ts">
  // One container up close, in a sheet of the app's page: how it stands and
  // what it uses in words, its live log (or the run before the restart) and
  // what the cluster said about its pod. Names, the image and exit codes are
  // for technicians, one click deeper.
  import type { components } from "../../../lib/api/schema";
  import { imageOf, logoKeysOf, mb, processor, status, tight, type Container, type Pod } from "../../../lib/container";
  import { mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";
  import Events, { plain } from "./Events.svelte";
  import Log from "./Log.svelte";

  type AppEvent = components["schemas"]["AppEvent"];
  let { app, pod, container: c, events, gone = false }: { app: string; pod: Pod; container: Container; events: AppEvent[]; gone?: boolean } = $props();

  // This run, live; a container that restarted also has the run before.
  let run = $state<"now" | "before">("now");
  const s = $derived(status(c));
  const mine = $derived(events.filter((e) => e.object === `Pod/${pod.name}`));
  // postgres:16 from docker.io/library/postgres:16: what a person recognizes.
  const product = $derived(imageOf(c).split("@")[0]!.split(":")[0]!.split("/").at(-1) || c.name);
  const hot = $derived(tight(c));
</script>

<div class="ap-h">
  <div class="ct-h">
    <AppIcon title={c.name} mark={mark(logoKeysOf(c))} size={40} />
    <div class="ap-s">
      <span class="ap-n">{product} · started {ago(pod.createdAt)}</span>
      <span class="ap-z">
        <span class="zs {gone ? 'none' : s.tone === 'ok' ? 'ok' : s.tone === 'warn' ? 'bad' : 'wait'}"><i></i>{gone ? "Ended" : s.tone === "ok" ? "Runs" : plain(s.word)}</span>
        <span>{c.restarts ? `Restarted ${plural(c.restarts, "time")}` : "Never restarted"}</span>
        {#if c.memoryUsed !== undefined}<span class:ct-hot={hot}>{mb(c.memoryUsed)} of memory{hot ? ", close to its limit" : ""}</span>{/if}
      </span>
    </div>
  </div>
</div>

{#if gone}<p class="ax-note" role="status">This container has ended. The page shows the containers that run now.</p>{/if}

<div class="ax-card">
  {#if c.memoryUsed !== undefined}
    <Row icon="server" title="Memory" note={c.memoryLimit ? `${mb(c.memoryUsed)} of ${mb(c.memoryLimit)}${hot ? ". Past the limit it is stopped." : ""}` : `${mb(c.memoryUsed)}, without a limit`}>
      {#snippet trail()}{#if c.memoryLimit}<span class="ct-bar"><Bar pct={(c.memoryUsed! / c.memoryLimit!) * 100} bad={hot} label="{mb(c.memoryUsed!)} of {mb(c.memoryLimit!)} memory" /></span>{/if}{/snippet}
    </Row>
  {/if}
  {#if c.cpuUsed !== undefined}
    <Row icon="sliders" title="Processor" note={c.cpuLimit ? `${processor(c.cpuUsed)} of ${processor(c.cpuLimit)}` : processor(c.cpuUsed)}>
      {#snippet trail()}{#if c.cpuLimit}<span class="ct-bar"><Bar pct={(c.cpuUsed! / c.cpuLimit!) * 100} label="{processor(c.cpuUsed!)} of {processor(c.cpuLimit!)}" /></span>{/if}{/snippet}
    </Row>
  {/if}
  {#if c.lastExit}
    <Row icon="warn" title="Ended last {ago(c.lastExit.at)}" note={plain(c.lastExit.reason)} />
  {/if}
</div>
<Tech
  cells={[
    ["Container", c.name],
    ["Pod", pod.name],
    ["Image", c.image],
    ["State", `${c.state || "unknown"}${c.reason ? `, ${c.reason}` : ""}`],
    ["Restarts", String(c.restarts)],
    ...(c.message ? [["It says", c.message] as [string, string]] : []),
    ...(c.lastExit ? [["Last exit", `${c.lastExit.reason}, code ${c.lastExit.exitCode}, ${new Date(c.lastExit.at).toLocaleString()}`] as [string, string]] : []),
    ...(c.lastExit?.message ? [["Exit message", c.lastExit.message] as [string, string]] : []),
    ...(c.memoryRequest !== undefined ? [["Memory asked for", mb(c.memoryRequest)] as [string, string]] : []),
    ...(c.cpuRequest !== undefined ? [["Processor asked for", processor(c.cpuRequest)] as [string, string]] : []),
  ]}
/>

<div class="ct-head">
  <h3 class="ax-h">Log</h3>
  {#if c.restarts && !gone}<Seg bind:value={run} options={[["now", "This run"], ["before", "Before the restart"]]} label="Which run" />{/if}
</div>
{#if !gone}
  <Log {app} pod={pod.name} container={c.name} previous={run === "before"} restarts={c.restarts} />
{:else}
  <p class="ax-note">The log ended with the pod.</p>
{/if}

<h3 class="ax-h">Events</h3>
<Events events={mine} title={c.name} />

<style>
  .ct-h {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .ct-hot {
    color: var(--bad);
  }
  .ct-bar {
    display: block;
    width: 96px;
  }
  .ct-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    margin: var(--s5) 0 8px;
  }
  .ct-head .ax-h {
    margin: 0;
  }
  @container sheet (max-width: 560px) {
    .ct-bar {
      width: 64px;
    }
  }
</style>
