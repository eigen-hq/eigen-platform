<script lang="ts">
  // The cell's update window (E-380), in the reader's own time: apps that
  // update by themselves take the catalog's new versions in it. Below it,
  // whether a company app's new builds from the repository it follows
  // apply themselves (E-385).
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  let { admin }: { admin: boolean } = $props();
  let win = $state<components["schemas"]["UpdateSettings"] | null>(null);
  let failed = $state("");
  let editing = $state(false);
  let saving = $state(false);
  let start = $state(3);
  let hours = $state(4);

  // The browser's offset from UTC in whole hours.
  // ponytail: whole hours, a half-hour zone (India) sees the window rounded.
  const offset = -Math.round(new Date().getTimezoneOffset() / 60);
  const wrap = (h: number) => ((h % 24) + 24) % 24;
  const clock = (utc: number) => `${String(wrap(utc + offset)).padStart(2, "0")}:00`;

  $effect(() => {
    api.GET("/v0/update-settings").then(
      (r) => (win = must(r)),
      (e) => (failed = e instanceof Error ? e.message : String(e)),
    );
  });

  function edit() {
    if (!win) return;
    start = wrap(win.start + offset);
    hours = win.hours;
    failed = "";
    editing = true;
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (saving) return;
    saving = true;
    failed = "";
    try {
      win = must(await api.PUT("/v0/update-settings", { body: { start: wrap(start - offset), hours } }));
      editing = false;
    } catch (err) {
      failed = err instanceof Error ? err.message : String(err);
    } finally {
      saving = false;
    }
  }
  async function setSource(v: "apply" | "wait") {
    failed = "";
    try {
      win = must(await api.PUT("/v0/update-settings", { body: { sourceUpdates: v } }));
    } catch (err) {
      failed = err instanceof Error ? err.message : String(err);
    }
  }
</script>

{#if win}
  <section class="sec" aria-labelledby="h-updates">
    <div class="sec-head">
      <h2 id="h-updates">Updates</h2>
      <span>One try a night for each app</span>
    </div>
    <div class="keep">
      <Icon name="clock" size={16} />
      <span>
        Apps that update by themselves take the catalog's new versions between <strong>{clock(win.start)} and {clock(win.start + win.hours)}</strong>, your time.
        Each update backs the app up first, does nothing if that fails, and puts the backup back if the app is not healthy after it.
      </span>
      {#if admin}<Button kind="outline" size="sm" onclick={edit}>Change</Button>{/if}
    </div>
    <div class="keep">
      <Icon name="code" size={16} />
      <span>
        {win.sourceUpdates === "apply" ? "A company app's new build from the repository it follows applies by itself, any time of day:" : "A company app's new build from the repository it follows waits for an admin:"}
        a backup first, and the backup back if the app is not healthy. A new app, more access, outbound ports and more storage always wait for an admin. An app's own choice on its page wins.
      </span>
      {#if admin}
        <Segmented
          label="New builds of company apps"
          value={win.sourceUpdates}
          onpick={setSource}
          options={[
            ["wait", "Wait for an admin"],
            ["apply", "Apply by themselves"],
          ]}
        />
      {/if}
    </div>
    {#if failed && !editing}<p class="fail" role="alert">{failed}</p>{/if}
  </section>
{:else if failed && !editing}
  <p class="fail" role="alert">{failed}</p>
{/if}

{#if editing}
  <Drawer title="When apps update" subtitle="Pick hours when nobody needs the apps: each one is away for a minute or two while it updates." onclose={() => (editing = false)}>
    <form onsubmit={save}>
      <label class="field">Starts at, your time
        <select bind:value={start}>
          {#each Array.from({ length: 24 }, (_, h) => h) as h (h)}<option value={h}>{String(h).padStart(2, "0")}:00</option>{/each}
        </select>
      </label>
      <label class="field">For how many hours<input type="number" min="1" max="24" step="1" required bind:value={hours} /><small>1 to 24. Apps keep updating until the window closes.</small></label>
      {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
      <div><Button type="submit" size="lg" disabled={saving}>Save</Button></div>
    </form>
  </Drawer>
{/if}

<style>
  .keep {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 24px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
  }
  .keep + .keep {
    margin-top: 8px;
  }
  .keep span {
    flex: 1;
  }
  @media (max-width: 640px) {
    .keep {
      flex-wrap: wrap;
    }
  }
  .keep strong {
    font-weight: 500;
  }
  form {
    display: grid;
    gap: 16px;
  }
  .field small {
    font-size: 12px;
    color: var(--color-muted);
  }
</style>
