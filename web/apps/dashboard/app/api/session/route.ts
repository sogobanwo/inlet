import { apiUrl, demoEnabled, endSession, startSession } from "@/lib/session";

const fail = (error: string, status: number) => Response.json({ error }, { status });

export async function POST(request: Request) {
  const body = (await request.json().catch(() => null)) as { apiKey?: unknown; demo?: unknown } | null;

  if (body?.demo === true) {
    if (!demoEnabled()) return fail("The demo is not available here.", 404);
    await startSession("demo");
    return Response.json({ ok: true });
  }

  const apiKey = typeof body?.apiKey === "string" ? body.apiKey.trim() : "";
  if (!/^inlet_(sandbox|live)_\w+$/.test(apiKey)) {
    return fail("That doesn't look like an Inlet API key. Keys start with inlet_sandbox_ or inlet_live_.", 400);
  }
  const check = await fetch(`${apiUrl}/v1/transfers?limit=1`, {
    headers: { Authorization: `Bearer ${apiKey}` },
    cache: "no-store",
  }).catch(() => null);
  if (!check) return fail("Can't reach the Inlet API. Try again in a moment.", 502);
  if (check.status === 401) return fail("Inlet doesn't recognize that key. It may have been revoked.", 401);
  if (!check.ok) return fail("The Inlet API had a problem. Try again in a moment.", 502);

  await startSession({ apiKey });
  return Response.json({ ok: true });
}

export async function DELETE() {
  await endSession();
  return Response.json({ ok: true });
}
