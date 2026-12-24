import { api } from "./api";
import type { NavState } from "./nav";

// The features an admin granted this account, or null when the backend did
// not answer: then nothing is hidden, the API still refuses what is not allowed.
export async function readFeatures(token: string): Promise<string[] | null> {
  const res = await api("/api/nav", { headers: { Authorization: `Bearer ${token}` } });
  if (!res.ok) return null;

  const nav = (await res.json().catch(() => null)) as NavState | null;
  return nav?.features ?? null;
}
