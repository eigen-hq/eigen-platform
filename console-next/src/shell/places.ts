// The places of the side bar, in its order. A place is one line here: the bar,
// the address and the page's title all come from it.
import type { Component } from "svelte";
import NeedsYouIcon from "phosphor-svelte/lib/BellIcon";
import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
import OrganizationIcon from "phosphor-svelte/lib/BuildingsIcon";
import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
import MachinesIcon from "phosphor-svelte/lib/HardDrivesIcon";
import SecurityIcon from "phosphor-svelte/lib/ShieldCheckIcon";
import AiIcon from "phosphor-svelte/lib/SparkleIcon";
import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
import CatalogIcon from "phosphor-svelte/lib/StorefrontIcon";
import YesIcon from "phosphor-svelte/lib/CheckCircleIcon";
import LaterIcon from "phosphor-svelte/lib/ClockIcon";
import HandIcon from "phosphor-svelte/lib/HandIcon";
import ArrivingIcon from "phosphor-svelte/lib/PackageIcon";
import UrgentIcon from "phosphor-svelte/lib/WarningCircleIcon";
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
import DeviceIcon from "phosphor-svelte/lib/LaptopIcon";
import TasksIcon from "phosphor-svelte/lib/ListChecksIcon";
import AgentIcon from "phosphor-svelte/lib/RobotIcon";
import AppearanceIcon from "phosphor-svelte/lib/PaletteIcon";
import PersonIcon from "phosphor-svelte/lib/UserIcon";
import GroupsIcon from "phosphor-svelte/lib/UsersThreeIcon";

type Link = { href: string; label: string; icon: Component };
/** A place with several lists has one tab for each; the first has the place's own address. */
export type Place = Link & {
  tabs?: (Link & { /** The only roles that may see it; without any, all of them. */ roles?: string[] })[];
  /** Its list stands in a column beside the side bar, what is open has the page (parts/Split.svelte). */
  column?: boolean;
};
export type Group = { label?: string; places: Place[] };

export const GROUPS: Group[] = [
  // What needs a person: the first thing they see.
  {
    places: [
      {
        href: "/",
        label: "Needs you",
        icon: NeedsYouIcon,
        tabs: [
          { href: "/", label: "All", icon: NeedsYouIcon },
          { href: "/urgent", label: "Urgent", icon: UrgentIcon },
          { href: "/approvals", label: "Approvals", icon: YesIcon },
          { href: "/to-do", label: "To do", icon: HandIcon },
          { href: "/later", label: "Put off", icon: LaterIcon },
        ],
      },
    ],
  },
  {
    label: "Apps",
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
      {
        href: "/catalog",
        label: "Catalog",
        icon: CatalogIcon,
        tabs: [
          { href: "/catalog", label: "For the company", icon: OrganizationIcon },
          { href: "/catalog/computers", label: "For computers", icon: DeviceIcon, roles: ["admin"] },
        ],
      },
    ],
  },
  {
    label: "Company",
    places: [
      {
        href: "/organization",
        label: "Organization",
        icon: OrganizationIcon,
        tabs: [
          { href: "/organization", label: "People", icon: PersonIcon },
          { href: "/organization/groups", label: "Groups", icon: GroupsIcon },
          { href: "/organization/devices", label: "Devices", icon: DeviceIcon, roles: ["admin", "auditor"] },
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
          { href: "/ai", label: "Tasks", icon: TasksIcon },
          { href: "/ai/agents", label: "Agents", icon: AgentIcon },
          { href: "/ai/models", label: "Models", icon: ModelsIcon },
          { href: "/ai/costs", label: "Costs", icon: CostsIcon },
        ],
      },
    ],
  },
  {
    label: "System",
    places: [
      {
        href: "/machines",
        label: "Machines",
        icon: MachinesIcon,
        column: true,
      },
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
          { href: "/security/breaches", label: "Data breaches", icon: BreachIcon },
          { href: "/security/changes", label: "Changes", icon: ChangesIcon },
          { href: "/security/rules", label: "Rules", icon: RulesIcon },
        ],
      },
    ],
  },
];

/** At the bar's foot, open beside the page one is on: its tabs. */
export const SETTINGS = [
  { id: "you", label: "Profile", icon: PersonIcon },
  { id: "appearance", label: "Appearance", icon: AppearanceIcon },
  { id: "updates", label: "Updates", icon: UpdatesIcon },
] as const;

/** The place whose page or tab a path is. */
export const placeOf = (path: string) => GROUPS.flatMap((g) => g.places).find((p) => p.href === path || p.tabs?.some((t) => t.href === path));
