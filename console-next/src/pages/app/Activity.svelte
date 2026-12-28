<script lang="ts" module>
  import { byWhom, changeStands, changeTitle, taskStands, taskTitle, type App, type Change, type Task, type User } from "$lib/say";
  import type { Standing } from "../../parts/Stand.svelte";

  type Done = { key: string; at: string; title: string; by: string; stands: Standing; href: string; task: boolean };
  /** What was changed in these apps and what agents did for them, the newest first. */
  export function activity(of: App[], name: (a: App) => string, changes: Change[] | undefined, tasks: Task[] | undefined, users: User[] | undefined): Done[] {
    const by = new Map(of.map((a) => [a.name, name(a)]));
    return [
      ...(changes ?? []).flatMap((c): Done[] => {
        const app = by.get(c.app);
        return app === undefined ? [] : [{ key: `change-${c.name}`, at: c.createdAt, title: changeTitle(c, app), by: byWhom(users, c.requester), stands: changeStands(c), href: `/records/changes?open=${encodeURIComponent(c.name)}`, task: false }];
      }),
      ...(tasks ?? []).flatMap((t): Done[] => {
        const app = t.app && by.get(t.app);
        return !app ? [] : [{ key: `task-${t.name}`, at: t.createdAt, title: taskTitle(t, app, users), by: byWhom(users, t.requester), stands: taskStands(t), href: `/agents?open=${encodeURIComponent(t.name)}`, task: true }];
      }),
    ].sort((x, y) => y.at.localeCompare(x.at));
  }
</script>

<script lang="ts">
  import ChangeIcon from "phosphor-svelte/lib/GitCommitIcon";
  import TaskIcon from "phosphor-svelte/lib/ListChecksIcon";
  import { read } from "$lib/api/read.svelte";
  import { beside, when } from "$lib/words";
  import Line from "../../parts/Line.svelte";
  import There from "../../parts/There.svelte";

  let { done }: { done: Done[] } = $props();
  const changes = read("/v0/changes"), tasks = read("/v0/tasks");
</script>

<There of={[changes, tasks]}>
  {#each done as d (d.key)}
    <Line text={d.title} stands={d.stands} more={beside(d.by, when(d.at))} href={d.href}>
      {#snippet mark()}{#if d.task}<TaskIcon class="size-5 text-muted-foreground" />{:else}<ChangeIcon class="size-5 text-muted-foreground" />{/if}{/snippet}
    </Line>
  {:else}
    <p class="flex min-h-8 items-center px-1 text-muted-foreground">Nothing happened yet.</p>
  {/each}
</There>
