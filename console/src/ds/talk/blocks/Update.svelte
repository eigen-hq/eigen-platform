<script lang="ts">
  // An app's update (E-560, the design's Update): the version waiting for
  // it and when it runs (E-562), with Update now, Postpone and Back on plan
  // as on Updates.
  import { byWhom } from "../../../lib/who";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { runsIn } from "../../../lib/updates";
  import AppIcon from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, waits, type Props } from "./read.svelte";

  type Pending = components["schemas"]["PendingUpdate"];
  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const name = b.subject ?? "";
    const [app, updates] = await Promise.all([api.GET("/v0/apps/{name}", { params: { path: { name } } }).then(must), api.GET("/v0/updates").then(must)]);
    return { app, u: updates.find((x) => x.app === name) };
  }, () => onhide());
  const act = new Act(r.run);

  const state = (u: Pending) =>
    u.state === "window"
      ? `comes ${u.runsAt ? runsIn(u.runsAt) : "in the update window"}`
      : u.state === "postponed"
        ? `postponed${u.postponed?.by ? ` by ${byWhom(u.postponed.by)}` : ""}${u.postponed?.reason ? `, ${u.postponed.reason}` : ""}; comes ${u.runsAt ? runsIn(u.runsAt) : "later"}`
        : u.state === "holds"
          ? "held at its version: it waits for you"
          : "it went back from it before: it waits for you";
  const updateNow = (u: Pending) =>
    act.run("update", async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: u.app } }, body: { patch: { version: u.to }, reason: `update to ${u.to} from an agent's answer in the console` } }));
      return waits(c) ? "Asked for. It waits for approval under Changes." : `${u.title} takes ${u.to} now, with a backup first.`;
    });
  const postpone = (u: Pending) =>
    act.run("postpone", async () => {
      const x = must(await api.PUT("/v0/updates/{name}/postponement", { params: { path: { name: u.app } }, body: { windows: 1, reason: "postponed from an agent's answer in the console" } }));
      return `Moved. ${u.title} takes ${x.to} ${x.runsAt ? runsIn(x.runsAt) : "later"}.`;
    });
  const resume = (u: Pending) =>
    act.run("resume", async () => {
      must(await api.DELETE("/v0/updates/{name}/postponement", { params: { path: { name: u.app } } }));
      return `Back on plan. ${u.title} takes ${u.to} in the next window.`;
    });
</script>

<Frame {r} {act} reading="loading the update of {b.subject}" doing="the update of {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {@const a = g.app}
    {@const u = g.u}
    <Row title={a.title || a.name} note={u ? `${u.from} → ${u.to} · ${state(u)}` : `${a.runningVersion || a.version} · up to date`}>
      {#snippet lead()}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} state={u ? "upd" : ""} size={32} />{/snippet}
    </Row>
    {#if admin && u}
      <div class="pline">
        {#if u.state === "window"}
          <button type="button" class="b sm" disabled={!!act.busy} onclick={() => postpone(u)}>Postpone</button>
        {:else if u.state === "postponed"}
          <button type="button" class="b sm" disabled={!!act.busy} onclick={() => resume(u)}>Back on plan</button>
        {/if}
        <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => updateNow(u)}>Update now</button>
      </div>
    {/if}
  {/snippet}
</Frame>

<style>
  .pline {
    justify-content: flex-end;
  }
  .pline .b {
    margin-left: 0;
  }
</style>
