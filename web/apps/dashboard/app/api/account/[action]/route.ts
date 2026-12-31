import { startSession } from "@/lib/session";
import { fail, forward } from "@/lib/upstream";

// Everything someone can do before they are signed in. Session tokens stop
// here: they go into the cookie and never reach the page.

const signsIn: Record<string, string> = {
  signup: "/business/signup",
  signin: "/business/signin",
  join: "/business/invite/accept",
};

export async function POST(request: Request, { params }: { params: Promise<{ action: string }> }) {
  // Otherwise another site could sign a visitor in to an account that isn't theirs.
  if (request.headers.get("sec-fetch-site") === "cross-site") return fail("Not allowed", 403);

  const { action } = await params;
  if (action === "invite") return forward(request, "/business/invite");
  if (!Object.hasOwn(signsIn, action)) return fail("Not found", 404);

  const answer = await forward(request, signsIn[action]);
  if (!answer.ok) return answer;
  const { token } = (await answer.json()) as { token: string };
  await startSession(token);
  return Response.json({ ok: true });
}
