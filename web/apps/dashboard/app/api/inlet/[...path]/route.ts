import { getSession } from "@/lib/session";
import { fail, forward, isPlainPath } from "@/lib/upstream";

// Forwards the dashboard's calls to the Inlet API as whoever is signed in.

type Context = { params: Promise<{ path: string[] }> };

async function handle(request: Request, { params }: Context) {
  const session = await getSession();
  if (!session) return fail("Your session has ended. Sign in again.", 401);
  if (session.kind === "demo" && request.method !== "GET") {
    return fail("The demo is read-only. Create an account to make changes.", 403);
  }
  const { path } = await params;
  if (!isPlainPath(path)) return fail("Not found", 404);
  return forward(request, `/v1/${path.join("/")}${new URL(request.url).search}`, { token: session.token });
}

export { handle as GET, handle as POST, handle as DELETE };
