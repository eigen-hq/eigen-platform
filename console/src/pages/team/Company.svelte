<script lang="ts">
  // The company itself (E-544, E-416): the name apps show for it, and the
  // time zone mails and the update window go by. The zone is set where
  // the update window is.
  import { api, must } from "../../lib/api/client";
  import { city, isUTC } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { name, zone, admin, onchanged }: { name?: string; zone?: string; admin: boolean; onchanged: () => Promise<void> } = $props();
  let form = $state<string | null>(null);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let said = $state("");

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (form === null || busy) return;
    busy = true;
    failed = null;
    try {
      const n = must(await api.PUT("/v0/company", { body: { name: form.trim() } })).name;
      form = null;
      said = n ? `Apps that show the company's name show ${n} within a minute.` : "The name is cleared. Apps fall back to their own.";
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
</script>

{#if name !== undefined || zone !== undefined}
  <Section icon="home" title="Your company" statement={name || "No name yet"} caption={name ? "Apps that show a company's name show this one." : "Apps guess one, often from an address. Give them the real one."}>
    {#if name !== undefined}
      <Row icon="team" title="Name" note={said || (name ? "as people know it" : "not set")}>
        {#snippet trail()}{#if admin && form === null}<button class="b sm" onclick={() => ((form = name ?? ""), (said = ""))}>{name ? "Change" : "Set it"}</button>{/if}{/snippet}
      </Row>
      {#if form !== null}
        <form class="pline" onsubmit={save}>
          <input bind:value={form} maxlength="100" autocomplete="organization" placeholder="Mueller Bau GmbH" aria-label="The company's name" />
          <button class="b p sm" disabled={busy}>{busy ? "Saving …" : "Save"}</button>
          <button type="button" class="b sm" onclick={() => (form = null)}>Cancel</button>
        </form>
      {/if}
      {#if failed}<Failure error={failed} />{/if}
    {/if}
    {#if zone !== undefined}
      <Row icon="globe" title="Time zone" note={zone && !isUTC(zone) ? `${city(zone)} (${zone}): mails and the update window go by it` : "none set, so the cell goes by UTC"}>
        {#snippet trail()}{#if admin}<a class="lk" href="/updates">Change ›</a>{/if}{/snippet}
      </Row>
    {/if}
  </Section>
{/if}

<style>
  input {
    flex: 1;
    min-width: 0;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
</style>
