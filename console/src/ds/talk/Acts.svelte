<script lang="ts">
  // What one does with an answer (E-790): say whether it helped (E-771), copy
  // it, hear it. Small and in one line, so the words above stay the answer.
  // "No" counts at once. It asks what was off, and the agent can take that up
  // right there: who says so wants it right, not counted.
  import { api, must } from "../../lib/api/client";
  import { plain } from "../../lib/prose";
  import { reader, type Reading } from "../../lib/readaloud";
  import type { Task } from "../../lib/task";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let {
    text,
    aloud = false,
    task,
    at,
    onagain,
  }: {
    /** The answer's words. */
    text: string;
    /** The person may have it read out (E-210). */
    aloud?: boolean;
    /** The task whose answer it is, where the person may rate it, and where in its transcript the answer stands. */
    task?: Task;
    at?: number;
    /** Hands what was off to the agent. */
    onagain?: (text: string) => Promise<void>;
  } = $props();

  // What the person just pressed goes before what the task says; another answer starts clean.
  let mine = $state<{ at: number; rating: "up" | "down" | "" }>();
  const rated = $derived(mine && mine.at === at ? mine.rating : (task?.ratings?.find((r) => r.at === at)?.rating ?? ""));
  let asks = $state<number>();
  let off = $state("");
  let busy = $state(false);
  let noted = $state<number>();
  let rateFailed = $state<unknown>(null);
  async function rate(rating: "up" | "down" | "", comment = "") {
    if (!task || at === undefined) return false;
    const before = rated;
    const params = { path: { name: task.name, at } };
    mine = { at, rating };
    rateFailed = null;
    try {
      if (rating) must(await api.PUT("/v0/tasks/{name}/ratings/{at}", { params, body: { rating, ...(comment && { comment }) } }));
      else must(await api.DELETE("/v0/tasks/{name}/ratings/{at}", { params }));
      return true;
    } catch (e) {
      mine = { at: params.path.at, rating: before };
      rateFailed = e;
      return false;
    }
  }
  function press(r: "up" | "down") {
    const next = rated === r ? "" : r;
    noted = undefined;
    off = "";
    asks = next === "down" ? at : undefined;
    void rate(next);
  }
  async function tell(again: boolean) {
    const words = off.trim();
    if (!words || busy) return;
    busy = true;
    const here = at;
    if (await rate("down", words)) {
      try {
        if (again) await onagain?.(words);
        else noted = here;
        asks = undefined;
      } catch (e) {
        rateFailed = e;
      }
    }
    busy = false;
  }
  const focus = (el: HTMLElement) => el.focus();

  let copied = $state(false);
  let failed = $state("");
  async function copy() {
    failed = "";
    try {
      await toClipboard(plain(text));
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch {
      failed = "Your browser does not let me copy. Select the text instead.";
    }
  }

  // Read aloud (E-210): the voice in the cell reads the answer.
  let reading = $state<Reading>({ playing: false, fetching: false, held: false, failed: "" });
  const read = reader(
    async (t, signal) => must(await api.POST("/v0/speech", { body: { text: t.slice(0, 5000) }, parseAs: "blob", signal })),
    (r) => (reading = r),
  );
  $effect(() => read.hush);
  const id = $props.id();
  const hear = $derived(reading.fetching ? "Getting the voice" : reading.playing ? "Stop reading" : "Read aloud");
</script>

<span class="acts" role="group" aria-label="This answer">
  {#if task && at !== undefined}
    <button type="button" class:on={rated === "up"} aria-pressed={rated === "up"} aria-label="This helped" title="This helped" onclick={() => press("up")}><Icon name="good" size={15} /></button>
    <button type="button" class:on={rated === "down"} aria-pressed={rated === "down"} aria-label="This did not help" title="This did not help" onclick={() => press("down")}><Icon name="bad" size={15} /></button>
  {/if}
  <button type="button" aria-label={copied ? "Copied" : "Copy"} title={copied ? "Copied" : "Copy"} onclick={copy}><Icon name={copied ? "check" : "copy"} size={15} /></button>
  {#if aloud}<button type="button" class:on={reading.playing} class:wait={reading.fetching} aria-label={hear} title={hear} disabled={reading.fetching} onclick={() => read.toggle(plain(text))}><Icon name={reading.playing ? "x" : "aloud"} size={15} /></button>{/if}
</span>
{#if failed || reading.failed}<div class="why"><Notice kind="note">{failed || reading.failed}</Notice></div>{/if}
{#if rateFailed}<div class="why"><Failure error={rateFailed} doing="keeping what you said about this answer" /></div>{/if}
{#if asks !== undefined && asks === at}
  <form class="off" onsubmit={(e) => (e.preventDefault(), void tell(!!onagain))}>
    <label for="{id}off">What was off?</label>
    <input id="{id}off" bind:value={off} maxlength="1000" autocomplete="off" placeholder="In your own words" use:focus />
    <span class="go">
      {#if onagain}<button type="submit" class="b p" disabled={!off.trim() || busy}>Try again with this</button>{/if}
      <button type={onagain ? "button" : "submit"} class="b" disabled={!off.trim() || busy} onclick={onagain ? () => void tell(false) : undefined}>Only note it</button>
    </span>
  </form>
{:else if noted !== undefined && noted === at}
  <div class="why"><Notice>Thank you. I keep that with this answer.</Notice></div>
{/if}

<style>
  .acts {
    display: inline-flex;
    gap: 2px;
    margin-left: -7px;
  }
  .acts button {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--mute);
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .acts button:hover,
  .acts button.on {
    background: var(--tint2);
    color: var(--ink);
  }
  .acts button.wait {
    animation: tkd 1s ease-in-out infinite;
  }
  .why,
  .off {
    order: 1;
    flex-basis: 100%;
  }
  .off {
    display: grid;
    gap: 8px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    animation: tkin 0.25s var(--ease) both;
  }
  .off label {
    font-weight: 600;
  }
  .off input {
    min-width: 0;
    padding: 8px 12px;
    border: 1px solid var(--edge);
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
