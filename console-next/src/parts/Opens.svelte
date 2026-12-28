<script lang="ts">
  // Who opens an app, set right in its row: everyone, or the groups and people one
  // ticks. All at once, once it is right: an app that only half of them opens for a
  // moment helps nobody.
  import MoreIcon from "phosphor-svelte/lib/CaretDownIcon";
  import FindIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";
  import { Button } from "$lib/components/ui/button";
  import { Checkbox } from "$lib/components/ui/checkbox";
  import * as Popover from "$lib/components/ui/popover";
  import type { components } from "$lib/api/schema";
  import { opening, opensTo, type App, type Opens, type User } from "$lib/say";
  import { holds } from "$lib/words";
  import Busy from "./Busy.svelte";

  type S = components["schemas"];
  let { app, says, groups, users, onset }: { app: App; /** Who opens it now, in words. */ says: string; groups: S["Group"][]; users: User[]; onset: (to: S["AccessChange"]) => Promise<unknown> } = $props();
  let open = $state(false), busy = $state(false), find = $state("");
  let to = $state.raw<Opens & { everyone: boolean }>({ groups: [], people: [], everyone: true });
  const start = () => {
    to = { ...opensTo(app, groups), everyone: !app.groups.length };
    find = "";
  };
  const teams = $derived(groups.filter((g) => (!g.platform || app.groups.includes(g.name)) && !g.app && holds(find, g.title)));
  const people = $derived(users.filter((u) => u.active && holds(find, u.name, u.username)).sort((a, b) => a.name.localeCompare(b.name)));
  const none = $derived(!to.everyone && !to.groups.length && !to.people.length);
  const flip = (list: string[], one: string) => (list.includes(one) ? list.filter((x) => x !== one) : [...list, one]);
  async function keep() {
    const call = opening(app, groups, to.everyone ? { groups: [], people: [] } : to);
    open = false;
    if (!call.groups && !call.people) return;
    busy = true;
    await onset(to.everyone ? { groups: [] } : call);
    busy = false;
  }
</script>

{#snippet row(name: string, picked: boolean, onpick: () => void)}
  <label class="flex min-h-8 cursor-pointer items-center gap-2 rounded-md px-1.5 hover:bg-accent pointer-coarse:min-h-9">
    <Checkbox checked={picked} onCheckedChange={onpick} />
    <span class="min-w-0 flex-1 truncate">{name}</span>
  </label>
{/snippet}

<Popover.Root bind:open={() => open, (v) => ((open = v), v && start())}>
  <Popover.Trigger>
    {#snippet child({ props })}
      <Button {...props} variant="ghost" disabled={busy} aria-label="Who opens it: {says}" class="-ml-[11px] h-auto min-h-8 max-w-full py-1.5 text-left font-normal whitespace-normal pointer-coarse:min-h-9">
        {says}{#if busy}<Busy />{:else}<MoreIcon data-icon="inline-end" class="text-muted-foreground" />{/if}
      </Button>
    {/snippet}
  </Popover.Trigger>
  <Popover.Content align="start" class="gap-1 p-1">
    {@render row("Everyone who works here", to.everyone, () => (to = { ...to, everyone: !to.everyone }))}
    <label class="flex h-8 items-center gap-2 px-1.5 pointer-coarse:h-9"><FindIcon class="size-4 shrink-0 text-muted-foreground" /><input bind:value={find} aria-label="Search groups and people" placeholder="Search groups and people…" class="min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground md:text-sm" /></label>
    <div class="max-h-64 overflow-y-auto">
      {#each teams as g (g.name)}
        {@render row(g.title, !to.everyone && to.groups.includes(g.name), () => (to = { everyone: false, people: to.people, groups: flip(to.groups, g.name) }))}
      {/each}
      {#if teams.length && people.length}<div class="mx-1 my-1 h-px bg-border"></div>{/if}
      {#each people as u (u.username)}
        {@render row(u.name, !to.everyone && to.people.includes(u.username), () => (to = { everyone: false, groups: to.groups, people: flip(to.people, u.username) }))}
      {/each}
      {#if !teams.length && !people.length}<p class="px-1.5 py-1.5 text-muted-foreground">Nobody by that name</p>{/if}
    </div>
    <div class="flex items-center gap-2 p-1.5">
      {#if none}<span class="flex-1 text-xs text-muted-foreground">Pick at least one.</span>{/if}
      <Button variant="ghost" class="ml-auto pointer-coarse:h-9" onclick={() => (open = false)}>Cancel</Button>
      <Button class="pointer-coarse:h-9" disabled={none} onclick={keep}>Save</Button>
    </div>
  </Popover.Content>
</Popover.Root>
