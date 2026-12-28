// The places of the side bar, in its order. A place is one line here: the bar,
// the address and the page's title all come from it.
import type { Component } from "svelte";
import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
import OrganizationIcon from "phosphor-svelte/lib/BuildingsIcon";
import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
import MachinesIcon from "phosphor-svelte/lib/HardDrivesIcon";
import SecurityIcon from "phosphor-svelte/lib/ShieldCheckIcon";
import AiIcon from "phosphor-svelte/lib/SparkleIcon";
import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
import CatalogIcon from "phosphor-svelte/lib/StorefrontIcon";
import ArrivingIcon from "phosphor-svelte/lib/PackageIcon";
import KeptIcon from "phosphor-svelte/lib/ArchiveIcon";
import UpdatesIcon from "phosphor-svelte/lib/ArrowsClockwiseIcon";
import CostsIcon from "phosphor-svelte/lib/CoinsIcon";
import ModelsIcon from "phosphor-svelte/lib/BrainIcon";
import BreachIcon from "phosphor-svelte/lib/WarningIcon";
import WeakIcon from "phosphor-svelte/lib/BugIcon";
import CertificateIcon from "phosphor-svelte/lib/CertificateIcon";
import ChangesIcon from "phosphor-svelte/lib/GitCommitIcon";
import DomainIcon from "phosphor-svelte/lib/GlobeIcon";
import SignInIcon from "phosphor-svelte/lib/KeyIcon";
import RulesIcon from "phosphor-svelte/lib/SlidersHorizontalIcon";
import ProgramsIcon from "phosphor-svelte/lib/AppWindowIcon";
import DeviceIcon from "phosphor-svelte/lib/LaptopIcon";
import AgentIcon from "phosphor-svelte/lib/RobotIcon";
import AppearanceIcon from "phosphor-svelte/lib/PaletteIcon";
import PersonIcon from "phosphor-svelte/lib/UserIcon";
import GroupsIcon from "phosphor-svelte/lib/UsersThreeIcon";
import TalkIcon from "phosphor-svelte/lib/ChatsCircleIcon";
import RecordsIcon from "phosphor-svelte/lib/SealCheckIcon";

type Link = { href: string; label: string; icon: Component };
/** A place with several lists has one tab for each; the first has the place's own address. */
export type Place = Link & {
  tabs?: (Link & { /** The only roles that may see it; without any, all of them. */ roles?: string[] })[];
  /** Its tabs come with what it lists, each at an address under its own: `/catalog/finance`. */
  under?: boolean;
  /** Its list stands in a column beside the side bar, what is open has the page (parts/Split.svelte). */
  column?: boolean;
};
export type Group = { label?: string; places: Place[] };

export const GROUPS: Group[] = [
  {
    places: [
      {
        href: "/apps",
        label: "My apps",
        icon: AppsIcon,
        column: true,
        tabs: [
          { href: "/apps", label: "Company", icon: OrganizationIcon },
          { href: "/apps/personal", label: "Personal", icon: PersonIcon },
          { href: "/apps/on-the-way", label: "On the way", icon: ArrivingIcon },
          { href: "/apps/removed", label: "Removed", icon: KeptIcon },
        ],
      },
      { href: "/catalog", label: "Catalog", icon: CatalogIcon, under: true },
    ],
  },
  {
    label: "Company",
    places: [
      {
        href: "/organization",
        label: "People",
        icon: GroupsIcon,
        tabs: [
          { href: "/organization", label: "Accounts", icon: PersonIcon },
          { href: "/organization/groups", label: "Groups", icon: GroupsIcon },
          { href: "/organization/devices", label: "Devices", icon: DeviceIcon, roles: ["admin", "auditor"] },
          // What runs on their computers themselves; the catalog has what runs here and opens in a browser.
          { href: "/organization/programs", label: "Programs", icon: ProgramsIcon, roles: ["admin"] },
        ],
      },
      {
        href: "/mail",
        label: "Domains and addresses",
        icon: DomainIcon,
        tabs: [
          { href: "/mail", label: "Mailboxes", icon: MailIcon },
          { href: "/mail/domains", label: "Domains", icon: DomainIcon },
          { href: "/mail/certificates", label: "Certificates", icon: CertificateIcon },
        ],
      },
      {
        href: "/ai",
        label: "AI",
        icon: AiIcon,
        tabs: [
          { href: "/ai", label: "Models", icon: ModelsIcon },
          { href: "/ai/costs", label: "Costs", icon: CostsIcon },
        ],
      },
      {
        href: "/agents",
        label: "Agents",
        icon: AgentIcon,
        tabs: [
          { href: "/agents", label: "Conversations", icon: TalkIcon },
          { href: "/agents/team", label: "Team", icon: AgentIcon },
        ],
      },
    ],
  },
  {
    label: "System",
    places: [
      { href: "/machines", label: "Machines", icon: MachinesIcon, column: true },
      {
        href: "/backups",
        label: "Backups",
        icon: BackupsIcon,
        tabs: [
          { href: "/backups", label: "Apps", icon: AppsIcon },
          { href: "/backups/history", label: "History", icon: BackupsIcon },
          { href: "/backups/places", label: "Where they lie", icon: KeptIcon },
          { href: "/backups/rules", label: "Rules", icon: RulesIcon },
        ],
      },
      {
        href: "/security",
        label: "Security",
        icon: SecurityIcon,
        tabs: [
          { href: "/security", label: "Sign-in", icon: SignInIcon },
          { href: "/security/vulnerabilities", label: "Vulnerabilities", icon: WeakIcon },
          { href: "/security/rules", label: "Rules", icon: RulesIcon },
        ],
      },
      {
        href: "/records",
        label: "Records",
        icon: RecordsIcon,
        tabs: [
          { href: "/records", label: "Data breaches", icon: BreachIcon },
          { href: "/records/changes", label: "Changes", icon: ChangesIcon },
        ],
      },
    ],
  },
];

/** Where the console opens: the root shows it too (router.svelte.ts). */
export const START = GROUPS[0]!.places[0]!.href;

/** At the bar's foot, open beside the page one is on: its tabs. */
export const SETTINGS: { id: "you" | "appearance" | "updates"; label: string; icon: Component }[] = [
  { id: "you", label: "Profile", icon: PersonIcon },
  { id: "appearance", label: "Appearance", icon: AppearanceIcon },
  { id: "updates", label: "Updates", icon: UpdatesIcon },
];

/** The place whose page or tab a path is. */
export const placeOf = (path: string) => GROUPS.flatMap((g) => g.places).find((p) => p.href === path || p.tabs?.some((t) => t.href === path) || (p.under && path.startsWith(`${p.href}/`)));
