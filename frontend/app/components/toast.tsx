import { useEffect, useState } from "react";
import { Icon } from "./icons";

type ToastProps = {
  message: string | null;
};

export function Toast({ message }: ToastProps) {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!message) return;

    // one frame late, so the element mounts hidden and then transitions in
    const id = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(id);
  }, [message]);

  if (!message) return null;

  return (
    // the whole card takes the dismiss, so it goes away wherever it is hit
    <div
      role="alert"
      aria-live="assertive"
      onClick={() => setVisible(false)}
      className={`fixed top-3 right-3 z-50 flex w-72 max-w-[calc(100vw-1.5rem)] cursor-pointer items-start gap-3 rounded-lg border border-ui-border bg-ui-raised p-3 transition-[opacity,translate,visibility] duration-200 ease-out motion-reduce:transition-none ${
        visible
          ? "visible translate-y-0 opacity-100"
          : "pointer-events-none invisible -translate-y-2 opacity-0"
      }`}
    >
      <span className="grid size-5 shrink-0 place-items-center text-ui-danger">
        <Icon name="alert" />
      </span>

      <p className="min-w-0 flex-1 text-sm text-ui-fg">{message}</p>

      <button
        type="button"
        onClick={() => setVisible(false)}
        aria-label="Dismiss"
        className="grid size-5 shrink-0 cursor-pointer place-items-center rounded text-ui-fg-muted outline-none hover:text-ui-fg focus-visible:ring-2 focus-visible:ring-ui-ring"
      >
        <Icon name="close" className="size-3.5" />
      </button>
    </div>
  );
}
