import { useEffect, useState } from "react";
import { accentColors, accentVars } from "../../lib/nav";
import { linkHost, type AppLink } from "../../lib/links";
import { Icon } from "../icons";
import { buttonClass, dangerButtonClass, primaryButtonClass } from "../setting-row";
import { useSubmission } from "../use-submission";

// The other services of the server, shown on the apps page. A form posts the
// fields as they are; the backend checks them, so only http(s) links get in.
function LinkForm({
  link,
  onDone,
}: {
  link?: AppLink;
  onDone?: () => void;
}) {
  const { fetcher, busy, fieldClass, toast } = useSubmission();

  // close the edit form only once the save went through, so an error stays
  // next to the fields it is about
  useEffect(() => {
    if (fetcher.state === "idle" && fetcher.data?.ok) onDone?.();
  }, [fetcher.state, fetcher.data, onDone]);

  return (
    <fetcher.Form
      method="post"
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        if (!link) {
          const form = event.currentTarget;
          requestAnimationFrame(() => form.reset());
        }
      }}
    >
      {link && <input type="hidden" name="id" value={link.id} />}
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="text-xs text-ui-fg-muted">Name</span>
          <input
            name="link_name"
            required
            maxLength={40}
            defaultValue={link?.name}
            placeholder="OpenCloud"
            className={fieldClass}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-xs text-ui-fg-muted">Address</span>
          <input
            name="url"
            type="url"
            required
            maxLength={300}
            defaultValue={link?.url}
            placeholder="https://cloud.example.org"
            className={fieldClass}
          />
        </label>
        <label className="flex flex-col gap-1 sm:col-span-2">
          <span className="text-xs text-ui-fg-muted">Description</span>
          <input
            name="description"
            maxLength={160}
            defaultValue={link?.description}
            placeholder="Files and documents"
            className={fieldClass}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-xs text-ui-fg-muted">Colour</span>
          <select name="color" defaultValue={link?.color ?? "blue"} className={fieldClass}>
            {accentColors.map((color) => (
              <option key={color} value={color}>
                {color}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-xs text-ui-fg-muted">Order</span>
          <input
            name="position"
            type="number"
            min={0}
            max={999}
            defaultValue={link?.position ?? 0}
            className={fieldClass}
          />
        </label>
      </div>
      <div className="flex flex-wrap items-center gap-4">
        <label className="flex cursor-pointer items-center gap-2 text-sm text-ui-fg">
          <input
            type="checkbox"
            name="admin_only"
            defaultChecked={link?.admin_only}
            className="size-4 accent-[var(--ctp-mauve)]"
          />
          Admins only
        </label>
        <button
          type="submit"
          name="intent"
          value={link ? "link-update" : "link-create"}
          disabled={busy}
          className={`${link ? primaryButtonClass : buttonClass} ml-auto`}
        >
          {busy ? "…" : link ? "Save" : "Add link"}
        </button>
      </div>
      {toast}
    </fetcher.Form>
  );
}

function LinkRow({ link }: { link: AppLink }) {
  const [editing, setEditing] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const { fetcher, busy, toast } = useSubmission();

  return (
    <li className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0" style={accentVars(link.color)}>
      <div className="flex flex-wrap items-center gap-3">
        <Icon name="external" className="size-4 shrink-0 text-[var(--accent)]" />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm text-ui-fg">
            {link.name}
            {link.admin_only && (
              <span className="ml-2 text-xs text-ui-fg-faint">admins only</span>
            )}
          </span>
          <span className="block truncate text-xs text-ui-fg-muted">{linkHost(link.url)}</span>
        </span>
        <button type="button" className={buttonClass} onClick={() => setEditing(!editing)}>
          {editing ? "Close" : "Edit"}
        </button>
        {confirm ? (
          <fetcher.Form method="post">
            <input type="hidden" name="id" value={link.id} />
            <button name="intent" value="link-delete" disabled={busy} className={dangerButtonClass}>
              {busy ? "…" : "Confirm delete"}
            </button>
          </fetcher.Form>
        ) : (
          <button
            type="button"
            className={buttonClass}
            aria-label={`Delete ${link.name}`}
            onClick={() => setConfirm(true)}
          >
            <Icon name="trash" className="size-4" />
          </button>
        )}
      </div>
      {editing && <LinkForm link={link} onDone={() => setEditing(false)} />}
      {toast}
    </li>
  );
}

export function Links({ links }: { links: AppLink[] }) {
  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-ui-fg-muted">
        Every user sees these on the apps page, OpenCloud or Forgejo for
        example. The page only shows in the sidebar once there is a link.
      </p>
      {links.length > 0 && (
        <ul className="flex flex-col divide-y divide-ui-border-soft">
          {links.map((link) => (
            <LinkRow key={`${link.id}-${link.position}-${link.name}`} link={link} />
          ))}
        </ul>
      )}
      <LinkForm />
    </div>
  );
}
