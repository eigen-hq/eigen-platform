<script lang="ts">
  // Another model to think with: from a provider with its key, one that runs in the
  // cell, or a key with which a program elsewhere uses the ones there are.
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, Refused, send } from "$lib/api/write";
  import { amount, costs, run, serviceOf, SERVICES, type Models, type Offered, type Open, type Provider } from "$lib/models";
  import { room, size } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { once } from "../../shell/once.svelte";
  import { go, opened } from "../../shell/router.svelte";

  const models = read("/v0/models"), known = read("/v0/models/open");
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;

  // From a provider. Its key is tried before it is kept.
  let old = $state.raw<Provider>(), from = $state("anthropic"), url = $state(""), key = $state(""), monthly = $state("50");
  let offers = $state.raw<Offered[]>(), model = $state("");
  const service = $derived(SERVICES.find((s) => s.id === from));
  const first = $derived(!old && !models.value?.providers.some((p) => p.provider !== "cell"));
  const base = $derived(service ? service.baseUrl : url.trim());
  const called = $derived.by(() => {
    if (old) return old.name;
    const said = service?.id ?? (URL.canParse(base) ? (new URL(base).hostname.split(".").at(-2) ?? "") : "");
    const name = said.toLowerCase().replace(/[^a-z0-9]+/g, "").replace(/^\d+/, "").slice(0, 20) || "provider";
    const taken = (models.value?.providers ?? []).map((p) => p.name);
    return !taken.includes(name) ? name : `${name}-${[2, 3, 4, 5, 6, 7, 8, 9].find((n) => !taken.includes(`${name}-${n}`))}`;
  });
  export function provider(at: HTMLElement, of?: Provider) {
    [old, from, url, key, monthly, offers, model] = [of, of ? (serviceOf(of)?.id ?? "other") : (SERVICES.find((s) => !models.value?.providers.some((p) => serviceOf(p)?.id === s.id))?.id ?? "other"), of?.baseUrl ?? "", "", "50", undefined, of?.model ?? ""];
    ask(at, {
      title: of ? `A new key for ${service?.title ?? of.name}` : "Connect a provider",
      text: "The key is tried first, and stays here. No agent and no app sees it.",
      yes: of ? "Try it and save" : "Connect",
      fields,
      ready: () => (service ? true : /^https?:\/\/[^\s/]+/.test(url.trim())) && (!!key.trim() || (!old && from === "other")) && (!offers || !!model) && (!first || amount(monthly) !== undefined),
      does: connect,
    });
  }
  async function connect() {
    const kind = old?.provider ?? (from === "anthropic" ? ("anthropic" as const) : ("openai" as const));
    const it = { name: called, provider: kind, baseUrl: old?.baseUrl ?? (base || undefined), apiKey: key.trim() || undefined };
    await carry(async () => {
      let fast = old?.fast;
      if (!old) {
        const o = await send("post", "/v0/models/offered", { body: { ...it, ...(model && { model }) } });
        fast = o.fast;
        if (!model) {
          offers = o.models.filter((m) => m.kind === "chat" || !m.kind).sort((a, b) => a.name.localeCompare(b.name));
          if (!o.usual) throw new Refused({ error: "Which of its models should think?", detail: "It has models of many makers. You can change it at any time." });
          model = o.usual;
        }
      }
      await send("put", "/v0/models", { body: { ...it, model, fast: fast && fast !== model ? fast : undefined, ...(first && { monthly: amount(monthly) }) } });
    });
    key = "";
    if (!old) go(opened(`provider-${it.name}`));
  }

  // One that runs here.
  let pick = $state(""), link = $state("");
  const list = $derived((known.value ?? []).filter((m) => !m.running));
  const now = $derived(list.find((m) => m.name === pick) ?? (pick === "link" ? undefined : (list.find((m) => m.recommended) ?? list[0])));
  const needs = (m: Open) => `${room(m.memory)} of memory, ${size(m.size)} to download${m.copies === 0 ? ". No machine has room now, it waits." : ""}`;
  export function here(at: HTMLElement) {
    [pick, link] = ["", ""];
    ask(at, {
      title: "Run a model of your own",
      text: "No question costs, and nothing leaves. It knows less than a provider's, and without a graphics card an answer takes minutes.",
      yes: "Run it",
      fields: open,
      ready: () => !!now || /^https:\/\/\S+\/\S+/.test(link.trim()),
      does: async () => {
        let name = "";
        await carry(async () => {
          const m = now ?? (await send("get", "/v0/models/open", { query: { link: link.trim() } }))[0];
          if (!m) throw new Refused({ error: "There is no model behind this link", detail: "Copy it from the address bar, on the model's own page." });
          name = (await run(m) as { name?: string }).name ?? m.name;
        });
        go(opened(`here-${name}`));
      },
    });
  }

  // A key for a program elsewhere.
  let program = $state("");
  const slug = $derived(program.trim().toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^[^a-z]+|-+$/g, "").slice(0, 40));
  export function outside(at: HTMLElement) {
    program = "";
    ask(at, {
      title: "A key for a program elsewhere",
      text: "Such as an editor on a laptop. With it the program uses the models here, and what it spends counts here.",
      yes: "Make the key",
      fields: naming,
      ready: () => !!slug,
      does: async () => {
        await carry(async () => {
          const k = await send("post", "/v0/models/keys", { body: { name: slug } });
          once(`key-${k.name}`, { title: `The key for ${program.trim()}`, text: "Enter it in the program. It is shown only now.", lines: [{ label: "key", text: k.key }, ...(k.anthropicUrl ? [{ label: "address for programs made for Anthropic", text: k.anthropicUrl }] : []), ...(k.openaiUrl ? [{ label: "address for all others", text: k.openaiUrl }] : [])] });
        });
        go(opened(`key-${slug}`));
      },
    });
  }
</script>

{#snippet fields()}
  {#if !old}<Fact label="From">{#snippet control()}<Pick label="From" value={from} options={[...SERVICES.map((s) => ({ value: s.id, label: s.title })), { value: "other", label: "Another one", hint: "Any that speaks as OpenAI's does, also a server of your own." }]} onpick={(v) => void ([from, offers, model] = [v, undefined, ""])} />{/snippet}</Fact>{/if}
  {#if !service && !old}<Fact label="Address">{#snippet control()}<Input type="url" aria-label="Address" placeholder="https://" bind:value={() => url, (v) => ([url, offers, model] = [v, undefined, ""])} maxlength={2000} {...field} />{/snippet}</Fact>{/if}
  {#if service}<p class="px-1 py-1.5 text-muted-foreground"><a class="underline underline-offset-4" href={service.keys} target="_blank" rel="noreferrer">Open {service.title}</a>, sign in, press “{service.press}” and copy the key.</p>{/if}
  <Fact label="Key">{#snippet control()}<Input type="password" aria-label="Key" placeholder={service ? "" : "If it asks for one"} bind:value={key} maxlength={8192} {...field} />{/snippet}</Fact>
  {#if offers}<Fact label="Thinks with">{#snippet control()}<Pick label="Thinks with" value={model} says={model || "Pick one"} options={offers!.map((m) => ({ value: m.name, label: m.name, hint: costs(m) }))} onpick={(v) => void (model = v)} />{/snippet}</Fact>{/if}
  {#if first}<Fact label="At most a month">{#snippet control()}<Input aria-label="At most a month" inputmode="decimal" placeholder="No limit" bind:value={monthly} maxlength={12} {...field} /><p class="w-full pt-1 text-muted-foreground">Then all AI pauses till the next month. You hear of it before.</p>{/snippet}</Fact>{/if}
{/snippet}

{#snippet open()}
  <Fact label="Model">{#snippet control()}<Pick label="Model" value={now?.name ?? "link"} options={[...list.map((m) => ({ value: m.name, label: m.recommended ? `${m.title}, recommended` : m.title, hint: m.says })), { value: "link", label: "Another, by its link" }]} onpick={(v) => void (pick = v)} />{#if now}<p class="w-full pt-1 text-muted-foreground">{needs(now)}</p>{/if}{/snippet}</Fact>
  {#if !now}<Fact label="Link">{#snippet control()}<Input type="url" aria-label="Link" placeholder="https://huggingface.co/" bind:value={link} maxlength={2000} {...field} /><p class="w-full pt-1 text-muted-foreground">To its page or its file. What it needs is worked out. Nobody has tried it here yet.</p>{/snippet}</Fact>{/if}
{/snippet}

{#snippet naming()}<Fact label="For what">{#snippet control()}<Input aria-label="For what" placeholder="Editor on my laptop" bind:value={program} maxlength={40} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>{/snippet}
