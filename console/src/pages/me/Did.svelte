<script lang="ts">
  // What the person's assistants did in their name in the last 30 days: the
  // audit log marks such a call "via assistant" (E-141). For those who may
  // read the log, admins and auditors; the page shows it to nobody else.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { failed } from "../../lib/audit";
  import { targetHref, targetWord } from "../../lib/auditview";
  import { deedLine } from "../../lib/deed";
  import { Word, word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { gives, roomOf } from "@cell/ui/holds";
  import Section from "../../ds/page/Section.svelte";
  import type { Reach } from "./Bridge.svelte";
  import { SPOKEN } from "../../lib/spoken";

  let { username, apps }: { username: string; apps: Reach[] | null } = $props();
  type Action = components["schemas"]["Action"];
  let list = $state<Action[] | null>(null);
  let lost = $state<unknown>(null);
  /** There was something last time: its place is kept while it is read. */
  const before = roomOf("assistant/did", 0) > 0;
  $effect(() => {
    if (list && !list.length) gives("assistant/did");
  });
  let all = $state(false);
  // A busy cell's month is more than one page; past PAGES of them the count is a floor.
  const PAGES = 5;
  let more = $state(false);
  async function load() {
    try {
      const since = new Date(Date.now() - 30 * 864e5).toISOString();
      const mine: Action[] = [];
      let before: string | undefined;
      let n = 0;
      do {
        const p = must(await api.GET("/v0/actions", { params: { query: { since, limit: 1000, before } } }));
        mine.push(...p.actions.filter((a) => a.actorKind === "person" && a.actor === username && SPOKEN.viaAssistant.test(a.detail ?? "")));
        before = p.next;
      } while (before && ++n < PAGES);
      more = !!before;
      list = mine;
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    load();
  });
  const app = (a: Action) => apps?.find((x) => a.targets.includes(`app/${x.name}`));
  const named = (t: string) => targetWord(t, (kind, name) => (kind === "app" ? apps?.find((x) => x.name === name)?.title : undefined));
</script>

<!-- Before it did anything there is nothing to show, and the card beside it says what it may do. -->
{#if lost || list?.length || (!list && before)}
<Section icon="log" title="What it did for you" hold="assistant/did" ready={!!list || !!lost} statement={!list ? (lost ? "The record did not load" : "Reading …") : list.length ? `${more ? `At least ${word(list.length)}` : Word(list.length)} ${list.length === 1 ? "thing" : "things"} in 30 days` : "Nothing changed through it yet"}>
  {#snippet link()}{#if list?.length}<a class="lk" href="/audit">Audit log ›</a>{/if}{/snippet}
  {#if lost && !list}<Failure error={lost} doing="reading what it did" onretry={load} />{/if}
  {#if list?.length}
    <ol>
      {#each all ? list : list.slice(0, 4) as a (a.id)}
        {@const x = app(a)}
        {@const to = a.targets.map(targetHref).find(Boolean)}
        <li class:bad={failed(a)}>
          {#if x}<AppIcon title={x.title} mark={x.mark} size={28} />{:else}<span class="i"><Icon name={failed(a) ? "warn" : "check"} size={14} /></span>{/if}
          <span><b>{#if to}<a href={to}>{deedLine(a, named)}</a>{:else}{deedLine(a, named)}{/if}</b><small>{ago(a.startedAt)}{failed(a) ? ", did not go through" : ""}</small></span>
        </li>
      {/each}
    </ol>
    {#if list.length > 4}<button type="button" class="lk" onclick={() => (all = !all)}>{all ? "Fewer" : `${list.length - 4} more ›`}</button>{/if}
  {/if}
</Section>
{/if}

<style>
  b a {
    color: inherit;
    text-decoration: none;
  }
  b a:hover {
    text-decoration: underline;
  }
  ol {
    margin: 0 0 4px;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 14px;
    align-items: center;
    padding: 7px 0;
  }
  li:not(:last-child)::after {
    content: "";
    position: absolute;
    left: 13.25px;
    top: calc(50% + 18px);
    height: calc(100% - 36px);
    border-left: 1.5px solid var(--line);
  }
  .i {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .bad .i {
    background: var(--bg-page);
    color: var(--ink);
  }
  b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  button.lk {
    padding: 0;
    font-size: var(--t-sm);
  }
</style>
