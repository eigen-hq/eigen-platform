<script lang="ts">
  // The names of your own that lead to an app: one is its address, the others lead
  // there. A new one works once the domain points here; until then it says what to set.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import FirstIcon from "phosphor-svelte/lib/StarIcon";
  import type { components } from "$lib/api/schema";
  import { Input } from "$lib/components/ui/input";
  import { read, until } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import type { App } from "$lib/say";
  import Copied from "../../parts/Copied.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import More, { type Deed } from "../../parts/More.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import type { Standing } from "../../parts/Stand.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";

  type State = components["schemas"]["DomainState"];
  type Host = { name: string; subdomain: string; domain?: string };
  type Name = { name: string; role: "first" | "leads" | "part"; part?: Host; st?: State };
  let { a, title, sets }: { a: App; title: string; sets: boolean } = $props();
  const apps = read("/v0/apps"), dns = read("/v0/dns");

  const home = location.hostname.replace(/^console\./, "");
  const access = $derived((a.spec as { access?: { subdomain?: string; domain?: string; aliases?: string[]; hosts?: Host[] } }).access ?? {});
  const aliases = $derived(access.aliases ?? []), hosts = $derived(access.hosts ?? []);
  const here = $derived(`${access.subdomain ?? a.name}.${home}`);
  const names = $derived<Name[]>([
    ...(access.domain ? [{ name: access.domain, role: "first" as const, st: a.domain?.name === access.domain ? a.domain : undefined }] : []),
    ...aliases.map((name) => ({ name, role: "leads" as const, st: a.aliases.find((x) => x.name === name) })),
    ...hosts.filter((h) => h.domain).map((h) => ({ name: h.domain!, role: "part" as const, part: h, st: a.hosts.find((s) => s.name === h.name && s.domain?.name === h.domain)?.domain })),
  ]);
  until(apps, () => names.some((n) => n.st?.state !== "Live"));
  const stands = ({ st }: Name): Standing =>
    !st ? { say: "Being set up" } : st.state === "Live" ? { say: "Works" } : st.state === "Issuing" ? (st.message ? { say: "No certificate yet", tone: "bad" } : { say: "Almost there" }) : st.record ? { say: "Points elsewhere", tone: "look" } : { say: "Not possible here", tone: "bad" };
  /** Its records as the platform could set them itself: those in a domain that is connected. */
  const settable = (n: Name) => (dns.value?.records ?? []).filter((r) => r.name === n.name && r.zone && r.state === "add");

  const change = (to: Record<string, unknown>, reason: string) => send("patch", "/v0/apps/{name}", { at: { name: a.name }, body: { patch: { access: to }, reason: `${reason}, from the console` } });

  let typed = $state(""), part = $state("");
  const clean = $derived(typed.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/[/?#].*$/, "").replace(/\.$/, ""));
  const wrong = $derived(
    !clean ? "" : clean === home || clean.endsWith(`.${home}`) ? "That one belongs to the platform. Take a name of a domain of your own." : names.some((n) => n.name === clean) ? "It leads here already." : !/^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$/.test(clean) ? "A name looks like shop.example.com." : "",
  );
  const free = $derived(hosts.filter((h) => !h.domain));
  const add = (at: HTMLElement) => {
    typed = part = "";
    ask(at, {
      title: `A name of your own for ${title}`,
      text: names.length ? `It leads people to ${access.domain ?? here}. The app restarts once for it.` : `It becomes the address of ${title}. ${here} goes on working. The app restarts once for it.`,
      yes: "Use it",
      fields,
      ready: () => !!clean && !wrong,
      does: () => {
        const h = hosts.find((x) => x.name === part);
        const to = h ? { hosts: hosts.map((x) => (x === h ? { ...x, domain: clean } : x)) } : access.domain || aliases.length ? { aliases: [...aliases, clean] } : { domain: clean };
        return carry(() => change(to, `lead ${clean} to ${title}`));
      },
    });
  };
  const deeds = (n: Name): Deed[] => [
    ...(n.role === "leads" && n.st?.state === "Live" ? [{ label: "Make it the address", icon: FirstIcon, does: () => make(() => change({ domain: n.name, aliases: [...(access.domain ? [access.domain] : []), ...aliases.filter((x) => x !== n.name)] }, `make ${n.name} the address of ${title}`)) }] : []),
    {
      label: "Remove",
      icon: DeleteIcon,
      bad: true,
      does: (at) =>
        ask(at, {
          title: `Remove ${n.name}?`,
          text: `Links to it stop working.${n.role === "first" ? ` ${title} is at ${here} again.` : ""}`,
          yes: "Remove",
          bad: true,
          does: () => carry(() => change(n.role === "first" ? { domain: null } : n.role === "leads" ? { aliases: aliases.filter((x) => x !== n.name) } : { hosts: hosts.map((h) => (h === n.part ? without(h) : h)) }, `remove ${n.name} from ${title}`)),
        }),
    },
  ];
  const without = ({ domain: _, ...rest }: Host) => rest;
</script>

{#snippet fields()}
  <Fact label="Name">{#snippet control()}<Input aria-label="Name" placeholder="shop.example.com" bind:value={typed} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} aria-invalid={!!wrong} class="pointer-coarse:h-9" />{#if wrong}<p class="w-full pt-1 text-muted-foreground">{wrong}</p>{/if}{/snippet}</Fact>
  {#if free.length}
    <Fact label="Leads to">{#snippet control()}<Pick label="Leads to" value={part} options={[{ value: "", label: title }, ...free.map((h) => ({ value: h.name, label: `${h.subdomain}.${home}` }))]} onpick={(v) => void (part = v)} />{/snippet}</Fact>
  {/if}
{/snippet}
{#snippet tools()}{#if sets}<Tool label="Use a name of your own" icon={AddIcon} does={add} />{/if}{/snippet}

{#if names.length || sets}
  <Part title="Names of your own" count={names.length} {tools}>
    {#each names as n (n.name)}
      {@const records = [n.st?.record, n.st?.record6].filter((r) => !!r)}
      {@const own = settable(n)}
      <Line text={n.name} stands={stands(n)} more={stands(n).tone ? "" : n.st?.state !== "Live" ? stands(n).say : n.role === "first" ? "Its address" : n.role === "part" ? `${n.part!.subdomain}.${home}` : "Leads there"}>
        {#snippet tools()}{#if sets}<More deeds={deeds(n)} />{/if}{/snippet}
      </Line>
      {#if n.st && n.st.state !== "Live" && (records.length || n.st.message)}
        <div class="flex flex-col gap-1 px-1 pb-2">
          {#if n.st.state === "Waiting" && own.length && sets}
            <p class="text-muted-foreground">The domain does not point here yet. The platform can set that for you.</p>
            <div class="py-1"><Go does={() => make(() => send("post", "/v0/dns/records", { body: { records: own.map((r) => ({ type: r.type, name: r.name })) } }))}>Set it for me</Go></div>
          {:else if n.st.state === "Waiting" && records.length}
            <p class="text-muted-foreground">Set {records.length > 1 ? "these records" : "this record"} where the domain is kept. The rest happens by itself.</p>
            {#each records as r (r.type)}
              <Fact label="Record {r.type}"><Copied label="Copy the name" text={r.name} /><div class="mt-1"><Copied label="Copy what it holds" text={r.value} /></div></Fact>
            {/each}
          {:else if n.st.message}
            <p class="text-muted-foreground">{n.st.message}</p>
          {/if}
        </div>
      {/if}
    {:else}
      <p class="px-1 py-1.5 text-muted-foreground">None yet. It is at {here}.</p>
    {/each}
  </Part>
{/if}
