import type { Route } from "./+types/machine.terminal";
import { api } from "../lib/api";
import { requireToken } from "../lib/session";

const base = "/api/machine/terminals";

async function relay(res: Response) {
  const text = await res.text();
  return new Response(text || "{}", {
    status: res.status === 204 ? 200 : res.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

function machineId(params: Route.ActionArgs["params"]) {
  const id = Number(params.id);
  return Number.isInteger(id) && id > 0 ? id : null;
}

export async function loader({ request, params }: Route.LoaderArgs) {
  const token = await requireToken(request);
  const id = machineId(params);
  if (id === null) return Response.json({ error: "invalid_id" }, { status: 400 });

  return relay(
    await api(`${base}/hostkey?${new URLSearchParams({ id: String(id) })}`, {
      headers: { Authorization: `Bearer ${token}` },
    }),
  );
}

export async function action({ request, params }: Route.ActionArgs) {
  const token = await requireToken(request);
  const id = machineId(params);
  const body = (await request.json().catch(() => null)) as
    | { intent?: unknown; password?: unknown }
    | null;
  const paths: Record<string, string> = {
    ticket: "/ticket",
    "forget-hostkey": "/hostkey/delete",
    sessions: "/sessions",
    shutdown: "/shutdown",
  };
  const intent = typeof body?.intent === "string" ? body.intent : "";
  const path = Object.hasOwn(paths, intent) ? paths[intent] : null;
  const withPassword = intent === "sessions" || intent === "shutdown";
  const password = typeof body?.password === "string" ? body.password : "";

  if (id === null || path === null || (withPassword && password === "")) {
    return Response.json({ error: "invalid_body" }, { status: 400 });
  }

  return relay(
    await api(`${base}${path}`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(withPassword ? { id, password } : { id }),
    }),
  );
}
