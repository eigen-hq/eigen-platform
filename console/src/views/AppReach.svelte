<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Flip from "../lib/ui/Flip.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  type App = components["schemas"]["App"];
  // act runs an action and puts what became of it on the page; outcome says
  // what the API made of a change. asking is the page's one request at a time.
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  import { isNew, reachChange, reachRows, type Outbound } from "../lib/reach";
  import { type Proto } from "../lib/ports";

  // online: it reaches websites, onlineAsked a change of that on its way;
  // note is the page's outcome, which names an address the API refused.
  let {
    app,
    admin,
    nodes,
    changes,
    act,
    outcome,
    asking = $bindable(),
    mine,
    online,
    onlineAsked,
    setOnline,
    note = $bindable(),
  }: {
    app: App;
    admin: boolean;
    nodes: components["schemas"]["Node"][];
    changes: Change[];
    act: Act;
    outcome: (c: Change) => { text: string };
    asking: boolean;
    mine: boolean;
    online: boolean;
    onlineAsked: Change | undefined;
    setOnline: (use: boolean) => Promise<void>;
    note: { text: string; bad?: boolean; task?: string } | null;
  } = $props();
  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });

  // What it reaches outside the cell (E-381, E-386, E-419): ports on the
  // internet besides 80 and 443, and devices in the company's network.
  const outbound = $derived((Array.isArray(obj(obj(app.spec).needs).outbound) ? (obj(obj(app.spec).needs).outbound as unknown[]) : []).map(obj) as Outbound[]);
  const machineIPs = $derived(nodes.flatMap((n) => [n.address, ...(n.address6 ? [n.address6] : [])]));
  // Apps reach devices at IPv6 addresses once the cell's machines have
  // IPv6 (E-432, E-435).
  const ipv6 = $derived(nodes.some((n) => n.address6));
  const reach = $derived(reachRows(outbound, machineIPs, app.officeNames ?? []));
  const internet = $derived(reach.find((r) => !r.office));
  // A company app reaches websites unless it says no, an own app only once
  // its owner allowed it (E-491).
  const devices = $derived(reach.filter((r) => r.office));
  const reachAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "outbound" in obj(obj(c.patch).needs)));
  // The devices a change waiting or running would add, shown as asked for.
  const askedDevices = $derived.by(() => {
    const list = obj(obj(reachAsked?.patch).needs).outbound;
    return Array.isArray(list) ? reachRows(list.map(obj) as Outbound[], machineIPs, app.officeNames ?? []).filter((r) => r.office && isNew(r, outbound)) : [];
  });
  // The drawer edits a draft of the whole list, proposed as one change:
  // the patch replaces the list.
  let reachDraft = $state<Outbound[] | null>(null);
  const device = () => ({ purpose: "", address: "", ports: "one" as "one" | "every", port: null as number | null, protocol: "TCP" as Proto });
  let dev = $state(device());
  const picks: [string, string, number][] = [
    ["File server", "Office file server", 445],
    ["Directory (LDAPS)", "Office directory", 636],
    ["Printer", "Office printer", 631],
    ["NFS share", "Office NFS share", 2049],
  ];
  const devEntry = $derived.by((): Outbound | null => {
    const address = dev.address.trim();
    const purpose = dev.purpose.trim();
    if (!address || !purpose || (dev.ports === "one" && !dev.port)) return null;
    return dev.ports === "every" ? { address, port: 0, purpose } : { address, port: dev.port ?? 0, protocol: dev.protocol, purpose };
  });
  const devClash = $derived(!!devEntry && !!reachDraft?.some((o) => o.address === devEntry.address && o.port === devEntry.port && (o.protocol || "TCP") === (devEntry.protocol || "TCP")));
  const reachDrafted = $derived(reachDraft ? reachChange(outbound, reachDraft) : "");
  // The API names the address it refuses first (E-419).
  const refused = $derived(note?.bad && note.text.startsWith("needs.outbound: ") ? note.text.slice(16).split(/[ :]/)[0] : "");
  function editReach() {
    note = null;
    dev = device();
    reachDraft = outbound.map((o) => ({ ...o }));
  }
  function addDevice(e: SubmitEvent) {
    e.preventDefault();
    if (!devEntry || !reachDraft || devClash) return;
    reachDraft = [...reachDraft, devEntry];
    dev = device();
  }
  async function saveReach() {
    if (asking || !reachDraft || !reachDrafted) return;
    asking = true;
    const list = reachDraft;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { outbound: list } }, reason: `${reachDrafted.charAt(0).toUpperCase()}${reachDrafted.slice(1)}, from the console` } }));
      reachDraft = null;
      return outcome(c);
    });
    asking = false;
  }
</script>

<section class="sec" aria-labelledby="h-reach">
  <div class="sec-head">
    <h2 id="h-reach">Outside the cell</h2>
    <span>{app.copyOf ? "nothing" : devices.length ? `${online || internet ? "the internet and " : ""}${plural(devices.length, "device")} in your network` : online || internet ? "the internet" : "nothing"}</span>
    {#if admin && !app.copyOf}
      <span class="end">
        {#if reachAsked}<a class="muted" href={itemPath("/changes", reachAsked.name)}>A change of what it reaches is on its way</a>{:else}<button class="go" onclick={editReach}>Let it reach a device<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
      </span>
    {/if}
  </div>
  {#if app.copyOf}
    <p class="empty plain">A copy reaches nothing outside the cell, so it never touches what {app.copyOf.app} uses.</p>
  {:else}
    <ul class="list ports">
      <li class="port reach">
        <span class="plug"><Icon name="globe" size={16} stroke={2} /></span>
        <span class="txt">
          The internet
          <small>{internet?.entries.some((o) => o.port === 0) ? "Every port, ping included" : internet ? `${online ? "Websites on 80 and 443, and " : "Only "}${internet.line}` : online ? "Websites and services, on ports 80 and 443" : "Closed"}</small>
        </span>
        {#if onlineAsked}
          <span class="where"><a href={itemPath("/changes", onlineAsked.name)}><Tag>Changing</Tag></a></span>
        {:else if mine || admin}
          <Flip on={online} label="Websites and services on the internet" onflip={() => setOnline(!online)} />
        {/if}
        {#if internet}
          <details class="raw">
            <summary>Ports</summary>
            <dl>{#each internet.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        {/if}
      </li>
      {#each devices as r (r.name + r.line)}
        <li class="port reach office" class:warn={!!r.problem}>
          <span class="plug"><Icon name="building" size={16} stroke={2} /></span>
          <span class="txt">{r.name}<small>{r.line}</small></span>
          <span class="where"><Tag>Your network</Tag></span>
          {#if r.problem}<p class="why">{r.problem}</p>{/if}
          <details class="raw">
            <summary>Address and ports</summary>
            <dl>{#each r.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        </li>
      {/each}
      {#each askedDevices as r (r.name + r.line)}
        <li class="port reach office asked">
          <span class="plug"><Icon name="building" size={16} stroke={2} /></span>
          <span class="txt">{r.name}<small>{r.line}</small></span>
          <span class="where"><a href={itemPath("/changes", reachAsked!.name)}><Tag>Asked for</Tag></a></span>
          <details class="raw">
            <summary>Address and ports</summary>
            <dl>{#each r.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        </li>
      {/each}
    </ul>
    {#if !devices.length && !askedDevices.length}
      <p class="quiet-note tip">Nothing in your company's own network, such as a file server or a directory. {admin ? "Let it reach a device, or ask the agent when the app cannot reach one." : "An admin can let it reach one."}</p>
    {/if}
  {/if}
</section>

{#if admin && reachDraft}
  <Drawer title="What {title} reaches" subtitle="Besides websites, {title} reaches only what this list names. The new list is a change: it applies once an admin approves it." onclose={() => (reachDraft = null)}>
    <div class="form">
      {#if reachDraft.length}
        <ul class="list drafted">
          {#each reachRows(reachDraft, machineIPs, app.officeNames ?? []) as r (r.name + r.line)}
            <li class="line" class:refused={!!refused && r.entries.some((o) => o.address === refused)}>
              <span class="plug"><Icon name={r.office ? "building" : "globe"} size={15} stroke={2} /></span>
              <span class="txt">{r.name}<small>{r.line}</small></span>
              {#if isNew(r, outbound)}<Tag>New</Tag>{/if}
              <button class="x" aria-label="Stop reaching {r.name}" onclick={() => (reachDraft = reachDraft!.filter((o) => !r.entries.includes(o)))}><Icon name="x" size={14} stroke={2} /></button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="hint">Websites only, on ports 80 and 443.</p>
      {/if}

      <form class="add" onsubmit={addDevice}>
        <h3>A device in your network</h3>
        <div class="kinds" role="group" aria-label="Kind of device">
          {#each picks as [label, name, port] (label)}
            <button type="button" class="chip" class:on={dev.port === port && dev.ports === "one"} onclick={() => ((dev.port = port), (dev.protocol = "TCP"), (dev.ports = "one"), dev.purpose || (dev.purpose = name))}>{label}<span class="mono">{port}</span></button>
          {/each}
        </div>
        <label class="field">What it is <input bind:value={dev.purpose} maxlength="200" placeholder="Office file server" autocomplete="off" required /></label>
        <label class="field">Address
          <input class="mono" bind:value={dev.address} oninput={() => (dev.address = dev.address.toLowerCase())} placeholder={ipv6 ? "192.168.1.20, fd00::20 or nas.office.lan" : "192.168.1.20 or nas.office.lan"} title={`An ${ipv6 ? "IPv4 or IPv6" : "IPv4"} address, a range such as 192.168.1.0/24, or a full name such as nas.office.lan`} autocomplete="off" spellcheck="false" required pattern={"\\d{1,3}(\\.\\d{1,3}){3}(/\\d{1,2})?|[0-9a-f]*:[0-9a-f:.]*(/\\d{1,3})?|([a-z0-9]([a-z0-9\\-]*[a-z0-9])?\\.)+[a-z][a-z0-9\\-]*"} />
          <small>Its address{ipv6 ? ", IPv4 or IPv6" : ""}, a range such as 192.168.1.0/24 for several devices, or its full name in your network's DNS, such as nas.office.lan: the app follows the name when its address changes. Never the cell's own machines{nodes.length ? ` (${nodes.map((n) => n.address).join(", ")}${ipv6 ? " and their IPv6 addresses" : ""})` : ""}, its internal network or link-local addresses.{ipv6 ? "" : " The cell's machines have no IPv6 address yet, so IPv6 addresses do not work here."}</small>
        </label>
        <span class="field">Ports <Segmented label="Ports" bind:value={dev.ports} options={[["one", "One port"], ["every", "Every port"]]} /></span>
        {#if dev.ports === "one"}
          <div class="pair">
            <label class="field">Port <input class="mono" type="number" min="1" max="65535" required bind:value={dev.port} placeholder="445" /></label>
            <span class="field">Protocol <Segmented label="Protocol" bind:value={dev.protocol} options={[["TCP", "TCP"], ["UDP", "UDP"]]} /></span>
          </div>
        {:else}
          <p class="hint">Every port and protocol, ping included: for a monitor that checks the devices. An admin approves it like any other.</p>
        {/if}
        {#if devEntry}
          <p class="route" aria-live="polite">
            <span>{title}</span>
            <Icon name="arrow" size={13} stroke={2} />
            <span>{devEntry.address}{#if devEntry.port}<b>:{devEntry.port}</b>/{(devEntry.protocol ?? "TCP").toLowerCase()}{:else}<b> every port</b>{/if}</span>
            <span class="muted">{devEntry.purpose}</span>
          </p>
        {/if}
        {#if devClash}<p class="fail" role="alert">The list has {devEntry?.address}{devEntry?.port ? ` on port ${devEntry.port}` : ""} already.</p>{/if}
        <Button type="submit" kind="outline" disabled={!devEntry || devClash}><Icon name="plus" size={14} stroke={2} />Add to the list</Button>
      </form>

      {#if reachDrafted}<p class="hint">This {reachDrafted}.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{refused ? `${note.text.slice(16)}. Take it off the list and propose again.` : note.text}</p>{/if}
      <div class="actions">
        <Button onclick={saveReach} disabled={!reachDrafted || asking}>Propose</Button>
        <Button kind="plain" onclick={() => (reachDraft = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

<style>

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 22px;
    padding: 0 8px;
    border-radius: var(--radius-chip);
    background: var(--color-tile);
    color: var(--color-text);
    font-size: 11.5px;
  }



  .quiet-note {
    margin: 0 0 12px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .quiet-note.tip {
    margin: 10px 0 0;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    min-height: 54px;
    padding: 8px 18px;
  }
  .txt {
    flex: 1 1 140px;
    min-width: 0;
  }
  .txt small {
    display: block;
    font-size: 12px;
    color: var(--color-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .empty.plain {
    padding: 0;
  }
  /* A port: its number on the cell's address, where it leads, how it stands. */
  .port {
    display: grid;
    grid-template-columns: minmax(150px, auto) minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 18px;
    padding: 12px 18px 12px 15px;
    border-left: 3px solid transparent;
  }
  .port.warn {
    border-left-color: var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 45%, transparent);
  }
  .plug {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
  }
  .where {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    justify-self: end;
  }
  .why {
    grid-column: 2 / -1;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .why::first-letter {
    text-transform: uppercase;
  }
  .warn .why {
    color: var(--color-warn-text);
  }
  .raw {
    grid-column: 2 / -1;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .raw summary {
    cursor: pointer;
    width: max-content;
  }
  .raw dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 2px 12px;
    margin: 6px 0 0;
  }
  .raw dd {
    margin: 0;
    font-family: var(--font-mono);
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--color-muted);
  }
  .x {
    display: inline-grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-muted);
  }
  .x:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .drafted,
  .add {
    justify-self: stretch;
  }
  .add {
    display: grid;
    gap: 12px;
    padding: 16px 18px;
    border: 1px dashed var(--color-line-strong);
    border-radius: var(--radius-panel);
  }
  .add h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 500;
  }
  .add > :global(.btn) {
    justify-self: start;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    gap: 12px;
  }
  summary {
    font-size: 13px;
    color: var(--color-text);
    cursor: pointer;
  }
  details[open] summary {
    margin-bottom: 12px;
  }
  .route {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--color-text);
  }
  .route b {
    font-weight: 600;
    color: var(--color-ink);
  }
  /* What the app reaches: an icon, the name a person gave it, its address. */
  .port.reach {
    grid-template-columns: 32px minmax(0, 1fr) auto;
  }
  .reach .plug {
    display: inline-grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
  }
  .reach.office .plug {
    color: var(--color-ink);
  }
  /* It starts with the device's name, which keeps its case. */
  .reach .why::first-letter {
    text-transform: none;
  }
  .drafted .refused {
    box-shadow: inset 3px 0 0 var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 45%, transparent);
  }
  .reach.asked .plug {
    color: var(--color-muted);
    background: none;
    border: 1px dashed var(--color-line-strong);
  }
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .kinds .chip {
    height: 28px;
    border: 1px solid var(--color-line);
    font-size: 12.5px;
    cursor: pointer;
  }
  .kinds .chip:hover {
    border-color: var(--color-line-strong);
  }
  .kinds .chip .mono {
    margin-left: 6px;
    color: var(--color-muted);
  }
  .kinds .chip.on {
    border-color: var(--color-ink);
    color: var(--color-ink);
  }
  @media (max-width: 640px) {
    .port.reach {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .port.reach .raw {
      grid-column: 2 / -1;
    }
    .port.reach .txt {
      grid-row: auto;
      grid-column: 2;
    }
    .port.reach .where {
      grid-row: auto;
      grid-column: 2 / -1;
    }
    .port {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .port .txt {
      grid-row: 2;
      grid-column: 1 / -1;
    }
    .port .where {
      grid-row: 3;
      grid-column: 1 / -1;
      justify-self: start;
    }
    .why {
      grid-column: 1 / -1;
    }
    .port.reach .why {
      grid-column: 2;
    }
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .form {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .form .field {
    justify-self: stretch;
  }
</style>
