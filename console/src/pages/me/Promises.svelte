<script lang="ts">
  // What the agents promised the person (E-558): a timeline by day, with a
  // way to let an agent off and to take that back.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { Word } from "../../lib/soul";
  import { ago, byDay, clock24, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Section from "../../ds/page/Section.svelte";

  type Pledge = components["schemas"]["Promise"];
  let { promises, lost, admin, wide = false, onchange, onretry }: { wide?: boolean; promises?: Pledge[]; lost: unknown; admin: boolean; onchange: (list: Pledge[]) => void; onretry: () => void } = $props();

  // Promises by the day they are due; the day after today is "Tomorrow".
  const dueDay = (iso: string) => {
    const t = new Date();
    t.setDate(t.getDate() + 1);
    return new Date(iso).toDateString() === t.toDateString() ? "Tomorrow" : day(iso);
  };
  const promised = $derived(byDay([...(promises ?? [])].sort((x, y) => x.due.localeCompare(y.due)), (p) => p.due).map((g) => ({ ...g, day: dueDay(g.items[0]!.due) })));
  const open = $derived((promises ?? []).filter((p) => p.state === "open").length);
  let promiseBusy = $state("");
  let promiseFailed = $state<{ id: string; error: unknown; again: () => void }>();
  async function letOff(p: Pledge, back: boolean) {
    promiseBusy = p.id;
    promiseFailed = undefined;
    try {
      const path = { params: { path: { id: p.id } } };
      const out = must(back ? await api.POST("/v0/me/promises/{id}/restore", path) : await api.POST("/v0/me/promises/{id}/release", path));
      if (promises) onchange(promises.map((x) => (x.id === p.id ? out : x)));
    } catch (e) {
      promiseFailed = { id: p.id, error: e, again: () => letOff(p, back) };
    } finally {
      promiseBusy = "";
    }
  }
  const agentName = (a: string) => a[0]!.toUpperCase() + a.slice(1);
</script>

<Section icon="todo" title="Promised" wide={wide || !admin} statement={!promises ? "I could not read what I promised" : open ? `${Word(open)} ${open === 1 ? "thing is" : "things are"} still to come` : "Nothing open right now"}>
  {#if !promises}
    <Failure error={lost} doing="reading what I promised you" {onretry} />
  {:else if promised.length}
    <div class="rail prm" class:wd={wide || !admin}>
      {#each promised as g (g.key)}
        <div class="lg-d">{g.day}</div>
        {#each g.items as p (p.id)}
          <div class="prow ln two">
            <span class="pr-o" class:done={p.state !== "open"}><i></i></span>
            <span class="nm">{#if admin}<a href="/agents/{encodeURIComponent(p.task)}">{p.what || "Something private"}</a>{:else}{p.what || "Something private"}{/if}<small title="Promised {ago(p.at)}{p.person ? '' : ', to the admins'}"><Mascot mood="neutral" size={16} />{agentName(p.agent)}{#if p.state === "missed"}. Missed: {p.why || "the conversation could not go on"}{/if}</small></span>
            <span class="tr">
              <time>{clock24(p.due)}</time>
              {#if p.state === "open"}<button type="button" class="b sm" disabled={promiseBusy === p.id} onclick={() => letOff(p, false)}>Not needed</button>
              {:else if p.state === "released"}<span class="okm">Not needed</span><button type="button" class="b sm" disabled={promiseBusy === p.id} onclick={() => letOff(p, true)}><Icon name="undo" size={12} />Undo</button>
              {:else if p.state === "kept"}<Ok text="Kept" />{/if}
            </span>
          </div>
          {#if promiseFailed?.id === p.id}<Failure error={promiseFailed.error} doing="changing a promise" onretry={promiseFailed.again} />{/if}
        {/each}
      {/each}
    </div>
  {/if}
</Section>

<style>
  /* Promised: a timeline by day. */
  .pr-o {
    width: 32px;
    height: 20px;
    display: grid;
    place-items: center;
  }
  .pr-o i {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink), 0 0 0 4px var(--surface);
  }
  .pr-o.done i {
    background: var(--ink);
  }
  .rail.prm::before {
    display: none;
  }
  .rail.prm .prow {
    position: relative;
    align-items: start;
    grid-template-columns: 32px minmax(0, 1fr);
  }
  .rail.prm :is(.prow, .lg-d)::after {
    content: "";
    position: absolute;
    left: 15.25px;
    top: 0;
    bottom: 0;
    border-left: 1.5px solid var(--line);
  }
  .rail.prm .lg-d:first-child {
    padding-top: 0;
  }
  .rail.prm .lg-d:first-child::after {
    top: 8px;
  }
  .rail.prm .lg-d::before {
    z-index: 1;
  }
  .rail.prm .prow:last-child::after {
    bottom: auto;
    height: 16px;
  }
  .rail.prm .prow > :first-child {
    position: relative;
    z-index: 1;
  }
  .rail.prm .tr {
    grid-column: 2;
    justify-self: start;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  @container sec (min-width: 620px) {
    .rail.prm.wd .prow {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .rail.prm.wd .tr {
      grid-column: 3;
    }
  }
  .nm a {
    color: inherit;
  }
  .nm a:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .prow .nm small {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    margin-top: 2px;
  }
</style>
