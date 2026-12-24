import type { Route } from "./+types/apps";
import { Block, Stack } from "../components/block";
import { Icon } from "../components/icons";
import { Page } from "../components/page";
import { primaryButtonClass } from "../components/setting-row";
import { api } from "../lib/api";
import { linkHost, type AppLink } from "../lib/links";
import { formatSize } from "../lib/moodle";
import { accentVars, navColor } from "../lib/nav";
import { requireToken } from "../lib/session";

type Release = {
  version: string;
  name: string;
  path: string;
  size: number;
};

export function meta() {
  return [{ title: "Apps" }];
}

export async function loader({ request }: Route.LoaderArgs) {
  const token = await requireToken(request);
  const headers = { Authorization: `Bearer ${token}` };
  const [linksRes, versionRes, meRes] = await Promise.all([
    api("/api/links", { headers }),
    api("/api/app/version"),
    api("/api/auth/me", { headers }),
  ]);

  const links: AppLink[] = linksRes.ok ? ((await linksRes.json()).links ?? []) : [];
  const release: Release | null = versionRes.ok
    ? ((await versionRes.json()).release ?? null)
    : null;
  const me = meRes.ok ? await meRes.json() : null;

  return { links, release, isAdmin: me?.is_admin === true };
}

export default function Apps({ loaderData }: Route.ComponentProps) {
  const { links, release, isAdmin } = loaderData;

  return (
    <Page title="Apps" icon="apps" color={navColor("apps")}>
      <Stack>
        {links.length === 0 ? (
          <Block>
            <p className="text-sm text-ui-fg-muted">
              No apps linked yet.
              {isAdmin && " Add them on the admin page under “Apps and links”."}
            </p>
          </Block>
        ) : (
          <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {links.map((link) => (
              <li key={link.id} style={accentVars(link.color)}>
                <a
                  href={link.url}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="flex h-full items-start gap-3 rounded-xl border border-ui-border bg-ui-raised p-4 outline-none transition-colors hover:border-[var(--accent)] focus-visible:ring-2 focus-visible:ring-ui-ring motion-reduce:transition-none"
                >
                  <span className="grid size-10 shrink-0 place-items-center rounded-lg bg-[color-mix(in_oklab,var(--accent)_16%,transparent)] text-lg font-semibold text-[var(--accent-fg)]">
                    {link.name.slice(0, 1).toUpperCase()}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-2 text-sm font-medium text-ui-fg">
                      <span className="truncate">{link.name}</span>
                      <Icon name="external" className="size-3.5 shrink-0 text-ui-fg-faint" />
                    </span>
                    {link.description && (
                      <span className="mt-0.5 block text-xs text-ui-fg-muted">
                        {link.description}
                      </span>
                    )}
                    <span className="mt-1 block truncate text-xs text-ui-fg-faint">
                      {linkHost(link.url)}
                    </span>
                  </span>
                </a>
              </li>
            ))}
          </ul>
        )}

        {release && (
          <Block title="Android app">
            <div className="flex flex-wrap items-center gap-3">
              <Icon name="download" className="size-4 shrink-0 text-ui-fg-muted" />
              <span className="min-w-0 flex-1">
                <span className="block text-sm text-ui-fg">Version {release.version}</span>
                <span className="block text-xs text-ui-fg-muted tabular-nums">
                  {formatSize(release.size)}
                </span>
              </span>
              <a href={release.path} className={`${primaryButtonClass} leading-9`}>
                Download
              </a>
            </div>
          </Block>
        )}
      </Stack>
    </Page>
  );
}
