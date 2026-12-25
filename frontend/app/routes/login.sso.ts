import { redirect } from "react-router";
import type { Route } from "./+types/login.sso";
import { api } from "../lib/api";
import { sessionCookie } from "../lib/session";

// The backend's single sign-on callback lands here with a one-time code (or
// an error) and the code is traded for the session token server side, so the
// token itself never appears in a URL.
export async function loader({ request }: Route.LoaderArgs) {
  const params = new URL(request.url).searchParams;
  const code = params.get("code");

  if (!code) {
    const reason = params.get("error") ?? "provider";
    return redirect(`/login?sso_error=${encodeURIComponent(reason)}`);
  }

  const res = await api("/api/auth/sso/exchange", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ code }),
  });
  if (!res.ok) {
    return redirect("/login?sso_error=state");
  }

  const { token, expires_at } = await res.json();

  return redirect("/", {
    headers: {
      "Set-Cookie": await sessionCookie.serialize(token, {
        expires: new Date(expires_at),
      }),
    },
  });
}
