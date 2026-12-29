<script lang="ts">
  // The platform's own updates (E-750): which release runs, when the next one
  // comes by itself, and what an admin may do about it. The words are the
  // API's, so an assistant says the same.
  import { byWhom } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { day } from "../../lib/time";
  import { runsIn } from "../../lib/updates";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Section from "../../ds/page/Section.svelte";
  import UpdateTrack, { type At } from "../../ds/viz/UpdateTrack.svelte";
  import NotNow from "./NotNow.svelte";
  import ReleaseNotes from "./ReleaseNotes.svelte";

  type View = components["schemas"]["PlatformUpdate"];
  let { it, admin, night, onchanged }: { it: View; admin: boolean; night: boolean; onchanged: (v: View) => void } = $props();

  // The platform's own sign (ds/Mark) in the grid of the apps' logos.
  const SIGN = "M.75 7.5h12a.75.75 0 0 1 .75.75v4.5a.75.75 0 0 1-.75.75h-12a.75.75 0 0 1-.75-.75v-4.5a.75.75 0 0 1 .75-.75zM24 23.25a.75.75 0 0 1-.75.75H6.75a.75.75 0 0 1-.75-.75v-4.5a.75.75 0 0 1 .75-.75h10.5a.75.75 0 0 0 .75-.75V6.75a.75.75 0 0 1 .75-.75h4.5a.75.75 0 0 1 .75.75z";
  const plain = (v: string) => v.replace(/^v/, "");
  const next = $derived(it.latest ? plain(it.latest) : "");
  const statement = $derived.by(() => {
    switch (it.state) {
      case "running": return "Updating right now";
      case "stuck": return "The last update got stuck";
      case "wentBack": return `Stayed on ${plain(it.version)}`;
      case "held": return `Holds ${plain(it.version)}`;
      case "window":
      case "postponed": return `${next} comes ${it.runsAt ? runsIn(it.runsAt) : "later"}`;
      case "waits": return `${next} is next`;
      case "byHand": return "Updated by hand";
      default: return `Up to date with ${plain(it.version)}`;
    }
  });
  const caption = $derived.by(() => {
    if (it.state === "postponed") return `${it.by ? `Moved by ${byWhom(it.by)}` : "Moved by an admin"}${it.reason ? `: ${it.reason}` : ""}.`;
    if (it.state === "window") return it.urgent ? `It closes something that should not wait: ${it.urgent}` : "It comes by itself, once it has run well elsewhere. If it does not work here, the version before comes back.";
    if (it.state === "current") return "New versions come by themselves, in your update window.";
    const says = it.says.replace(/\bv(?=\d+\.\d)/g, "");
    return it.state === "held" && it.by ? `${says} Held by ${byWhom(it.by)}${it.reason ? `: ${it.reason}` : ""}.` : says;
  });
  const at = $derived<At>(it.state === "running" ? "update" : it.state === "wentBack" || it.state === "stuck" ? "back" : "before");
  const ENDED = { updated: "came", wentBack: "went back", stuck: "got stuck", notLoaded: "did not load" } as const;

  let busy = $state(false);
  let said = $state("");
  let failed = $state<{ error: unknown; again: () => void }>();
  let moving = $state(false);
  let reading = $state(false);
  async function set(body: components["schemas"]["PlatformUpdateRequest"], words = "") {
    busy = true;
    failed = undefined;
    try {
      // An agent's proposal answers otherwise; a person's own tap never does.
      const v = must(await api.PUT("/v0/platform-update", { body })) as View;
      onchanged(v);
      said = words;
      moving = false;
    } catch (error) {
      failed = { error, again: () => void set(body, words) };
    } finally {
      busy = false;
    }
  }
  const now = () => set({ do: "now" }, "It starts within a few minutes. Your apps keep running, the console may be away for a moment.");
  const hold = () => set({ do: "hold" });
</script>

{#snippet failure()}{#if failed}<div class="tfail"><Failure error={failed.error} onretry={failed.again} /></div>{/if}{/snippet}

<Section icon="cloud" title="The platform itself" {statement} {caption} wide need={it.state === "stuck"}>
  <!-- The way itself only while it is on it: ahead of that it is every update's way, shown above. -->
  {#if it.state === "running" || it.state === "wentBack" || it.state === "stuck"}<UpdateTrack app={{ title: "The platform", mark: { path: SIGN, hex: "1f2126" } }} from={plain(it.version)} to={next || "new"} {at} />{/if}
  {#if said && (it.state === "waits" || it.state === "running")}<Notice kind="wait">{said}</Notice>{/if}
  {#if !moving}{@render failure()}{/if}
  {#if it.error && it.state !== "running"}<Notice kind="note">I could not look for a new version. I try again within the hour.</Notice>{/if}
  <div class="pact">
    {#if admin && it.state !== "running" && it.state !== "byHand"}
      {#if it.state === "window"}
        <button type="button" class="b" disabled={busy} onclick={() => (moving = true)}>Not now</button>
        <button type="button" class="b" disabled={busy} onclick={now}>Update now</button>
        <button type="button" class="b" disabled={busy} onclick={hold}>Hold this version</button>
      {:else if it.state === "postponed" || it.state === "held"}
        <button type="button" class="b p" disabled={busy} onclick={() => set({ do: "auto" })}>{it.state === "held" ? "Let it update by itself" : "Run it in the next window"}</button>
        {#if next}<button type="button" class="b" disabled={busy} onclick={now}>Update now</button>{/if}
      {:else if it.state === "wentBack"}
        <button type="button" class="b" disabled={busy} onclick={now}>Try it again now</button>
      {:else if it.state === "current"}
        <button type="button" class="b" disabled={busy} onclick={hold}>Hold this version</button>
      {/if}
    {/if}
    {#if it.state !== "byHand"}<button type="button" class="b" onclick={() => (reading = true)}>{next ? "What changes?" : "What is new?"}</button>{/if}
  </div>
  {#if it.history.length}
    <ul class="hist">{#each it.history.slice(0, 4) as h}<li class:bad={h.state !== "updated"}><b>{plain(h.version)}</b><span>{ENDED[h.state]} {day(h.at)}</span></li>{/each}</ul>
  {/if}
</Section>

{#if moving}<NotNow title="the platform" {night} {busy} {failure} onmove={(windows, why) => set({ do: "later", windows, reason: why || undefined })} onclose={() => (moving = false)} />{/if}
{#if reading}<ReleaseNotes title="platform" version={it.latest ?? it.version} onclose={() => (reading = false)} />{/if}

<style>
  .pact {
    flex-wrap: wrap;
    margin-top: var(--s3);
  }
  .tfail {
    margin: 8px 0;
  }
  .hist {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 24px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .hist li {
    display: flex;
    gap: 6px;
  }
  .hist b {
    color: var(--t2);
  }
  .hist .bad span {
    color: var(--warn);
  }
</style>
