<script lang="ts">
  // One address: whose it is or who reads it, the mail programs on it, what it sends.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import DeviceIcon from "phosphor-svelte/lib/DevicesIcon";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import OutIcon from "phosphor-svelte/lib/XIcon";
  import SendIcon from "phosphor-svelte/lib/PaperPlaneTiltIcon";
  import SharedIcon from "phosphor-svelte/lib/TrayIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import type { Box } from "$lib/mail";
  import { admin } from "$lib/rights";
  import { appAt } from "$lib/say";
  import { size, stamp } from "$lib/words";
  import Face from "../../parts/Face.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import More, { type Deed } from "../../parts/More.svelte";
  import Once from "../../parts/Once.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Stand, { type Standing } from "../../parts/Stand.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { once } from "../../shell/once.svelte";
  import { closed, go, router } from "../../shell/router.svelte";
  import Held from "./Held.svelte";
  import Sends from "./Sends.svelte";

  let { b, stands }: { b: Box; stands: Standing } = $props();
  const me = read("/v0/whoami"), mail = read("/v0/mailboxes"), apps = read("/v0/apps"), users = read("/v0/users");
  const sets = $derived(admin(me.value));
  const it = $derived(b.own ?? b.shared);
  const at = $derived({ name: it?.name ?? "" });
  const about = $derived(`mailbox/${b.key}`);
  const leave = (key: string) => router.open === key && go(closed());

  // --- A person's: one password for each phone or program
  let device = $state("");
  const program = (el: HTMLElement) => {
    device = "";
    ask(el, { title: "Where do they read this mail?", text: "Each phone and program gets a password of its own, so that one can be ended alone.", yes: "Make a password", fields, ready: () => !!device.trim(), does: made });
  };
  async function made() {
    const key = about, address = b.address, name = device.trim(), m = mail.value!;
    await carry(async () => {
      const { secret } = await send("post", "/v0/users/{name}/mailbox/passwords", { at, body: { description: name } });
      once(key, { title: `For ${name}`, text: "Enter this in the mail program. The password is shown only now.", lines: [{ label: "name to sign in with", text: address }, { label: "password", text: secret }, { label: "server for incoming mail (IMAP)", text: `${m.host}:${m.imapPort}` }, { label: "server for outgoing mail (SMTP)", text: `${m.host}:${m.smtpPort}` }] });
    });
  }
  const ends = (el: HTMLElement, id: string, name: string) =>
    ask(el, { title: `End the password for ${name || "this program"}?`, text: "Mail no longer arrives there. In the mailbox nothing changes.", yes: "End it", bad: true, does: () => carry(() => send("delete", "/v0/users/{name}/mailbox/passwords/{id}", { at: { ...at, id } })) });

  // --- A shared one: who reads it, and who answers in its name
  const could = $derived((mail.value?.mailboxes ?? []).filter((m) => m.person === "active" && !b.shared?.people.some((p) => p.username === m.name)).map((m) => ({ value: m.name, label: m.description })));
  const others = $derived((mail.value?.mailApps ?? []).filter((a) => !b.shared?.apps.some((x) => x.name === a.name)).map((a) => ({ value: a.name, label: a.title })));
  const person = (username: string, sends: boolean) => send("put", "/v0/shared-mailboxes/{name}/people/{username}", { at: { ...at, username }, body: { sends } });
  const app = (name: string, sends: boolean) => send("put", "/v0/shared-mailboxes/{name}/apps/{app}", { at: { ...at, app: name }, body: { sends } });
  const each = (all: string[], does: (one: string) => Promise<unknown>) => make(async () => { for (const one of all) await does(one); });
  const may = [{ value: "reads", label: "Only reads" }, { value: "sends", label: "Also answers", hint: "In the name of this address." }];

  const deeds = $derived.by((): Deed[] => {
    const key = b.key;
    if (b.own) {
      const first = b.name;
      return [
        ...(users.value?.some((u) => u.username === b.own!.name && u.active) ? [{ label: "Make a new password", icon: AddIcon, does: program }] : []),
        { label: "Share it with others", icon: SharedIcon, does: (el) => ask(el, { title: `Make ${b.address} a shared mailbox?`, text: `All its mail stays and new mail keeps arriving. It is no longer ${first}'s own: their mail programs stop, and only who you add reads it. That cannot be undone.`, yes: "Share it", does: () => carry(() => send("post", "/v0/users/{name}/mailbox/share", { at, body: { description: first } })) }) },
        { label: "Delete the mailbox", icon: DeleteIcon, bad: true, does: (el) => ask(el, { title: `Delete ${b.address}?`, text: "All its mail goes for good, and mail sent to it comes back to the sender. The person keeps their account.", yes: "Delete for good", bad: true, does: async () => (await carry(() => send("delete", "/v0/users/{name}/mailbox", { at })), leave(key)) }) },
      ];
    }
    return [{ label: "Delete the mailbox", icon: DeleteIcon, bad: true, does: (el) => ask(el, { title: `Delete ${b.address}?`, text: "All its mail goes for good, for everyone who reads it, and mail sent to it comes back to the sender.", yes: "Delete for good", bad: true, does: async () => (await carry(() => send("delete", "/v0/shared-mailboxes/{name}", { at })), leave(key)) }) }];
  });
</script>

{#snippet fields()}<Input aria-label="Phone or program" placeholder="Phone, Outlook at the office…" bind:value={device} maxlength={60} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}

<Panel title={b.name}>
  {#snippet mark()}{#if b.own}<Face name={b.name} own={b.own.name === me.value?.username} />{:else if b.shared}<SharedIcon class="size-5" />{:else}<SendIcon class="size-5" />{/if}{/snippet}
  {#key b.key}
    <Once {about} />
    <Held {b} />
    <Fact label="Address" text={b.address} />
    <Fact label="State"><Stand {...stands} /></Fact>
    <Sends {b} />
    {#if it}
      <Fact label="Size" text={size(it.used)} />
      <Fact label="Since" text={stamp(it.created)} />
    {/if}
    {#if b.shared}
      {@const box = b.shared}
      <Part title="Who reads it" count={box.people.length}>
        {#snippet tools()}{#if sets && could.length}<Ticks label="Add people" icon={AddIcon} yes="Add" parts={[could]} onset={(to) => each(to, (n) => person(n, true))} />{/if}{/snippet}
        {#each box.people as p (p.username)}
          <Line text={p.name} more={p.state === "locked" ? "Locked" : p.state === "noMailbox" ? "Has no mailbox" : sets ? undefined : p.sends ? "Also answers" : "Only reads"}>
            {#snippet mark()}<Face name={p.name} own={p.username === me.value?.username} />{/snippet}
            {#snippet tools()}{#if sets}{#if p.state === "reads"}<Pick label="What {p.name} may do" value={p.sends ? "sends" : "reads"} options={may} onpick={(v) => make(() => person(p.username, v === "sends"))} />{/if}<Tool label="Take {p.name} out" icon={OutIcon} does={() => make(() => send("delete", "/v0/shared-mailboxes/{name}/people/{username}", { at: { ...at, username: p.username } }))} />{/if}{/snippet}
          </Line>
        {:else}<p class="px-1 py-1.5 text-muted-foreground">Nobody yet. Mail to it is kept.</p>{/each}
      </Part>
      {#if box.apps.length || (sets && others.length)}
        <Part title="Apps that read along" count={box.apps.length}>
          {#snippet tools()}{#if sets && others.length}<Ticks label="Add apps" icon={AddIcon} yes="Add" parts={[others]} onset={(to) => each(to, (n) => app(n, true))} />{/if}{/snippet}
          {#each box.apps as a (a.name)}
            <Line text={a.title} more={a.state === "noLogin" ? "Cannot sign in yet" : undefined}>
              {#snippet mark()}<Logo names={[a.name]} title={a.title} />{/snippet}
              {#snippet tools()}{#if sets}<Pick label="What {a.title} may do" value={a.sends ? "sends" : "reads"} options={may} onpick={(v) => make(() => app(a.name, v === "sends"))} /><Tool label="Take {a.title} out" icon={OutIcon} does={() => make(() => send("delete", "/v0/shared-mailboxes/{name}/apps/{app}", { at: { ...at, app: a.name } }))} />{/if}{/snippet}
            </Line>
          {:else}<p class="px-1 py-1.5 text-muted-foreground">None. A help desk can answer from here, for example.</p>{/each}
        </Part>
      {/if}
    {:else if b.own}
      {@const box = b.own}
      <Part title="Phones and mail programs" count={box.passwords.length}>
        {#snippet tools()}{#if sets && box.person === "active"}<Tool label="Add a phone or program" icon={AddIcon} does={program} />{/if}{/snippet}
        {#each box.passwords as p (p.id)}
          <Line text={p.description || "No name"} more={stamp(p.created)}>
            {#snippet mark()}<DeviceIcon class="size-5" />{/snippet}
            {#snippet tools()}{#if sets}<Tool label="End the password for {p.description}" icon={OutIcon} does={(el) => ends(el, p.id, p.description)} />{/if}{/snippet}
          </Line>
        {:else}<p class="px-1 py-1.5 text-muted-foreground">None yet. In the company's apps they read it without one.</p>{/each}
      </Part>
      {#if box.apps.length}
        <Part title="Apps that read along" count={box.apps.length}>
          {#each box.apps as a (a.name)}<Line text={a.title} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={[a.name]} title={a.title} />{/snippet}</Line>{/each}
        </Part>
      {/if}
    {/if}
  {/key}
  {#snippet foot()}
    {#if it}<Tool label="Write a mail" icon={MailIcon} href="mailto:{b.address}" />{/if}<Tool label="Copy the address" copies={b.address} />
    {#if sets && it}<span class="ml-auto"><More {deeds} /></span>{/if}
  {/snippet}
</Panel>
