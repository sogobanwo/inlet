import { apiUrl, getSession } from "@/lib/session";

// Forwards the dashboard's calls to the Inlet API with the session's key.

type Context = { params: Promise<{ path: string[] }> };

const fail = (error: string, status: number) => Response.json({ error }, { status });

async function forward(request: Request, { params }: Context) {
  const session = await getSession();
  if (!session) return fail("Your session has ended. Sign in again.", 401);
  if (session.demo && request.method !== "GET") {
    return fail("The demo is read-only. Sign in with an API key to make changes.", 403);
  }

  const { path } = await params;
  // Plain names and IDs only, so a request cannot climb out of /v1.
  if (!path.every((part) => /^[\w-]+$/.test(part))) return fail("Not found", 404);

  const hasBody = request.method === "POST";
  const upstream = await fetch(`${apiUrl}/v1/${path.join("/")}${new URL(request.url).search}`, {
    method: request.method,
    headers: {
      Authorization: `Bearer ${session.apiKey}`,
      ...(hasBody ? { "Content-Type": "application/json" } : {}),
    },
    body: hasBody ? await request.text() : undefined,
    cache: "no-store",
  }).catch(() => null);
  if (!upstream) return fail("Can't reach the Inlet API. Try again in a moment.", 502);

  if (upstream.status === 204) return new Response(null, { status: 204 });
  return new Response(await upstream.text(), {
    status: upstream.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { forward as GET, forward as POST, forward as DELETE };
