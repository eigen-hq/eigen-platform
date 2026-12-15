<script lang="ts">
  // One agent in a sheet (E-201): what it does and how it stands, then
  // its model, what it asks first, the kinds of task and tools it takes
  // (E-224) and the rights it was given when it asked (E-462). "Change"
  // opens the form. A model counts from its next call, the rest from its
  // next task.
  import { fastModel } from "../../lib/aimodels";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { rightDoes } from "../../lib/rights";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import "../../ds/page/sheet.css";
  import { keepEscape, pretty } from "./words";

  type Agent = components["schemas"]["Agent"];
  let {
    agent,
    title,
    does,
    status,
    week,
    appTitle,
    onclose,
    onsaved,
  }: { agent: Agent; title: string; does: string; status: { word: string; tone: string }; week: number; appTitle: (app: string) => string; onclose: () => void; onsaved: (a: Agent) => void } = $props();

  const MAX = 8192;
  const values = (a: Agent) => ({
    model: a.model ?? "",
    instructions: a.instructions,
    maxTasks: a.maxTasks ?? 3,
    askUpdate: !!a.askFirst?.includes("update"),
    askRestart: !!a.askFirst?.includes("restart"),
    withoutKinds: [...(a.withoutKinds ?? [])].sort(),
    // A tool a release dropped shows no switch but stays switched off.
    withoutTools: [...(a.withoutTools ?? [])].sort(),
  });
  const same = (x: string[], y: string[]) => x.join() === [...y].sort().join();
  // now with only what this sheet switched: on taken out, off added.
  const over = (now: string[] | undefined, was: string[], is: string[]) => [
    ...new Set([...(now ?? []).filter((x) => !was.includes(x) || is.includes(x)), ...is.filter((x) => !was.includes(x))]),
  ];
  const toggle = (list: string[], v: string, on: boolean) => (on ? list.filter((x) => x !== v) : [...list, v]);
  // listApps reads as "list apps", listMCPTools as "list mcp tools".
  const words = (id: string) => id.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase();
  const KINDS: Record<string, string> = { diagnose: "Diagnose problems", package: "Package apps", ask: "Answer questions", request: "Prepare what staff ask for", alert: "Sort out what apps did" };
  type Kind = "update" | "restart";
  const asks = (f: { askUpdate: boolean; askRestart: boolean }): Kind[] => [...(f.askUpdate ? (["update"] as const) : []), ...(f.askRestart ? (["restart"] as const) : [])];
  // A save sends what changed since the sheet opened or last saved, not
  // since the roster last refreshed: another admin's change stays.
  // svelte-ignore state_referenced_locally
  let base = $state(values(agent));
  // svelte-ignore state_referenced_locally
  let form = $state(values(agent));
  let editing = $state(false);
  let saved = $state("");
  let failed = $state<{ error: unknown; doing: string; retry: () => void } | null>(null);
  let busy = $state(false);
  // The cell's usual and fast model (E-485), by what answers each now; any
  // other is typed: a price list holds retired ones too.
  let models = $state<components["schemas"]["Models"] | null>(null);
  $effect(() => {
    api
      .GET("/v0/models")
      .then((m) => (models = must(m)))
      .catch(() => {}); // Only the names in the model line.
  });
  const LEVELS = ["", "fast"];
  // svelte-ignore state_referenced_locally
  let other = $state(!LEVELS.includes(agent.model ?? ""));
  function pickModel(v: string) {
    other = v === "other";
    form.model = other ? (LEVELS.includes(base.model) ? "" : base.model) : v;
  }
  const usual = $derived(models?.model ? pretty(models.model) : "");
  const fast = $derived(models ? pretty(fastModel(models)) : "");
  const modelLine = $derived(
    agent.model === "fast" ? `The fast one${fast ? `, ${fast}` : ""}` : agent.model ? pretty(agent.model) : `The cell's usual one${usual ? `, ${usual}` : ""}`,
  );
  const askLine = $derived(
    base.askUpdate && base.askRestart ? "Before updates and restarts" : base.askUpdate ? "Before updates" : base.askRestart ? "Before restarts" : "Only for what an undo cannot bring back",
  );
  const takes = $derived(agent.kinds.filter((k) => !base.withoutKinds.includes(k)).map((k) => KINDS[k] ?? k));
  const toolsOn = $derived(agent.allTools ? agent.allTools.length - base.withoutTools.filter((t) => agent.allTools?.includes(t)).length : 0);

  const body = $derived({
    ...(form.model.trim() !== base.model && { model: form.model.trim() }),
    ...(form.instructions !== base.instructions && { instructions: form.instructions }),
    ...(form.maxTasks !== base.maxTasks && { maxTasks: form.maxTasks }),
    ...((form.askUpdate !== base.askUpdate || form.askRestart !== base.askRestart) && { askFirst: asks(form) }),
    ...(!same(base.withoutKinds, form.withoutKinds) && { withoutKinds: form.withoutKinds as components["schemas"]["Task"]["kind"][] }),
    ...(!same(base.withoutTools, form.withoutTools) && { withoutTools: form.withoutTools }),
  });
  const changed = $derived(Object.keys(body).length > 0);

  async function run(doing: string, retry: () => void, step: () => Promise<void>) {
    busy = true;
    failed = null;
    saved = "";
    try {
      await step();
    } catch (error) {
      failed = { error, doing, retry };
    } finally {
      busy = false;
    }
  }

  // Pause and resume: its tasks wait for another agent meanwhile.
  const pause = () =>
    run(`${agent.paused ? "resuming" : "pausing"} the ${title}`, pause, async () => {
      onsaved(must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: agent.name } }, body: { paused: !agent.paused } })));
    });

  // What it was given for good when it asked (E-462): taken back at once,
  // apart from the form.
  // svelte-ignore state_referenced_locally
  let rights = $state(agent.rights ?? []);
  const takeBack = (r: { tool: string; app: string }) =>
    run(`taking a right back from the ${title}`, () => takeBack(r), async () => {
      const a = must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent.name, tool: r.tool }, query: r.app ? { app: r.app } : {} } }));
      rights = a.rights ?? [];
      saved = `Taken back: ${rightDoes(r, appTitle)}. Its next call is refused, also in a running task.`;
      onsaved(a);
    });

  const save = () =>
    run(`saving the ${title}`, save, async () => {
      // The lists go whole: what this sheet switched, laid over what the
      // cell holds now, so another admin's switch since stays.
      const send: typeof body & { version?: string } = { ...body };
      if (send.withoutKinds || send.withoutTools) {
        const now = must(await api.GET("/v0/agents")).find((x) => x.name === agent.name);
        if (send.withoutKinds) send.withoutKinds = over(now?.withoutKinds, base.withoutKinds, form.withoutKinds) as typeof send.withoutKinds;
        if (send.withoutTools) send.withoutTools = over(now?.withoutTools, base.withoutTools, form.withoutTools);
        send.version = now?.version;
      }
      const a = must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: agent.name } }, body: send }));
      saved = "Saved. A kind or tool switched off is refused from its next call. A model counts from its next call, the rest from its next task.";
      base = values(a);
      form = values(a);
      editing = false;
      onsaved(a);
    });
  function cancel() {
    form = { ...base, withoutKinds: [...base.withoutKinds], withoutTools: [...base.withoutTools] };
    other = !LEVELS.includes(base.model);
    editing = false;
  }
</script>

<Sheet {title} icon="robot" wide {onclose}>
  <div {@attach keepEscape}>
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">{does}</span>
        <span class="ap-z"><span class="zs {status.tone}"><i></i>{status.word}</span><span>{plural(week, "task")} done this week</span></span>
      </div>
      <span class="ap-a">
        <button class="b" disabled={busy} onclick={pause}>{agent.paused ? "Resume" : "Pause"}</button>
        {#if !editing}<button class="b p" disabled={busy} onclick={() => ((editing = true), (saved = ""))}>Change</button>{/if}
      </span>
    </div>
    {#if agent.paused}<p class="sh-p">Paused. Its tasks wait for another agent that takes them.</p>{/if}
    {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.retry} />{/if}
    {#if saved}<p class="sh-said" role="status">{saved}</p>{/if}

    {#if editing}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), save())}>
        <div class="two">
          <label
            >Model
            <select value={other ? "other" : form.model} onchange={(e) => pickModel(e.currentTarget.value)} disabled={busy}>
              <option value="">Usual: thinks things through{usual ? ` (${usual})` : ""}</option>
              <option value="fast">Fast: short, simple work, cheaper{fast ? ` (${fast})` : ""}</option>
              <option value="other">Another model</option>
            </select>
            <small>{other ? "It stays on this one when the cell changes its provider." : "Both follow the providers under AI, Models and budgets."}</small>
          </label>
          <label
            >Tasks at once
            <input type="number" bind:value={form.maxTasks} min="1" max="20" required disabled={busy} />
            <small>1 to 20. More works in parallel and spends faster.</small>
          </label>
        </div>
        {#if other}
          <label
            >Its name
            <input bind:value={form.model} required maxlength="128" pattern="[A-Za-z0-9._:\/@\-]+" placeholder="provider/model" disabled={busy} />
            <small>A provider's model as provider/model, or one the cell runs (cell- and its name). While a budget is set, it needs a price.</small>
          </label>
        {/if}
        <label
          >Instructions
          <textarea bind:value={form.instructions} maxlength={MAX} rows="5" placeholder="For every task, such as: Answer in German. Restarts only after 18:00." disabled={busy}></textarea>
          <small>{form.instructions.length} of {MAX} characters</small>
        </label>
        <fieldset>
          <legend>Ask first</legend>
          <label class="tick"><input type="checkbox" bind:checked={form.askUpdate} disabled={busy} /> Updates</label>
          <label class="tick"><input type="checkbox" bind:checked={form.askRestart} disabled={busy} /> Restarts</label>
          <small>What the cell can undo applies itself. Ticked, it waits for a person. A new version of an app with data, access, removals and restores always wait.</small>
        </fieldset>
        <fieldset>
          <legend>Takes</legend>
          {#each agent.kinds as k (k)}
            <label class="tick"><input type="checkbox" checked={!form.withoutKinds.includes(k)} onchange={(e) => (form.withoutKinds = toggle(form.withoutKinds, k, e.currentTarget.checked))} disabled={busy} /> {KINDS[k] ?? k}</label>
          {/each}
          <small>Unticked, it takes no new task of that kind; another agent takes it, or it waits.</small>
        </fieldset>
        {#if agent.allTools?.length}
          <fieldset>
            <legend>Tools, {agent.allTools.length - form.withoutTools.filter((t) => agent.allTools?.includes(t)).length} of {agent.allTools.length} on</legend>
            <div class="tools">
              {#each agent.allTools as t (t)}
                <label class="tick" class:off={form.withoutTools.includes(t)}><input type="checkbox" checked={!form.withoutTools.includes(t)} onchange={(e) => (form.withoutTools = toggle(form.withoutTools, t, e.currentTarget.checked))} disabled={busy} /> {words(t)}</label>
              {/each}
            </div>
            <small>Each tool is one call of the platform API. Unticked, the agent is not offered it and the API refuses it.</small>
          </fieldset>
        {/if}
        <div class="acts">
          <button class="b p" type="submit" disabled={!changed || busy}>{busy ? "Saving …" : "Save"}</button>
          <button class="b" type="button" disabled={busy} onclick={cancel}>Cancel</button>
        </div>
      </form>
    {:else}
      <div class="pcard">
        <Row icon="spark" title="Model" note={modelLine} />
        <Row icon="todo" title="Ask first" note={askLine} />
        <Row icon="robot" title="Takes" note={takes.length ? takes.join(", ") : "No task for now"} />
        {#if agent.allTools?.length}<Row icon="tools" title="Tools" note="{toolsOn} of {agent.allTools.length} on, each one call of the platform API" />{/if}
        <Row icon="chat" title="Instructions" note={agent.instructions.trim() || "None added to what it is told"} />
        <Row icon="opt" title="Tasks at once" note="Up to {agent.maxTasks ?? 3}" />
      </div>
      {#if rights.length}
        <h3 class="sh-h">Given when it asked</h3>
        <div class="pcard">
          {#each rights as r (`${r.tool}/${r.app}`)}
            <Row icon="key" title={rightDoes(r, appTitle)} note="By {r.by} {ago(r.at)}{r.app ? '' : ', in tasks about the whole cell'}">
              {#snippet trail()}<button class="b" disabled={busy} onclick={() => takeBack(r)}>Take back</button>{/snippet}
            </Row>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Sheet>

<style>
  .tools {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
    gap: 4px 12px;
    max-height: 260px;
    overflow: auto;
  }
  .tools .off {
    color: var(--mute);
  }
</style>
