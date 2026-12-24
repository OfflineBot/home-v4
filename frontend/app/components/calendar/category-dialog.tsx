import { useEffect, useState } from "react";
import { Dialog } from "../dialog";
import {
  Field,
  buttonClass,
  dangerButtonClass,
  inputClass,
  primaryButtonClass,
} from "../setting-row";
import type { CalendarCategory, CategoryDraft } from "../../lib/calendar-events";
import { accentColors, accentVars } from "../../lib/nav";

type CategoryDialogProps = {
  open: boolean;
  adding: boolean;
  categories: CalendarCategory[];
  onClose: () => void;
  onSave: (draft: CategoryDraft) => Promise<void>;
  onDelete: (id: string) => Promise<void>;
  onShare: (id: string, user: string, canEdit: boolean) => Promise<void>;
  onUnshare: (id: string, user: string) => Promise<void>;
};

function freshDraft(categories: CalendarCategory[]): CategoryDraft {
  const used = new Set(categories.map((category) => category.color));
  return {
    name: "",
    color: accentColors.find((color) => !used.has(color)) ?? accentColors[0],
    hidden: false,
  };
}

export function CategoryDialog({
  open,
  adding,
  categories,
  onClose,
  onSave,
  onDelete,
  onShare,
  onUnshare,
}: CategoryDialogProps) {
  const [editing, setEditing] = useState<CategoryDraft | null>(null);
  const [confirming, setConfirming] = useState<string | null>(null);
  const [sharing, setSharing] = useState<string | null>(null);
  const shared = categories.find((category) => category.id === sharing);

  useEffect(() => {
    if (open && adding) setEditing(freshDraft(categories));
  }, [open, adding]);

  function close() {
    setEditing(null);
    setConfirming(null);
    setSharing(null);
    onClose();
  }

  function add() {
    setConfirming(null);
    setSharing(null);
    setEditing(freshDraft(categories));
  }

  return (
    <Dialog open={open} title="Categories" onClose={close}>
      {categories.length > 0 && (
        <ul className="-mt-1 mb-3 flex flex-col divide-y divide-ui-border-soft">
          {categories.map((category) => (
            <li
              key={category.id}
              style={accentVars(category.color)}
              className="flex items-center gap-3 py-2"
            >
              <span className="size-2.5 shrink-0 rounded-full bg-[var(--accent)]" />
              <span className="min-w-0 flex-1 truncate text-sm text-ui-fg">
                {category.name}
                {category.source && (
                  <span className="ml-2 text-xs text-ui-fg-muted">
                    DHBW timetable
                  </span>
                )}
                {category.shared_by && (
                  <span className="ml-2 text-xs text-ui-fg-muted">
                    from {category.shared_by} ·{" "}
                    {category.can_edit ? "can edit" : "view only"}
                  </span>
                )}
                {!!category.shares?.length && (
                  <span className="ml-2 text-xs text-ui-fg-muted">
                    shared with {category.shares.length}
                  </span>
                )}
              </span>
              {category.owned !== false && (
                <button
                  type="button"
                  onClick={() => {
                    setConfirming(null);
                    setSharing(null);
                    setEditing(category);
                  }}
                  className={`${buttonClass} h-8`}
                >
                  Edit
                </button>
              )}
              {category.owned !== false && !category.source && (
                <button
                  type="button"
                  onClick={() => {
                    setConfirming(null);
                    setEditing(null);
                    setSharing(sharing === category.id ? null : category.id);
                  }}
                  aria-expanded={sharing === category.id}
                  className={`${buttonClass} h-8`}
                >
                  Share
                </button>
              )}
              {!category.source && (
                <button
                  type="button"
                  onClick={async () => {
                    if (confirming !== category.id) {
                      setConfirming(category.id);
                      return;
                    }
                    await onDelete(category.id);
                    setConfirming(null);
                    if (editing?.id === category.id) setEditing(null);
                  }}
                  className={`${dangerButtonClass} h-8`}
                >
                  {category.owned === false
                    ? confirming === category.id
                      ? "Really leave"
                      : "Leave"
                    : confirming === category.id
                      ? "Delete with events"
                      : "Delete"}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}

      {shared && (
        <SharePanel
          key={shared.id}
          category={shared}
          onShare={(user, canEdit) => onShare(shared.id, user, canEdit)}
          onUnshare={(user) => onUnshare(shared.id, user)}
          onDone={() => setSharing(null)}
        />
      )}

      {shared ? null : editing ? (
        <CategoryForm
          key={editing.id ?? "new"}
          draft={editing}
          onCancel={() => setEditing(null)}
          onSave={async (draft) => {
            await onSave(draft);
            setEditing(null);
          }}
        />
      ) : (
        <button type="button" onClick={add} className={buttonClass}>
          Add category
        </button>
      )}
    </Dialog>
  );
}

type CategoryFormProps = {
  draft: CategoryDraft;
  onSave: (draft: CategoryDraft) => Promise<void>;
  onCancel: () => void;
};

function CategoryForm({ draft, onSave, onCancel }: CategoryFormProps) {
  const [name, setName] = useState(draft.name);
  const [color, setColor] = useState(draft.color);
  const [busy, setBusy] = useState(false);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    try {
      await onSave({ ...draft, name: name.trim(), color });
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={submit}
      className="flex flex-col gap-3 rounded-lg border border-ui-border-soft bg-ui-surface p-3"
    >
      <Field label="Name">
        <input
          value={name}
          onChange={(event) => setName(event.target.value)}
          required
          autoFocus
          autoComplete="off"
          className={inputClass}
        />
      </Field>

      <fieldset>
        <legend className="mb-1 text-xs text-ui-fg-muted">Color</legend>
        <div className="flex flex-wrap gap-1">
          {accentColors.map((option) => (
            <label
              key={option}
              title={option}
              style={accentVars(option)}
              className={`grid size-7 cursor-pointer place-items-center rounded-full border-2 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ui-ring motion-reduce:transition-none ${
                color === option ? "border-[var(--accent)]" : "border-transparent"
              }`}
            >
              <input
                type="radio"
                name="color"
                value={option}
                checked={color === option}
                onChange={() => setColor(option)}
                className="sr-only"
              />
              <span className="size-4 rounded-full bg-[var(--accent)]" />
              <span className="sr-only">{option}</span>
            </label>
          ))}
        </div>
      </fieldset>

      <div className="flex gap-2">
        <button
          type="submit"
          disabled={busy || name.trim() === ""}
          className={primaryButtonClass}
        >
          {draft.id ? "Save" : "Add"}
        </button>
        <button type="button" onClick={onCancel} className={buttonClass}>
          Cancel
        </button>
      </div>
    </form>
  );
}

type SharePanelProps = {
  category: CalendarCategory;
  onShare: (user: string, canEdit: boolean) => Promise<void>;
  onUnshare: (user: string) => Promise<void>;
  onDone: () => void;
};

function SharePanel({ category, onShare, onUnshare, onDone }: SharePanelProps) {
  const [user, setUser] = useState("");
  const [canEdit, setCanEdit] = useState(false);
  const [busy, setBusy] = useState(false);
  const shares = category.shares ?? [];

  async function run(action: () => Promise<void>) {
    setBusy(true);
    try {
      await action();
      return true;
    } catch {
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    const name = user.trim();
    if (!name) return;
    if (await run(() => onShare(name, canEdit))) setUser("");
  }

  return (
    <div
      style={accentVars(category.color)}
      className="flex flex-col gap-3 rounded-lg border border-ui-border-soft bg-ui-surface p-3"
    >
      <p className="text-sm text-ui-fg">
        Share <span className="font-medium">{category.name}</span>
      </p>

      {shares.length > 0 ? (
        <ul className="flex flex-col divide-y divide-ui-border-soft">
          {shares.map((share) => (
            <li key={share.user} className="flex flex-wrap items-center gap-2 py-2">
              <span className="min-w-0 flex-1 truncate text-sm text-ui-fg">
                {share.user}
              </span>
              <select
                value={share.can_edit ? "edit" : "view"}
                disabled={busy}
                aria-label={`Rights of ${share.user}`}
                onChange={(event) =>
                  run(() => onShare(share.user, event.target.value === "edit"))
                }
                className={`${inputClass} h-8 w-auto`}
              >
                <option value="view">View</option>
                <option value="edit">Edit</option>
              </select>
              <button
                type="button"
                disabled={busy}
                onClick={() => run(() => onUnshare(share.user))}
                className={`${dangerButtonClass} h-8`}
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-xs text-ui-fg-muted">Not shared with anyone yet.</p>
      )}

      <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
        <div className="min-w-40 flex-1">
          <Field label="User">
            <input
              value={user}
              onChange={(event) => setUser(event.target.value)}
              autoComplete="off"
              autoCapitalize="none"
              placeholder="username"
              className={inputClass}
            />
          </Field>
        </div>
        <Field label="Rights">
          <select
            value={canEdit ? "edit" : "view"}
            onChange={(event) => setCanEdit(event.target.value === "edit")}
            className={`${inputClass} w-auto`}
          >
            <option value="view">View</option>
            <option value="edit">Edit</option>
          </select>
        </Field>
        <button
          type="submit"
          disabled={busy || user.trim() === ""}
          className={primaryButtonClass}
        >
          Share
        </button>
      </form>

      <p className="text-xs text-ui-fg-muted">
        They see every event in this category. With edit they can add, change
        and remove events in it.
      </p>

      <button type="button" onClick={onDone} className={`${buttonClass} w-fit`}>
        Done
      </button>
    </div>
  );
}
