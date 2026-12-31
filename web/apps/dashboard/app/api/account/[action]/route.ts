import { endCode, getCode, getDevice, startCode, startSession } from "@/lib/session";
import { fail, forward } from "@/lib/upstream";

// Everything someone can do before they are signed in. Session, device and code
// tokens stop here: they go into cookies and never reach the page.

const signsIn: Record<string, string> = {
  signup: "/business/signup",
  signin: "/business/signin",
  code: "/business/code",
  join: "/business/invite/accept",
};

export async function POST(request: Request, { params }: { params: Promise<{ action: string }> }) {
  // Otherwise another site could sign a visitor in to an account that isn't theirs.
  if (request.headers.get("sec-fetch-site") === "cross-site") return fail("Not allowed", 403);

  const { action } = await params;
  if (action === "invite") return forward(request, "/business/invite");
  if (action === "forgot") return forward(request, "/business/forgot");

  const code = await getCode();
  const codeEnded = () => fail("This code has expired. Go back and start again.", 410);
  if (action === "resend") {
    return code ? forward(request, "/business/code/resend", { body: { token: code.token } }) : codeEnded();
  }
  if (!Object.hasOwn(signsIn, action)) return fail("Not found", 404);
  if (action === "code" && !code) return codeEnded();

  const sent = (await request.json().catch(() => null)) as Record<string, unknown> | null;
  if (!sent) return fail("Invalid request", 400);
  const body =
    action === "code" ? { code: sent.code, token: code?.token }
    : action === "signin" ? { ...sent, device: await getDevice() }
    : sent;

  const answer = await forward(request, signsIn[action], { body });
  if (!answer.ok) return answer;
  const got = (await answer.json()) as { token?: string; device?: string; code_token?: string };
  if (got.code_token) {
    await startCode({ token: got.code_token, email: String(sent.email).trim(), from: action === "signup" ? "signup" : "signin" });
    return Response.json({ next: "/code" });
  }
  if (!got.token) return fail("Something went wrong. Try again.", 502);
  await startSession(got.token, got.device);
  await endCode();
  return Response.json({ next: "/dashboard" });
}
