import { useState } from "react";
import { Link, redirect } from "react-router";
import type { Route } from "./+types/admin";
import { Links } from "../components/admin/links";
import { Releases, type ReleaseFile } from "../components/admin/releases";
import { CreateUserForm, UserDetail } from "../components/admin/user-detail";
import { Badge, Block, ExpandableBlock, Stack, Stat } from "../components/block";
import { Page } from "../components/page";
import {
  buttonClass,
  dangerButtonClass,
  primaryButtonClass,
} from "../components/setting-row";
import {
  useSubmission,
  type ActionResult,
} from "../components/use-submission";
import {
  adminActions,
  adminError,
  formatJoined,
  isAdminIntent,
  toAdminUser,
  type AdminDetail,
  type AdminOverview,
  type AdminUser,
} from "../lib/admin";
import { formatBytes } from "../lib/format";
import type { AppLink } from "../lib/links";
import { api, unreachableStatus } from "../lib/api";
import { navColor } from "../lib/nav";
import { requireToken } from "../lib/session";

export function meta() {
  return [{ title: "Admin" }];
}

export async function loader({ request }: Route.LoaderArgs) {
  const token = await requireToken(request);
  const headers = { Authorization: `Bearer ${token}` };
  const selected = new URL(request.url).searchParams.get("user");
  const [me, list, overviewRes, detailRes, releasesRes, keyRes, linksRes] = await Promise.all([
    api("/api/auth/me", { headers }),
    api("/api/admin/users", { headers }),
    api("/api/admin/", { headers }),
    selected
      ? api(`/api/admin/users/detail?${new URLSearchParams({ name: selected })}`, { headers })
      : null,
    api("/api/releases"),
    api("/api/admin/releases/key", { headers }),
    api("/api/admin/links", { headers }),
  ]);

  const self = me.ok ? await me.json() : null;
  if (!self?.is_admin || list.status === 403) {
    throw new Response("Not found", { status: 404 });
  }

  const users: AdminUser[] = list.ok
    ? ((await list.json()).users ?? []).map(toAdminUser)
    : [];

  const overview = overviewRes.ok ? ((await overviewRes.json()) as AdminOverview) : null;
  const detail = detailRes?.ok ? ((await detailRes.json()) as AdminDetail) : null;
  const releases: ReleaseFile[] = releasesRes.ok
    ? ((await releasesRes.json()).files ?? [])
    : [];
  const uploadKey: string = keyRes.ok ? ((await keyRes.json()).upload_key ?? "") : "";
  const links: AppLink[] = linksRes.ok ? ((await linksRes.json()).links ?? []) : [];

  return {
    self: String(self.name),
    users: users.sort((a, b) => a.name.localeCompare(b.name)),
    overview,
    selected: detail ? selected : null,
    detail,
    releases,
    uploadKey,
    links,
  };
}

export async function action({
  request,
}: Route.ActionArgs): Promise<ActionResult> {
  const token = await requireToken(request);
  const form = await request.formData();
  const intent = String(form.get("intent") ?? "");
  const name = String(form.get("name") ?? "").trim();
  const passwordHash = String(form.get("passwordHash") ?? "");

  if (intent === "release-delete" || intent === "release-key") {
    return releaseAction(token, intent, String(form.get("id") ?? ""));
  }
  if (intent === "link-create" || intent === "link-update" || intent === "link-delete") {
    return linkAction(token, intent, form);
  }
  if (intent === "features" && name) {
    return featuresAction(token, name, form.getAll("feature").map(String));
  }

  let path: string;
  let body: Record<string, unknown>;
  if (intent === "create" && name && passwordHash) {
    path = "create";
    body = { name, passwordHash, is_admin: form.get("is_admin") === "true" };
  } else if (intent === "rename" && name && passwordHash) {
    const newName = String(form.get("newName") ?? "").trim();
    const res = await api("/api/admin/users/rename", {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ name, newName, passwordHash }),
    });
    if (res.ok) {
      throw redirect(`/admin?${new URLSearchParams({ user: newName })}`);
    }
    if (res.status === unreachableStatus) {
      return { ok: false, message: "Backend not reachable" };
    }
    const data = await res.json().catch(() => ({}));
    return { ok: false, message: adminError(res.status, data.error) };
  } else if (intent === "set-password" && name && passwordHash) {
    path = "password";
    body = { name, passwordHash };
  } else if (isAdminIntent(intent) && name) {
    const target = adminActions[intent];
    path = target.path;
    body = target.admin === undefined ? { name } : { name, is_admin: target.admin };
  } else {
    return { ok: false, message: "Unknown action" };
  }

  const res = await api(`/api/admin/users/${path}`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
  });

  if (res.ok) return { ok: true, message: "Done." };
  if (res.status === unreachableStatus) {
    return { ok: false, message: "Backend not reachable" };
  }
  const data = await res.json().catch(() => ({}));
  return { ok: false, message: adminError(res.status, data.error) };
}

async function featuresAction(
  token: string,
  name: string,
  features: string[],
): Promise<ActionResult> {
  const res = await api("/api/admin/users/features", {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: JSON.stringify({ name, features }),
  });

  if (res.ok) return { ok: true, message: "Access saved." };
  if (res.status === unreachableStatus) return { ok: false, message: "Backend not reachable" };
  const data = await res.json().catch(() => ({}));
  return { ok: false, message: adminError(res.status, data.error) };
}

async function releaseAction(
  token: string,
  intent: "release-delete" | "release-key",
  id: string,
): Promise<ActionResult> {
  if (intent === "release-delete" && !id) {
    return { ok: false, message: "Unknown action" };
  }

  const res = await api(
    intent === "release-delete" ? "/api/admin/releases/delete" : "/api/admin/releases/key",
    {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: intent === "release-delete" ? JSON.stringify({ id }) : undefined,
    },
  );

  if (res.ok) {
    return {
      ok: true,
      message: intent === "release-key" ? "New key. The old one no longer works." : "Deleted.",
    };
  }
  if (res.status === unreachableStatus) {
    return { ok: false, message: "Backend not reachable" };
  }
  return { ok: false, message: res.status === 404 ? "Already gone." : "Failed." };
}

const linkErrors: Record<string, string> = {
  invalid_link: "Needs a name and an http(s) address.",
  too_many_links: "That is the most links there can be.",
  not_found: "Already gone.",
};

async function linkAction(
  token: string,
  intent: "link-create" | "link-update" | "link-delete",
  form: FormData,
): Promise<ActionResult> {
  const id = Number(form.get("id") ?? 0);
  const path = { "link-create": "create", "link-update": "update", "link-delete": "delete" }[intent];
  const body =
    intent === "link-delete"
      ? { id }
      : {
          id,
          name: String(form.get("link_name") ?? ""),
          url: String(form.get("url") ?? ""),
          description: String(form.get("description") ?? ""),
          color: String(form.get("color") ?? "blue"),
          admin_only: form.get("admin_only") === "on",
          position: Math.max(0, Math.trunc(Number(form.get("position") ?? 0)) || 0),
        };

  const res = await api(`/api/admin/links/${path}`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
  });

  if (res.ok) {
    return { ok: true, message: intent === "link-delete" ? "Deleted." : "Saved." };
  }
  if (res.status === unreachableStatus) {
    return { ok: false, message: "Backend not reachable" };
  }
  const data = await res.json().catch(() => ({}));
  return { ok: false, message: linkErrors[data.error] ?? "Failed." };
}

export default function Admin({ loaderData }: Route.ComponentProps) {
  const { self, users, overview, selected, detail, releases, uploadKey, links } = loaderData;
  const pending = users.filter((user) => !user.approved);
  const active = users.filter((user) => user.approved);

  return (
    <Page title="Admin" icon="security" color={navColor("admin")}>
      <Stack>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 xl:grid-cols-6">
          <Stat label="Users" value={String(overview?.users.total ?? users.length)} />
          <Stat label="Waiting" value={String(overview?.users.pending ?? pending.length)} />
          <Stat
            label="Admins"
            value={String(overview?.users.admins ?? users.filter((user) => user.isAdmin).length)}
          />
          <Stat
            label="Locked"
            value={String(overview?.users.locked ?? users.filter((user) => user.locked).length)}
          />
          <Stat label="Failing syncs" value={overview?.sync ? String(overview.sync.failing) : "/"} />
          <Stat
            label="Storage"
            value={overview ? formatBytes(overview.storage.files_bytes + overview.storage.database_bytes) : "/"}
          />
        </div>

        <ExpandableBlock title="Add user" icon="user" color="green" summary={null}>
          <CreateUserForm />
        </ExpandableBlock>

        <ExpandableBlock
          title="Apps and links"
          icon="apps"
          color="sapphire"
          summary={<span className="text-xs text-ui-fg-muted tabular-nums">{links.length}</span>}
        >
          <Links links={links} />
        </ExpandableBlock>

        <ExpandableBlock
          title="App releases"
          icon="download"
          color="flamingo"
          summary={<span className="text-xs text-ui-fg-muted tabular-nums">{releases.length}</span>}
        >
          <Releases files={releases} uploadKey={uploadKey} />
        </ExpandableBlock>

        {pending.length > 0 && (
          <Block title="Waiting for approval">
            <UserList users={pending} self={self} selected={selected} detail={detail} />
          </Block>
        )}

        <Block title="Users">
          {active.length === 0 ? (
            <p className="text-sm text-ui-fg-muted">No approved users.</p>
          ) : (
            <UserList users={active} self={self} selected={selected} detail={detail} />
          )}
        </Block>
      </Stack>
    </Page>
  );
}

type UserListProps = {
  users: AdminUser[];
  self: string;
  selected: string | null;
  detail: AdminDetail | null;
};

function UserList({ users, self, selected, detail }: UserListProps) {
  return (
    <ul className="flex flex-col divide-y divide-ui-border-soft">
      {users.map((user) => (
        <UserRow
          key={user.id || user.name}
          user={user}
          isSelf={user.name.toLowerCase() === self.toLowerCase()}
          detail={selected?.toLowerCase() === user.name.toLowerCase() ? detail : null}
        />
      ))}
    </ul>
  );
}

function UserRow({ user, isSelf, detail }: { user: AdminUser; isSelf: boolean; detail: AdminDetail | null }) {
  const { fetcher, busy, intent, toast } = useSubmission();
  const [confirming, setConfirming] = useState(false);

  function action(value: string, label: string, className = buttonClass) {
    return (
      <button
        type="submit"
        name="intent"
        value={value}
        disabled={busy}
        className={className}
      >
        {busy && intent === value ? "…" : label}
      </button>
    );
  }

  return (
    <li className="py-3 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="truncate text-sm font-medium text-ui-fg">
              {user.name}
            </span>
            {isSelf && <Badge tone="accent">You</Badge>}
            {user.isAdmin && <Badge>Admin</Badge>}
            {user.twoFactor && <Badge tone="good">2FA</Badge>}
            {user.locked && <Badge tone="bad">{user.lockedPermanently ? "Locked" : "Locked for now"}</Badge>}
          </div>
          <p className="mt-0.5 text-xs text-ui-fg-muted tabular-nums">
            {[
              `Joined ${formatJoined(user.createdAt)}`,
              `${user.sessions} session${user.sessions === 1 ? "" : "s"}`,
              user.loginFailures > 0 ? `${user.loginFailures} failed logins` : "",
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </div>
        <Link
          to={detail ? "?" : `?${new URLSearchParams({ user: user.name })}`}
          preventScrollReset
          className={buttonClass + " inline-flex items-center"}
        >
          {detail ? "Hide" : "Details"}
        </Link>

        {!isSelf && (
          <fetcher.Form method="post" className="flex flex-wrap gap-2">
            <input type="hidden" name="name" value={user.name} />

            {!user.approved && action("approve", "Approve", primaryButtonClass)}
            {user.locked && action("unlock", "Unlock")}
            {user.approved &&
              (user.isAdmin
                ? action("remove-admin", "Remove admin")
                : action("make-admin", "Make admin"))}
            {user.twoFactor && action("reset-2fa", "Reset 2FA")}
            {user.approved && action("revoke", "Revoke access")}

            {confirming ? (
              action("delete", "Confirm delete", dangerButtonClass)
            ) : (
              <button
                type="button"
                onClick={() => setConfirming(true)}
                disabled={busy}
                className={dangerButtonClass}
              >
                Delete
              </button>
            )}
            {toast}
          </fetcher.Form>
        )}
      </div>
      {detail && (
        <UserDetail name={user.name} detail={detail} isSelf={isSelf} isAdmin={user.isAdmin} />
      )}
    </li>
  );
}
