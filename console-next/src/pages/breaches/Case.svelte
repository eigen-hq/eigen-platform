<script lang="ts">
  // One case: the one thing to do now, how long is left for it, and what the report
  // to the authority says, each answer set right where it stands.
  import CloseIcon from "phosphor-svelte/lib/CheckCircleIcon";
  import OpenIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import ReportIcon from "phosphor-svelte/lib/FileArrowDownIcon";
  import CaseIcon from "phosphor-svelte/lib/WarningIcon";
  import type { operations } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, save, send } from "$lib/api/write";
  import { left, stands, type Case } from "$lib/breach";
  import { admin } from "$lib/rights";
  import { personName } from "$lib/say";
  import { stamp } from "$lib/words";
  import Area from "../../parts/Area.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Stand from "../../parts/Stand.svelte";
  import ToApp from "../../parts/ToApp.svelte";
  import Tool from "../../parts/Tool.svelte";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";

  type Said = operations["updateBreach"]["requestBody"]["content"]["application/json"];
  let { b, places }: { b: Case; places: { title: string; url: string }[] } = $props();
  const me = read("/v0/whoami"), users = read("/v0/users"), apps = read("/v0/apps");
  const may = $derived(admin(me.value));
  const say = (body: Said) => send("patch", "/v0/breaches/{id}", { at: { id: b.id }, body });
  const set = (body: Said) => make(() => say(body));
  const report = () => make(() => save(`/v0/breaches/${encodeURIComponent(b.id)}/report`, "data-breach-report.html"));
  const find = () => make(() => send("post", "/v0/tasks", { body: { kind: "ask", app: b.app, input: `Please find out whether somebody got at people's data, whose and how many, and write what you find into the case ${b.id}: ${b.what}` } }));

  let why = $state("");
  const close = (at: HTMLElement) =>
    ask(at, {
      title: "Nobody is at risk?",
      text: "Then nobody has to be told. Your reason stays on file, the authority may ask for it later.",
      yes: "Close the case",
      fields: reason,
      ready: () => !!why.trim(),
      does: async () => (await carry(() => say({ state: "notNeeded", reason: why.trim() })), (why = "")),
    });
  const sent = (at: HTMLElement) => ask(at, { title: "Did you send it to the authority?", text: "The platform sends nothing itself. The case counts as reported from then on.", yes: "Yes, it is sent", does: () => carry(() => say({ state: "reported" })) });

  const known = [{ value: "", label: "Not answered yet" }, { value: "yes", label: "Yes" }, { value: "no", label: "No" }, { value: "unknown", label: "Not known yet" }] as const;
  const picks = [["gotOut", "Got out or lost", "Somebody got at the data, or it is gone for good."], ["sensitive", "Sensitive data", "Such as health, bank details, passwords or identity papers."]] as const;
  const words = [["people", "Whose data", "Such as: customers"], ["data", "Which data", "Such as: names and addresses"], ["began", "When it was", "Such as: Tuesday around noon"], ["done", "What you did", "Such as: asked for the mail to be deleted"]] as const;
</script>

{#snippet reason()}<Area label="Why" rows={2} placeholder="Our tax adviser got it and deleted the mail." bind:value={why} />{/snippet}

<Panel title={b.kind === "lost" ? "A computer is lost" : b.kind === "attack" ? "An app was attacked" : "Data may have got out"}>
  {#snippet mark()}<CaseIcon class="size-5" />{/snippet}
  {#if b.advice.do !== "nothing"}
    <Notice title={b.advice.title} text={b.advice.why} bad={stands(b).tone === "bad"}>
      {#if may}
        {#if b.advice.do === "find"}
          <Go does={find}>Let an agent find out</Go>
        {:else if b.advice.do === "report"}
          <Go does={report}>Save the report</Go>
          <Go variant="outline" does={sent}>I have sent it</Go>
        {:else if b.advice.do === "inform"}
          <Go does={() => set({ informed: true })}>They know</Go>
        {:else}
          <Go does={() => set({ state: "notNeeded" })}>Close the case</Go>
        {/if}
      {/if}
    </Notice>
  {/if}
  {#if b.advice.do === "report"}
    <Fact label="Goes to">
      The authority of the place your company is in:
      {#each places as p (p.url)}<a href={p.url} target="_blank" rel="noreferrer" class="keyed mr-3 rounded-sm underline underline-offset-2">{p.title}</a>{/each}
    </Fact>
  {/if}
  <Fact label="State"><Stand {...stands(b)} /></Fact>
  {#if b.state === "open"}<Fact label="Time left" text={left(b)} />{/if}
  <Fact label="What happened" text={b.what} />
  <Fact label="Said by" text={b.by && personName(users.value, b.by)} />
  <Fact label="Known since" text={stamp(b.knownAt)} />
  <Fact label="Decided" text={stamp(b.decidedAt)} />
  <Fact label="Why" text={b.reason} />
  <Fact label="People told" text={stamp(b.informedAt)} />
  {#if b.state !== "notNeeded"}
    <Part title="What the report says">
      {#each picks as [k, label, hint] (k)}
        <Fact {label}>{#snippet control()}<Pick {label} off={!may} value={b[k] ?? ""} options={known.filter((o) => o.value || !b[k]).map((o) => (o.value === "yes" ? { ...o, hint } : o))} onpick={(v) => set({ [k]: v })} />{/snippet}</Fact>
      {/each}
      {#if may}
        {#each words as [k, label, placeholder] (k)}
          <Fact {label}>{#snippet control()}<Word {label} {placeholder} most={2000} long value={b[k] ?? ""} onkeep={(v) => set({ [k]: v })} />{/snippet}</Fact>
        {/each}
        <Fact label="How many">{#snippet control()}<Word label="How many" placeholder="A number, roughly" most={9} value={b.count === undefined ? "" : String(b.count)} onkeep={async (v) => /^\d+$/.test(v) && set({ count: Number(v) })} />{/snippet}</Fact>
      {:else}
        {#each words as [k, label] (k)}<Fact {label} text={b[k] || "Not known yet"} />{/each}
        <Fact label="How many" text={b.count === undefined ? "Not known yet" : `About ${b.count}`} />
      {/if}
      {#if b.guessed}<p class="px-1 py-1.5 text-muted-foreground">Whose data and which comes from your record of what you keep about people. Please check it.</p>{/if}
    </Part>
  {/if}
  {#if b.facts.length}
    <Part title="What the platform knows and did">
      {#each b.facts as f (f.says)}<Line text={f.says} />{/each}
    </Part>
  {/if}
  {#snippet foot()}
    {#if b.app}<ToApp apps={apps.value} app={b.app} />{/if}
    {#if may}
      {#if b.state !== "notNeeded"}<Tool label="Save the report" icon={ReportIcon} does={report} />{/if}
      {#if b.state === "open"}{#if b.advice.do !== "close"}<Tool label="Nobody is at risk" icon={CloseIcon} does={close} />{/if}
      {:else}<Tool label="Open it again" icon={OpenIcon} does={() => set({ state: "open" })} />{/if}
    {/if}
  {/snippet}
</Panel>
