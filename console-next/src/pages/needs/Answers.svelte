<script lang="ts">
  // What waits, as one has to know it before one answers, and the answers one may
  // give. What takes something away or costs money is asked once more.
  import { grid } from "$lib/grid";
  import { Input } from "$lib/components/ui/input";
  import type { components } from "$lib/api/schema";
  import { carry, make, send } from "$lib/api/write";
  import { read } from "$lib/api/read.svelte";
  import { upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Reply from "../../parts/Reply.svelte";
  import { ask } from "../../shell/asked.svelte";
  import Asked from "./Asked.svelte";

  type S = components["schemas"];
  type Answer = S["InboxAction"];
  let { item, ondone }: { item: S["InboxItem"]; /** Told which one it was: it is gone from the inbox by then. */ ondone: (id: string) => void } = $props();
  const tasks = read("/v0/tasks"), changes = read("/v0/changes"), apps = read("/v0/apps");

  // Each has a component of its own, so this one stays the same.
  // svelte-ignore state_referenced_locally
  const { id } = item;
  const done = () => ondone(id);

  // The inbox names the call that gives each answer; these are the ones it knows.
  const calls: Record<string, (at: Record<string, string>, body: never) => Promise<unknown>> = {
    approveChange: (at, body) => send("post", "/v0/changes/{name}/approve", { at, body }),
    rejectChange: (at) => send("post", "/v0/changes/{name}/reject", { at, body: {} }),
    approveProposal: (at, body) => send("post", "/v0/tasks/{name}/proposal/approve", { at, body }),
    replyTask: (at, body) => send("post", "/v0/tasks/{name}/reply", { at, body }),
    answerRight: (at, body) => send("post", "/v0/tasks/{name}/rights/{id}", { at, body }),
    answerTodo: (at, body) => send("post", "/v0/tasks/{name}/todos/{id}/answer", { at, body }),
    decideAlert: (at, body) => send("post", "/v0/alerts/{name}/decide", { at, body }),
    removeLeftover: async (at) => {
      const c = await send("delete", "/v0/leftovers/{name}", { at });
      return c.phase === "WaitingForApproval" && c.mayDecide ? send("post", "/v0/changes/{name}/approve", { at: { name: c.name }, body: { revision: c.revision ?? "" } }) : c;
    },
    releaseMailSender: (at) => send("post", "/v0/mail/senders/{address}/release", { at }),
    lockMailSender: (at) => send("post", "/v0/mail/senders/{address}/lock", { at }),
    updateBreach: (at, body) => send("patch", "/v0/breaches/{id}", { at, body }),
    setModelsBudget: (_, body) => send("put", "/v0/models/budget", { body }),
    setUnderAttack: (at, body) => send("put", "/v0/apps/{name}/under-attack", { at, body }),
    answerMyRequest: (at, body) => send("post", "/v0/me/requests/{id}/messages", { at, body }),
    takeMailAgain: () => send("delete", "/v0/mail/pause"),
    callAppTool: (at, body) => send("post", "/v0/apps/{name}/tools/{tool}", { at, body }),
  };

  const change = $derived(item.kind === "change" ? changes.value?.find((c) => `change:${c.name}` === item.id) : undefined);
  /** What has to be read before the yes, by answer. */
  function warns(a: Answer): { title: string; text: string; yes: string } | undefined {
    if (a.answer === "malicious") return { title: "Disconnect it?", text: "Nobody can open it, and it reaches nothing any more, until you connect it again. Its data stays.", yes: "Disconnect it" };
    if (a.answer === "delete") return { title: "Delete its data?", text: "It goes for good. Its backups stay, so it can come back from the newest one.", yes: "Delete it" };
    if (a.answer === "lock") return { title: "Lock this mailbox?", text: "Its person cannot sign in any more, and the mail that waits is deleted. Unlock them once they have a new password.", yes: "Lock it" };
    if (a.answer === "off") return { title: "Switch the check off?", text: "Whoever opens the app is not checked any more. If the attack goes on, it reaches the app.", yes: "Switch it off" };
    if (a.operation === "setModelsBudget") return { title: `${a.label}?`, text: "AI may then cost up to that much every month. What waits goes on at once.", yes: "Raise it" };
    if (a.answer === "yes" && (item.means || change?.risk === "high")) return { title: `${item.title}?`, text: item.means ?? "This one can do harm, so look at what it does first.", yes: "Yes, do it" };
  }

  let secrets = $state<Record<string, string>>({});
  const wants = $derived(item.actions.find((a) => a.input?.includes("credentials")));
  const proposal = $derived(wants ? tasks.value?.find((t) => t.name === wants.params?.name)?.proposal : undefined);

  function call(a: Answer, more: object = {}) {
    const does = calls[a.operation]!;
    return () => does(a.params ?? {}, { ...a.body, ...more } as never);
  }
  async function give(a: Answer, at: HTMLElement) {
    const run = call(a, a === wants ? { credentials: Object.fromEntries(Object.entries(secrets).filter(([, v]) => v.trim())) } : {});
    const w = warns(a);
    if (w) return ask(at, { ...w, bad: a.operation !== "setModelsBudget", does: () => carry(run).then(done) });
    if (await make(run)) done();
  }
  /** One that is disconnected already is not offered that again. */
  const cut = $derived(!!apps.value?.find((a) => a.name === item.app)?.cutOff);
  const buttons = $derived(item.actions.filter((a) => calls[a.operation] && a.answer !== "reply" && !(cut && a.answer === "malicious")));
  const reply = $derived(item.actions.find((a) => a.answer === "reply"));
</script>

{#if item.actions.some((a) => a.operation === "decideRequest")}
  <Asked id={item.actions[0]?.params?.id ?? item.id.replace(/^request:/, "")} ondone={done} />
{:else}
  {#each item.with ?? [] as w}
    <Fact label={w.name} text={w.value === null || w.value === undefined ? "Nothing" : w.value === true ? "Yes" : w.value === false ? "No" : String(w.value)} />
  {/each}
  {#if item.means}
    <Part title="What a yes means"><p class="px-1 py-1.5">{item.means}</p></Part>
  {/if}
  {#if item.does?.length}
    <Part title="What a yes does" count={item.does.length}>
      <ol {@attach grid} class="flex flex-col gap-1">
        {#each item.does as step, i (i)}
          <li class="flex min-h-8 gap-3 px-1 py-1.5">
            <span class="w-6 shrink-0 text-center font-mono text-xs leading-5 text-muted-foreground">{i + 1}</span>
            <span class="min-w-0 flex-1">{step.says}{#if step.means}<span class="block text-muted-foreground">{step.means}</span>{/if}</span>
          </li>
        {/each}
      </ol>
    </Part>
  {/if}
  {#if item.text}
    <Part title="Word for word"><p class="px-1 py-1.5 whitespace-pre-wrap">{item.text}</p></Part>
  {/if}
  {#if wants && proposal}
    <Notice title="It needs what only you know" text="It is kept safe here, and the agent does not get to see it. What you leave empty stays as it is set now." />
    {#each proposal.credentials as k (k)}
      <Fact label={upper(k.replaceAll("_", " "))}>
        {#snippet control()}<Input type="password" autocomplete="off" aria-label={k} bind:value={() => secrets[k] ?? "", (v) => (secrets[k] = v)} class="max-w-64 pointer-coarse:h-9" />{/snippet}
      </Fact>
    {/each}
  {/if}
  {#if cut && item.kind === "alert"}<Notice title="It is disconnected" text="Nobody opens it, and it reaches nothing. On its own page you connect it again or remove it." />{/if}
  {#if reply}
    <div class="px-1 py-2"><Reply label="Your answer" onsend={async (text) => (await make(call(reply, { text }))) && (done(), true)} /></div>
  {/if}
  {#if item.actions.some((a) => !calls[a.operation])}<Notice title="It cannot be answered here yet" text="Tell an agent or your assistant what you decided, and they do it for you." />{/if}
  {#if buttons.length}
    <div class="flex flex-wrap gap-2 px-1 py-2">
      {#each buttons as a, i (a.label)}
        <Go variant={i ? "outline" : "default"} does={(at) => give(a, at)}>{a.label}</Go>
      {/each}
    </div>
  {/if}
{/if}
