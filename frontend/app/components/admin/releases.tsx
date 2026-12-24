import { useRef, useState } from "react";
import { useRevalidator } from "react-router";
import { formatBytes } from "../../lib/format";
import { Icon } from "../icons";
import {
  buttonClass,
  dangerButtonClass,
  primaryButtonClass,
} from "../setting-row";
import { Toast } from "../toast";
import { useSubmission } from "../use-submission";

export type ReleaseFile = {
  id: string;
  name: string;
  size: number;
  created_at: string;
  downloads: number;
};

const codeClass =
  "mt-3 block overflow-x-auto rounded-md border border-ui-border bg-ui-field px-3 py-2 text-xs text-ui-fg-muted";

export function releaseLink(file: ReleaseFile) {
  return `/api/releases/files/${file.id}/${encodeURIComponent(file.name)}`;
}

// The upload goes from the browser straight to the backend with the key, the
// same way a build script does it, so a large apk never passes through the
// frontend server.
export function Releases({
  files,
  uploadKey,
}: {
  files: ReleaseFile[];
  uploadKey: string;
}) {
  const { fetcher, busy, intent, toast } = useSubmission();
  const revalidator = useRevalidator();
  const input = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [note, setNoteText] = useState<string | null>(null);
  const [noteCount, setNoteCount] = useState(0);

  function setNote(text: string | null) {
    setNoteText(text);
    setNoteCount((count) => count + 1);
  }
  const [confirm, setConfirm] = useState("");

  const origin = typeof window === "undefined" ? "" : window.location.origin;
  const curl = `curl -T app.apk -H "X-File-Name: home-v4-1.4.0+7.apk" "${origin}/api/releases/upload?key=${uploadKey}"`;

  async function upload(list: FileList | null) {
    if (!list || list.length === 0) return;
    setUploading(true);
    setNote(null);

    let failed = 0;
    for (const file of Array.from(list)) {
      const res = await fetch(
        `/api/releases/upload?${new URLSearchParams({ key: uploadKey, name: file.name })}`,
        { method: "PUT", body: file },
      ).catch(() => null);
      if (!res?.ok) failed++;
    }

    setUploading(false);
    if (input.current) input.current.value = "";
    setNote(failed ? `${failed} upload(s) failed.` : "Uploaded.");
    revalidator.revalidate();
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-ui-fg-muted">
        Files here can be downloaded by anyone. The newest{" "}
        <code>home-v4-X.Y.Z+BUILD.apk</code> is what the app offers as its
        update.
      </p>

      <div>
        <input
          ref={input}
          type="file"
          multiple
          className="hidden"
          onChange={(event) => upload(event.target.files)}
        />
        <button
          type="button"
          className={primaryButtonClass}
          disabled={uploading || !uploadKey}
          onClick={() => input.current?.click()}
        >
          <Icon name="upload" className="size-4" />
          {uploading ? "Uploading…" : "Upload"}
        </button>
      </div>

      {files.length === 0 ? (
        <p className="text-sm text-ui-fg-muted">Nothing uploaded yet.</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {files.map((file) => (
            <li key={file.id} className="flex flex-wrap items-center gap-3">
              <Icon name="file" className="size-4 shrink-0 text-ui-fg-muted" />
              <span className="min-w-0 flex-1">
                <a
                  href={releaseLink(file)}
                  className="block truncate text-sm text-ui-fg hover:underline"
                >
                  {file.name}
                </a>
                <span className="block text-xs text-ui-fg-muted tabular-nums">
                  {formatBytes(file.size)} · {file.downloads} downloads ·{" "}
                  {file.created_at.slice(0, 10)}
                </span>
              </span>
              {confirm === file.id ? (
                <fetcher.Form method="post" onSubmit={() => setConfirm("")}>
                  <input type="hidden" name="id" value={file.id} />
                  <button
                    name="intent"
                    value="release-delete"
                    className={dangerButtonClass}
                    disabled={busy}
                  >
                    {busy && intent === "release-delete" ? "…" : "Confirm delete"}
                  </button>
                </fetcher.Form>
              ) : (
                <button
                  type="button"
                  className={buttonClass}
                  onClick={() => setConfirm(file.id)}
                  aria-label={`Delete ${file.name}`}
                >
                  <Icon name="trash" className="size-4" />
                </button>
              )}
            </li>
          ))}
        </ul>
      )}

      <div>
        <p className="text-sm text-ui-fg-muted">
          Upload from a script with the key. A <code>+</code> in the name goes
          in the header, because in the URL it turns into a space.
        </p>
        <code className={codeClass}>{curl}</code>
        <div className="mt-3 flex flex-wrap gap-2">
          <button
            type="button"
            className={buttonClass}
            onClick={async () => {
              await navigator.clipboard.writeText(curl);
              setNote("Command copied.");
            }}
          >
            <Icon name="copy" className="size-4" />
            Copy
          </button>
          <fetcher.Form method="post">
            <button
              name="intent"
              value="release-key"
              className={buttonClass}
              disabled={busy}
            >
              {busy && intent === "release-key" ? "…" : "New key"}
            </button>
          </fetcher.Form>
        </div>
      </div>

      <Toast key={noteCount} message={note} />
      {toast}
    </div>
  );
}
