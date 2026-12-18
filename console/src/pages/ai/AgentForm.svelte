<script lang="ts">
  // One agent's finer settings (E-201, E-224): its model, what it is told in
  // every task, how many tasks it takes at once, which kinds, and each tool
  // behind what it may do. A save sends only what this form changed, laid
  // over the agent as the cell holds it now.
  import { fastModel } from "../../lib/aimodels";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import { pretty } from "./words";

  type Agent = components["schemas"]["Agent"];
  let { agent, models, onclose, onsaved }: { agent: Agent; models: components["schemas"]["Models"] | null; onclose: () => void; onsaved: (a: Agent) => void } = $props();

  const MAX = 8192;
  const values = (a: Agent) => ({
    model: a.model ?? "",
    instructions: a.instructions,
    maxTasks: a.maxTasks ?? 3,
    withoutKinds: [...(a.withoutKinds ?? [])].sort(),
    // A tool a release dropped shows no switch but stays switched off.
    withoutTools: [...(a.withoutTools ?? [])].sort(),
  });
  const same = (x: string[], y: string[]) => x.join() === [...y].sort().join();
  // now with only what this form switched: on taken out, off added.
  const over = (now: string[] | undefined, was: string[], is: string[]) => [
    ...new Set([...(now ?? []).filter((x) => !was.includes(x) || is.includes(x)), ...is.filter((x) => !was.includes(x))]),
  ];
  const toggle = (list: string[], v: string, on: boolean) => (on ? list.filter((x) => x !== v) : [...list, v]);
  // listApps reads as "list apps", listMCPTools as "list mcp tools".
  const words = (id: string) => id.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase();
  const KINDS: Record<string, string> = { diagnose: "Diagnose problems", package: "Package apps", ask: "Answer questions", request: "Prepare what staff ask for", alert: "Sort out what apps did" };
  // svelte-ignore state_referenced_locally
  const base = values(agent);
  // svelte-ignore state_referenced_locally
  let form = $state(values(agent));
  let busy = $state(false);
  let failed = $state<unknown>(null);

  const LEVELS = ["", "fast"];
  let other = $state(!LEVELS.includes(base.model));
  function pickModel(v: string) {
    other = v === "other";
    form.model = other ? (LEVELS.includes(base.model) ? "" : base.model) : v;
  }
  const usual = $derived(models?.model ? pretty(models.model) : "");
  const fast = $derived(models ? pretty(fastModel(models)) : "");
  const body = $derived({
    ...(form.model.trim() !== base.model && { model: form.model.trim() }),
    ...(form.instructions !== base.instructions && { instructions: form.instructions }),
    ...(form.maxTasks !== base.maxTasks && { maxTasks: form.maxTasks }),
    ...(!same(base.withoutKinds, form.withoutKinds) && { withoutKinds: form.withoutKinds as components["schemas"]["Task"]["kind"][] }),
    ...(!same(base.withoutTools, form.withoutTools) && { withoutTools: form.withoutTools }),
  });
  const changed = $derived(Object.keys(body).length > 0);
  async function save() {
    busy = true;
    failed = null;
    try {
      // The lists go whole: what this form switched, laid over what the
      // cell holds now, so another admin's switch since stays.
      const send: typeof body & { version?: string } = { ...body };
      if (send.withoutKinds || send.withoutTools) {
        const now = must(await api.GET("/v0/agents")).find((x) => x.name === agent.name);
        if (send.withoutKinds) send.withoutKinds = over(now?.withoutKinds, base.withoutKinds, form.withoutKinds) as typeof send.withoutKinds;
        if (send.withoutTools) send.withoutTools = over(now?.withoutTools, base.withoutTools, form.withoutTools);
        send.version = now?.version;
      }
      onsaved(must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: agent.name } }, body: send })));
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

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
  {#if failed}<Failure error={failed} doing="saving the agent" onretry={save} />{/if}
  <div class="acts">
    <button class="b p" type="submit" disabled={!changed || busy}>{busy ? "Saving …" : "Save"}</button>
    <button class="b" type="button" disabled={busy} onclick={onclose}>Cancel</button>
  </div>
</form>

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
