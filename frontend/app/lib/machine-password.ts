const rememberMs = 10 * 60 * 1000;
const passwords = new Map<number, { password: string; at: number }>();

/// The SSH password typed for a machine, kept in this page only (never on
/// disk) so the session list and the shutdown do not ask right after a login.
export function recallPassword(machine: number) {
  const known = passwords.get(machine);
  if (!known) return null;
  if (Date.now() - known.at > rememberMs) {
    passwords.delete(machine);
    return null;
  }
  known.at = Date.now();
  return known.password;
}

export function rememberPassword(machine: number, password: string) {
  if (password) passwords.set(machine, { password, at: Date.now() });
}

export function forgetPassword(machine: number) {
  passwords.delete(machine);
}

const errors: Record<string, string> = {
  auth_failed: "Wrong password.",
  sudo_password: "sudo rejected the password.",
  shutdown_refused: "This user may not shut the machine down (sudo).",
  unreachable: "The machine is not reachable.",
  too_many_requests: "Busy. Try again in a moment.",
  host_key_changed: "The host key of this machine has changed. Open a terminal to review it.",
  not_found: "This machine no longer exists.",
};

export function sshActionError(code: string | undefined, detail?: string) {
  if (code === "shutdown_failed") return detail ? `Shutdown failed: ${detail}` : "Shutdown failed.";
  return (code && errors[code]) || "Something went wrong.";
}

export async function machineRequest(
  machine: number,
  intent: "sessions" | "shutdown",
  password: string,
) {
  const res = await fetch(`/machine/terminal/${machine}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ intent, password }),
  });
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
  return { ok: res.ok, data };
}
