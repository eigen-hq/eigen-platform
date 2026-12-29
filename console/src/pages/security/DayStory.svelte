<script lang="ts">
  // The audit log day by day, told as one would tell it: who, and in one
  // sentence what they did. Each part of it opens its record.
  import type { Snippet } from "svelte";
  import type { components } from "../../lib/api/schema";
  import { failed as notDone, incident } from "../../lib/audit";
  import { grouped } from "../../lib/auditview";
  import { breath, byParts, deed, deedLine } from "../../lib/deed";
  import { logoKeys, mark } from "../../lib/logos";
  import { byDay, clock24 } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";

  type Action = components["schemas"]["Action"];
  type App = components["schemas"]["App"];
  let {
    actions,
    row,
    nameOf,
    word,
    appOf,
    titles,
    onopen,
    full = false,
    older,
  }: {
    actions: Action[];
    /** Whose row an action is in. */ row: (a: Action) => string;
    nameOf: (key: string) => string;
    /** A target by its name. */ word: (target: string) => string;
    appOf: (a: Action) => App | undefined;
    titles: Record<string, string>;
    onopen: (a: Action) => void;
    /** What somebody searched for: every day of it at once. */ full?: boolean;
    /** The way to what is older, under the last day. */ older?: Snippet;
  } = $props();

  // What each one did on a day: the same thing on several counts as one, and so does all an agent did in one go, the first first.
  const story = $derived(
    byDay(actions, (a) => a.startedAt).map((d) => ({
      ...d,
      by: grouped(d.items, (a) => (a.actorKind === "machine" ? `node/${a.actor}` : row(a))).map(([key, list]) => ({
        key,
        list,
        when: [...new Set([clock24(list.at(-1)!.startedAt), clock24(list[0]!.startedAt)])].join(" to "),
        deeds: grouped(list, breath).map(([key, l]) => ({ key, go: byParts(l[0]!), list: byParts(l[0]!) ? l.toReversed() : l })),
      })),
    })),
  );
  // The parts of a sentence are links, not buttons: a button never breaks across lines like the words around it.
  // Something done several times opens its single actions in place.
  let spread = $state("");

  // On a phone the latest day, and of a long sentence its beginning (E-1613): a press tells the rest.
  const FEW = 3;
  let every = $state(false);
  let whole = $state<string[]>([]);
  const days = $derived(phone.current && !every && !full ? story.slice(0, 1) : story);
  const upTo = (id: string, n: number) => (phone.current && n > FEW + 1 && !whole.includes(id) ? FEW : n);
</script>

{#snippet face(key: string, a: Action, size = 36)}
  {#if a.actorKind === "person"}<span class="fa" style:--z="{size}px" aria-hidden="true">{nameOf(key).split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2)}</span>
  {:else if a.actorKind === "agent"}<Mascot mood="neutral" {size} />
  {:else}<span class="fa" style:--z="{size}px"><Icon name={a.actorKind === "machine" ? "server" : "set"} size={16} /></span>{/if}
{/snippet}

<!-- The app's logo stands before its name, wherever the sentence has it. -->
{#snippet told(text: string, l: Action[])}
  {@const app = appOf(l[0]!)}
  {@const name = app ? (titles[app.name] ?? app.name) : ""}
  {@const at = app ? text.indexOf(name) : -1}
  {#if app && at >= 0}{text.slice(0, at)}<span class:nb={name.length < 24}><span class="lg"><AppIcon title={name} mark={mark(logoKeys(app))} size={20} /></span>{name}</span>{text.slice(at + name.length)}{:else}{text}{/if}
{/snippet}

{#each days as d (d.key)}
  <section class="dsec day"><Fence>
    <h2>{d.day}</h2>
    <div class="by">
      {#each d.by as p (p.key)}
        {@const n = upTo(`${d.key}/${p.key}`, p.deeds.length)}
        {@const wide = p.deeds.find((x) => spread === `${d.key}/${p.key}/${x.key}`)}
        <div class="p">
          {@render face(p.key, p.list[0]!)}
          <div class="t">
            <p>
              <b>{p.key.startsWith("node/") ? word(p.key).replace(/^m/, "M") : nameOf(p.key)}</b>{" "}{#each p.deeds.slice(0, n) as x, i (x.key)}
                {@const id = `${d.key}/${p.key}/${x.key}`}
                {@const many = x.list.length > 1 && !x.go}
                {i ? (i === n - 1 && n === p.deeds.length ? " and " : ", ") : ""}<a href="#{x.list[0]!.id}" class:bad={notDone(x.list[0]!)} class:on={many && spread === id} aria-expanded={many ? spread === id : undefined} onclick={(e) => (e.preventDefault(), many ? (spread = spread === id ? "" : id) : onopen(x.list[0]!))}>{@render told(deed(x.list, word, i > 0 && !notDone(p.deeds[i - 1]!.list[0]!)), x.list)}</a>{#if x.list.some((a) => a.security)}{" "}<em>security</em>{:else if x.list[0]!.outcome === "accepted"}{" "}<em class="q">waits for approval</em>{:else if incident(x.list[0]!) && !x.list[0]!.endedAt}{" "}<em class="q">not over yet</em>{:else if !x.list[0]!.outcome && !x.list[0]!.endedAt}{" "}<em class="q">under way</em>{/if}{/each}{#if n < p.deeds.length}{" "}<button type="button" class="lk" onclick={() => (whole = [...whole, `${d.key}/${p.key}`])}>and {p.deeds.length - n} more</button>{:else}.{/if}
            </p>
            {#if wide}
              <div class="more">{#each wide.list as a (a.id)}<button type="button" onclick={() => onopen(a)}><span>{@render told(deedLine(a, word), [a])}</span><time>{clock24(a.startedAt)}</time></button>{/each}</div>
            {/if}
          </div>
          <time>{p.when}</time>
        </div>
      {/each}
    </div>
  </Fence></section>
{/each}
{#if days.length < story.length}<button type="button" class="b rest" onclick={() => (every = true)}>{story.length === 2 ? "One more day" : `${story.length - 1} more days`}</button>{:else}{@render older?.()}{/if}

<style>
  .day {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: var(--s4);
  }
  h2 {
    margin: 7px 0 0;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .by {
    display: grid;
    gap: var(--s4);
  }
  .p {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr) auto;
    gap: 14px;
  }
  .fa {
    width: var(--z);
    height: var(--z);
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .t {
    min-width: 0;
    max-width: 74ch;
  }
  .rest {
    justify-self: stretch;
    height: 44px;
    justify-content: center;
  }
  p .lk {
    font-size: inherit;
  }
  p {
    margin: 4px 0 0;
    font-size: var(--t-lead);
    line-height: 28px;
    color: var(--mute);
    text-wrap: pretty;
  }
  p b {
    font-weight: 600;
    color: var(--ink);
  }
  p a {
    color: var(--ink);
    font-weight: 500;
    text-decoration: underline;
    text-decoration-color: transparent;
    text-decoration-thickness: 1px;
    text-underline-offset: 5px;
    transition: text-decoration-color var(--d1) var(--ease);
  }
  p a:is(:hover, :focus-visible, .on) {
    text-decoration-color: currentcolor;
  }
  p .bad {
    color: var(--warn-ink);
  }
  .nb {
    white-space: nowrap;
  }
  .lg {
    display: inline-flex;
    margin-right: 6px;
    vertical-align: middle;
    translate: 0 -1px;
  }
  em {
    padding: 2px 8px;
    border-radius: var(--r-pill);
    background: color-mix(in oklab, var(--warn) 16%, transparent);
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 600;
    color: var(--warn-ink);
    white-space: nowrap;
  }
  em.q {
    background: var(--tint2);
    color: var(--t2);
  }
  time {
    font-size: var(--t-cap);
    line-height: 36px;
    color: var(--mute);
    white-space: nowrap;
  }
  .more {
    display: grid;
    margin-top: 10px;
    padding: 4px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .more button {
    display: flex;
    align-items: center;
    min-height: 36px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
  }
  .more button:hover {
    background: var(--tint-ink);
  }
  .more button > span {
    flex: 1;
    min-width: 0;
  }
  @media (max-width: 720px) {
    .day {
      grid-template-columns: minmax(0, 1fr);
    }
    .p {
      grid-template-columns: 36px minmax(0, 1fr);
    }
    .p > time {
      grid-column: 2;
      margin-top: -10px;
      line-height: 20px;
    }
  }
  @media (max-width: 720px) {
    p {
      font-size: var(--t-body);
      line-height: 25px;
    }
  }
</style>
