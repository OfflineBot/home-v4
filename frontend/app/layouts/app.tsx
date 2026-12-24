import { Outlet, redirect } from "react-router";
import type { Route } from "./+types/app";
import { Sidebar } from "../components/sidebar";
import { api } from "../lib/api";
import { featureOfPath, visibleNavItems, type NavState } from "../lib/nav";
import { clearedSession, readSession } from "../lib/session";
import { readSidebarOpen } from "../lib/sidebar";

export async function loader({ request }: Route.LoaderArgs) {
  const cookie = request.headers.get("Cookie");
  const token = await readSession(cookie);

  if (!token) {
    throw redirect("/login");
  }

  const headers = { Authorization: `Bearer ${token}` };
  const [res, navRes] = await Promise.all([
    api("/api/auth/me", { headers }),
    api("/api/nav", { headers }),
  ]);

  if (res.status === 401 || res.status === 403) {
    throw redirect("/login", {
      headers: { "Set-Cookie": await clearedSession() },
    });
  }

  const nav = navRes.ok ? ((await navRes.json().catch(() => null)) as NavState | null) : null;

  // a page an admin has not enabled for this account is not there for it
  const feature = featureOfPath(new URL(request.url).pathname);
  if (feature && nav && !nav.features?.includes(feature)) {
    throw redirect("/");
  }

  return {
    user: res.ok ? await res.json() : null,
    sidebarOpen: readSidebarOpen(cookie),
    nav,
  };
}

// The layout checks access on every navigation, not only on the first load.
export function shouldRevalidate() {
  return true;
}

export default function AppLayout({ loaderData }: Route.ComponentProps) {
  return (
    <div className="flex h-dvh flex-col overflow-hidden px-2 pb-2 md:flex-row md:py-3 md:pr-3 md:pl-0">
      <Sidebar
        defaultOpen={loaderData.sidebarOpen}
        isAdmin={loaderData.user?.is_admin === true}
        items={visibleNavItems(loaderData.nav)}
      />
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <Outlet />
      </div>
    </div>
  );
}
