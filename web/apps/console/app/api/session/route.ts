import { adminApi, endSession, getToken, startSession } from "@/lib/session";

const fail = (error: string, status: number) => Response.json({ error }, { status });

export async function POST(request: Request) {
  const body = (await request.json().catch(() => null)) as { email?: unknown; password?: unknown; token?: unknown; code?: unknown }
    | null;
  if (typeof body?.token === "string") return confirm(body.token, body.code);
  if (typeof body?.email !== "string" || typeof body.password !== "string") {
    return fail("Enter your email and password.", 400);
  }

  const res = await adminApi("login", {
    method: "POST",
    body: JSON.stringify({ email: body.email.trim().toLowerCase(), password: body.password }),
  });
  if (!res) return fail("Can't reach the Inlet API. Try again in a moment.", 502);
  if (res.status === 401) return fail("That email and password don't match a staff account.", 401);
  if (res.status === 429) return fail("Too many codes were sent. Try again in an hour.", 429);
  if (!res.ok) return fail("The Inlet API had a problem. Try again in a moment.", 502);

  // Useless without the code, so the page may hold it.
  return Response.json({ codeToken: ((await res.json()) as { code_token: string }).code_token });
}

/** The second step: the code we emailed. */
async function confirm(token: string, code: unknown) {
  const res = await adminApi("login/code", { method: "POST", body: JSON.stringify({ token, code: String(code ?? "") }) });
  if (!res) return fail("Can't reach the Inlet API. Try again in a moment.", 502);
  if (res.status === 400) return fail("That code isn't right. Check the newest email from us.", 400);
  if (res.status === 410) return fail("This code has expired or was tried too often. Go back and sign in again.", 410);
  if (!res.ok) return fail("The Inlet API had a problem. Try again in a moment.", 502);

  await startSession(((await res.json()) as { token: string }).token);
  return Response.json({ ok: true });
}

export async function DELETE() {
  const token = await getToken();
  // Ends the session in Inlet too, so a copied token stops working.
  if (token) {
    const res = await adminApi("logout", { method: "POST", token });
    if (!res || (!res.ok && res.status !== 401)) return fail("Sign out didn't work. Try again.", 502);
  }
  await endSession();
  return Response.json({ ok: true });
}
