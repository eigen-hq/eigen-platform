<script lang="ts" module>
  // What the cluster's reasons mean, in the words of the person reading
  // them; a reason not listed reads as its own words (BackOff: "Back off").
  const WORDS: Record<string, string> = {
    BackOff: "Kept failing, waits before it starts again",
    CrashLoopBackOff: "Keeps crashing",
    Unhealthy: "Did not answer its health check",
    ProbeWarning: "Its health check warned",
    Killing: "Was stopped",
    Pulling: "Fetching its image",
    Pulled: "Its image is here",
    Created: "Its container was made",
    Started: "Started",
    Scheduled: "Got a machine to run on",
    FailedScheduling: "Found no machine with room",
    FailedMount: "Could not attach its storage",
    FailedAttachVolume: "Could not attach its storage",
    FailedCreatePodSandBox: "Could not set up its container",
    Failed: "Failed",
    ErrImagePull: "Could not fetch its image",
    ImagePullBackOff: "Could not fetch its image",
    OOMKilled: "Ran out of memory",
    OOMKilling: "Ran out of memory",
    Evicted: "Was moved off its machine",
    NodeNotReady: "Its machine stopped answering",
    SuccessfulCreate: "Started a new copy",
    SuccessfulDelete: "Removed a copy",
    ScalingReplicaSet: "Changed how many copies run",
    ContainerCreating: "Starting",
    PodInitializing: "Starting",
    CreateContainerConfigError: "Its settings do not fit",
    Error: "Stopped with an error",
    Completed: "Finished its work",
  };
  export const plain = (reason: string) =>
    WORDS[reason] ?? (reason.replace(/([a-z])([A-Z])/g, "$1 $2").toLowerCase().replace(/^./, (x) => x.toUpperCase()) || "Something happened");
</script>

<script lang="ts">
  // What the cluster said about an app or a pod, newest first, in plain
  // words: a warning stands out, a repeated one says how often it came, and
  // the cluster's own text opens one click deeper.
  import type { components } from "../../../lib/api/schema";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";

  type AppEvent = components["schemas"]["AppEvent"];
  let { events, title }: { events: AppEvent[]; title: string } = $props();

  let open = $state(-1);
  const warnings = $derived(events.filter((e) => e.type === "Warning").length);
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">What the cluster said about {title}, the newest first.</span>
    <span class="ap-z"><span class="zs {warnings ? 'warn' : 'ok'}"><i></i>{warnings ? plural(warnings, "warning") : "No warnings"}</span>{#if events.length}<span>{plural(events.length, "event")}</span>{/if}</span>
  </div>
</div>
{#if events.length}
  <div class="ax-card">
    {#each events as e, i (i)}
      {@const warn = e.type === "Warning"}
      <Row title={plain(e.reason)} note="{ago(e.last)}{e.count > 1 ? `, ${e.count} times` : ''}">
        {#snippet lead()}<span class="mt neu" class:ev-warn={warn}><Icon name={warn ? "warn" : "info"} /></span>{/snippet}
        {#snippet trail()}<button class="lk" aria-expanded={open === i} onclick={() => (open = open === i ? -1 : i)}>{open === i ? "Less" : "More"}</button>{/snippet}
      </Row>
      {#if open === i}
        <div class="ax-open">
          <div class="ap-t">
            <div><span>The cluster says</span><b>{e.message || "Nothing more"}</b></div>
            <div><span>Reason</span><b>{e.reason}</b></div>
            <div><span>About</span><b>{e.object}</b></div>
            <div><span>Last</span><b>{new Date(e.last).toLocaleString()}{e.count > 1 ? `, ${e.count} times` : ""}</b></div>
          </div>
        </div>
      {/if}
    {/each}
  </div>
{:else}
  <p class="ax-note">Nothing happened to it lately.</p>
{/if}

<style>
  .mt.ev-warn {
    color: var(--warn-ink);
  }
  /* The cluster's own text, on the card's tone; its sentence over the whole width. */
  .ax-open .ap-t {
    margin-top: 0;
  }
  .ax-open .ap-t div {
    background: var(--surface);
    min-width: 0;
  }
  .ax-open .ap-t div:first-child {
    grid-column: 1 / -1;
  }
  .ax-open .ap-t b {
    overflow-wrap: anywhere;
  }
  .ax-open .ap-t div:first-child b {
    font-weight: 400;
  }
</style>
