<script lang="ts">
  // What an app on its way needs from a person, right where one looks at it: its
  // start, a yes, an answer, the secrets only they know, or another try.
  import { Checkbox } from "$lib/components/ui/checkbox";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { approve, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { personName, plain, type Deploy } from "$lib/say";
  import { upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Reply from "../../parts/Reply.svelte";

  import { go, opened } from "../../shell/router.svelte";

  let { d, name }: { d: Deploy; name: string } = $props();
  const me = read("/v0/whoami"), users = read("/v0/users"), changes = read("/v0/changes");
  const at = $derived({ name: d.name });
  /** An own app is its owner's to decide; the company's are the admins'. */
  const owner = $derived(d.start?.mode === "personal" ? (d.start.owner ?? d.requester.name) : undefined);
  const mine = $derived(owner ? owner === me.value?.username : admin(me.value));
  const theirs = $derived(owner ? `${personName(users.value, owner)} decides this, it is their own app.` : "Someone who runs the platform decides this.");

  // svelte-ignore state_referenced_locally
  let called = $state(d.proposedName ?? "");
  let whom = $state<"company" | "personal">("company");
  let refused = $state<string[]>([]);
  let secrets = $state<Record<string, string>>({});
  const open = $derived(d.credentials.filter((c) => !c.set));
  const missing = $derived(open.some((c) => !c.optional && !secrets[c.name]));
  const change = $derived(changes.value?.find((c) => c.name === d.change));

  const start = () => make(() => send("post", "/v0/deploys/{name}/start", { at, body: { name: called.trim(), mode: whom } }));
  const allow = () => {
    const keys = d.asks!.map((a) => a.key);
    return make(() => send("post", "/v0/deploys/{name}/allow", { at, body: { allow: keys.filter((k) => !refused.includes(k)), refuse: refused } }));
  };
  const enter = async () => {
    const values = Object.fromEntries(Object.entries(secrets).filter(([, v]) => v));
    if (await make(() => send("put", "/v0/deploys/{name}/credentials", { at, body: { values } }))) secrets = {};
  };
  // The new try is one of its own, and has the page from now on.
  const again = async () => {
    let next = "";
    if (await make(async () => (next = (await send("post", "/v0/deploys/{name}/again", { at, body: {} })).name))) go(opened(next));
  };
</script>

{#if d.stage === "Understood" && !d.start}
  <Notice title="How shall it be set up?" text="It is read and understood. Say what it is called here and who it is for." />
  <Fact label="Its name here">{#snippet control()}<Input bind:value={called} aria-label="Its name here" maxlength={40} class="max-w-64 pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="For whom">{#snippet control()}<Pick label="For whom" value={whom} options={[{ value: "company", label: "The company" }, { value: "personal", label: "Only me", hint: "It runs as your own app, and nobody else opens it." }]} onpick={(to) => void (whom = to)} />{/snippet}</Fact>
  <div class="px-1 py-2"><Go does={start} disabled={!called.trim()}>Set it up</Go></div>
{:else if d.asks?.length}
  <Notice title="It wants to reach further than itself" text={mine ? "What you do not allow it goes without." : theirs} />
  {#each d.asks as a (a.key)}
    <label class={["flex min-h-8 items-start gap-3 px-1 py-1.5", mine && "cursor-pointer"]}>
      <span class="flex w-6 shrink-0 justify-center pt-0.5"><Checkbox disabled={!mine} checked={!refused.includes(a.key)} onCheckedChange={(on) => (refused = on ? refused.filter((k) => k !== a.key) : [...refused, a.key])} /></span>
      <span class="min-w-0 flex-1 wrap-anywhere">{upper(a.text)}</span>
    </label>
  {/each}
  {#if mine}<div class="px-1 py-2 pl-10"><Go does={allow}>{refused.length === d.asks.length ? "Go on without them" : refused.length ? "Allow only these" : "Allow and go on"}</Go></div>{/if}
{:else if d.stage === "WaitingForYou" && open.length}
  <Notice title="It needs what only you know" text={mine ? "What you enter is kept safe here, and nobody can read it again." : theirs} />
  {#if mine}
    {#each open as c (c.name)}
      <Fact label={upper(c.name.replaceAll("_", " ").toLowerCase())}>
        {#snippet control()}
          <Input type="password" autocomplete="off" aria-label={c.name} placeholder={c.optional ? "Can stay empty" : ""} bind:value={() => secrets[c.name] ?? "", (v) => (secrets[c.name] = v)} class="max-w-64 pointer-coarse:h-9" />
          {#if c.description}<p class="w-full py-1 text-muted-foreground">{c.description}</p>{/if}
        {/snippet}
      </Fact>
    {/each}
    <div class="px-1 py-2"><Go does={enter} disabled={missing}>Enter and go on</Go></div>
  {/if}
{:else if d.stage === "WaitingForYou" && d.malware?.open}
  <Notice title="It brings something dangerous" text={plain(d.summary)} bad>
    {#if mine && !d.malware.replacement}<Go does={() => make(() => send("post", "/v0/deploys/{name}/malware/replace", { at }))}>Let an agent replace it</Go>{/if}
  </Notice>
{:else if d.stage === "WaitingForYou" && d.question}
  <Notice title="The agent asks you" text={plain(d.question)} />
  {#if mine && d.task}<div class="px-1 py-2 pl-10"><Reply label="Your answer" onsend={(text) => make(() => send("post", "/v0/tasks/{name}/reply", { at: { name: d.task! }, body: { text } }))} /></div>{/if}
{:else if d.stage === "WaitingForApproval"}
  <Notice title="It is ready" text={change?.mayDecide === false ? theirs : "Everything is prepared and checked. It runs once you install it."}>
    {#if change?.mayDecide}<Go does={() => make(() => approve(change))}>Install it</Go>{/if}
  </Notice>
{:else if d.stage === "Failed"}
  <Notice title="It did not get here" text={plain(d.summary)} bad>
    {#if mine}<Go does={again}>Try again</Go>{/if}
  </Notice>
{/if}
