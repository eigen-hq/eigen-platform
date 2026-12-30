<script lang="ts">
  // What waits for this person on Changes (E-577): yes, no or later right
  // here, the first few open and the rest behind a line. "Later" holds on
  // every device until tomorrow at eight (E-532) and can be taken back.
  import { Whom, personName } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { goes, named, safety, type Change } from "../../lib/change";
  import { names } from "../../lib/request";
  import { word } from "../../lib/soul";
  import { initials } from "../../lib/team";
  import { ago } from "../../lib/time";
  import { byAgent, sentence, stop } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import { inbox, tomorrow } from "../../shell/inbox.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { say } from "@cell/ui/keyboard";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Need from "../../ds/page/Need.svelte";

  let { changes, requests, title, onload }: { /** The changes this person decides. */ changes: Change[]; requests: components["schemas"]["Request"][]; title: (app: string) => string; onload: () => Promise<void> } = $props();

  type Said = { text: string; mood: "happy" | "neutral"; later?: boolean };
  let said = $state<Record<string, Said>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let busy = $state("");
  // What was just answered stays in its place with the answer, until the page is left.
  let kept = $state<Record<string, Change>>({});
  let all = $state(false);
  const FEW = 3;
  const off = $derived(new Set(inbox.later.map((i) => i.id)));
  const id = (c: Change) => `change:${c.name}`;
  const mine = $derived([...changes.filter((c) => !(c.name in kept) && !off.has(id(c))), ...Object.values(kept)].sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
  const wanted = $derived(requests.filter((r) => !off.has(`request:${r.id}`)));
  const shown = $derived(all || mine.length <= FEW + 1 ? mine : mine.filter((c, i) => i < FEW || c.name in said));
  const askers = $derived(all || wanted.length + mine.length <= FEW + 1 ? wanted : wanted.slice(0, 1));
  const more = $derived(mine.length - shown.length + wanted.length - askers.length);

  async function act(key: string, run: () => Promise<Said | null>) {
    busy = key;
    delete tried[key];
    try {
      const s = await run();
      if (s) (said[key] = s), say(s.text);
      else delete said[key];
      if (s?.mood === "happy") moment.show("happy");
      await onload();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  // An approval names the app as the decider saw it (E-247).
  const decide = (c: Change, yes: boolean) =>
    act(c.name, async () => {
      const path = { params: { path: { name: c.name } } };
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { ...path, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", path));
      kept[c.name] = c;
      return yes ? { text: "Good. I am on it.", mood: "happy" } : { text: "All right, nothing changes.", mood: "neutral" };
    });
  const later = (c: Change) =>
    act(c.name, async () => {
      await inbox.putOff(id(c), tomorrow());
      kept[c.name] = c;
      return { text: "All right, it waits. I bring it up again tomorrow at eight.", mood: "neutral", later: true };
    });
  const back = (c: Change) =>
    act(c.name, async () => {
      await inbox.putOff(id(c));
      delete kept[c.name];
      return null;
    });
  const who = (c: Change) => Whom(c.requester.name, c.requester.kind);
</script>

{#if mine.length || wanted.length}
  <Need {more} onall={() => (all = true)}>
    {#each shown as c (c.name)}
      {@const s = said[c.name]}
      <div class="prow" role="group" aria-label={named(c, title(c.app))}>
        <span class="ld">{#if s}<Mascot mood={s.mood} size={28} />{:else if byAgent(c)}<Mascot mood="ask" size={28} />{:else}<span class="fa" data-i={initials(personName(c.requester.name))}></span>{/if}</span>
        <a class="nm" href="/changes/{encodeURIComponent(c.name)}">{named(c, title(c.app))}<small class:one={!s && !c.removal}>{#if s}{s.text}{:else}{#if c.removal}{goes(c)}{" "}{/if}{(sentence(c.reason) || safety(c)).replace(/[.?!]$/, "").replace(/^./, (x) => x.toUpperCase())}. {who(c)}, {stop(ago(c.createdAt))}{/if}</small></a>
        <span class="tr">
          {#if s?.later}<button class="b" disabled={busy === c.name} onclick={() => back(c)}>Undo</button>
          {:else if !s}
            <button class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Approve</button>
            <button class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>Decline</button>
            <button class="b q" disabled={busy === c.name} onclick={() => later(c)}>Later</button>
          {/if}
        </span>
      </div>
      {#if tried[c.name]}<div class="tfail"><Failure error={tried[c.name]!.error} onretry={tried[c.name]!.again} /></div>{/if}
    {/each}
    {#each askers as r (r.id)}
      <div class="prow" role="group" aria-label={r.title}>
        <span class="ld"><span class="fa" data-i={initials(personName(r.people[0]?.username ?? "?"))}></span></span>
        <a class="nm" href="/changes/requests/{encodeURIComponent(r.id)}">{r.title}<small>Asked by {names(r)}</small></a>
        <span class="tr"><a class="b" href="/changes/requests/{encodeURIComponent(r.id)}">Look</a></span>
      </div>
    {/each}
    {#if more > 0}<p class="small hint"><button class="lk" onclick={() => (all = true)}>Show the {word(more)} other{more === 1 ? "" : "s"} ›</button></p>{/if}
  </Need>
{/if}

<style>
  .ld,
  .fa {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 50%;
  }
  .fa {
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  /* One line why: the whole reason is where it opens. */
  .prow .nm .one {
    overflow: hidden;
    text-overflow: ellipsis;
    text-wrap: nowrap;
  }
  .prow a.nm {
    color: inherit;
    text-decoration: none;
  }
  .prow a.nm:hover {
    color: var(--link);
  }
  a.b {
    text-decoration: none;
    color: inherit;
    background: var(--bg-page);
  }
  .tfail {
    padding: 0 0 8px 44px;
  }
  .hint {
    margin-top: var(--s3);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
