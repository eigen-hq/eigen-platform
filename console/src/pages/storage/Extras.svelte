<script lang="ts">
  // What runs only where memory is left for it (E-700): each extra with how
  // it is and the one thing to do about it. Waiting ones start by
  // themselves; what a person set stays.
  import { api, must } from "../../lib/api/client";
  import { Doing } from "../../lib/doing.svelte";
  import { andList } from "../../lib/deploy";
  import { gib } from "../../lib/malware";
  import { EXTRAS, extraPath, extraSaid, extrasHead, squeezes, turning, waits, type Extra } from "../../lib/extras";
  import Failure from "../../lib/ui/Failure.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { all, admin, more, onload }: { all: Extra[]; admin: boolean; /** Adding a machine, as the page does it. */ more: { open?: () => void; href?: string }; onload: () => unknown } = $props();

  const d = new Doing(() => onload());
  // One question at a time: what "anyway" or "off" means for the others.
  let sure = $state("");
  const set = async (x: Extra, mode: Extra["mode"]) => {
    const done = await d.act(x.name, async () => {
      if (x.name === "malware-scan") must(await api.PUT("/v0/malware/scanner", { body: { mode } }));
      else must(await api.PUT("/v0/extras/{name}", { params: { path: { name: x.name } }, body: { mode } }));
      sure = "";
      return "";
    });
    const is = all.find((e) => e.name === x.name);
    if (done && is) say(`${EXTRAS[is.name].title}: ${extraSaid(is)}`);
  };
  const short = $derived(all.some(waits));
</script>

<Section wide icon="sliders" title="Runs while there is room" statement={extrasHead(all)} caption={short ? "Your apps get the memory first. What waits starts by itself once there is room." : ""}>
  {#each all as x (x.name)}
    <Row title={EXTRAS[x.name].title} note={extraSaid(x)} off={x.phase === "off" || x.phase === "idle"}>
      {#snippet lead()}{@const open = x.name === "malware-scan" && (waits(x) || x.phase === "off" || x.phase === "down")}<span class="mt" class:neu={!open} style:--c={open ? "var(--warn)" : undefined}><Icon name={EXTRAS[x.name].icon} /></span>{/snippet}
      {#snippet trail()}
        {#if admin && !turning(x) && sure !== x.name}
          {#if x.name === "malware-scan" && !waits(x)}<a class="lk" href={extraPath(x)}>Open ›</a>
          {:else if x.phase === "off"}<button type="button" class="b" disabled={d.busy === x.name} onclick={() => set(x, "auto")}>Switch on</button>
          {:else if squeezes(x)}<button type="button" class="b" onclick={() => (sure = x.name)}>Turn on anyway</button>
          {:else}<button type="button" class="b" onclick={() => (sure = x.name)}>{waits(x) ? "Go without it" : "Switch off"}</button>{/if}
        {/if}
      {/snippet}
    </Row>
    {#if sure === x.name}
      <div class="in" role="group" aria-label={EXTRAS[x.name].title}>
        {#if squeezes(x)}
          <p>It takes {gib(x.need)} your apps could need. When they get busy, everything may get slow, and an app may stop and start again.</p>
          <div class="pact"><button type="button" class="b p" disabled={d.busy === x.name} onclick={() => set(x, "on")}>Turn it on anyway</button><button type="button" class="b" onclick={() => (sure = "")}>Keep waiting</button><button type="button" class="b" disabled={d.busy === x.name} onclick={() => set(x, "off")}>Go without it</button></div>
        {:else}
          <p>{EXTRAS[x.name].without}{x.apps.length ? ` ${andList(x.apps.map((a) => a.title))} ${x.apps.length === 1 ? "uses" : "use"} it too and ${x.apps.length === 1 ? "goes" : "go"} without.` : ""} It stays off until you switch it on again.</p>
          <div class="pact"><button type="button" class="b p" disabled={d.busy === x.name} onclick={() => set(x, "off")}>Switch it off</button>{#if x.mode === "on"}<button type="button" class="b" disabled={d.busy === x.name} onclick={() => set(x, "auto")}>Only while there is room</button>{/if}<button type="button" class="b" onclick={() => (sure = "")}>Cancel</button></div>
        {/if}
      </div>
    {/if}
    {#if d.tried[x.name]}<Failure error={d.tried[x.name]!.error} doing="changing {EXTRAS[x.name].title.toLowerCase()}" onretry={d.tried[x.name]!.again} />{/if}
  {/each}
  {#if short && admin}
    {#if more.href}<a class="lk sm" href={more.href}>Add a machine ›</a>{:else}<button type="button" class="lk sm" onclick={more.open}>Add a machine ›</button>{/if}
  {/if}
</Section>

<style>
  p {
    margin: 0;
    max-width: 56ch;
    font-size: var(--t-sm);
    line-height: var(--lh);
    color: var(--t2);
  }
  .in {
    margin: 0 0 var(--s3);
    padding-left: 44px;
  }
  .pact {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 8px 0;
  }
  .lk.sm {
    display: inline-block;
    margin-top: var(--s4);
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--link);
    text-decoration: none;
    cursor: pointer;
  }
</style>
