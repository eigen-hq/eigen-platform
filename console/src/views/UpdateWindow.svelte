<script lang="ts">
  // The cell's update window (E-380), in the reader's own time: apps that
  // update by themselves take the catalog's new versions in it.
  import { api, must } from "../lib/api/client";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";

  let { admin }: { admin: boolean } = $props();
  let win = $state<{ start: number; hours: number } | null>(null);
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
  .keep span {
    flex: 1;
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
