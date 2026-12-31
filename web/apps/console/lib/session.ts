import "server-only";
import { cookies } from "next/headers";
import type { Member } from "./types";

// The session token lives in an httpOnly cookie: page scripts cannot read it,
// and only this server sends it to the API.
const COOKIE = "inlet_staff";
const options = {
  httpOnly: true,
  sameSite: "strict", // other sites cannot make requests with it
  secure: process.env.NODE_ENV === "production",
  path: "/staff",
} as const;

const apiUrl = (process.env.INLET_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");

export const getToken = async () => (await cookies()).get(COOKIE)?.value;

/** The API ends sessions after 12 hours, so the cookie does too. */
export async function startSession(token: string) {
  (await cookies()).set(COOKIE, token, { ...options, maxAge: 60 * 60 * 12 });
}

export async function endSession() {
  (await cookies()).set(COOKIE, "", { ...options, maxAge: 0 });
}

/** Calls the staff API. null when it can't be reached. */
export function adminApi(path: string, init: { method?: string; body?: string; token?: string } = {}) {
  const { token, ...rest } = init;
  return fetch(`${apiUrl}/admin/${path}`, {
    ...rest,
    headers: {
      ...(token && { Authorization: `Bearer ${token}` }),
      ...(rest.body && { "Content-Type": "application/json" }),
    },
    cache: "no-store",
  }).catch(() => null);
}

/** Who is signed in. null when nobody is, or their session has ended. */
export async function getMember(): Promise<Member | null> {
  const token = await getToken();
  if (!token) return null;
  const res = await adminApi("me", { token });
  if (res?.status === 401) return null;
  if (!res?.ok) throw new Error("The Inlet API did not answer.");
  return (await res.json()) as Member;
}
