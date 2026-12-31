import { getSession } from "@/lib/session";
import { fail, forward, isPlainPath } from "@/lib/upstream";

// The signed-in person's own business: its keys, team and password.

type Context = { params: Promise<{ path: string[] }> };

async function handle(request: Request, { params }: Context) {
  const session = await getSession();
  if (session?.kind !== "member") return fail("Your session has ended. Sign in again.", 401);
  const { path } = await params;
  if (!isPlainPath(path)) return fail("Not found", 404);
  return forward(request, `/business/${path.join("/")}`, { token: session.token });
}

export { handle as GET, handle as POST, handle as DELETE };
