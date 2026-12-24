import type { CSSProperties } from "react";

export type NavItem = {
  slug: string;
  label: string;
  color: string;
};

export const navItems: NavItem[] = [
  { slug: "apps", label: "Apps", color: "sapphire" },
  { slug: "automation", label: "Automation", color: "mauve" },
  { slug: "calendar", label: "Calendar", color: "blue" },
  { slug: "grades", label: "Grades", color: "yellow" },
  { slug: "lights", label: "Lights", color: "pink" },
  { slug: "machine", label: "Machine", color: "red" },
  { slug: "mail", label: "Mail", color: "teal" },
  { slug: "moodle", label: "Moodle", color: "sky" },
];

// What the account has set up, as /api/nav reports it. A page that depends on
// a connection only shows in the sidebar once that connection exists; the
// rest are always there.
export type NavState = {
  grades: boolean;
  mail: boolean;
  moodle: boolean;
  machine: boolean;
  lights: boolean;
  automation: boolean;
  apps: boolean;
  // what an admin granted this account; admins have all of them
  features: string[];
};

const conditional: Partial<Record<string, keyof NavState>> = {
  apps: "apps",
  automation: "automation",
  grades: "grades",
  lights: "lights",
  mail: "mail",
  moodle: "moodle",
  machine: "machine",
};

// The page that needs a feature, by the first segment of its path.
const pageFeatures: Record<string, string> = {
  automation: "automation",
  grades: "grades",
  lights: "lights",
  machine: "machine",
  mail: "mail",
  moodle: "moodle",
};

// Without an answer about features nothing is hidden: the API still refuses
// what is not allowed.
export function allows(features: string[] | null, feature: string) {
  return features === null || features.includes(feature);
}

export function featureOfPath(pathname: string) {
  return pageFeatures[pathname.split("/")[1] ?? ""];
}

// Without an answer from the backend every page stays visible, so a slow or
// failed request never hides something the user has.
export function visibleNavItems(state: NavState | null) {
  if (!state) return navItems;

  return navItems.filter((item) => {
    const flag = conditional[item.slug];
    return flag === undefined || state[flag] === true;
  });
}

// Explore is the page for someone without an account: what the server shares
// with everyone. A signed-in user owns those things anyway, so it stays out of
// the sidebar and keeps only its colour here.
export const exploreItem: NavItem = {
  slug: "explore",
  label: "Explore",
  color: "rosewater",
};

export const homeItem: NavItem = {
  slug: "",
  label: "Home",
  color: "mauve",
};

export const settingsItem: NavItem = {
  slug: "settings",
  label: "Settings",
  color: "green",
};

export const adminItem: NavItem = {
  slug: "admin",
  label: "Admin",
  color: "maroon",
};

export const allItems: NavItem[] = [...navItems, exploreItem, settingsItem];

export function eventAccent(color: string, online = false) {
  if (!online) return accentVars(color);

  const shift = color === "teal" ? "lavender" : "teal";
  const mixed = `color-mix(in oklab, var(--ctp-${color}) 50%, var(--ctp-${shift}))`;
  return {
    "--accent": mixed,
    "--accent-fg": `color-mix(in oklab, ${mixed} var(--accent-mix), var(--ui-fg))`,
  } as CSSProperties;
}

export function navColor(slug: string) {
  return allItems.find((item) => item.slug === slug)?.color ?? "mauve";
}

export const accentColors = [
  "rosewater",
  "flamingo",
  "pink",
  "mauve",
  "red",
  "maroon",
  "peach",
  "yellow",
  "green",
  "teal",
  "sky",
  "sapphire",
  "blue",
  "lavender",
];

export function accent(item: NavItem) {
  return accentVars(item.color);
}

// --accent paints surfaces and icons, --accent-fg is the text-safe variant:
// in a light theme the raw accent does not reach 4.5:1, so it is mixed toward --ui-fg
export function accentVars(color: string) {
  return {
    "--accent": `var(--ctp-${color})`,
    "--accent-fg": `color-mix(in oklab, var(--ctp-${color}) var(--accent-mix), var(--ui-fg))`,
  } as CSSProperties;
}
