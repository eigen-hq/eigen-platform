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
import AgentIcon from "phosphor-svelte/lib/RobotIcon";
import AppearanceIcon from "phosphor-svelte/lib/PaletteIcon";
import PersonIcon from "phosphor-svelte/lib/UserIcon";
import GroupsIcon from "phosphor-svelte/lib/UsersThreeIcon";
import AssistantIcon from "phosphor-svelte/lib/ChatCircleIcon";
import TalkIcon from "phosphor-svelte/lib/ChatsCircleIcon";
import RoundsIcon from "phosphor-svelte/lib/BinocularsIcon";
import KnowledgeIcon from "phosphor-svelte/lib/LightbulbIcon";
import EntriesIcon from "phosphor-svelte/lib/NotebookIcon";
import MapIcon from "phosphor-svelte/lib/GraphIcon";
import MoveIcon from "phosphor-svelte/lib/TruckIcon";
import OutIcon from "phosphor-svelte/lib/ExportIcon";
import MalwareIcon from "phosphor-svelte/lib/VirusIcon";
import WaysIcon from "phosphor-svelte/lib/ArrowsLeftRightIcon";
import RecordsIcon from "phosphor-svelte/lib/SealCheckIcon";
import PrivacyIcon from "phosphor-svelte/lib/LockIcon";
import AuditIcon from "phosphor-svelte/lib/FileTextIcon";
import UsageIcon from "phosphor-svelte/lib/PulseIcon";
import LogIcon from "phosphor-svelte/lib/ScrollIcon";
import SetupIcon from "phosphor-svelte/lib/WrenchIcon";

/** What the current console does here and this one does not yet, a line each: `soon`, where
 * there is no page so far, `lacks`, where there is one. They stand there (parts/Soon.svelte)
 * and are counted at the place (shell/SideBar.svelte), a dot marks the tab (parts/Dot.svelte).
 * Once a thing is built its line goes, with the last one the mark. */
export type Coming = { soon?: string[]; lacks?: string[] };
type Link = Coming & { href: string; label: string; icon: Component };
/** A place with several lists has one tab for each; the first has the place's own address. */
export type Place = Link & {
  tabs?: (Link & { /** The only roles that may see it; without any, all of them. */ roles?: string[] })[];
  /** Its list stands in a column beside the side bar, what is open has the page (parts/Split.svelte). */
  column?: boolean;
  /** Sides of what is open there that are only to come (parts/Sheet.svelte), by the side's id; for one that is there, what it lacks. */
  sides?: Record<string, Coming & { label?: string; icon?: Component }>;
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
      {
        href: "/agents",
        label: "Agents",
        icon: AgentIcon,
        tabs: [
          {
            href: "/agents",
            label: "Conversations",
            icon: TalkIcon,
            lacks: [
              "Ask an agent anything and read along while it answers",
              "Give it pictures and files",
              "Talk to it, and have its answers read out",
              "Say whether an answer helped",
              "Bring in a person when it gets stuck",
            ],
          },
          {
            href: "/agents/team",
            label: "Team",
            icon: AgentIcon,
            lacks: [
              "What they learned from your decisions, and what they no longer have to ask",
              "What they remember for next time",
              "What they worked on in the last days, and how well it went",
              "Let your own AI assistant do their work",
            ],
          },
          {
            href: "/agents/rounds",
            label: "Rounds",
            icon: RoundsIcon,
            roles: ["admin"],
            soon: ["Set how often an agent looks after everything by itself", "Read the letter it writes afterwards", "See when it comes next"],
          },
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
        sides: {
          data: { lacks: ["Take the database back to any minute", "Let a program outside read the database", "Bring a copy of company data into an app of your own"] },
          backups: { lacks: ["Make a copy of the app from a backup", "See what changed since a backup and bring back single things"] },
          usage: { label: "Usage", icon: UsageIcon, soon: ["Memory, processor and network over time", "How well people could reach it", "What it works together with"] },
          log: { label: "Log", icon: LogIcon, soon: ["Read and search what the app writes down", "See what happened to it last on its machine"] },
          ways: {
            label: "Connections",
            icon: WaysIcon,
            soon: ["Say who reaches it from where, in your own words", "Say what it may connect to outside", "Limit how much one visitor may call and how much it sends"],
          },
          setup: {
            label: "Setup",
            icon: SetupIcon,
            soon: ["Enter keys and passwords it needs", "Change its settings, storage and addresses", "Make a new password for its admin", "Run a changed version of it", "Say what it is for"],
          },
        },
        tabs: [
          { href: "/apps", label: "Company", icon: OrganizationIcon },
          { href: "/apps/personal", label: "Personal", icon: PersonIcon },
          {
            href: "/apps/on-the-way",
            label: "On the way",
            icon: ArrivingIcon,
            lacks: ["Change its settings while it is being set up", "Look at the files it is made of", "Let it go on when a warning was a false alarm"],
          },
          { href: "/apps/removed", label: "Removed", icon: KeptIcon },
        ],
      },
      {
        href: "/catalog",
        label: "Catalog",
        icon: CatalogIcon,
        tabs: [
          { href: "/catalog", label: "For the company", icon: OrganizationIcon, lacks: ["Say what you want to do and find the app for it", "See whether it fits on your machines before you install it"] },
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
          {
            href: "/organization/devices",
            label: "Devices",
            icon: DeviceIcon,
            roles: ["admin", "auditor"],
            lacks: [
              "Add a computer",
              "Lock a lost one, find it again or erase it",
              "Let one in although it is not safe",
              "Set updates, screen lock and Wi-Fi for all of them",
              "Take one out",
            ],
          },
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
          {
            href: "/mail/move",
            label: "Moving in",
            icon: MoveIcon,
            roles: ["admin"],
            soon: ["Move over from Microsoft 365 or Google Workspace", "Bring mail, calendars, contacts and files along", "Choose who moves, and see how far it is", "Switch over on the day you pick"],
          },
        ],
      },
      {
        href: "/knowledge",
        label: "Knowledge",
        icon: KnowledgeIcon,
        tabs: [
          {
            href: "/knowledge",
            label: "Entries",
            icon: EntriesIcon,
            soon: ["Search what your apps and people know", "Write something down and share it with everyone, a group or a person", "Connect what belongs together", "Choose how the search finds things"],
          },
          { href: "/knowledge/map", label: "Map", icon: MapIcon, soon: ["See all entries and how they hang together", "Open one from the picture"] },
        ],
      },
      {
        href: "/ai",
        label: "AI",
        icon: AiIcon,
        tabs: [
          { href: "/ai", label: "Models", icon: ModelsIcon, lacks: ["Let the platform understand speech and read aloud"] },
          { href: "/ai/costs", label: "Costs", icon: CostsIcon, lacks: ["What each agent and app used, by model", "What was spent day by day, and last month"] },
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
        lacks: ["Book another machine where yours are rented", "Set how much booked machines may cost a month", "Set how much room the files of all apps may take"],
        sides: { history: { label: "History", icon: UsageIcon, soon: ["How full and how busy it was over time", "What changed against the time before"] } },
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
          {
            href: "/backups/move",
            label: "Export and move",
            icon: OutIcon,
            roles: ["admin"],
            soon: [
              "Take everything along in one export, once or regularly",
              "Bring in what another platform exported",
              "Move the whole platform to a new server",
              "End the platform and see before what is lost",
            ],
          },
        ],
      },
      {
        href: "/security",
        label: "Security",
        icon: SecurityIcon,
        tabs: [
          { href: "/security", label: "Sign-in", icon: SignInIcon },
          { href: "/security/vulnerabilities", label: "Vulnerabilities", icon: WeakIcon },
          {
            href: "/security/malware",
            label: "Malware",
            icon: MalwareIcon,
            roles: ["admin"],
            soon: [
              "See what was found in files, mail and apps",
              "Release a false alarm or delete what was found",
              "Put an app back on the network after a warning",
              "Hold back the mail of a sender that looks taken over",
              "Turn the scanner on or off",
            ],
          },
          {
            href: "/security/ways",
            label: "Connections",
            icon: WaysIcon,
            roles: ["admin", "auditor"],
            soon: [
              "See who gets in and what leaves the platform, and to which country",
              "See who is locked out right now, and let them in again",
              "Let people sign in to outside services with their account here",
              "See which programs outside may read a database",
              "Check what can be reached from the internet",
            ],
          },
          { href: "/security/rules", label: "Rules", icon: RulesIcon },
        ],
      },
      {
        href: "/records",
        label: "Records",
        icon: RecordsIcon,
        tabs: [
          { href: "/records", label: "Data breaches", icon: BreachIcon },
          { href: "/records/changes", label: "Changes", icon: ChangesIcon, lacks: ["See every single step, who took it and what it did", "Undo what was done with people, groups and access"] },
          {
            href: "/records/privacy",
            label: "Data protection",
            icon: PrivacyIcon,
            roles: ["admin", "auditor"],
            soon: ["See which app keeps whose data, and what for", "Fill in what only you know", "Save the record the authority asks for"],
          },
          {
            href: "/records/audit",
            label: "Audit documents",
            icon: AuditIcon,
            roles: ["admin"],
            soon: ["See what you can prove for a time you pick, and what is still missing", "Save everything for the auditor in one file"],
          },
        ],
      },
    ],
  },
];

/** At the bar's foot, open beside the page one is on: its tabs. */
export const SETTINGS: (Coming & { id: string; label: string; icon: Component; roles?: string[] })[] = [
  { id: "you", label: "Profile", icon: PersonIcon, lacks: ["Get told on your phone what waits for you", "See and forget what agents remember about you", "See what agents promised you", "Switch to another company of yours"] },
  { id: "assistant", label: "Assistant", icon: AssistantIcon, soon: ["Turn on an AI assistant of your own", "Connect Claude, ChatGPT or another one you use", "Give it keys to apps with a sign-in of their own"] },
  { id: "appearance", label: "Appearance", icon: AppearanceIcon },
  { id: "updates", label: "Updates", icon: UpdatesIcon, lacks: ["Install a new version now or later", "Read what a version brings"] },
  {
    id: "company",
    label: "Company",
    icon: OrganizationIcon,
    roles: ["admin"],
    soon: [
      "Change the company's name and language",
      "Send warnings to Slack or another channel as well",
      "Get warned when the whole platform is down",
      "Let support look inside for a while",
      "Say who may run apps of their own and have an assistant",
    ],
  },
];

/** What a place lacks with all that belongs to it; `soon` only where nothing of it is there. */
export function comingAt(p: Place): Coming {
  const all: Coming[] = [...(p.tabs ?? [p]), ...Object.values(p.sides ?? {})], lines = all.flatMap((x) => x.soon ?? x.lacks ?? []);
  return !lines.length ? {} : all.every((x) => x.soon) ? { soon: lines } : { lacks: lines };
}
/** The tab an address is, or the place itself where it has none. */
export const tabOf = (path: string) => placeOf(path)?.tabs?.find((t) => t.href === path) ?? placeOf(path);
/** The place whose page or tab a path is. */
export const placeOf = (path: string) => GROUPS.flatMap((g) => g.places).find((p) => p.href === path || p.tabs?.some((t) => t.href === path));
