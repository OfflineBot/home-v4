import { useEffect, useRef } from "react";
import { Dialog } from "../dialog";
import { Field, buttonClass, dangerButtonClass, inputClass, primaryButtonClass } from "../setting-row";
import type { Machine } from "../../lib/machine";

type PasswordDialogProps = {
  open: boolean;
  machine: Machine;
  title: string;
  text?: string;
  confirm: string;
  danger?: boolean;
  busy: boolean;
  error: string | null;
  onSubmit: (password: string) => void;
  onClose: () => void;
};

export function PasswordDialog({
  open,
  machine,
  title,
  text,
  confirm,
  danger = false,
  busy,
  error,
  onSubmit,
  onClose,
}: PasswordDialogProps) {
  const form = useRef<HTMLFormElement>(null);

  useEffect(() => {
    if (!open) return;
    const frame = requestAnimationFrame(() => {
      form.current?.reset();
      form.current?.querySelector<HTMLInputElement>("input[type=password]")?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [open]);

  return (
    <Dialog open={open} title={title} onClose={() => !busy && onClose()}>
      <form
        ref={form}
        onSubmit={(event) => {
          event.preventDefault();
          const password = String(new FormData(event.currentTarget).get("password") ?? "");
          if (password) onSubmit(password);
        }}
        className="flex flex-col gap-4"
      >
        <span className="truncate font-mono text-sm text-ui-fg-muted">
          {machine.username}@{machine.name}
        </span>
        {text && <p className="text-sm text-ui-fg-muted">{text}</p>}
        <input
          type="text"
          name="username"
          autoComplete="username"
          value={`${machine.username}@${machine.ip}`}
          readOnly
          hidden
        />
        <Field label="SSH password">
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            spellCheck={false}
            className={`${inputClass} ${error ? "border-ui-danger!" : ""}`}
          />
        </Field>
        {error && <p className="text-sm text-ui-danger">{error}</p>}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} disabled={busy} className={buttonClass}>
            Cancel
          </button>
          <button type="submit" disabled={busy} className={danger ? dangerButtonClass : primaryButtonClass}>
            {busy ? "Working…" : confirm}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
