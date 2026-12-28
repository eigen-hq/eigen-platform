// The places of the side bar, in its order. A place is one line here: the bar,
// the address and the page's title all come from it.
import type { Component } from "svelte";
import NeedsYouIcon from "phosphor-svelte/lib/BellIcon";
import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
import OrganizationIcon from "phosphor-svelte/lib/BuildingsIcon";
import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
import SettingsIcon from "phosphor-svelte/lib/GearSixIcon";
import MachinesIcon from "phosphor-svelte/lib/HardDrivesIcon";
import SecurityIcon from "phosphor-svelte/lib/ShieldCheckIcon";
import AiIcon from "phosphor-svelte/lib/SparkleIcon";
import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
import CatalogIcon from "phosphor-svelte/lib/StorefrontIcon";

export type Place = { href: string; label: string; icon: Component };
export type Group = { label?: string; places: Place[] };

export const GROUPS: Group[] = [
  // What needs a person: the first thing they see.
  { places: [{ href: "/", label: "Needs you", icon: NeedsYouIcon }] },
  {
    label: "Apps",
    places: [
      { href: "/apps", label: "My apps", icon: AppsIcon },
      { href: "/catalog", label: "Catalog", icon: CatalogIcon },
    ],
  },
  {
    label: "Company",
    places: [
      { href: "/organization", label: "Organization", icon: OrganizationIcon },
      { href: "/mail", label: "Mail and domains", icon: MailIcon },
      { href: "/ai", label: "AI", icon: AiIcon },
    ],
  },
  {
    label: "System",
    places: [
      { href: "/machines", label: "Machines", icon: MachinesIcon },
      { href: "/backups", label: "Backups", icon: BackupsIcon },
      { href: "/security", label: "Security", icon: SecurityIcon },
    ],
  },
];

/** At the bar's foot. */
export const SETTINGS: Place = { href: "/settings", label: "Settings", icon: SettingsIcon };

const all = [...GROUPS.flatMap((g) => g.places), SETTINGS];

/** The place a path lies in, also deeper than its own page. */
export const placeOf = (path: string) => all.find((p) => p.href === path || (p.href !== "/" && path.startsWith(`${p.href}/`)));
