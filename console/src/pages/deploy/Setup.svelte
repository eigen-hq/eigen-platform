<script lang="ts">
  // The start of an install (E-255): the app as a picture that changes while
  // the person decides its name, who it is for and what the cell runs for
  // it. Ports, folders, settings and secrets sit in Details. Only what
  // differs from what the platform found goes to the API. Adjusting a
  // prepared app (E-355) starts from its start; with nothing changed it
  // stays as it is.
  import { api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { BLOCKS, draftOf, draftProblems, has, money, setupFrom, type Deploy, type Draft } from "../../lib/deploy";
  import type { Mark as M } from "../../lib/logos";
  import { NAME } from "../../lib/package";
  import { initials, ordered, staffOf } from "../../lib/team";
  import Mark from "../../lib/ui/Mark.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Kit from "../../ds/viz/Kit.svelte";
  import Details from "./Details.svelte";
  import type { Taken } from "./install.svelte";
  import { blockMark, draftThings, SHORT } from "./kit";
  import { ic, titled } from "./words";
  import Fence from "../../ds/page/Fence.svelte";

  type Start = components["schemas"]["DeployStartRequest"];
  let {
    d,
    me,
    logo,
    users,
    groups,
    cell,
    busy,
    taken,
    onstart,
    current,
    oncancel,
  }: {
    d: Pick<Deploy, "found" | "proposedName" | "detected">;
    me: string;
    logo?: M;
    users: components["schemas"]["User"][];
    groups: components["schemas"]["Group"][];
    cell: string;
    busy: boolean;
    /** The name the API refused, and a free one. */
    taken?: Taken | null;
    onstart: (body: Start) => void;
    current?: Pick<Start, "name" | "mode" | "port" | "groups">;
    oncancel?: () => void;
  } = $props();

  let appName = $state("");
  let touched = false;
  let mode = $state<"company" | "personal">("company");
  let into = $state<string[]>([]);
  let port = $state("");
  let draft = $state<Draft>(draftOf());
  let seeded = false;
  // The proposed name and the found setup arrive with the deploy; a person's
  // edits stay while it is read again.
  $effect(() => {
    if (!touched && (current?.name || d.proposedName)) appName = current?.name || d.proposedName || "";
    if (!seeded) {
      draft = draftOf(d.found, current?.mode === "personal");
      if (current) {
        mode = current.mode;
        port = current.port ? String(current.port) : "";
        into = current.groups ?? [];
      }
      seeded = true;
    }
  });

  const personal = $derived(mode === "personal");
  // The AI models cost money: own apps get them once an admin set what each
  // person may spend (E-492).
  let mine = $state<components["schemas"]["MyModels"]>();
  let asked = false;
  $effect(() => {
    if (!personal || asked) return;
    asked = true;
    api.GET("/v0/me/models").then(
      (r) => (mine = r.data),
      (e: unknown) => console.error("the AI limit did not load; the start says the same when it refuses", e),
    );
  });
  const shut = (b: (typeof BLOCKS)[number]) => (!personal ? "" : b.personal || (b.key === "models" && mine?.closed) || "");
  // The internet starts as it is for whom the app is, until the person says.
  let chose = false;
  $effect(() => {
    if (!chose) draft.blocks.internet.use = has(d.found, "internet", personal);
  });
  const nameProblem = $derived(appName && !NAME.test(appName) ? "Lowercase letters, digits and dashes, up to 40." : "");
  const isTaken = $derived(!!taken && taken.name === appName);
  const problems = $derived(draftProblems(draft, personal));
  const changed = $derived(setupFrom(d.found, draft, personal));
  const same = $derived(!!current && appName === current.name && mode === current.mode && Number(port || 0) === (current.port ?? 0) && (personal || [...into].sort().join() === [...(current.groups ?? [])].sort().join()) && !changed);
  const things = $derived(draftThings(d.found, draft, personal));
  const people = $derived(staffOf(users).filter((u) => u.active));
  const who = $derived(personal ? people.filter((u) => u.username === me) : into.length ? people.filter((u) => u.groups.some((g) => into.includes(g))) : people);
  const flip = (g: string) => ((mode = "company"), (into = into.includes(g) ? into.filter((x) => x !== g) : [...into, g]));
  let details = $state(false);

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (same && oncancel) return oncancel();
    if (!appName || nameProblem || isTaken || problems.length) return;
    onstart({ name: appName, mode, ...(port ? { port: Number(port) } : {}), ...(!personal && (into.length || current?.groups?.length) ? { groups: $state.snapshot(into) } : {}), ...(changed ? { setup: changed } : {}) });
  }
</script>

<section class="dsec" aria-label={current ? "Change what I prepared" : "Set it up"}><Fence>
  <form onsubmit={submit}>
    <Kit title={titled(appName) || "?"} {logo} address="{appName || '…'}.{cell}" people={who.map((u) => u.name || u.username)} who={personal ? "Only you" : into.join(", ") || "Everyone"} open={!personal && draft.login === "none"} {things} copied={things.length > 0 && !personal} />

    <div class="q">
      <label for="setup-name">Its name</label>
      <span class="addr" class:bad={isTaken || !!nameProblem}><input id="setup-name" bind:value={appName} oninput={() => (touched = true)} autocomplete="off" spellcheck="false" aria-invalid={isTaken || !!nameProblem} aria-describedby="setup-name-said" /><span>.{cell}</span></span>
      <div id="setup-name-said" class="said" aria-live="polite">
        {#if isTaken}
          <span><a href={taken!.href}>{taken!.name}</a> {taken!.by === "install" ? "is being set up right now." : "has this name already."}</span>
          <button type="button" class="b p" onclick={() => ((appName = taken!.free), (touched = true))}>Use {taken!.free}</button>
        {:else if nameProblem}<span>{nameProblem}</span>{/if}
      </div>
    </div>

    <fieldset class="q">
      <legend>Who it is for</legend>
      <div class="who">
        <button type="button" class:on={!personal && !into.length} aria-pressed={!personal && !into.length} onclick={() => ((mode = "company"), (into = []))}>
          <span class="fs">{#each people.slice(0, 3) as u (u.username)}<i data-i={initials(u.name || u.username)}></i>{/each}</span><b>Everyone</b>
        </button>
        {#each ordered(groups).filter((g) => people.some((u) => u.groups.includes(g.name))) as g (g.name)}
          {@const on = !personal && into.includes(g.name)}
          <button type="button" class:on aria-pressed={on} onclick={() => flip(g.name)}>
            <span class="fs">{#each people.filter((u) => u.groups.includes(g.name)).slice(0, 3) as u (u.username)}<i data-i={initials(u.name || u.username)}></i>{/each}</span><b>{g.title}</b>
          </button>
        {/each}
        <button type="button" class:on={personal} aria-pressed={personal} onclick={() => (mode = "personal")}><span class="fs"><i data-i={initials(people.find((u) => u.username === me)?.name || me)}></i></span><b>Just me</b></button>
      </div>
    </fieldset>

    <fieldset class="q">
      <legend>What it uses</legend>
      <div class="bl">
        {#each BLOCKS as b (b.key)}
          {@const x = draft.blocks[b.key]}
          {@const why = shut(b)}
          {@const on = x.use && !why}
          {@const m = blockMark(b.key, draft.engine)}
          <button type="button" role="switch" aria-checked={on} aria-label="{b.title}: {why || b.text}" title={why || b.text} class:on disabled={!!why} onclick={() => ((x.use = !x.use), b.key === "internet" && (chose = true))}>
            <span>{#if m && on}<Mark mark={m} size={22} />{:else}<Icon name={ic(b.icon)} size={22} />{/if}</span><b>{SHORT[b.key]}</b>
          </button>
        {/each}
      </div>
      {#if personal && draft.blocks.models.use && mine?.limit}<p class="note">{money(mine.spent, mine.currency)} of your {money(mine.limit, mine.currency)} for AI used this month</p>{/if}
    </fieldset>

    {#if problems.length}<ul class="pr">{#each problems as p}<li>{p}</li>{/each}</ul>{/if}
    <div class="go">
      <button type="submit" class="b p" disabled={busy || (!same && (!appName || !!nameProblem || isTaken || problems.length > 0))}>{same && oncancel ? "Keep it as it is" : current ? "Prepare it again" : personal ? "Install it for me" : "Prepare it"}</button>
      {#if oncancel && !same}<button type="button" class="b" onclick={oncancel}>Cancel</button>{/if}
      <button type="button" class="b" onclick={() => (details = true)}><Icon name="sliders" size={14} />Details</button>
      <span>{personal ? "Runs at once, only you open it" : "You look at it before it runs"}</span>
    </div>
  </form>
</Fence></section>

{#if details}<Details bind:draft bind:port {personal} {cell} found={d.detected?.port} onclose={() => (details = false)} />{/if}

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s5);
  }
  .q {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  label,
  legend {
    padding: 0;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  legend {
    margin-bottom: 10px;
  }
  .addr {
    display: flex;
    align-items: center;
    height: 52px;
    max-width: 560px;
    padding: 0 18px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-title);
    letter-spacing: var(--tr-s);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .addr:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .addr.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .addr input {
    field-sizing: content;
    min-width: 3ch;
    max-width: 100%;
    border: 0;
    padding: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-weight: 600;
    letter-spacing: inherit;
    outline: 0;
  }
  .addr span {
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .said {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
  }
  .said:not(:has(*)) {
    display: none;
  }
  .said a {
    color: inherit;
    font-weight: 600;
  }
  .said .b {
    height: 30px;
    padding: 0 14px;
  }
  .who,
  .bl {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .who button,
  .bl button {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 8px;
    min-width: 92px;
    padding: 14px 12px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
    font: inherit;
    font-size: var(--t-cap);
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .who b,
  .bl b {
    font-weight: 600;
  }
  .who button:hover,
  .bl button:hover:not(:disabled) {
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .who .on,
  .bl .on {
    color: var(--ink);
    box-shadow: inset 0 0 0 2px var(--ink) !important;
  }
  .who button:focus-visible,
  .bl button:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: 2px;
  }
  .bl button:disabled {
    opacity: 0.35;
    cursor: default;
  }
  .bl span {
    display: grid;
    place-items: center;
    height: 26px;
  }
  .fs {
    display: flex;
    height: 26px;
  }
  .fs i {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    margin-left: -6px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 14%, var(--bg-page));
    box-shadow: 0 0 0 2px var(--bg-page);
    font-style: normal;
    font-size: 9px;
    font-weight: 600;
  }
  .fs i:first-child {
    margin-left: 0;
  }
  .note {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pr {
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    color: var(--bad);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .go .b {
    height: 40px;
    padding: 0 20px;
    gap: 6px;
  }
  .go span {
    margin-left: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @container sec (max-width: 480px) {
    .who button,
    .bl button {
      min-width: 0;
      flex: 1 1 28%;
    }
    .addr {
      font-size: var(--t-body);
    }
  }
</style>
