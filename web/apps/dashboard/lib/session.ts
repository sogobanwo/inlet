import "server-only";
import { cookies } from "next/headers";
import type { Env } from "./types";

// The API key lives in an httpOnly cookie: page scripts cannot read it, and
// only this server sends it to the API. The demo cookie holds no key at all.

const COOKIE = "inlet_session";
const DEMO = "demo";

export const apiUrl = (process.env.INLET_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");
export const demoEnabled = () => Boolean(process.env.INLET_DEMO_API_KEY);

export interface Session {
  apiKey: string;
  env: Env;
  /** Shared, read-only access for visitors without a key. */
  demo: boolean;
}

export async function getSession(): Promise<Session | null> {
  const value = (await cookies()).get(COOKIE)?.value;
  if (!value) return null;
  const demo = value === DEMO;
  const apiKey = demo ? process.env.INLET_DEMO_API_KEY : value;
  if (!apiKey) return null;
  return { apiKey, demo, env: apiKey.startsWith("inlet_live_") ? "live" : "sandbox" };
}

export async function startSession(key: { apiKey: string } | "demo") {
  (await cookies()).set(COOKIE, key === "demo" ? DEMO : key.apiKey, {
    httpOnly: true,
    sameSite: "strict", // other sites cannot make requests with it
    secure: process.env.NODE_ENV === "production",
    path: "/",
    maxAge: 60 * 60 * 12,
  });
}

export async function endSession() {
  (await cookies()).delete(COOKIE);
}
