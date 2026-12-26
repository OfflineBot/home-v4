import type { ReactNode } from "react";
import { Link } from "react-router";
import type { Route } from "./+types/explore";
import { Block, Stack } from "../components/block";
import { Icon } from "../components/icons";
import { primaryButtonClass } from "../components/setting-row";
import { api } from "../lib/api";
import { formatSize } from "../lib/format";
import { releaseLink, type ReleaseFile } from "../components/admin/releases";
import { accentVars } from "../lib/nav";

type Release = {
  version: string;
  build: number;
  name: string;
  path: string;
  size: number;
};

type Listing = {
  files: ReleaseFile[];
  app: Release | null;
};

const empty: Listing = { files: [], app: null };

export function meta() {
  return [{ title: "Explore" }];
}

export async function loader() {
  const res = await api("/api/explore");
  const listing = res.ok ? ((await res.json()) as Listing) : empty;

  return {
    files: listing.files ?? [],
    app: listing.app ?? null,
  };
}

// No session is read here: this is the page for someone without an account,
// and a signed-in visitor gets the same view, which is the point — it is what
// everyone else sees.
function Frame({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-screen overflow-y-auto">
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 p-6">
        <header className="flex items-center gap-3">
          <span className="grid size-6 place-items-center text-ctp-mauve">
            <Icon name="home" className="size-5" />
          </span>
          <span className="text-lg font-semibold text-ctp-mauve">home-v4</span>
          <Link to="/login" className={`${primaryButtonClass} ml-auto`}>
            Sign in
          </Link>
        </header>

        <p className="text-sm text-ui-fg-muted">
          Everything below is open to everyone. No account needed.
        </p>

        {children}
      </div>
    </div>
  );
}

function Count({ value }: { value: number }) {
  return (
    <span className="ml-auto text-xs text-ui-fg-muted tabular-nums">
      {value}
    </span>
  );
}

function Nothing({ message }: { message: string }) {
  return <p className="text-sm text-ui-fg-muted">{message}</p>;
}

export default function Explore({ loaderData }: Route.ComponentProps) {
  const { files, app } = loaderData;

  return (
    <Frame>
      <Stack>
        {app && (
          <Block title="Android app">
            <div className="flex flex-wrap items-center gap-3">
              <Icon
                name="download"
                className="size-4 shrink-0 text-ui-fg-muted"
              />
              <span className="min-w-0 flex-1">
                <span className="block text-sm text-ui-fg">
                  Version {app.version}
                </span>
                <span className="block text-xs text-ui-fg-muted tabular-nums">
                  {formatSize(app.size)} · installs over the browser
                </span>
              </span>
              <a href={app.path} className={primaryButtonClass + " leading-9"}>
                Download
              </a>
            </div>
          </Block>
        )}

        <Block title="Downloads" status={<Count value={files.length} />}>
          {files.length === 0 ? (
            <Nothing message="Nothing to download yet." />
          ) : (
            <ul className="flex flex-col gap-3">
              {files.map((file) => (
                <li
                  key={file.id}
                  style={accentVars("flamingo")}
                  className="flex items-start gap-3"
                >
                  <Icon
                    name="file"
                    className="mt-0.5 size-4 shrink-0 text-[var(--accent-fg)]"
                  />
                  <div className="min-w-0 flex-1">
                    <a
                      href={releaseLink(file)}
                      className="block truncate text-sm text-ui-fg hover:underline"
                    >
                      {file.name}
                    </a>
                    <p className="truncate text-xs text-ui-fg-muted tabular-nums">
                      {formatSize(file.size)} · {file.downloads} downloads
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Block>
      </Stack>
    </Frame>
  );
}
