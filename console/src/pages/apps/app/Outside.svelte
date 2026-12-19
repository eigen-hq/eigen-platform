<script lang="ts">
  // What an app reaches outside the cell (E-381, E-386, E-419, E-491):
  // websites on the internet, on or off, and the devices in the company's
  // network it was given, such as a file server. Admins change the list
  // here; the new list is one change, approved like any other.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { obj, open, type Change } from "../../../lib/change";
  import { isNew, reachChange, reachRows, type Outbound } from "../../../lib/reach";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  type App = components["schemas"]["App"];
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  type Proto = "TCP" | "UDP";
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
    note,
  }: {
    app: App;
    admin: boolean;
    nodes: components["schemas"]["Node"][];
    changes: Change[];
    act: Act;
    outcome: (c: Change) => { text: string };
    asking: boolean;
    mine: boolean;
    /** It reaches websites; onlineAsked is a change of that on its way. */
    online: boolean;
    onlineAsked: Change | undefined;
    setOnline: (use: boolean) => Promise<void>;
    /** The page's outcome: it names an address the API refused. */
    note: { text: string; bad?: boolean; task?: string } | null;
  } = $props();
  const title = $derived(app.title || app.name);

  const outbound = $derived((Array.isArray(obj(obj(app.spec).needs).outbound) ? (obj(obj(app.spec).needs).outbound as unknown[]) : []).map(obj) as Outbound[]);
  const machineIPs = $derived(nodes.flatMap((n) => [n.address, ...(n.address6 ? [n.address6] : [])]));
  // Apps reach devices at IPv6 addresses once the cell's machines have IPv6 (E-432, E-435).
  const ipv6 = $derived(nodes.some((n) => n.address6));
  const reach = $derived(reachRows(outbound, machineIPs, app.officeNames ?? []));
  const internet = $derived(reach.find((r) => !r.office));
  const devices = $derived(reach.filter((r) => r.office));
  const reachAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "outbound" in obj(obj(c.patch).needs)));
  const askedDevices = $derived.by(() => {
    const list = obj(obj(reachAsked?.patch).needs).outbound;
    return Array.isArray(list) ? reachRows(list.map(obj) as Outbound[], machineIPs, app.officeNames ?? []).filter((r) => r.office && isNew(r, outbound)) : [];
  });
  // "192.168.1.20, port 445": the ports; the address is one click deeper.
  const portsOf = (line: string) => line.replace(/^.*?, (?=(ports? |every port))/, "").replace(/^./, (x) => x.toUpperCase());

  // The editor holds a draft of the whole list, proposed as one change.
  let draft = $state<Outbound[] | null>(null);
  const device = () => ({ purpose: "", address: "", ports: "one" as "one" | "every", port: null as number | null, protocol: "TCP" as Proto });
  let dev = $state(device());
  const picks: [string, string, number][] = [
    ["File server", "Office file server", 445],
    ["Directory", "Office directory", 636],
    ["Printer", "Office printer", 631],
    ["NFS share", "Office NFS share", 2049],
  ];
  const entry = $derived.by((): Outbound | null => {
    const address = dev.address.trim();
    const purpose = dev.purpose.trim();
    if (!address || !purpose || (dev.ports === "one" && !dev.port)) return null;
    return dev.ports === "every" ? { address, port: 0, purpose } : { address, port: dev.port ?? 0, protocol: dev.protocol, purpose };
  });
  const clash = $derived(!!entry && !!draft?.some((o) => o.address === entry.address && o.port === entry.port && (o.protocol || "TCP") === (entry.protocol || "TCP")));
  const drafted = $derived(draft ? reachChange(outbound, draft) : "");
  // The API names the address it refuses first (E-419).
  const refused = $derived(note?.bad && note.text.startsWith("needs.outbound: ") ? note.text.slice(16).split(/[ :]/)[0] : "");
  function edit() {
    dev = device();
    draft = outbound.map((o) => ({ ...o }));
  }
  function addDevice(e: SubmitEvent) {
    e.preventDefault();
    if (!entry || !draft || clash) return;
    draft = [...draft, entry];
    dev = device();
  }
  async function save() {
    if (asking || !draft || !drafted) return;
    asking = true;
    const list = draft;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app.name } }, body: { patch: { needs: { outbound: list } }, reason: `${drafted.charAt(0).toUpperCase()}${drafted.slice(1)}, from the console` } }));
      draft = null;
      return outcome(c);
    });
    asking = false;
  }
  const net = $derived(internet?.entries.some((o) => o.port === 0) ? "Every port, ping included" : internet ? `${online ? "Websites, and " : "Only "}${internet.line}` : online ? "Websites and services" : "Closed");
</script>

{#if app.copyOf}
  <div class="wires" role="img" aria-label="A copy reaches nothing outside the cell">
    <span class="me"><AppIcon {title} mark={mark(logoKeys(app))} size={40} /></span>
    <div class="ws"><div class="w off"><i></i><span class="to"><Icon name="globe" size={18} /><span><b>Nothing outside</b><small>so it never touches what {app.copyOf.app} uses</small></span></span></div></div>
  </div>
{:else}
  <div class="wires" role="group" aria-label="What {title} may reach outside the cell">
    <span class="me"><AppIcon {title} mark={mark(logoKeys(app))} size={40} /></span>
    <div class="ws">
      <div class="w" class:off={!online && !internet}>
        <i></i>
        <span class="to"><Icon name="globe" size={18} /><span><b>The internet</b>{#if internet}<small>{net}</small>{/if}</span>
          {#if onlineAsked}<a class="lk" href={itemPath("/changes", onlineAsked.name)}>Changing ›</a>
          {:else if mine || admin}<Seg bind:value={() => (online ? "open" : "closed"), (v) => (v === "open") !== online && setOnline(v === "open")} options={[["closed", "Closed"], ["open", "Open"]]} label="Websites and services on the internet" />
          {:else}<small>{online || internet ? "Open" : "Closed"}</small>{/if}
        </span>
      </div>
      {#each devices as r (r.name + r.line)}
        <div class="w" class:lost={r.problem}><i></i><span class="to"><Icon name="lan" size={18} /><span><b>{r.name}</b><small>{r.problem || portsOf(r.line)}</small></span></span></div>
      {/each}
      {#each askedDevices as r (r.name + r.line)}
        <div class="w off"><i></i><span class="to"><Icon name="lan" size={18} /><span><b>{r.name}</b><small>{portsOf(r.line)}</small></span><a class="lk" href={itemPath("/changes", reachAsked!.name)}>Asked for ›</a></span></div>
      {/each}
    </div>
  </div>
  {#if reach.length}<Tech cells={distinct(reach.flatMap((r) => r.detail.map(([k, v]) => [`${r.name}: ${k.toLowerCase()}`, v] as [string, string])))} />{/if}

  {#if admin}
    {#if reachAsked && !draft}<p class="ax-note">A change of what it reaches is on its way.</p>
    {:else if !draft}<div class="ax-acts gap"><button class="b" onclick={edit}><Icon name="plus" size={13} />Let it reach a device</button></div>
    {:else}
      <h3 class="ax-h">The new list</h3>
      <div class="ax-card">
        {#each reachRows(draft, machineIPs, app.officeNames ?? []) as r (r.name + r.line)}
          <Row icon={r.office ? "lan" : "globe"} title={r.name} note="{portsOf(r.line)}{isNew(r, outbound) ? ' · new' : ''}{refused && r.entries.some((o) => o.address === refused) ? ' · refused' : ''}">
            {#snippet trail()}<button class="lk" aria-label="Stop reaching {r.name}" onclick={() => (draft = draft!.filter((o) => !r.entries.includes(o)))}>Remove</button>{/snippet}
          </Row>
        {:else}<p class="ax-note">Websites only.</p>{/each}
      </div>
      <form class="ax-form gap" onsubmit={addDevice}>
        <span class="ax-fl">A device in your network
          <span class="ax-chips">
            {#each picks as [label, name, port] (label)}
              <button type="button" class:on={dev.port === port && dev.ports === "one"} onclick={() => ((dev.port = port), (dev.protocol = "TCP"), (dev.ports = "one"), dev.purpose || (dev.purpose = name))}>{label}</button>
            {/each}
          </span>
        </span>
        <label class="ax-fl">What it is<input bind:value={dev.purpose} maxlength="200" placeholder="Office file server" autocomplete="off" required /></label>
        <label class="ax-fl">Its address or name
          <input bind:value={dev.address} oninput={() => (dev.address = dev.address.toLowerCase())} placeholder={ipv6 ? "192.168.1.20, fd00::20 or nas.office.lan" : "192.168.1.20 or nas.office.lan"} autocomplete="off" spellcheck="false" required pattern={"\\d{1,3}(\\.\\d{1,3}){3}(/\\d{1,2})?|[0-9a-f]*:[0-9a-f:.]*(/\\d{1,3})?|([a-z0-9]([a-z0-9\\-]*[a-z0-9])?\\.)+[a-z][a-z0-9\\-]*"} />
          <small>192.168.1.0/24 for several devices.{ipv6 ? "" : " IPv6 once the cell's machines have one."}</small>
        </label>
        <span class="ax-fl">Ports
          <span class="ax-chips">
            <button type="button" class:on={dev.ports === "one"} onclick={() => (dev.ports = "one")}>One port</button>
            <button type="button" class:on={dev.ports === "every"} onclick={() => (dev.ports = "every")}>Every port</button>
          </span>
        </span>
        {#if dev.ports === "one"}
          <div class="ax-two">
            <label class="ax-fl">Port<input type="number" min="1" max="65535" required bind:value={dev.port} placeholder="445" /></label>
            <span class="ax-fl">Protocol<span class="ax-chips">{#each ["TCP", "UDP"] as const as p (p)}<button type="button" class:on={dev.protocol === p} onclick={() => (dev.protocol = p)}>{p}</button>{/each}</span></span>
          </div>
        {:else}<p class="ax-note">Every port and protocol, ping included.</p>{/if}
        {#if clash}<p class="ax-note bad" role="alert">The list has {entry?.address}{entry?.port ? ` on port ${entry.port}` : ""} already.</p>{/if}
        <div class="ax-acts"><button class="b" type="submit" disabled={!entry || clash}><Icon name="plus" size={13} />Add to the list</button></div>
      </form>
      {#if drafted}<p class="ax-note">This {drafted}. It applies once an admin approves it.</p>{/if}
      {#if note?.bad}<p class="ax-note bad" role="alert">{refused ? `${note.text.slice(16)}. Take it off the list and propose again.` : note.text}</p>{/if}
      <div class="ax-acts gap">
        <button class="b p" disabled={!drafted || asking} onclick={save}>Propose</button>
        <button class="b" onclick={() => (draft = null)}>Cancel</button>
      </div>
    {/if}
  {/if}
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
  /* The app, and a line to each thing it may reach: drawn, or cut. */
  .wires {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .me {
    position: relative;
    z-index: 1;
  }
  .ws {
    display: grid;
    gap: 8px;
    margin-left: 14px;
    position: relative;
  }
  .ws::before {
    content: "";
    position: absolute;
    left: -14px;
    top: 50%;
    width: 14px;
    border-top: 2px solid var(--ink);
  }
  /* The stem, from the first line to the last. */
  .w::before {
    content: "";
    position: absolute;
    left: 0;
    top: -4px;
    bottom: -4px;
    border-left: 2px solid var(--ink);
  }
  .w:first-child::before {
    top: 50%;
  }
  .w:last-child::before {
    bottom: 50%;
  }
  .w {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    align-items: center;
    position: relative;
  }
  .w > i {
    border-top: 2px solid var(--ink);
    transform-origin: 0 50%;
  }
  @media (prefers-reduced-motion: no-preference) {
    .w > i {
      animation: growx 0.4s var(--ease) both;
    }
  }
  .w.off > i {
    border-top: 2px dashed var(--hl3);
  }
  .w.lost > i {
    border-top: 2px dashed var(--warn);
  }
  .to {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
    min-width: 0;
    min-height: 48px;
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
  }
  .w.off .to {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl);
  }
  .w.off .to > :global(svg),
  .w.off .to b {
    color: var(--mute);
  }
  .to > span {
    display: grid;
    flex: 1 1 96px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .to small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .to > :global(svg) {
    flex: none;
  }
  .to :global(.seg2) {
    background: var(--bg-page);
  }
</style>
