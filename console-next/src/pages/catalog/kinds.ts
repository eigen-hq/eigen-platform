// The categories of the catalog, each a tab of it. The catalog says which there are
// and names them in English; one that is not known here stands under its own name.
import type { Component } from "svelte";
import FinanceIcon from "phosphor-svelte/lib/BankIcon";
import CodeIcon from "phosphor-svelte/lib/CodeIcon";
import FilesIcon from "phosphor-svelte/lib/FilesIcon";
import WebIcon from "phosphor-svelte/lib/GlobeIcon";
import CustomersIcon from "phosphor-svelte/lib/HandshakeIcon";
import WorkIcon from "phosphor-svelte/lib/KanbanIcon";
import MarketingIcon from "phosphor-svelte/lib/MegaphoneIcon";
import AssistantIcon from "phosphor-svelte/lib/RobotIcon";
import SecurityIcon from "phosphor-svelte/lib/ShieldCheckIcon";
import OtherIcon from "phosphor-svelte/lib/TagIcon";
import PeopleIcon from "phosphor-svelte/lib/UsersThreeIcon";

const known: Record<string, { label: string; icon: Component }> = {
  "ai-assistant": { label: "AI assistant", icon: AssistantIcon },
  customers: { label: "Customers", icon: CustomersIcon },
  development: { label: "Development", icon: CodeIcon },
  "files-and-documents": { label: "Files and documents", icon: FilesIcon },
  finance: { label: "Finance", icon: FinanceIcon },
  marketing: { label: "Marketing", icon: MarketingIcon },
  people: { label: "People", icon: PeopleIcon },
  security: { label: "Security", icon: SecurityIcon },
  teamwork: { label: "Teamwork", icon: WorkIcon },
  "websites-and-it": { label: "Websites and IT", icon: WebIcon },
};

export function kind(category: string) {
  const id = category.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "");
  return { href: `/catalog/${encodeURIComponent(id)}`, ...(known[id] ?? { label: category, icon: OtherIcon }) };
}
