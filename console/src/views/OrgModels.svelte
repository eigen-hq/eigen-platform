<script lang="ts">
  // The Organization page's AI sections, for admins: the model providers
  // and how calls are routed, the models the cell runs, keys from outside
  // and the budget.
  import { api, applied, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { zoneTime } from "../lib/zone";
  import { plural } from "../lib/text";
  import { newest, STALE } from "../lib/newest";
  import { obj } from "../lib/change";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import { modelLogo, modelTitle, usageLine } from "../lib/aimodels";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import { cheaper, prefill } from "../lib/prices";
  import ModelRoom from "../lib/ui/ModelRoom.svelte";
  import ProviderDrawer from "./ProviderDrawer.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  type Group = components["schemas"]["Group"];
  type App = components["schemas"]["App"];
  type Models = components["schemas"]["Models"];
  type Provider = components["schemas"]["ModelProviderView"];
  type CellModel = components["schemas"]["CellModel"];
  type Room = components["schemas"]["ModelRoom"];
  type ModelKey = components["schemas"]["ModelKey"];
  type ModelKeyMade = components["schemas"]["ModelKeyMade"];
  type Usage = components["schemas"]["ModelsUsage"]["accounts"];
  type Budget = components["schemas"]["ModelsBudgetView"];

  // apps and groups name what the budget form bounds.
  let { admin, apps, groups }: { admin: boolean; apps: App[]; groups: Group[] } = $props();
  let models = $state<Models | null>(null);
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  let modelsFailed = $state("");
  // A provider's own name of a model the gateway names <provider>/<model>: prices go by it.
  const bare = (m: string) => (m.includes("/") ? m.slice(m.indexOf("/") + 1) : m);
  // A poll that started before a provider or routing save may answer after
  // it and bring back the old settings, which a later move() would send
  // back: saves go through the same guard, and no poll starts during one.
  const modelsGuard = newest();
  async function loadModels() {
    if (savingModels) return;
    try {
      const answer = await modelsGuard(api.GET("/v0/models"));
      if (answer === STALE) return;
      models = must(answer);
      modelsFailed = "";
    } catch (e) {
      modelsFailed = e instanceof Error ? e.message : String(e);
    }
  }
  // The models the cell runs (E-230), each with the apps and agents that ask for it.
  let cellModels = $state<CellModel[] | null>(null);
  let cellModelsFailed = $state("");
  const cellModelsGuard = newest();
  // What memory each machine has for their copies (E-281).
  let room = $state<Room | null>(null);
  async function loadCellModels() {
    try {
      const answer = await cellModelsGuard(Promise.all([api.GET("/v0/models/cell"), api.GET("/v0/models/room")]));
      if (answer === STALE) return;
      cellModels = must(answer[0]);
      room = must(answer[1]);
      cellModelsFailed = "";
    } catch (e) {
      cellModelsFailed = e instanceof Error ? e.message : String(e);
    }
  }
  // Keys from outside to the cell's models (E-231): the cell keeps only
  // their hashes, so a new key shows once.
  let modelKeys = $state<ModelKey[] | null>(null);
  let modelKeysFailed = $state("");
  async function loadModelKeys() {
    try {
      modelKeys = must(await api.GET("/v0/models/keys"));
      modelKeysFailed = "";
    } catch (e) {
      modelKeysFailed = e instanceof Error ? e.message : String(e);
    }
  }
  let keyName = $state<string | null>(null);
  let keyMade = $state<ModelKeyMade | null>(null);
  let keyNote = $state<{ text: string; bad?: boolean } | null>(null);
  let keyBusy = $state(false);
  let confirmKey = $state("");
  async function addModelKey(e: SubmitEvent) {
    e.preventDefault();
    if (keyName === null || keyBusy) return;
    keyBusy = true;
    keyNote = null;
    try {
      keyMade = must(await api.POST("/v0/models/keys", { body: { name: keyName.trim() } }));
      keyName = null;
      loadModelKeys();
    } catch (err) {
      keyNote = { text: msg(err), bad: true };
    } finally {
      keyBusy = false;
    }
  }
  async function removeModelKey(name: string) {
    if (keyBusy) return;
    keyBusy = true;
    try {
      must(await api.DELETE("/v0/models/keys/{name}", { params: { path: { name } } }));
      confirmKey = "";
      if (keyMade?.name === name) keyMade = null;
      keyNote = { text: `Removed the key for ${name}; the gateway refuses it within a minute.` };
      loadModelKeys();
    } catch (err) {
      keyNote = { text: msg(err), bad: true };
    } finally {
      keyBusy = false;
    }
  }
  const usedBy = (m: CellModel) => [...m.apps.map((a) => `app ${a}`), ...m.agents.map((a) => `${a} agent`)];
  // Tokens per agent and app since the gateway last started.
  let usage = $state<Usage | null>(null);
  let usageFailed = $state("");
  const usageGuard = newest();
  async function loadUsage() {
    try {
      const answer = await usageGuard(api.GET("/v0/models/usage"));
      if (answer === STALE) return;
      usage = must(answer).accounts;
      usageFailed = "";
    } catch (e) {
      usageFailed = e instanceof Error ? e.message : String(e);
    }
  }
  const accountName = (a: string) => (a.startsWith("cell-agent-") ? `${a.slice("cell-agent-".length)} agent` : a.startsWith("client-") ? `${a.slice("client-".length)} key` : a === "cell-api" ? "knowledge search" : a.replace(/^app-/, ""));
  const tokens = (n: number) => n.toLocaleString("en");
  let usageMax = $derived(Math.max(1, ...(usage ?? []).map((a) => a.inputTokens + a.outputTokens)));

  // What the agents may spend on models per month (E-169), and what they
  // spent this month at the prices set now.
  let budget = $state<Budget | null>(null);
  let budgetFailed = $state("");
  const budgetGuard = newest();
  async function loadBudget() {
    try {
      const answer = await budgetGuard(api.GET("/v0/models/budget"));
      if (answer === STALE) return;
      budget = must(answer);
      budgetFailed = "";
    } catch (e) {
      budgetFailed = e instanceof Error ? e.message : String(e);
    }
  }
  const money = (n: number) => n.toLocaleString("en", { style: "currency", currency: budget?.currency || "USD" });
  let bounded = $derived(!!budget && (budget.monthly > 0 || Object.keys(budget.agents).length > 0 || Object.keys(budget.keys).length > 0 || Object.keys(budget.apps).length > 0 || budget.ownApps > 0 || Object.keys(budget.departments).length > 0 || budget.knowledge > 0));
  let allReached = $derived(!!budget?.spent.reached);
  // At 80 percent the admins get a mail (E-176); the screen says it too.
  let allNearly = $derived(!!budget?.spent.nearly && !allReached);
  // Each agent with a budget of its own or spend this month, against its
  // own budget, else the one of all, else the most any agent spent.
  let spendRows = $derived.by(() => {
    if (!budget) return [];
    const b = budget;
    const names = [...new Set([...Object.keys(b.agents), ...Object.keys(b.spent.agents)])].sort();
    const most = Math.max(0.01, ...Object.values(b.spent.agents));
    return names.map((name) => {
      const spent = b.spent.agents[name] ?? 0;
      const cap = b.agents[name] ?? 0;
      return { name, spent, cap, share: Math.min(1, spent / (cap || b.monthly || most)), reached: b.spent.agentsReached.includes(name), nearly: b.spent.agentsNearly.includes(name) && !b.spent.agentsReached.includes(name) };
    });
  });
  // Each key from outside (E-232) or app (E-283) with a budget or spend
  // this month, as the gateway metered it.
  const meteredRows = (caps: Record<string, number>, spentBy: Record<string, number>, reached: string[], near: string[]) => {
    const names = [...new Set([...Object.keys(caps), ...Object.keys(spentBy)])].sort();
    const most = Math.max(0.01, ...Object.values(spentBy));
    return names.map((name) => {
      const spent = spentBy[name] ?? 0;
      const cap = caps[name] ?? 0;
      return { name, spent, cap, share: Math.min(1, spent / (cap || most)), reached: reached.includes(name), nearly: near.includes(name) && !reached.includes(name) };
    });
  };
  let keyRows = $derived(budget ? meteredRows(budget.keys, budget.spent.keys, budget.spent.keysReached, budget.spent.keysNearly) : []);
  let appRows = $derived(budget ? meteredRows(budget.apps, budget.spent.apps, budget.spent.appsReached, budget.spent.appsNearly) : []);
  // What agents spent on each department's tasks (E-284).
  // What each person's own apps spent together, against the one limit for
  // everyone (E-492).
  let peopleRows = $derived(budget ? meteredRows(Object.fromEntries(Object.keys(budget.spent.people).map((p) => [p, budget!.ownApps])), budget.spent.people, budget.spent.peopleReached, budget.spent.peopleNearly) : []);
  let departmentRows = $derived(budget ? meteredRows(budget.departments, budget.spent.departments, budget.spent.departmentsReached, budget.spent.departmentsNearly) : []);
  let price = $derived(budget && models?.model ? budget.prices[bare(models.model)] : undefined);

  // The model providers (E-280): every agent and app of the cell reaches
  // them through the model gateway; their keys stay there. The first serves
  // the cell's model, the next ones take over in turn while it fails.
  let providerForm = $state<{ provider?: Provider } | null>(null);
  let modelsNote = $state<{ text: string; bad?: boolean } | null>(null);
  let savingModels = $state(false);
  const where = (p: { provider: string; baseUrl?: string }) => (p.provider === "cell" ? "in the cell" : p.provider === "openai" ? p.baseUrl : "Anthropic");
  // Its logo by its name or the host it answers at.
  const providerLogo = (p: Provider) => [p.name, ...(p.baseUrl && URL.canParse(p.baseUrl) ? [new URL(p.baseUrl).hostname.split(".").at(-2) ?? ""] : []), ...(p.provider === "anthropic" ? ["anthropic"] : [])];
  function editProvider(provider?: Provider) {
    providerForm = { provider };
    modelsNote = null;
  }
  // saveProvider throws why it was refused, for the form that asked.
  async function saveProvider(body: components["schemas"]["ModelsRequest"]) {
    const answer = await modelsGuard(api.PUT("/v0/models", { body }));
    if (answer === STALE) return;
    models = applied(answer);
    providerForm = null;
    loadOffers();
    modelsNote = { text: body.provider !== "cell" ? `Saved. The switch runs in the background and takes about a minute: agents wait for it, app calls may still go to the models before, or fail, until the new ones show as running.` : `The cell starts its open model. Its first start downloads it (2.5 GB); agents use it once it runs.` };
  }
  // What each provider has (E-485), as of the cell's daily look: a saved one
  // without a fast model shows the one suggested, taken with one press.
  let offers = $state<components["schemas"]["OfferedModels"][]>([]);
  async function loadOffers() {
    if (!admin) return;
    try {
      offers = must(await api.GET("/v0/models/offered"));
    } catch {
      offers = []; // Only the suggestion; the drawer says why a list is missing.
    }
  }
  function fastFor(p: Provider) {
    const o = offers.find((x) => x.name === p.name);
    const m = !p.fast && o?.usual === p.model ? o.models.find((x) => x.name === o.fast) : undefined;
    return m && { name: m.name, less: cheaper(m, o?.models.find((x) => x.name === p.model)) };
  }
  async function takeFast(p: Provider, fast: string) {
    if (savingModels) return;
    savingModels = true;
    modelsNote = null;
    try {
      await saveProvider({ name: p.name, provider: p.provider, baseUrl: p.baseUrl, model: p.model, fast });
    } catch (err) {
      modelsNote = { text: msg(err), bad: true };
    } finally {
      savingModels = false;
    }
  }
  async function removeProvider(name: string) {
    if (savingModels) return;
    savingModels = true;
    modelsNote = null;
    try {
      const answer = await modelsGuard(api.DELETE("/v0/models/providers/{name}", { params: { path: { name } } }));
      if (answer === STALE) return;
      models = must(answer);
      modelsNote = { text: `${name} is out. ${models.model ? `${models.model} serves the cell's model.` : "Agent tasks wait until a provider is set."}` };
    } catch (err) {
      modelsNote = { text: msg(err), bad: true };
    } finally {
      savingModels = false;
    }
  }
  // How calls go: the order, the model for long conversations and the limit.
  let routingForm = $state<{ tokensPerHour: number | null; longModel: string; longTokens: number | null } | null>(null);
  function editRouting() {
    routingForm = { tokensPerHour: models?.tokensPerHour ?? null, longModel: models?.longContext?.model ?? "", longTokens: models?.longContext?.tokens ?? null };
    modelsNote = null;
  }
  async function route(order?: string[], f = routingForm) {
    if (savingModels) return;
    savingModels = true;
    modelsNote = null;
    try {
      const m = models;
      const long = f ? (f.longModel.trim() ? { model: f.longModel.trim(), tokens: f.longTokens ?? 0 } : undefined) : m?.longContext;
      const body = { order, tokensPerHour: (f ? f.tokensPerHour : m?.tokensPerHour) || undefined, longContext: long };
      const answer = await modelsGuard(api.PUT("/v0/models/routing", { body }));
      if (answer === STALE) return;
      models = must(answer);
      routingForm = null;
      modelsNote = { text: order ? `${models.model} serves the cell's model now; the gateway takes the order up within a minute.` : "Saved; the gateway takes it up within a minute." };
    } catch (err) {
      modelsNote = { text: msg(err), bad: true };
    } finally {
      savingModels = false;
    }
  }
  function move(i: number, by: number) {
    const names = (models?.providers ?? []).map((p) => p.name);
    names.splice(i + by, 0, ...names.splice(i, 1));
    route(names, null);
  }
  async function saveRouting(e: SubmitEvent) {
    e.preventDefault();
    await route(undefined);
  }

  // A model the cell runs: add or change it; nothing is refused for lack
  // of hardware, a copy no machine can take waits and says why.
  let cellForm = $state<{ name: string; file: string; memory: string; replicas: number | null; storage: string; known: boolean } | null>(null);
  let cellNote = $state<{ text: string; bad?: boolean } | null>(null);
  let savingCell = $state(false);
  let removingCell = $state(false);
  let confirmRemove = $state(false);
  function editCellModel(m?: CellModel) {
    cellForm = m ? { name: m.name, file: m.file, memory: m.memory, replicas: m.replicas, storage: m.storage, known: true } : { name: "", file: "", memory: "8Gi", replicas: 1, storage: "", known: false };
    cellNote = null;
    confirmRemove = false;
  }
  async function saveCellModel(e: SubmitEvent) {
    e.preventDefault();
    if (!cellForm || savingCell) return;
    savingCell = true;
    cellNote = null;
    try {
      const f = cellForm;
      const m = applied(await api.PUT("/v0/models/cell/{name}", { params: { path: { name: f.name.trim() } }, body: { file: f.file.trim(), memory: f.memory.trim(), replicas: f.replicas ?? undefined, storage: f.storage.trim() || undefined } }));
      cellForm = null;
      cellNote = { text: `${f.known ? "Changed" : "Added"} ${m.model}. Apps and agents reach it by that name; a first start downloads its file.` };
      loadCellModels();
    } catch (err) {
      cellNote = { text: msg(err), bad: true };
    } finally {
      savingCell = false;
    }
  }
  async function removeCellModel() {
    if (!cellForm || removingCell) return;
    removingCell = true;
    try {
      const name = cellForm.name;
      must(await api.DELETE("/v0/models/cell/{name}", { params: { path: { name } } }));
      cellForm = null;
      cellNote = { text: `Removed cell-${name}.` };
      loadCellModels();
    } catch (err) {
      cellNote = { text: msg(err), bad: true };
    } finally {
      removingCell = false;
    }
  }
  // Before a start: how many copies of the memory asked for fit where,
  // a changed model's own copies counted as free (E-281).
  let formRoom = $state<Room | null>(null);
  const formRoomGuard = newest();
  $effect(() => {
    const f = cellForm;
    const memory = f?.memory.trim();
    if (!f || !memory) {
      formRoom = null;
      return;
    }
    const model = f.known ? `cell-${f.name}` : undefined;
    const t = setTimeout(async () => {
      try {
        const answer = await formRoomGuard(api.GET("/v0/models/room", { params: { query: { memory, model } } }));
        if (answer === STALE) return;
        formRoom = must(answer);
      } catch {
        // A size the API does not read yet shows no room; saving says why.
        formRoom = null;
      }
    }, 250);
    return () => clearTimeout(t);
  });
  let cellFormUsers = $derived.by(() => {
    const m = cellForm?.known && cellModels?.find((x) => x.name === cellForm?.name);
    return m ? usedBy(m) : [];
  });

  // The budget form: amounts in the budget's currency, prices per million
  // tokens for the model the cell uses, each model with a price, each used
  // this month without one, which keeps budgeted agents waiting, and any an
  // admin adds before the cell switches to it.
  type PriceField = { input: number | null; output: number | null };
  let editingBudget = $state(false);
  let budgetAgents = $state<string[]>([]);
  let budgetForm = $state({ currency: "USD", monthly: null as number | null, agents: {} as Record<string, number | null>, keys: {} as Record<string, number | null>, apps: {} as Record<string, number | null>, ownApps: null as number | null, departments: {} as Record<string, number | null>, knowledge: null as number | null, prices: {} as Record<string, PriceField> });
  let budgetKeys = $state<string[]>([]);
  let budgetApps = $state<string[]>([]);
  let budgetDepartments = $state<string[]>([]);
  // Each agent's own model, empty for the cell's (E-201): an agent of the
  // roster the form bounds needs a price for the model it calls, as the API
  // checks it; a kept cap of a deleted agent needs none.
  let agentModels = $state<Record<string, string>>({});
  // Every provider's model may answer for the cell's (E-280).
  const chain = (fast = false) => (models?.providers ?? []).filter((p) => p.provider !== "cell").map((p) => (fast && p.fast) || p.model);
  const modelsOf = (m: string) => (m === "fast" ? chain(true) : m ? [m] : chain());
  let boundModels = $derived(new Set([...(budgetForm.ownApps ? [...chain(), ...chain(true)] : []), ...budgetAgents.filter((n) => n in agentModels && (budgetForm.monthly || budgetForm.agents[n])).flatMap((n) => modelsOf(agentModels[n]!))]));
  let budgetNote = $state<{ text: string; bad?: boolean } | null>(null);
  let savingBudget = $state(false);
  let newModel = $state("");
  // The price list of the release (E-177) fills a price that is empty, never one set.
  type PriceList = components["schemas"]["ModelPriceList"]["prices"];
  let priceList = $state<PriceList>();
  let prefilled = $state<string[]>([]);
  // A dated model name has the price of its base unless it has its own, as the API counts it.
  // A model in the cell costs no tokens (E-211, E-230).
  function basePriced(m: string) {
    if (m.startsWith("cell-")) return true;
    const base = /^(.+)-(\d{4}-\d{2}-\d{2}|\d{8})$/.exec(m)?.[1];
    const p = base ? budgetForm.prices[base] : undefined;
    return p?.input != null && p?.output != null;
  }
  function addPrice() {
    const m = newModel.trim();
    if (m && !budgetForm.prices[m]) {
      budgetForm.prices[m] = { input: null, output: null };
      prefilled = [...prefilled, ...prefill({ [m]: budgetForm.prices[m] }, budgetForm.currency, priceList)];
    }
    newModel = "";
  }
  async function editBudget() {
    const b = budget;
    const prices: Record<string, PriceField> = {};
    // The open model in the cell costs no tokens (E-211).
    for (const m of [...chain(), ...chain(true), bare(models?.longContext?.model ?? ""), ...Object.keys(b?.prices ?? {}), ...(b?.spent.unpriced ?? [])].filter((m) => m && !m.startsWith("cell-"))) {
      prices[m] = { input: b?.prices[m]?.input ?? null, output: b?.prices[m]?.output ?? null };
    }
    budgetForm = { currency: b?.currency ?? "USD", monthly: b?.monthly || null, agents: { ...(b?.agents ?? {}) }, keys: { ...(b?.keys ?? {}) }, apps: { ...(b?.apps ?? {}) }, ownApps: b?.ownApps || null, departments: { ...(b?.departments ?? {}) }, knowledge: b?.knowledge || null, prices };
    budgetAgents = Object.keys(budgetForm.agents).sort();
    budgetKeys = [...new Set([...Object.keys(budgetForm.keys), ...(modelKeys ?? []).map((k) => k.name)])].sort();
    // Apps that call models with a key of their own (needs.models).
    budgetApps = [...new Set([...Object.keys(budgetForm.apps), ...apps.filter((a) => obj(a.spec.needs).models).map((a) => a.name)])].sort();
    budgetDepartments = [...new Set([...Object.keys(budgetForm.departments), ...groups.filter((g) => g.kind === "department").map((g) => g.name)])].sort();
    budgetNote = null;
    newModel = "";
    prefilled = [];
    editingBudget = true;
    try {
      priceList = must(await api.GET("/v0/models/prices")).prices;
      prefilled = prefill(budgetForm.prices, budgetForm.currency, priceList);
    } catch (err) {
      budgetNote = { text: msg(err), bad: true };
    }
    try {
      const list = must(await api.GET("/v0/agents"));
      agentModels = Object.fromEntries(list.map((a) => [a.name, a.model && a.model !== "default" ? bare(a.model) : ""]));
      for (const m of Object.values(agentModels).flatMap(modelsOf)) if (!budgetForm.prices[m] && !basePriced(m)) budgetForm.prices[m] = { input: null, output: null };
      prefilled = [...prefilled, ...prefill(budgetForm.prices, budgetForm.currency, priceList)];
      budgetAgents = [...new Set([...budgetAgents, ...list.map((a) => a.name)])].sort();
    } catch (err) {
      budgetNote = { text: msg(err), bad: true };
    }
  }
  async function saveBudget(e: SubmitEvent) {
    e.preventDefault();
    if (savingBudget) return;
    savingBudget = true;
    budgetNote = null;
    try {
      const f = budgetForm;
      const agents: Record<string, number> = {};
      for (const [name, v] of Object.entries(f.agents)) if (v) agents[name] = v;
      const keys: Record<string, number> = {};
      for (const [name, v] of Object.entries(f.keys)) if (v) keys[name] = v;
      const appCaps: Record<string, number> = {};
      for (const [name, v] of Object.entries(f.apps)) if (v) appCaps[name] = v;
      const departments: Record<string, number> = {};
      for (const [name, v] of Object.entries(f.departments)) if (v) departments[name] = v;
      const prices: Record<string, { input: number; output: number }> = {};
      for (const [m, p] of Object.entries(f.prices)) if (p.input != null && p.output != null) prices[m] = { input: p.input, output: p.output };
      budget = must(await api.PUT("/v0/models/budget", { body: { currency: f.currency.trim().toUpperCase(), monthly: f.monthly || 0, agents, keys, apps: appCaps, ownApps: f.ownApps || 0, departments, knowledge: f.knowledge || 0, prices } }));
      // A guarded reload: a poll started before the save cannot bring the old budget back.
      loadBudget();
      loadModelKeys();
      editingBudget = false;
      budgetNote = { text: "Saved. Agents keep to it from their next model call, apps and keys from outside within a minute." };
    } catch (err) {
      budgetNote = { text: msg(err), bad: true };
    } finally {
      savingBudget = false;
    }
  }

  $effect(() => {
    loadModels();
    loadOffers();
    loadCellModels();
    loadModelKeys();
    loadUsage();
    loadBudget();
    const t = setInterval(() => {
      loadUsage();
      loadBudget();
      // The open model shows when it runs.
      loadModels();
      loadCellModels();
    }, 15000);
    return () => clearInterval(t);
  });

  // A new key on screen, copied on request.
  let copied = $state("");
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      copied = "Copied";
    } catch {
      copied = "Copy failed";
    }
    setTimeout(() => (copied = ""), 1600);
  }
</script>

<section class="sec" aria-labelledby="h-models">
  <div class="sec-head">
    <h2 id="h-models">Models</h2>
    <span>the providers every agent and app of the cell uses, in order</span>
    <span class="end"><GuideHelp slug="models" here="/organization" {admin} />
      {#if models?.providers.length}<Button kind="plain" size="sm" onclick={editRouting}>Routing</Button>{/if}
      <Button kind="outline" size="sm" onclick={() => editProvider()}>{models?.providers.length ? "Add provider" : "Set up"}</Button>
    </span>
  </div>
  {#if modelsNote && !providerForm && !routingForm}<p class="note" class:fail={modelsNote.bad} role="status">{modelsNote.text}</p>{/if}
  {#if modelsFailed}<p class="fail" role="alert">{modelsFailed}</p>{/if}
  <div class="panel">
    {#if models?.configured}
      <p class="line"><Tile icon="spark" tone="agent" size={28} /><span><Tag mono>{models.model}</Tag> is the cell's usual model, for every agent and app; {models.providers.length > 1 ? "a provider that fails twice in a row pauses a minute and the next one serves it" : "add a second provider to take over while it fails"}. {models.tokensPerHour ? `At most ${tokens(models.tokensPerHour)} tokens an hour each.` : "No limit per hour."}</span></p>
    {:else if models?.pending}
      <p class="line"><Tile icon="spark" size={28} /><span><Tag mono>{models.model}</Tag> is starting in the model gateway. The switch runs in the background: agent tasks wait until it runs; app calls may reach the providers before, or fail, until then.</span></p>
    {:else}
      <p class="line"><Tile icon="spark" size={28} /><span>No model provider yet. Agent tasks wait until one is set.</span></p>
    {/if}
    {#if models?.providers.length}
      <ol class="chain" aria-label="Providers in order">
        {#each models.providers as p, i (p.name)}
          <li>
            <span class="rank mono" aria-hidden="true">{i + 1}</span>
            <Logo keys={providerLogo(p)} icon="spark" size={30} title={p.name} />
            <span class="who"><strong>{p.name}</strong><small>{where(p)}{i === 0 ? ", serves the cell" : `, takes over from ${models.providers[i - 1]?.name}`}</small></span>
            <dl class="two">
              <dt>Usual</dt><dd><span class="mono">{p.model}</span><small>thinks things through</small></dd>
              {#if p.provider !== "cell"}
                {@const s = fastFor(p)}
                <dt>Fast</dt>
                <dd>
                  {#if p.fast}<span class="mono">{p.fast}</span><small>short, simple work, cheaper</small>
                  {:else if s}<Button kind="outline" size="sm" disabled={savingModels} onclick={() => takeFast(p, s.name)}>Use {s.name}</Button><small>{s.less}, for short, simple work</small>
                  {:else}<small>none: the usual one does short work too</small>{/if}
                </dd>
              {/if}
            </dl>
            <span class="acts">
              <button type="button" class="step" disabled={i === 0 || savingModels} onclick={() => move(i, -1)} aria-label="Move {p.name} up" title="Earlier in the order"><Icon name="up" size={14} stroke={2} /></button>
              <button type="button" class="step" disabled={i === models.providers.length - 1 || savingModels} onclick={() => move(i, 1)} aria-label="Move {p.name} down" title="Later in the order"><Icon name="down" size={14} stroke={2} /></button>
              <Button kind="plain" size="sm" onclick={() => editProvider(p)}>Change</Button>
              <Button kind="plain" size="sm" disabled={savingModels} onclick={() => removeProvider(p.name)}>Remove</Button>
            </span>
          </li>
        {/each}
      </ol>
      <p class="hint">{#if models.longContext}A conversation past about 100,000 tokens goes to <span class="mono">{models.longContext.model}</span>, which takes {tokens(models.longContext.tokens)}.{:else}A conversation past about 100,000 tokens drops its oldest tool outputs; under Routing a model for long ones takes it instead.{/if} An agent, a task or an app asks for the fast model as <span class="mono">fast</span>, or for another one as provider/model.</p>
    {/if}
    {#if usageFailed}<p class="fail" role="alert">{usageFailed}</p>{/if}
    {#if usage?.length}
      <ul class="usage" aria-label="Tokens per account since the gateway last started">
        {#each usage as a (a.account)}
          <li>
            <span class="acct">{accountName(a.account)}</span>
            <span class="bar" aria-hidden="true">
              <span class="tin" style:width="{(a.inputTokens / usageMax) * 100}%"></span><span class="tout" style:width="{(a.outputTokens / usageMax) * 100}%"></span>
            </span>
            <small class="mono">{tokens(a.inputTokens)} in, {tokens(a.outputTokens)} out</small>
            {#if a.models.length}
              <details class="per-model">
                <summary>{a.models.length === 1 ? modelTitle(a.models[0]!) : `${a.models.length} models`}</summary>
                <ul aria-label="Per model">
                  {#each a.models as m (m.model)}
                    <li><Logo keys={modelLogo(m.model)} icon={m.operation === "transcription" || m.operation === "speech" ? "mic" : "spark"} size={20} title={m.model} /><span class:mono={modelTitle(m) === m.model} title={m.model}>{modelTitle(m)}</span><small>{usageLine(m)}</small></li>
                  {/each}
                </ul>
              </details>
            {/if}
          </li>
        {/each}
      </ul>
      <p class="hint">Tokens since the model gateway last started.</p>
    {/if}
  </div>
</section>

<section class="sec" aria-labelledby="h-cell-models">
  <div class="sec-head">
    <h2 id="h-cell-models">Models in the cell</h2>
    <span>open models the cell runs itself, for apps and agents that name them</span>
    <span class="end"><GuideHelp slug="cell-models" here="/organization" {admin} /><Button kind="outline" size="sm" onclick={() => editCellModel()}>Add a model</Button></span>
  </div>
  {#if cellNote && !cellForm}<p class="note" class:fail={cellNote.bad} role="status">{cellNote.text}</p>{/if}
  {#if cellModelsFailed}<p class="fail" role="alert">{cellModelsFailed}</p>{/if}
  {#if cellModels}
    <ul class="list">
      {#each cellModels as m (m.name)}
        <li>
          <div class="person row">
            <Tile icon="spark" tone={m.waiting ? "warn" : m.ready ? "ok" : "neutral"} size={30} />
            <span class="who"><strong class="mono">{m.model}</strong><small>{m.room ?? m.waiting ?? (m.replicas === 0 ? "stopped" : `${m.ready} of ${plural(m.replicas, "copy", "copies")} answering`)}</small></span>
            <span class="in">
              <Tag mono>{m.memory} each</Tag>
              <Tag>{m.search ? "used by the knowledge search" : usedBy(m).length ? `used by ${usedBy(m).join(", ")}` : "unused"}</Tag>
            </span>
            <span class="acts">{#if m.search}<Button kind="plain" size="sm" href="/knowledge">Open Knowledge</Button>{:else}<Button kind="plain" size="sm" onclick={() => editCellModel(m)}>Change</Button>{/if}</span>
          </div>
        </li>
      {:else}
        <li class="empty">No model runs in the cell. Add one by its GGUF file; apps ask for it in needs.models as cell- and its name.</li>
      {/each}
    </ul>
    {#if room?.machines.length}
      <div class="room-box">
        <h3>Memory for copies</h3>
        <ModelRoom {room} />
      </div>
    {/if}
  {/if}
</section>

<section class="sec" aria-labelledby="h-model-keys">
  <div class="sec-head">
    <h2 id="h-model-keys">Keys from outside</h2>
    <span>for clients beyond the cell, such as an editor on a laptop</span>
    <span class="end"><GuideHelp slug="model-keys" here="/organization" {admin} /><Button kind="outline" size="sm" onclick={() => { keyName = ""; keyNote = null; }}>Make a key</Button></span>
  </div>
  {#if keyNote && keyName === null}<p class="note" class:fail={keyNote.bad} role="status">{keyNote.text}</p>{/if}
  {#if keyMade}
    {@const k = keyMade}
    <div class="token" role="status">
      <p><strong>Key for {k.name}</strong>, shown only now. {#if k.anthropicUrl}Anthropic clients take <span class="mono">{k.anthropicUrl}</span>, OpenAI-compatible ones <span class="mono">{k.openaiUrl}</span>.{/if}{" "}It reaches default, fast, the cell's models as cell- and their name, and the provider's models, on the cell's provider key, {models?.tokensPerHour ? `at most ${tokens(models.tokensPerHour)} tokens an hour` : "without a token limit"}. A budget for it under Budget bounds what it spends a month.</p>
      <div class="copy">
        <code class="mono">{k.key}</code>
        <Button kind="outline" size="sm" onclick={() => copy(k.key)}>{copied || "Copy"}</Button>
        <Button kind="plain" size="sm" onclick={() => (keyMade = null)}>Done</Button>
      </div>
    </div>
  {/if}
  {#if modelKeysFailed}<p class="fail" role="alert">{modelKeysFailed}</p>{/if}
  {#if modelKeys}
    <ul class="list">
      {#each modelKeys as k (k.name)}
        <li>
          <div class="person row">
            <Tile icon="key" tone={k.stopped ? "warn" : "neutral"} size={30} />
            <span class="who"><strong>{k.name}</strong><small>made by {k.by} on {new Date(k.created).toLocaleDateString("en", { month: "long", day: "numeric" })}{#if k.stopped}; <span class="over">stopped at its budget: refused until next month or a higher budget</span>{/if}</small></span>
            <span class="acts">
              {#if confirmKey === k.name}
                <Button kind="warn" size="sm" disabled={keyBusy} onclick={() => removeModelKey(k.name)}>Remove</Button><Button kind="plain" size="sm" onclick={() => (confirmKey = "")}>Keep</Button>
              {:else}
                <Button kind="plain" size="sm" onclick={() => (confirmKey = k.name)}>Remove</Button>
              {/if}
            </span>
          </div>
        </li>
      {:else}
        <li class="empty">No key from outside. Each key calls the models on the cell's provider key, {models?.tokensPerHour ? `at most ${tokens(models.tokensPerHour)} tokens an hour` : "without a token limit"}, and within its budget when it has one.</li>
      {/each}
    </ul>
  {/if}
</section>

<section class="sec" aria-labelledby="h-budget">
  <div class="sec-head">
    <h2 id="h-budget">Budget</h2>
    <span>what agents, departments, apps, keys from outside and the knowledge search may spend on models each month</span>
    <!-- Only from a loaded budget: an empty form would replace it. -->
    <span class="end"><GuideHelp slug="budget" here="/organization" {admin} />{#if budget}<Button kind="outline" size="sm" onclick={editBudget} disabled={savingBudget}>{bounded ? "Change" : "Set up"}</Button>{/if}</span>
  </div>
  {#if budgetNote && !editingBudget}<p class="note" class:fail={budgetNote.bad} role="status">{budgetNote.text}</p>{/if}
  {#if budgetFailed}<p class="fail" role="alert">{budgetFailed}</p>{/if}
  {#if budget}
    {@const b = budget}
    <div class="panel">
      <p class="line">
        <Tile icon="pulse" tone={allReached || allNearly ? "warn" : "agent"} size={28} />
        <span>
          <strong class="mono">{money(b.spent.all)}</strong>
          {#if b.monthly > 0}of {money(b.monthly)} spent this month by all agents.{#if allReached}{" "}Reached: agent tasks wait until next month or a higher budget.{:else if allNearly}{" "}Nearly used.{/if}
          {:else}spent this month. {bounded ? "No budget for all agents together." : "No budget yet: agents spend without a bound."}{/if}
        </span>
      </p>
      {#if b.monthly > 0}
        <span class="bar total" aria-hidden="true"><span class="spend" class:reached={allReached || allNearly} style:width="{Math.min(1, b.spent.all / b.monthly) * 100}%"></span></span>
      {/if}
      {#if spendRows.length}
        <ul class="usage" aria-label="Spend per agent this month">
          {#each spendRows as r (r.name)}
            <li>
              <span class="acct">{r.name} agent</span>
              <span class="bar" aria-hidden="true"><span class="spend" class:reached={r.reached || r.nearly} style:width="{r.share * 100}%"></span></span>
              <small class="mono" class:over={r.reached || r.nearly}>{money(r.spent)}{r.cap ? ` of ${money(r.cap)}` : ""}{r.reached ? ", reached" : r.nearly ? ", nearly used" : ""}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if departmentRows.length}
        <ul class="usage" aria-label="Spend on each department's tasks this month">
          {#each departmentRows as r (r.name)}
            <li>
              <span class="acct">{r.name} department</span>
              <span class="bar" aria-hidden="true"><span class="spend" class:reached={r.reached || r.nearly} style:width="{r.share * 100}%"></span></span>
              <small class="mono" class:over={r.reached || r.nearly}>{money(r.spent)}{r.cap ? ` of ${money(r.cap)}` : ""}{r.reached ? ", its tasks wait" : r.nearly ? ", nearly used" : ""}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if appRows.length}
        <ul class="usage" aria-label="Spend per app this month">
          {#each appRows as r (r.name)}
            <li>
              <span class="acct">{r.name} app</span>
              <span class="bar" aria-hidden="true"><span class="spend" class:reached={r.reached || r.nearly} style:width="{r.share * 100}%"></span></span>
              <small class="mono" class:over={r.reached || r.nearly}>{money(r.spent)}{r.cap ? ` of ${money(r.cap)}` : ""}{r.reached ? ", stopped" : r.nearly ? ", nearly used" : ""}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if peopleRows.length}
        <ul class="usage" aria-label="Spend of each person's own apps this month">
          {#each peopleRows as r (r.name)}
            <li>
              <span class="acct">{r.name}'s own apps</span>
              <span class="bar" aria-hidden="true"><span class="spend" class:reached={r.reached || r.nearly} style:width="{r.share * 100}%"></span></span>
              <small class="mono" class:over={r.reached || r.nearly}>{money(r.spent)}{r.cap ? ` of ${money(r.cap)}` : ""}{r.reached ? ", stopped" : r.nearly ? ", nearly used" : ""}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if keyRows.length}
        <ul class="usage" aria-label="Spend per key from outside this month">
          {#each keyRows as r (r.name)}
            <li>
              <span class="acct">{r.name} key</span>
              <span class="bar" aria-hidden="true"><span class="spend" class:reached={r.reached || r.nearly} style:width="{r.share * 100}%"></span></span>
              <small class="mono" class:over={r.reached || r.nearly}>{money(r.spent)}{r.cap ? ` of ${money(r.cap)}` : ""}{r.reached ? ", stopped" : r.nearly ? ", nearly used" : ""}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if b.knowledge || b.spent.knowledge}
        <ul class="usage" aria-label="Spend of the knowledge search this month">
          <li>
            <span class="acct">knowledge search</span>
            <span class="bar" aria-hidden="true"><span class="spend" class:reached={b.spent.knowledgeReached || b.spent.knowledgeNearly} style:width="{b.knowledge ? Math.min(1, b.spent.knowledge / b.knowledge) * 100 : 0}%"></span></span>
            <small class="mono" class:over={b.spent.knowledgeReached || b.spent.knowledgeNearly}>{b.spent.knowledge > 0 && b.spent.knowledge < 0.01 ? `under ${money(0.01)}` : money(b.spent.knowledge)}{b.knowledge ? ` of ${money(b.knowledge)}` : ""}{b.spent.knowledgeReached ? ", finds words alone" : b.spent.knowledgeNearly ? ", nearly used" : ""}</small>
          </li>
        </ul>
      {/if}
      {#if b.spent.unpriced.length}
        <p class={bounded ? "fail" : "hint"} role={bounded ? "alert" : undefined}>No price for {b.spent.unpriced.join(", ")}: its tokens are not counted{bounded ? ", so agents with a budget wait and keys with a budget stop until it has one" : ""}.</p>
      {/if}
      <p class="hint">Since {new Date(b.spent.since).toLocaleDateString("en", { month: "long", day: "numeric", timeZone: b.spent.timeZone })}, {zoneTime(b.spent.timeZone)}, at the prices set now{price ? `: ${money(price.input)} in, ${money(price.output)} out per million tokens of ${models?.model}` : ""}.</p>
    </div>
  {/if}
</section>

{#if providerForm}
  <ProviderDrawer provider={providerForm.provider} first={!models?.providers.length} save={saveProvider} onclose={() => (providerForm = null)} />
{/if}

{#if routingForm}
  {@const f = routingForm}
  <Drawer title="Routing" onclose={() => { routingForm = null; modelsNote = null; }}>
    <form class="form" onsubmit={saveRouting}>
      {#if modelsNote?.bad}<p class="fail" role="alert">{modelsNote.text}</p>{/if}
      <label class="field">Tokens per hour<input type="number" min="1" step="1" bind:value={f.tokensPerHour} placeholder="no limit" /><small>for each agent and app on its own</small></label>
      <label class="field">Model for long conversations<input class="mono" bind:value={f.longModel} list="long-models" placeholder="none: the oldest tool outputs drop" autocomplete="off" /><small>provider/model; takes an agent's conversation past about 100,000 tokens</small></label>
      <datalist id="long-models">{#each models?.providers ?? [] as p (p.name)}<option value={p.provider === "cell" ? p.model : `${p.name}/${p.model}`}></option>{/each}</datalist>
      {#if f.longModel.trim()}
        <label class="field">Tokens it takes<input type="number" min="1" step="1" bind:value={f.longTokens} required placeholder="1000000" /><small>its context window; the conversation is trimmed to it</small></label>
      {/if}
      <div class="buttons">
        <Button type="submit" disabled={savingModels}>{savingModels ? "Saving" : "Save"}</Button>
        <Button kind="plain" onclick={() => { routingForm = null; modelsNote = null; }}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

{#if cellForm}
  {@const f = cellForm}
  <Drawer title={f.known ? `cell-${f.name}` : "Add a model"} subtitle="The cell downloads the file and serves it with llama.cpp. Nothing is refused for lack of hardware: a copy no machine can take waits and says why." onclose={() => (cellForm = null)}>
    <form class="form" onsubmit={saveCellModel}>
      {#if cellNote?.bad}<p class="fail" role="alert">{cellNote.text}</p>{/if}
      {#if !f.known}<label class="field">Name<input bind:value={f.name} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="qwen" /><small>apps and agents ask for cell-{f.name || "<name>"}</small></label>{/if}
      <label class="field">GGUF file<input type="url" bind:value={f.file} required autocomplete="off" placeholder="https://huggingface.co/<repo>/resolve/<commit>/<file>.gguf" /><small>pinned to a commit</small></label>
      <label class="field">Memory per copy<input bind:value={f.memory} required autocomplete="off" placeholder="8Gi" /><small>for the file and its context</small></label>
      <label class="field">Copies<input type="number" min="0" step="1" bind:value={f.replicas} placeholder="1" /><small>each answers one request at a time; 0 stops it</small></label>
      {#if formRoom && (f.replicas ?? 1) > 0}
        <div class="field room-field">
          <span>Where a copy fits now</span>
          <ModelRoom room={formRoom} asked={f.replicas ?? 1} />
        </div>
      {/if}
      {#if !f.known}<label class="field">Storage<input bind:value={f.storage} autocomplete="off" placeholder="8Gi" /><small>room for the file; stays as made</small></label>{/if}
      <div class="buttons">
        <Button type="submit" disabled={savingCell}>{savingCell ? "Saving" : f.known ? "Save" : "Add"}</Button>
        <Button kind="plain" onclick={() => (cellForm = null)}>Cancel</Button>
      </div>
    </form>
    {#if f.known}
      {#if confirmRemove}
        <p class="note fail" role="alert">{cellFormUsers.length ? `${cellFormUsers.join(", ")} ask for it; their calls fail until they name another model.` : "No app or agent asks for it."} The downloaded file goes with it.</p>
        <div class="buttons"><Button kind="warn" size="sm" disabled={removingCell} onclick={removeCellModel}>Remove</Button><Button kind="plain" size="sm" onclick={() => (confirmRemove = false)}>Keep</Button></div>
      {:else}
        <div class="buttons"><Button kind="warn" size="sm" onclick={() => (confirmRemove = true)}>Remove the model</Button></div>
      {/if}
    {/if}
  </Drawer>
{/if}

{#if keyName !== null}
  <Drawer title="Make a key" subtitle="A client outside the cell calls its models with it. The cell keeps only its hash: copy it when it shows." onclose={() => (keyName = null)}>
    <form class="form" onsubmit={addModelKey}>
      {#if keyNote?.bad}<p class="fail" role="alert">{keyNote.text}</p>{/if}
      <label class="field">What it is for<input bind:value={keyName} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="laptop" /><small>its tokens show as {keyName || "<name>"} key</small></label>
      <div class="buttons">
        <Button type="submit" disabled={keyBusy}>{keyBusy ? "Making" : "Make"}</Button>
        <Button kind="plain" onclick={() => (keyName = null)}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

{#if editingBudget}
  <Drawer title="Budget" subtitle="Per calendar month, in the cell's time zone. An agent that reaches its budget, or the one of all, ends its task; new tasks wait. An app or a key from outside at its budget is refused within a minute." onclose={() => { editingBudget = false; budgetNote = null; }}>
    <form class="form" onsubmit={saveBudget}>
      {#if budgetNote?.bad}<p class="fail" role="alert">{budgetNote.text}</p>{/if}
      <label class="field">Currency<input bind:value={budgetForm.currency} required minlength="3" maxlength="3" autocomplete="off" /></label>
      <label class="field">All agents together<input type="number" min="0" step="0.01" bind:value={budgetForm.monthly} placeholder="no bound" /><small>a month; the agents' own budgets share it</small></label>
      {#each budgetAgents as name (name)}
        <label class="field">{name} agent<input type="number" min="0" step="0.01" bind:value={budgetForm.agents[name]} placeholder="no budget of its own" /></label>
      {/each}
      {#each budgetDepartments as name (name)}
        <label class="field">{name} department<input type="number" min="0" step="0.01" bind:value={budgetForm.departments[name]} placeholder="no budget" /><small>a month for agents' work on tasks of its people and its teams</small></label>
      {/each}
      {#each budgetApps as name (name)}
        <label class="field">{name} app<input type="number" min="0" step="0.01" bind:value={budgetForm.apps[name]} placeholder="no budget" /><small>a month for its own model calls, apart from the agents' budget</small></label>
      {/each}
      <label class="field">Each person's own apps<input type="number" min="0" step="0.01" bind:value={budgetForm.ownApps} placeholder="closed" /><small>a month for all apps one person made for themselves, together; empty, their apps cannot use the AI models</small></label>
      <label class="field">Knowledge search<input type="number" min="0" step="0.01" bind:value={budgetForm.knowledge} placeholder="no budget" /><small>a month, when a provider reads the texts for it; at it the search finds words alone</small></label>
      {#each budgetKeys as name (name)}
        <label class="field">{name} key<input type="number" min="0" step="0.01" bind:value={budgetForm.keys[name]} placeholder="no budget" /><small>a month, apart from the agents' budget</small></label>
      {/each}
      {#each Object.entries(budgetForm.prices) as [m, p] (m)}
        <!-- Used tokens without a price stop all agents only under the budget of all. -->
        {@const needed = !basePriced(m) && (boundModels.has(m) || (!!budgetForm.monthly && !!budget?.spent.unpriced.includes(m)))}
        <fieldset class="prices">
          <legend>Price of {m}, per million tokens{m === models?.model ? " (in use)" : ""}</legend>
          <label class="field">Input<input type="number" min="0" step="0.001" bind:value={p.input} required={needed || p.output != null} /></label>
          <label class="field">Output<input type="number" min="0" step="0.001" bind:value={p.output} required={needed || p.input != null} /></label>
          {#if prefilled.includes(m)}<small>filled from the price list of this release; check it against your provider</small>
          {:else if m === models?.model}<small>from the provider's price list; cache reads count at the full input price</small>{/if}
        </fieldset>
      {/each}
      <div class="add-price">
        <label class="field">Another model<input bind:value={newModel} placeholder="as the provider names it" autocomplete="off" onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); addPrice(); } }} /><small>price it before the cell switches to it</small></label>
        <Button kind="outline" onclick={addPrice} disabled={!newModel.trim()}>Add a price</Button>
      </div>
      <div class="buttons">
        <Button type="submit" disabled={savingBudget}>Save</Button>
        <Button kind="plain" onclick={() => { editingBudget = false; budgetNote = null; }}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

<style>
  .room-box {
    margin-top: 14px;
    padding: 14px 16px;
    border: 1px solid var(--color-hairline);
    border-radius: var(--radius-control);
  }
  .room-box h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 500;
    color: var(--color-muted);
  }
  .room-field {
    display: grid;
    gap: 8px;
  }
  .room-field > span {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .person {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .in {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .in {
    flex: 0 1 auto;
    justify-content: flex-end;
  }
  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .token {
    margin: 0 0 12px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .token p {
    margin: 0;
    color: var(--color-text);
  }
  .token strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 10px;
  }
  .copy code {
    flex: 1 1 260px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 12.5px;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .panel {
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .line {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin: 0;
    color: var(--color-text);
  }
  .line > span {
    padding-top: 3px;
  }
  .hint {
    margin: 14px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* The providers in their order: a rank, its two models, and moves. */
  .chain {
    margin: 16px 0 0;
    padding: 0;
    list-style: none;
    border-top: 1px solid var(--color-hairline);
  }
  .chain li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 0;
    border-bottom: 1px solid var(--color-hairline);
  }
  .rank {
    flex: none;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 1px solid var(--color-line);
    font-size: 11.5px;
    color: var(--color-muted);
  }
  .two {
    flex: 2;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: baseline;
    gap: 6px 12px;
    min-width: 0;
    margin: 0;
    font-size: 13px;
  }
  .two dt {
    color: var(--color-muted);
  }
  .two dd {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .two small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .chain li:first-child .rank {
    border-color: var(--color-agent);
    color: var(--color-ink);
  }
  .step {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-muted);
    cursor: pointer;
  }
  .step:hover:not(:disabled) {
    background: var(--color-surface-2);
    color: var(--color-ink);
  }
  .step:disabled {
    opacity: 0.35;
    cursor: default;
  }
  .usage {
    display: grid;
    gap: 10px;
    margin: 18px 0 0;
    padding: 0;
    list-style: none;
  }
  .usage li {
    display: grid;
    grid-template-columns: 160px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    font-size: 13px;
  }
  .acct {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .bar {
    display: flex;
    height: 6px;
    border-radius: 3px;
    background: var(--color-track);
    overflow: hidden;
  }
  .tin {
    background: var(--color-agent);
  }
  .tout {
    background: var(--color-agent-edge);
  }
  .usage small {
    font-size: 12px;
    color: var(--color-muted);
  }
  /* An account's models, one click deeper (E-447). */
  .per-model {
    grid-column: 2 / -1;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .per-model summary {
    cursor: pointer;
    width: max-content;
  }
  .per-model ul {
    display: grid;
    gap: 6px;
    margin: 8px 0 2px;
    padding: 0;
    list-style: none;
  }
  .usage .per-model li {
    grid-template-columns: 20px minmax(0, max-content) minmax(0, 1fr);
    gap: 10px;
    font-size: 12.5px;
  }
  .per-model .mono {
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  @media (max-width: 640px) {
    .usage li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .usage li .bar {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .per-model {
      grid-column: 1 / -1;
    }
    .usage .per-model li {
      grid-template-columns: 20px minmax(0, 1fr);
    }
    .per-model li small {
      grid-column: 2;
    }
  }
  .bar.total {
    height: 8px;
    margin: 14px 0 0 40px;
  }
  .spend {
    background: var(--color-agent);
  }
  .spend.reached {
    background: var(--color-warn);
  }
  .usage small.over,
  .who .over {
    color: var(--color-warn-text);
  }
  .prices {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 16px;
  }
  .prices legend,
  .prices small {
    grid-column: 1 / -1;
  }
  .add-price {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 12px;
    align-items: center;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .field small {
    color: var(--color-muted);
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
  }
  legend {
    padding: 0 4px;
    font-size: 13px;
    color: var(--color-text);
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  @media (max-width: 860px) {
    .person {
      flex-wrap: wrap;
    }
    .in {
      justify-content: flex-start;
    }
    .acts {
      flex-basis: 100%;
      flex-wrap: wrap;
      margin-left: 30px;
    }
    .usage li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .usage .bar {
      grid-column: 1 / -1;
      grid-row: 2;
    }
  }
  /* Phones: the name takes its own line, chips and actions go below it. */
  @media (max-width: 720px) {
    .chain li {
      display: grid;
      grid-template-columns: auto auto minmax(0, 1fr);
      gap: 8px 12px;
    }
    .chain .who {
      grid-column: 3;
    }
    .two {
      grid-column: 1 / -1;
    }
    .person {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 8px 12px;
    }
    .person > :global(:first-child) {
      grid-column: 1;
      grid-row: 1;
    }
    .who {
      grid-column: 2;
      grid-row: 1;
      align-self: center;
    }
    .in,
    .acts {
      grid-column: 2;
      justify-content: flex-start;
      margin-left: 0;
    }
    .acts {
      grid-column: 1 / -1;
      flex-wrap: wrap;
      gap: 4px 2px;
      margin-left: -10px;
    }
    .acts :global(button),
    .acts :global(a) {
      min-height: 32px;
    }
    .buttons {
      flex-wrap: wrap;
    }
  }
</style>
