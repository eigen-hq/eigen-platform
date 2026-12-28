<script lang="ts">
  // Where backups shall go: the main place, or one more for a copy. The platform
  // writes a small file there first, and only when that works does it count.
  import { Input } from "$lib/components/ui/input";
  import type { components } from "$lib/api/schema";
  import { carry, send } from "$lib/api/write";
  import { asked, blank, cities, complete, named, plainHttp, type At, type Kind } from "$lib/backup";
  import Area from "../../parts/Area.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import Pick from "../../parts/Pick.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";

  let p = $state(blank()), more = $state(false);

  export function begin(at: HTMLElement, target: components["schemas"]["BackupTarget"], another: boolean) {
    // What was typed for a try that failed stays, but for its secrets.
    if (another !== more || target[another ? "placeCheck" : "check"]?.state !== "failed") p = blank();
    more = another;
    // A second place at the company that has the first would go with the same account.
    if (another && p.accessKey === "" && /\.your-(objectstorage\.com|storagebox\.de)$/.test(target.host ?? hostOf(target.endpoint))) p.at = "other";
    ask(at, {
      title: another ? "One more place for backups" : target.configured ? "Move the backups" : "Where shall backups go?",
      text: another
        ? "It gets a copy of every backup. At another company it also helps when the first one closes or locks your account."
        : target.configured
          ? "New backups go there once it works. The ones there are stay where they are."
          : "Best away from this server, so a fire or a theft does not take both.",
      yes: another ? "Try it and add it" : "Try it and use it",
      fields,
      ready: () => complete(p),
      does,
    });
  }
  const hostOf = (url = "") => (URL.canParse(url) ? new URL(url).hostname : "");
  async function does() {
    const body = asked(p);
    if (more) {
      await carry(async () => {
        const there = (await send("get", "/v0/backup-target")).places ?? [];
        const { name, title } = named(p, there.map((x) => x.name));
        const { type: _, ...place } = body;
        await send("put", "/v0/backup-places/{name}", { at: { name }, body: { ...place, endpoint: body.endpoint!, accessKey: body.accessKey!, secretKey: body.secretKey!, title } });
      });
    } else await carry(() => send("put", "/v0/backup-target", { body }));
    p.secretKey = p.password = p.privateKey = "";
    go(opened(more ? "trying-more" : "trying"));
  }
  const kinds: { value: Kind; label: string; hint: string }[] = [
    { value: "s3", label: "Cloud storage", hint: "Hetzner Object Storage, or any other that speaks S3." },
    { value: "sftp", label: "Storage Box or server", hint: "A Hetzner Storage Box, or a server one reaches by SSH." },
    { value: "webdav", label: "Nextcloud folder", hint: "Also ownCloud, or a NAS that offers WebDAV." },
    { value: "smb", label: "Network drive", hint: "A NAS or a Windows share in the office." },
  ];
  const other: { value: At; label: string } = { value: "other", label: "Another service" };
  const keepers = $derived<{ value: At; label: string }[]>(p.kind === "s3" ? [...Object.entries(cities).map(([value, city]) => ({ value: value as At, label: `Hetzner in ${city}` })), other] : [{ value: "box", label: "Hetzner Storage Box" }, { value: "other", label: "Another server" }]);
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;
</script>

{#snippet fields()}
  {#if !more}
    <Fact label="Kind">{#snippet control()}<Pick label="Kind" value={p.kind} options={kinds} onpick={(k) => void ((p.kind = k), (p.at = k === "s3" ? "fsn1" : k === "sftp" ? "box" : "other"), (p.address = ""))} />{/snippet}</Fact>
  {/if}
  {#if p.kind === "s3" || p.kind === "sftp"}
    <Fact label="Where">{#snippet control()}<Pick label="Where" value={p.at} options={keepers} onpick={(at) => void (p.at = at)} />{/snippet}</Fact>
  {/if}
  {#if p.kind === "s3"}
    {#if p.at === "other"}
      <Fact label="Address">{#snippet control()}<Input aria-label="Address" type="url" placeholder="https://s3.example.com" bind:value={p.address} {...field} />{/snippet}</Fact>
      <Fact label="Region">{#snippet control()}<Input aria-label="Region" placeholder="Can stay empty" bind:value={p.region} {...field} />{/snippet}</Fact>
    {:else}
      <p class="px-1 py-1.5 text-muted-foreground">Open a project at <a href="https://console.hetzner.com" target="_blank" rel="noreferrer" class="keyed rounded-sm text-foreground underline underline-offset-2">Hetzner</a>, then Security, S3 Credentials, Generate credentials. It shows both keys once.</p>
    {/if}
    <Fact label="Access key">{#snippet control()}<Input aria-label="Access key" bind:value={p.accessKey} {...field} />{/snippet}</Fact>
    <Fact label="Secret key">{#snippet control()}<Input type="password" aria-label="Secret key" bind:value={p.secretKey} {...field} />{/snippet}</Fact>
    <Fact label="Bucket">{#snippet control()}<Input aria-label="Bucket" placeholder="Empty: a new one is made" bind:value={p.bucket} {...field} />{/snippet}</Fact>
  {:else}
    {#if p.at === "other"}
      <Fact label="Address">{#snippet control()}<Input aria-label="Address" placeholder={p.kind === "webdav" ? "https://cloud.example.com/remote.php/dav/files/backup/" : p.kind === "smb" ? "192.168.1.20" : "backup.example.com"} bind:value={p.address} {...field} />{/snippet}</Fact>
    {/if}
    {#if p.kind === "webdav"}
      <Fact label="Made by">{#snippet control()}<Pick label="Made by" value={p.vendor} options={[{ value: "nextcloud", label: "Nextcloud" }, { value: "owncloud", label: "ownCloud" }, { value: "other", label: "Something else" }]} onpick={(v) => void (p.vendor = v)} />{/snippet}</Fact>
    {:else if p.kind === "smb"}
      <Fact label="Share">{#snippet control()}<Input aria-label="Share" placeholder="backups" bind:value={p.share} {...field} />{/snippet}</Fact>
    {/if}
    <Fact label="User">{#snippet control()}<Input aria-label="User" placeholder={p.at === "box" ? "u123456" : ""} bind:value={p.user} {...field} />{/snippet}</Fact>
    {#if p.kind === "sftp"}
      <Fact label="Signs in with">{#snippet control()}<Pick label="Signs in with" value={p.signIn} options={[{ value: "password", label: "A password" }, { value: "key", label: "A key", hint: "Its public half has to be on the server already." }]} onpick={(v) => void (p.signIn = v)} />{/snippet}</Fact>
    {/if}
    {#if p.kind === "sftp" && p.signIn === "key"}
      <Fact label="Private key">{#snippet control()}<Area label="Private key" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" most={20000} exact bind:value={p.privateKey} />{/snippet}</Fact>
    {:else}
      <Fact label="Password">{#snippet control()}<Input type="password" aria-label="Password" bind:value={p.password} {...field} />{/snippet}</Fact>
    {/if}
    {#if p.kind !== "webdav"}
      <Fact label="Port">{#snippet control()}<Input aria-label="Port" inputmode="numeric" placeholder={p.kind === "smb" ? "445" : "22"} maxlength={5} bind:value={p.port} {...field} />{/snippet}</Fact>
    {/if}
    {#if p.kind === "smb"}
      <Fact label="Domain">{#snippet control()}<Input aria-label="Domain" placeholder="Can stay empty" bind:value={p.domain} {...field} />{/snippet}</Fact>
    {/if}
  {/if}
  {#if plainHttp(p)}
    <Fact label="Without encryption">{#snippet control()}<Flip label="Without encryption" on={p.plain} onflip={(on) => void (p.plain = on)} /><p class="w-full text-muted-foreground">The address begins with http. That is fine only inside your own network.</p>{/snippet}</Fact>
  {/if}
  <Fact label="Folder">{#snippet control()}<Input aria-label="Folder" placeholder="Can stay empty" bind:value={p.prefix} {...field} />{/snippet}</Fact>
{/snippet}
