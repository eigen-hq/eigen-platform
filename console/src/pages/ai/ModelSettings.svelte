<script lang="ts" module>
  export type Tab = "providers" | "cell" | "keys" | "budget";
</script>

<script lang="ts">
  // Models and budgets (E-552), one click deeper on the AI page, for admins:
  // the model providers and how calls go, the models the cell runs, keys
  // from outside, and what each may spend. Each form opens in place.
  import Failure from "../../lib/ui/Failure.svelte";
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { zoneTime } from "../../lib/zone";
  import { plural, quantity } from "../../lib/text";
  import { newest, STALE } from "../../lib/newest";
  import { bytes, obj } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { modelTitle, usageLine } from "../../lib/aimodels";
  import { cheaper, prefill } from "../../lib/prices";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import MailBars from "../../ds/viz/MailBars.svelte";
  import ProviderForm from "./ProviderForm.svelte";
  import { cap, pretty } from "./words";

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

  // apps and groups name what the budget form bounds; tab is where it opens.
  let { admin, apps, groups, tab: start = "providers" }: { admin: boolean; apps: App[]; groups: Group[]; tab?: Tab } = $props();
  // svelte-ignore state_referenced_locally
  let tab = $state<Tab>(start);
  let models = $state<Models | null>(null);
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  let modelsFailed = $state<unknown>("");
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
      modelsFailed = e;
    }
  }
  // The models the cell runs (E-230), each with the apps and agents that ask for it.
  let cellModels = $state<CellModel[] | null>(null);
  let cellModelsFailed = $state<unknown>("");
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
      cellModelsFailed = e;
    }
  }
  // Keys from outside to the cell's models (E-231): the cell keeps only
  // their hashes, so a new key shows once.
  let modelKeys = $state<ModelKey[] | null>(null);
  let modelKeysFailed = $state<unknown>("");
  async function loadModelKeys() {
    try {
      modelKeys = must(await api.GET("/v0/models/keys"));
      modelKeysFailed = "";
    } catch (e) {
      modelKeysFailed = e;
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
  let usageFailed = $state<unknown>("");
  const usageGuard = newest();
  async function loadUsage() {
    try {
      const answer = await usageGuard(api.GET("/v0/models/usage"));
      if (answer === STALE) return;
      usage = must(answer).accounts;
      usageFailed = "";
    } catch (e) {
      usageFailed = e;
    }
  }
  const accountName = (a: string) => (a.startsWith("cell-agent-") ? `${a.slice("cell-agent-".length)} agent` : a.startsWith("client-") ? `${a.slice("client-".length)} key` : a === "cell-api" ? "knowledge search" : a.replace(/^app-/, ""));
  const tokens = (n: number) => n.toLocaleString("en");
  let usageMax = $derived(Math.max(1, ...(usage ?? []).map((a) => a.inputTokens + a.outputTokens)));

  // What the agents may spend on models per month (E-169), and what they
  // spent this month at the prices set now.
  let budget = $state<Budget | null>(null);
  let budgetFailed = $state<unknown>("");
  const budgetGuard = newest();
  async function loadBudget() {
    try {
      const answer = await budgetGuard(api.GET("/v0/models/budget"));
      if (answer === STALE) return;
      budget = must(answer);
      budgetFailed = "";
    } catch (e) {
      budgetFailed = e;
    }
  }
  const money = (n: number) => n.toLocaleString("en", { style: "currency", currency: budget?.currency || "USD", maximumFractionDigits: n !== 0 && Math.abs(n) < 10 ? 2 : 0 });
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
    cellForm = m ? { name: m.name, file: m.file, memory: quantity(m.memory), replicas: m.replicas, storage: quantity(m.storage), known: true } : { name: "", file: "", memory: "8 GB", replicas: 1, storage: "", known: false };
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
  // Where a provider's models run, as people name it.
  const hostOf = (p: { provider: string; baseUrl?: string; name: string }) => (p.provider === "anthropic" ? "Anthropic" : p.provider === "cell" ? "your cell" : p.baseUrl && URL.canParse(p.baseUrl) ? new URL(p.baseUrl).hostname.replace(/^api\./, "") : p.name);
  const day = (iso: string) => new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" });
  type Spend = { name: string; spent: number; cap: number; share: number; reached: boolean; nearly: boolean };
  const spendBars = (rows: Spend[], what: (n: string) => string, stop = "stopped") =>
    rows.map((r) => ({ key: r.name, icon: "ai" as const, label: what(r.name), pct: r.share * 100, num: `${money(r.spent)}${r.cap ? ` of ${money(r.cap)}` : ""}${r.reached ? `, ${stop}` : r.nearly ? ", nearly" : ""}` }));
  const TABS: [Tab, string][] = [["providers", "Providers"], ["cell", "In your cell"], ["keys", "Keys"], ["budget", "Budgets"]];
</script>

{#snippet note(n: { text: string; bad?: boolean } | null)}
  {#if n}<p class="sh-said" class:bad={n.bad} role={n.bad ? "alert" : "status"}>{n.text}</p>{/if}
{/snippet}

{#snippet roomRows(r: Room, asked?: number)}
  <div class="pcard">
    {#each r.machines as m (m.name)}
      <Row icon="server" title={m.name} note="{bytes(m.free)} free of {bytes(m.memory)}" off={!m.open}>
        {#snippet trail()}
          {#if !m.open}<span class="zs off"><i></i>takes no new copies</span>
          {:else if m.copies !== undefined}{#if m.copies}<Ok text={m.copies === 1 ? "fits 1 copy" : `fits ${m.copies} copies`} />{:else}<span class="zs warn"><i></i>no room</span>{/if}{/if}
        {/snippet}
      </Row>
    {:else}
      <Row icon="server" title="Not read yet" note="The machines' memory shows once the operator has read it." />
    {/each}
  </div>
  {#if asked !== undefined && r.copies !== undefined && r.machines.length}
    <small class:bad={r.copies < asked}>{r.copies === 0 ? "No machine has room for a copy now: every copy waits until one has." : r.copies < asked ? `${r.copies} of ${asked} copies fit now; the others wait until a machine has room.` : `${asked === 1 ? "The copy fits" : `All ${asked} copies fit`} now.`}</small>
  {/if}
{/snippet}

<div class="tabs"><Seg label="Models and budgets" options={TABS} bind:value={tab} /></div>

{#if tab === "providers"}
  {#if providerForm}
    <ProviderForm provider={providerForm.provider} first={!models?.providers.length} save={saveProvider} onclose={() => (providerForm = null)} />
  {:else if routingForm}
    {@const f = routingForm}
    <form class="frm" onsubmit={saveRouting}>
      <h3 class="sh-h">How calls go</h3>
      {#if modelsNote?.bad}{@render note(modelsNote)}{/if}
      <label>Tokens per hour<input type="number" min="1" step="1" bind:value={f.tokensPerHour} placeholder="no limit" /><small>for each agent and app on its own</small></label>
      <label>Model for long conversations<input bind:value={f.longModel} list="long-models" placeholder="none: the oldest tool outputs drop" autocomplete="off" /><small>provider/model; takes an agent's conversation past about 100,000 tokens</small></label>
      <datalist id="long-models">{#each models?.providers ?? [] as p (p.name)}<option value={p.provider === "cell" ? p.model : `${p.name}/${p.model}`}></option>{/each}</datalist>
      {#if f.longModel.trim()}
        <label>Tokens it takes<input type="number" min="1" step="1" bind:value={f.longTokens} required placeholder="1000000" /><small>its context window; the conversation is trimmed to it</small></label>
      {/if}
      <div class="acts">
        <button class="b p" disabled={savingModels}>{savingModels ? "Saving …" : "Save"}</button>
        <button type="button" class="b" onclick={() => ((routingForm = null), (modelsNote = null))}>Cancel</button>
      </div>
    </form>
  {:else}
    <p class="sh-p">
      {#if models?.configured}{pretty(models.model ?? "")} answers first, for every agent and app. {models.providers.length > 1 ? "A provider that fails twice in a row pauses a minute, and the next one answers." : "Add a second provider to take over while it fails."}
      {:else if models?.pending}{pretty(models.model ?? "")} is starting. Agent tasks wait until it runs.
      {:else}No model provider yet. Agent tasks wait until one is set.{/if}
    </p>
    {@render note(modelsNote)}
    {#if modelsFailed}<Failure error={modelsFailed} onretry={loadModels} />{/if}
    {#if models?.providers.length}
      <div class="pcard">
        {#each models.providers as p, i (p.name)}
          {@const s = p.provider !== "cell" ? fastFor(p) : undefined}
          <Row title={hostOf(p) === "your cell" ? "Open model in your cell" : hostOf(p)} note="{pretty(p.model)}{p.fast ? `, fast: ${pretty(p.fast)}` : ''} · {i === 0 ? 'answers first' : `takes over from ${hostOf(models.providers[i - 1]!)}`}">
            {#snippet lead()}{#if p.provider === "cell"}<span class="mt neu"><Icon name="server" /></span>{:else}<AppIcon title={hostOf(p)} mark={mark(providerLogo(p))} size={32} />{/if}{/snippet}
            {#snippet trail()}
              <button class="b ic" disabled={i === 0 || savingModels} onclick={() => move(i, -1)} aria-label="Move {p.name} up" title="Earlier in the order"><Icon name="up" size={14} /></button>
              <button class="b ic dn" disabled={i === models!.providers.length - 1 || savingModels} onclick={() => move(i, 1)} aria-label="Move {p.name} down" title="Later in the order"><Icon name="up" size={14} /></button>
              <button class="b" onclick={() => editProvider(p)}>Change</button>
              <button class="b" disabled={savingModels} onclick={() => removeProvider(p.name)}>Remove</button>
            {/snippet}
          </Row>
          {#if s}
            <div class="pline"><span class="small">{pretty(s.name)} is {s.less}, for short, simple work.</span><button class="b" disabled={savingModels} onclick={() => takeFast(p, s.name)}>Use it as the fast one</button></div>
          {/if}
        {/each}
      </div>
    {/if}
    <Ghost title="Add a provider" sub="A provider's key, or an open model that runs in your cell" onclick={() => editProvider()} />
    {#if models?.providers.length}
      <div class="pcard sp">
        <Row icon="sliders" title="How calls go" note="{models.tokensPerHour ? `at most ${tokens(models.tokensPerHour)} tokens an hour each` : 'no limit per hour'} · {models.longContext ? `long conversations go to ${pretty(models.longContext.model)}` : 'long conversations drop their oldest tool output'}">
          {#snippet trail()}<button class="b" onclick={editRouting}>Change</button>{/snippet}
        </Row>
      </div>
    {/if}
    {#if usageFailed}<Failure error={usageFailed} onretry={loadUsage} />{/if}
    {#if usage?.length}
      <h3 class="sh-h">Tokens since the gateway last started</h3>
      <MailBars label="Tokens per account since the gateway last started" rows={usage.map((a) => ({ key: a.account, icon: "ai" as const, label: cap(accountName(a.account)), pct: ((a.inputTokens + a.outputTokens) / usageMax) * 100, num: tokens(a.inputTokens + a.outputTokens) }))} />
      <Tech cells={usage.flatMap((a) => a.models.map((m): [string, string] => [`${cap(accountName(a.account))}, ${modelTitle(m) === m.model ? pretty(m.model) : modelTitle(m)}`, usageLine(m)]))} />
    {/if}
  {/if}
{:else if tab === "cell"}
  {#if cellForm}
    {@const f = cellForm}
    <form class="frm" onsubmit={saveCellModel}>
      <h3 class="sh-h">{f.known ? pretty(f.name) : "Add a model"}</h3>
      <p class="sh-p">The cell downloads the file and serves it. Nothing is refused for lack of hardware: a copy no machine can take waits and says why.</p>
      {#if cellNote?.bad}{@render note(cellNote)}{/if}
      {#if !f.known}<label>Name<input bind:value={f.name} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="qwen" /><small>apps and agents ask for cell-{f.name || "<name>"}</small></label>{/if}
      <label>GGUF file<input type="url" bind:value={f.file} required autocomplete="off" placeholder="https://huggingface.co/<repo>/resolve/<commit>/<file>.gguf" /><small>pinned to a commit</small></label>
      <div class="two">
        <label>Memory per copy<input bind:value={f.memory} required autocomplete="off" placeholder="8 GB" /><small>for the file and its context</small></label>
        <label>Copies<input type="number" min="0" step="1" bind:value={f.replicas} placeholder="1" /><small>each answers one request at a time; 0 stops it</small></label>
      </div>
      {#if formRoom && (f.replicas ?? 1) > 0}
        <div class="fl"><span>Where a copy fits now</span>{@render roomRows(formRoom, f.replicas ?? 1)}</div>
      {/if}
      {#if !f.known}<label>Storage<input bind:value={f.storage} autocomplete="off" placeholder="8 GB" /><small>room for the file; stays as made</small></label>{/if}
      <div class="acts">
        <button class="b p" disabled={savingCell}>{savingCell ? "Saving …" : f.known ? "Save" : "Add"}</button>
        <button type="button" class="b" onclick={() => (cellForm = null)}>Cancel</button>
        {#if f.known && !confirmRemove}<button type="button" class="b" onclick={() => (confirmRemove = true)}>Remove the model</button>{/if}
      </div>
    </form>
    {#if f.known && confirmRemove}
      <div class="cfm"><span>{cellFormUsers.length ? `${cellFormUsers.join(", ")} ask for it; their calls fail until they name another model.` : "No app or agent asks for it."} The downloaded file goes with it.</span><button class="b p" disabled={removingCell} onclick={removeCellModel}>Remove</button><button class="b" onclick={() => (confirmRemove = false)}>Keep</button></div>
    {/if}
  {:else}
    <p class="sh-p">Open models the cell runs itself, for apps and agents that name them. What they read never leaves the cell.</p>
    {@render note(cellNote)}
    {#if cellModelsFailed}<Failure error={cellModelsFailed} onretry={loadCellModels} />{/if}
    {#if cellModels?.length}
      <div class="pcard">
        {#each cellModels as m (m.name)}
          <Row icon="server" title={pretty(m.name)} note="{m.room ?? m.waiting ?? (m.replicas === 0 ? 'stopped' : `${m.ready} of ${plural(m.replicas, 'copy', 'copies')} answering`)} · {quantity(m.memory)} each · {m.search ? 'for the knowledge search' : usedBy(m).length ? `for ${usedBy(m).join(', ')}` : 'unused'}">
            {#snippet trail()}{#if m.search}<a class="lk" href="/knowledge">Knowledge ›</a>{:else}<button class="b" onclick={() => editCellModel(m)}>Change</button>{/if}{/snippet}
          </Row>
        {/each}
      </div>
    {/if}
    <Ghost title="Add a model" sub="By its GGUF file; apps ask for it as cell- and its name" onclick={() => editCellModel()} />
    {#if room?.machines.length}
      <h3 class="sh-h">Memory for copies</h3>
      {@render roomRows(room)}
    {/if}
    {#if cellModels?.length}<Tech cells={cellModels.map((m): [string, string] => [m.model, m.file])} />{/if}
  {/if}
{:else if tab === "keys"}
  <p class="sh-p">For clients beyond the cell, such as an editor on a laptop. Each key reaches the cell's models on its provider key, {models?.tokensPerHour ? `at most ${tokens(models.tokensPerHour)} tokens an hour` : "without a token limit"}, and within its budget when it has one.</p>
  {#if keyNote && keyName === null}{@render note(keyNote)}{/if}
  {#if keyMade}
    {@const k = keyMade}
    <p class="sh-said"><b>The key for {k.name}</b>, shown only now. Copy it into the client.</p>
    <div class="secret"><code>{k.key}</code><button class="b" onclick={() => copy(k.key)}><Icon name="copy" size={14} />{copied || "Copy"}</button><button class="b" onclick={() => (keyMade = null)}>Done</button></div>
    {#if k.anthropicUrl}<Tech cells={[["Anthropic clients", k.anthropicUrl], ["OpenAI-compatible clients", k.openaiUrl ?? ""]]} />{/if}
  {/if}
  {#if modelKeysFailed}<Failure error={modelKeysFailed} onretry={loadModelKeys} />{/if}
  {#if modelKeys?.length}
    <div class="pcard">
      {#each modelKeys as k (k.name)}
        <Row icon="key" title={k.name} note="made by {k.by} on {day(k.created)}{k.stopped ? ', stopped at its budget until next month' : ''}">
          {#snippet trail()}
            {#if confirmKey === k.name}
              <button class="b p rm" disabled={keyBusy} onclick={() => removeModelKey(k.name)}>Remove</button><button class="b" onclick={() => (confirmKey = "")}>Keep</button>
            {:else}
              <button class="b" onclick={() => (confirmKey = k.name)}>Remove</button>
            {/if}
          {/snippet}
        </Row>
      {/each}
    </div>
  {/if}
  {#if keyName !== null}
    <form class="frm" onsubmit={addModelKey}>
      {#if keyNote?.bad}{@render note(keyNote)}{/if}
      <label>What it is for<input bind:value={keyName} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="laptop" /><small>its use shows as the {keyName || "<name>"} key; the cell keeps only its hash</small></label>
      <div class="acts">
        <button class="b p" disabled={keyBusy}>{keyBusy ? "Making …" : "Make"}</button>
        <button type="button" class="b" onclick={() => (keyName = null)}>Cancel</button>
      </div>
    </form>
  {:else}
    <Ghost title="Make a key" sub="A client outside the cell calls its models with it" onclick={() => ((keyName = ""), (keyNote = null))} />
  {/if}
{:else if editingBudget}
  <form class="frm" onsubmit={saveBudget}>
    <h3 class="sh-h">Budgets per month</h3>
    <p class="sh-p">In the cell's time zone. An agent at its budget, or at the one of all, ends its task and new ones wait. An app or a key at its budget is refused within a minute.</p>
    {#if budgetNote?.bad}{@render note(budgetNote)}{/if}
    <div class="two">
      <label>Currency<input bind:value={budgetForm.currency} required minlength="3" maxlength="3" autocomplete="off" /></label>
      <label>All agents together<input type="number" min="0" step="0.01" bind:value={budgetForm.monthly} placeholder="no bound" /><small>the agents' own budgets share it</small></label>
    </div>
    {#if budgetAgents.length}
      <fieldset><legend>Each agent</legend><div class="two">{#each budgetAgents as name (name)}<label>{cap(name)} agent<input type="number" min="0" step="0.01" bind:value={budgetForm.agents[name]} placeholder="no budget of its own" /></label>{/each}</div></fieldset>
    {/if}
    {#if budgetDepartments.length}
      <fieldset><legend>Agents' work for each department</legend><div class="two">{#each budgetDepartments as name (name)}<label>{cap(name)}<input type="number" min="0" step="0.01" bind:value={budgetForm.departments[name]} placeholder="no budget" /></label>{/each}</div></fieldset>
    {/if}
    {#if budgetApps.length}
      <fieldset><legend>Apps, for their own calls</legend><div class="two">{#each budgetApps as name (name)}<label>{apps.find((a) => a.name === name)?.title || name}<input type="number" min="0" step="0.01" bind:value={budgetForm.apps[name]} placeholder="no budget" /></label>{/each}</div></fieldset>
    {/if}
    <div class="two">
      <label>Each person's own apps<input type="number" min="0" step="0.01" bind:value={budgetForm.ownApps} placeholder="closed" /><small>together; empty, their apps cannot use the models</small></label>
      <label>Knowledge search<input type="number" min="0" step="0.01" bind:value={budgetForm.knowledge} placeholder="no budget" /><small>when a provider reads texts for it; at it, the search finds words alone</small></label>
    </div>
    {#if budgetKeys.length}
      <fieldset><legend>Keys from outside</legend><div class="two">{#each budgetKeys as name (name)}<label>{name} key<input type="number" min="0" step="0.01" bind:value={budgetForm.keys[name]} placeholder="no budget" /></label>{/each}</div></fieldset>
    {/if}
    <h3 class="sh-h">Prices per million tokens</h3>
    {#each Object.entries(budgetForm.prices) as [m, p] (m)}
      <!-- Used tokens without a price stop all agents only under the budget of all. -->
      {@const needed = !basePriced(m) && (boundModels.has(m) || (!!budgetForm.monthly && !!budget?.spent.unpriced.includes(m)))}
      <fieldset>
        <legend>{pretty(m)}{m === models?.model ? " (answers first)" : ""}</legend>
        <div class="two">
          <label>Input<input type="number" min="0" step="0.001" bind:value={p.input} required={needed || p.output != null} /></label>
          <label>Output<input type="number" min="0" step="0.001" bind:value={p.output} required={needed || p.input != null} /></label>
        </div>
        {#if prefilled.includes(m)}<small>filled from the price list of this release; check it against your provider</small>
        {:else if m === models?.model}<small>from the provider's price list; cache reads count at the full input price</small>{/if}
      </fieldset>
    {/each}
    <div class="addp">
      <label>Another model<input bind:value={newModel} placeholder="as the provider names it" autocomplete="off" onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); addPrice(); } }} /><small>price it before the cell switches to it</small></label>
      <button type="button" class="b" onclick={addPrice} disabled={!newModel.trim()}>Add a price</button>
    </div>
    <div class="acts">
      <button class="b p" disabled={savingBudget}>{savingBudget ? "Saving …" : "Save"}</button>
      <button type="button" class="b" onclick={() => ((editingBudget = false), (budgetNote = null))}>Cancel</button>
    </div>
  </form>
{:else}
  {@render note(budgetNote)}
  {#if budgetFailed}<Failure error={budgetFailed} onretry={loadBudget} />{/if}
  {#if budget}
    {@const b = budget}
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">This month, at the prices set now</span>
        <span class="ap-z"><span class="zs {allReached ? 'bad' : allNearly ? 'warn' : ''}"><i></i>{money(b.spent.all)}{b.monthly > 0 ? ` of ${money(b.monthly)}` : ""} by the agents</span><span>{allReached ? "reached: their tasks wait" : allNearly ? "nearly used" : b.monthly > 0 ? "within it" : bounded ? "no budget for all together" : "no budget yet"}</span></span>
      </div>
      <!-- Only from a loaded budget: an empty form would replace it. -->
      <span class="ap-a"><button class="b p" disabled={savingBudget} onclick={editBudget}>{bounded ? "Change" : "Set up"}</button></span>
    </div>
    {#if spendRows.length}<h3 class="sh-h">Agents</h3><MailBars label="Spend per agent this month" rows={spendBars(spendRows, (n) => `${cap(n)} agent`, "reached")} />{/if}
    {#if departmentRows.length}<h3 class="sh-h">Their work for departments</h3><MailBars label="Spend on each department's tasks" rows={spendBars(departmentRows, cap, "its tasks wait")} />{/if}
    {#if appRows.length}<h3 class="sh-h">Apps</h3><MailBars label="Spend per app" rows={spendBars(appRows, (n) => apps.find((a) => a.name === n)?.title || n)} />{/if}
    {#if peopleRows.length}<h3 class="sh-h">People's own apps</h3><MailBars label="Spend of each person's own apps" rows={spendBars(peopleRows, (n) => n)} />{/if}
    {#if keyRows.length}<h3 class="sh-h">Keys from outside</h3><MailBars label="Spend per key from outside" rows={spendBars(keyRows, (n) => `${n} key`)} />{/if}
    {#if b.knowledge || b.spent.knowledge}
      <h3 class="sh-h">Knowledge search</h3>
      <MailBars label="Spend of the knowledge search" rows={[{ key: "search", icon: "know", label: "Search", pct: b.knowledge ? Math.min(1, b.spent.knowledge / b.knowledge) * 100 : 0, num: `${b.spent.knowledge > 0 && b.spent.knowledge < 0.01 ? `under ${money(0.01)}` : money(b.spent.knowledge)}${b.knowledge ? ` of ${money(b.knowledge)}` : ""}${b.spent.knowledgeReached ? ", words alone" : ""}` }]} />
    {/if}
    {#if b.spent.unpriced.length}
      <p class="sh-said" class:bad={bounded}>No price for {b.spent.unpriced.map(pretty).join(", ")}: its tokens are not counted{bounded ? ", so agents with a budget wait and keys with a budget stop until it has one" : ""}. Set it under Change.</p>
    {/if}
    <Tech cells={[["Since", `${new Date(b.spent.since).toLocaleDateString("en", { month: "long", day: "numeric", timeZone: b.spent.timeZone })}, ${zoneTime(b.spent.timeZone)}`], ["Currency", b.currency], ...(price && models?.model ? [[`${pretty(models.model)}, per million tokens`, `${money(price.input)} in, ${money(price.output)} out`] as [string, string]] : []), ...Object.entries(b.prices).map(([m, p]): [string, string] => [pretty(m), `${money(p.input)} in, ${money(p.output)} out`])]} />
  {/if}
{/if}

<style>
  .tabs {
    margin-bottom: var(--s4);
  }
  .tabs :global(.seg2) {
    background: var(--bg-page);
    padding: 4px;
    font-size: var(--t-cap);
  }
  .tabs :global(.seg2 button) {
    padding: 4px 12px;
  }
  .bad {
    color: var(--bad);
  }
  .sp {
    margin-top: var(--s3);
  }
  .pline {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    padding: 0 0 8px 44px;
  }
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .b.ic {
    width: 30px;
    padding: 0;
    justify-content: center;
  }
  .b.ic.dn :global(svg) {
    rotate: 180deg;
  }
  .b.rm {
    background: var(--bad);
    color: #fff;
  }
  .fl {
    display: grid;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fl .pcard {
    margin: 0;
  }
  .addp {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  a.lk {
    font-size: var(--t-sm);
  }
  @media (max-width: 720px) {
    .pline {
      padding-left: 0;
    }
  }
</style>
