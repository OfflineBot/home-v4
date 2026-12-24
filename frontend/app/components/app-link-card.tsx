import { Icon } from "./icons";
import { linkHost, type AppLink } from "../lib/links";
import { accentVars } from "../lib/nav";

// One linked app, such as the cloud or the git server. Compact cards sit on
// the dashboard, full ones with description and host on the apps page.
export function AppLinkCard({ link, compact = false }: { link: AppLink; compact?: boolean }) {
  return (
    <a
      href={link.url}
      target="_blank"
      rel="noreferrer noopener"
      style={accentVars(link.color)}
      className={`flex h-full items-center gap-3 rounded-xl border border-ui-border bg-ui-raised outline-none transition-colors hover:border-[var(--accent)] focus-visible:ring-2 focus-visible:ring-ui-ring motion-reduce:transition-none ${
        compact ? "p-3" : "items-start p-4"
      }`}
    >
      <span
        className={`grid shrink-0 place-items-center rounded-lg bg-[color-mix(in_oklab,var(--accent)_16%,transparent)] font-semibold text-[var(--accent-fg)] ${
          compact ? "size-8 text-sm" : "size-10 text-lg"
        }`}
      >
        {link.name.slice(0, 1).toUpperCase()}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2 text-sm font-medium text-ui-fg">
          <span className="truncate">{link.name}</span>
          <Icon name="external" className="size-3.5 shrink-0 text-ui-fg-faint" />
        </span>
        {!compact && link.description && (
          <span className="mt-0.5 block text-xs text-ui-fg-muted">{link.description}</span>
        )}
        <span className="block truncate text-xs text-ui-fg-faint">{linkHost(link.url)}</span>
      </span>
    </a>
  );
}
