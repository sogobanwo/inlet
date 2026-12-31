import { adminApi, getToken } from "@/lib/session";

// Forwards the console's calls to the staff API with the session's token. The
// API decides what each role may do.

type Context = { params: Promise<{ path: string[] }> };

const fail = (error: string, status: number) => Response.json({ error }, { status });

async function forward(request: Request, { params }: Context) {
  const token = await getToken();
  if (!token) return fail("Your session has ended. Sign in again.", 401);

  const { path } = await params;
  // Plain names and IDs only, so a request cannot climb out of /admin.
  if (!path.every((part) => /^[\w-]+$/.test(part))) return fail("Not found", 404);

  const upstream = await adminApi(`${path.join("/")}${new URL(request.url).search}`, {
    method: request.method,
    token,
    body: request.method === "POST" ? await request.text() : undefined,
  });
  if (!upstream) return fail("Can't reach the Inlet API. Try again in a moment.", 502);

  if (upstream.status === 204) return new Response(null, { status: 204 });
  return new Response(await upstream.text(), {
    status: upstream.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { forward as GET, forward as POST, forward as DELETE };
