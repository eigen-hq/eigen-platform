<script lang="ts">
  // What a catalog app comes with, from its entry (ds/viz/Kit draws it).
  import type { components } from "../../../lib/api/schema";
  import { mark, type Mark as M } from "../../../lib/logos";
  import { quantity } from "../../../lib/text";
  import Picture, { type Thing } from "../../../ds/viz/Kit.svelte";

  type S = components["schemas"];
  let { e, logo, people, groups, cell }: { e: S["CatalogEntry"]; logo?: M; people: S["User"][]; /** Who may open it; empty: everyone. */ groups: string[]; cell: string } = $props();

  const who = $derived(people.filter((u) => u.active && !u.machine && (!groups.length || u.groups.some((g) => groups.includes(g)))));
  const ENGINE = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  const keeps = $derived<Thing[]>(
    [
      e.database && { icon: "db" as const, mark: mark([e.database === "postgres" ? "postgresql" : e.database]), name: "Database", size: ENGINE[e.database] },
      e.storage && { icon: "files" as const, name: "Files", size: quantity(e.storage) },
      e.bucket && { icon: "cloud" as const, name: "Uploads", size: "grows" },
      e.knowledge && { icon: "know" as const, name: "Knowledge", size: "searchable" },
    ].filter((x) => !!x),
  );
</script>

<Picture
  title={e.title}
  {logo}
  address="{e.subdomain}.{cell}"
  people={who.map((u) => u.name || u.username)}
  who={e.perPerson ? "One each" : groups.length ? groups.join(", ") : "Everyone"}
  open={e.auth === "none"}
  things={keeps}
  copied={keeps.length > 0}
  devices={[...new Set(e.downloads.map((d) => d.platform))]}
/>
