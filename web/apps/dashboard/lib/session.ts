import "server-only";
import { cookies } from "next/headers";
import type { Env, Me } from "./types";

// What signs someone in lives in an httpOnly cookie: page scripts cannot read
// it, and only this server sends it to the API. It is a session for people with
// an account, or an API key for those who use one instead. The demo cookie
// holds neither.

const COOKIE = "inlet_session";
const DEMO = "demo";

export const apiUrl = (process.env.INLET_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");
export const demoEnabled = () => Boolean(process.env.INLET_DEMO_API_KEY);

export interface Session {
  /** Sent to the API as the bearer token. */
  token: string;
  kind: "member" | "key" | "demo";
  env: Env;
}

export async function getSession(): Promise<Session | null> {
  const value = (await cookies()).get(COOKIE)?.value;
  if (!value) return null;
  const token = value === DEMO ? process.env.INLET_DEMO_API_KEY : value;
  if (!token) return null;
  return {
    token,
    kind: value === DEMO ? "demo" : value.startsWith("inlet_session_") ? "member" : "key",
    env: token.startsWith("inlet_live_") ? "live" : "sandbox",
  };
}

/** Who is signed in, or null if their session has ended. */
export async function getMe(session: Session): Promise<Me | null> {
  const res = await fetch(`${apiUrl}/business/me`, {
    headers: { Authorization: `Bearer ${session.token}` },
    cache: "no-store",
  });
  if (res.status === 401) return null;
  if (!res.ok) throw new Error(`/business/me answered ${res.status}`);
  return res.json();
}

export async function startSession(token: string) {
  (await cookies()).set(COOKIE, token, {
    httpOnly: true,
    sameSite: "strict", // other sites cannot make requests with it
    secure: process.env.NODE_ENV === "production",
    path: "/",
    maxAge: 60 * 60 * 12,
  });
}

export const startDemo = () => startSession(DEMO);

export async function endSession() {
  const session = await getSession();
  (await cookies()).delete(COOKIE);
  if (session?.kind === "member") {
    await fetch(`${apiUrl}/business/signout`, {
      method: "POST",
      headers: { Authorization: `Bearer ${session.token}` },
    }).catch(() => null);
  }
}
