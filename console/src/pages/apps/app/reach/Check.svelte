<script lang="ts">
  // "Would Lea get in from France?" (E-547): one sentence a person fills in,
  // and the platform's answer played out at the door, with its reason.
  import { api, must } from "../../../../lib/api/client";
  import Failure from "../../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { passes } from "./Door.svelte";
  import { countries, countryFrom, reason, targetBody, type Answer, type From, type Origin, type Rule } from "./rules";
  import { SPOKEN } from "../../../../lib/spoken";

  let { app, title, names, spots, parts, web, rules, part, onpart, from = $bindable() }: { app: string; title: string; names: Record<string, string>; spots: Origin[]; parts: [string, string][]; web: boolean; /** Rules to try instead of the app's. */ rules?: Rule[]; /** The part of the app, as the picture shows it. */ part: string; onpart: (p: string) => void; from: string } = $props();

  let person = $state("");
  let answer = $state<(Answer & { n: number }) | null>(null);
  let failed = $state<unknown>(null);
  let n = 0;

  const people = $derived(Object.entries(names).sort(([, x], [, y]) => x.localeCompare(y)));
  // A place, the cell's network or everywhere else by its key; any other country by its code.
  const source = $derived<From>(spots.find((o) => o.key === from)?.from ?? countryFrom(from));
  const who = $derived(person ? (names[person] ?? person) : "");
  const given = $derived(part.startsWith("port:") ? "" : person);

  async function run() {
    const at = ++n;
    failed = null;
    try {
      const got = must(await api.POST("/v0/apps/{name}/rules/check", { params: { path: { name: app } }, body: { from: { ...source, ...(given && { person: given }) }, ...targetBody(part), ...(rules && { rules }) } }));
      if (at === n) answer = { ...got, n: at };
    } catch (e) {
      if (at === n) (failed = e), (answer = null);
    }
  }
  $effect(() => {
    void [source, given, part, rules];
    const t = setTimeout(run, 150);
    return () => clearTimeout(t);
  });

  const p = $derived(answer ? passes(answer) : "");
  const says = $derived(!answer ? "" : p === "out" ? (who ? `No, ${who} stays out.` : "No, not from there.") : p === "in" ? (who ? `Yes, ${who} gets in.` : "Yes, anyone does.") : given ? `Yes, ${who} gets in after signing in.` : "Only after signing in.");
  // Which rule decided, in plain words; the platform's own reason where none did.
  const because = $derived.by(() => {
    const why = answer?.why ?? "";
    if (answer?.rule && !SPOKEN.notInGroups.test(why)) return `Your rule "${answer.rule}" ${answer.allow ? "lets them in" : "keeps them out"}.`;
    if (!answer?.allow && SPOKEN.noRuleFits.test(why)) return "None of the rules that give people access fits.";
    return reason(why.replace(/^its reach: /, "no rule of its own decides; it opens for "));
  });
  // What stands in front of every rule holds for everyone, so it is one step deeper.
  const ahead = $derived((answer?.ahead ?? []).map(reason));
</script>

<div class="ck">
  <p class="q">
    Would
    <select bind:value={person} aria-label="Who"><option value="">someone without an account</option>{#each people as [u, name] (u)}<option value={u}>{name}</option>{/each}</select>
    get in from
    <select bind:value={from} aria-label="From where">
      <optgroup label="Known to the cell">{#each spots.filter((o) => o.kind !== "country") as o (o.key)}<option value={o.key}>{o.kind === "world" ? "somewhere no rule names" : o.kind === "mesh" ? "a device in the cell's network" : o.title}</option>{/each}</optgroup>
      {#if web}<optgroup label="Countries">{#each countries as c (c.code)}<option value={c.code}>{c.name}</option>{/each}</optgroup>{/if}
    </select>{#if parts.length > 1}{" "}to
    <select value={part} onchange={(e) => onpart(e.currentTarget.value)} aria-label="To what">{#each parts as [k, l] (k)}<option value={k}>{k ? l : title}</option>{/each}</select>{/if}?
  </p>
  {#if failed}<Failure error={failed} doing="checking who gets in to {title}" onretry={run} />
  {:else if answer}
    {#key answer.n}
      <div class="walk {p}" aria-hidden="true"><i class="t"></i><i class="gate"><Icon name={p === "out" ? "x" : p === "sign" ? "lock" : "arrow"} size={13} /></i><span class="me"><Icon name="user" size={15} /></span></div>
    {/key}
    <div class="a" aria-live="polite"><b>{says}</b></div>
    <details><summary>Why?</summary><p>{because}</p>{#if ahead.length}<p>In front of every rule:</p><ul>{#each ahead as a}<li>{a}</li>{/each}</ul>{/if}</details>
  {/if}
</div>

<style>
  .ck {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: var(--s4);
  }
  .q {
    margin: 0;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 2.1;
    text-wrap: pretty;
  }
  select {
    max-width: 100%;
    field-sizing: content;
    height: 32px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface);
    font-weight: 600;
    cursor: pointer;
    text-overflow: ellipsis;
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .walk {
    position: relative;
    height: 34px;
    margin: var(--s3) 0 var(--s2);
  }
  .t,
  .gate,
  .me {
    position: absolute;
    top: 50%;
    translate: 0 -50%;
  }
  .t {
    left: 0;
    right: 0;
    height: 1.5px;
    background: linear-gradient(90deg, var(--hl3), color-mix(in oklch, var(--ink) 70%, transparent));
  }
  .out .t {
    right: 50%;
    background: linear-gradient(90deg, transparent, var(--hl3));
  }
  .gate {
    left: 50%;
    width: 26px;
    height: 34px;
    margin-left: -13px;
    border-radius: var(--r-xs);
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
  }
  .out .gate {
    background: var(--hl3);
    color: var(--ink);
  }
  .me {
    --to: calc(100% - 30px);
    left: var(--to);
    width: 30px;
    height: 30px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 4px var(--bg-page);
  }
  .out .me {
    --to: calc(50% - 52px);
    background: var(--mute);
  }
  .a {
    display: grid;
    gap: 4px;
  }
  .a b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
  }
  details p {
    margin: 4px 0 0;
  }
  details {
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.4;
  }
  details {
    margin-top: 8px;
  }
  summary {
    width: max-content;
    max-width: 100%;
    cursor: pointer;
  }
  ul {
    margin: 4px 0 0;
    padding-left: 18px;
  }
  @media (prefers-reduced-motion: no-preference) {
    .me {
      animation: walk 0.9s var(--ease) both;
    }
    .out .me {
      animation: bump 0.9s var(--ease) both;
    }
    .a {
      animation: fadein 0.3s 0.5s var(--ease) both;
    }
  }
  @keyframes walk {
    from {
      left: 0;
    }
    45%,
    55% {
      left: calc(50% - 15px);
    }
  }
  @keyframes bump {
    from {
      left: 0;
    }
    60% {
      left: calc(50% - 42px);
    }
  }
</style>
