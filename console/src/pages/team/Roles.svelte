<script lang="ts">
  // The console roles as stairs of light (E-552, E-587): the higher the step, the
  // more someone may do here, with the people who stand on it. Everyone
  // else stands on the ground floor with their own apps. A step opens its
  // group.
  import { initials, nameOf, ROLES, type Group, type User } from "../../lib/team";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { groups, people, onpick }: { groups: Group[]; people: User[]; onpick: (group: string) => void } = $props();
  const MAY: Record<string, string> = { "cell-admins": "Decide all", "cell-managers": "Decide for their apps", "cell-auditors": "Read all", "cell-viewers": "See the state" };
  const steps = $derived(
    [...ROLES].reverse().flatMap((r) => {
      const g = groups.find((x) => x.name === r.group);
      return g ? [{ key: r.group, name: `${r.label}s`, may: MAY[r.group]!, us: people.filter((u) => g.members.includes(u.username)) }] : [];
    }),
  );
  const admins = $derived(steps.find((s) => s.key === "cell-admins")?.us.length ?? 0);
  const rest = $derived(people.filter((u) => !ROLES.some((r) => u.groups.includes(r.group))));
</script>

<Section icon="home" title="Console roles" statement={admins === 1 ? "One decides" : `${admins} decide`}>
  <div class="st" style:--n={steps.length + 1}>
    {#snippet step(name: string, may: string, us: User[], i: number, key = "")}
      <svelte:element this={key ? "button" : "div"} type={key ? "button" : undefined} class="sp" role={key ? undefined : "group"} aria-label="{name}: {may}. {us.length ? us.map(nameOf).join(', ') : 'nobody'}" onclick={key ? () => onpick(key) : undefined} style:--i={i}>
        <span class="fs">{#each us.slice(0, 3) as u (u.username)}<i class="fa" title={nameOf(u)} data-i={initials(nameOf(u))}></i>{/each}{#if us.length > 3}<em data-i="+{us.length - 3}"></em>{/if}{#if !us.length}<i class="fa no"><Icon name="plus" size={12} /></i>{/if}</span>
        <span class="bl"><b>{name}</b>{" "}<small>{may}</small></span>
      </svelte:element>
    {/snippet}
    {@render step("Everyone", "Open their apps", rest, 0)}
    {#each steps as s, i (s.key)}{@render step(s.name, s.may, s.us, i + 1, s.key)}{/each}
  </div>
</Section>

<style>
  .st {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    align-items: end;
    gap: 4px;
    margin-top: var(--s5);
  }
  .sp {
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    min-width: 0;
  }
  button.sp {
    cursor: pointer;
  }
  .fs {
    display: flex;
    align-items: center;
  }
  .fs em {
    margin-left: 4px;
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .fa {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .fa + .fa {
    margin-left: -5px;
  }
  .fa.no {
    background: none;
    color: var(--mute);
    box-shadow: none;
  }
  .bl {
    display: grid;
    align-content: start;
    gap: 2px;
    width: 100%;
    height: calc(58px + var(--i) * 34px);
    padding: 10px 6px;
    border-radius: var(--r-md) var(--r-md) 0 0;
    background: linear-gradient(color-mix(in oklch, var(--ink) calc(12% + var(--i) * 5%), transparent), transparent);
    box-shadow: inset 0 2px color-mix(in oklch, var(--ink) calc(30% + var(--i) * 20%), transparent);
    text-align: center;
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(var(--i) * 70ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  :global(:root[data-lv]) .bl {
    --c: color-mix(in oklch, var(--g2) calc(var(--i) / (var(--n) - 1) * 100%), var(--g1));
    background: linear-gradient(color-mix(in oklch, var(--c) calc(18% + var(--i) * 12%), transparent), transparent);
    box-shadow: inset 0 2px var(--c), 0 -6px 18px -8px var(--c);
  }
  button.sp:hover .bl,
  button.sp:focus-visible .bl {
    box-shadow: inset 0 0 0 2px var(--link);
  }
  button.sp:focus-visible {
    outline: 0;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-micro);
    color: var(--t2);
    line-height: 1.25;
  }
</style>
