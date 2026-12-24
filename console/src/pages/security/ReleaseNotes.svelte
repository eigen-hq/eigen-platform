<script lang="ts">
  // What a version brings, as the project wrote it (E-416): read only when
  // somebody asks, never made up.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";

  let { app, title, version, onclose }: { /** Without one: the platform itself. */ app?: string; title: string; version: string; onclose: () => void } = $props();
  let notes = $state<components["schemas"]["UpdateNotes"]>();
  let failed = $state<unknown>();
  async function read() {
    failed = undefined;
    try {
      notes = must(await (app ? api.GET("/v0/updates/{name}/notes", { params: { path: { name: app }, query: { version } } }) : api.GET("/v0/platform-update/notes", { params: { query: { version } } })));
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void read());
</script>

<Sheet title="What the new {title} brings" icon="log" {onclose}>
  {#if failed}<Failure error={failed} doing="reading the release notes" onretry={read} />
  {:else if !notes}<p class="says">Reading …</p>
  {:else if !notes.available}<p class="says">{notes.why || "The project has no release notes I can read."}</p>
  {:else}
    <p class="says"><b>{version}</b>, in the project's own words</p>
    <ul class="rn">{#each notes.lines as l, n (n)}<li class:li={l.startsWith("- ")}>{l.replace(/^- /, "")}</li>{/each}</ul>
    <div class="pact">
      {#if ask.can}<button type="button" class="b" onclick={() => ask.after(onclose, `What does the newer version of ${app ? title : "the platform"} change for us, in plain words?`, "Updates", true)}><Icon name="chat" size={14} />Say it in plain words</button>{/if}
      {#if notes.url}<a class="b q" href={notes.url} target="_blank" rel="noreferrer">All of it at the project ›</a>{/if}
    </div>
  {/if}
</Sheet>

<style>
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .rn {
    margin: 0 0 var(--s3);
    padding: 0;
    list-style: none;
    display: grid;
    gap: 6px;
    color: var(--t2);
  }
  .rn li.li {
    padding-left: 16px;
    position: relative;
  }
  .rn li.li::before {
    content: "";
    position: absolute;
    left: 4px;
    top: 0.6em;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--mute);
  }
  .b.q {
    background: transparent;
    color: var(--link);
  }
</style>
