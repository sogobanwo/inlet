import "server-only";
import { apiUrl } from "./session";

export const fail = (error: string, status: number) => Response.json({ error }, { status });

/**
 * The visitor's address, for the API's limits on guessing passwords. Cloudflare
 * sets the first header itself. The last forwarded address is the one our own
 * proxy saw; anything before it could be made up by the visitor.
 */
function visitorIp(request: Request): string {
  return (
    request.headers.get("cf-connecting-ip") ??
    request.headers.get("x-forwarded-for")?.split(",").at(-1)?.trim() ??
    ""
  );
}

/** Passes a request on to the API and its answer back. body replaces what the page sent. */
export async function forward(
  request: Request,
  path: string,
  { token, body }: { token?: string; body?: unknown } = {},
): Promise<Response> {
  const hasBody = request.method === "POST";
  const upstream = await fetch(`${apiUrl}${path}`, {
    method: request.method,
    headers: {
      "X-Inlet-Visitor-IP": visitorIp(request),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(hasBody ? { "Content-Type": "application/json" } : {}),
    },
    body: !hasBody ? undefined : body === undefined ? await request.text() : JSON.stringify(body),
    cache: "no-store",
  }).catch(() => null);
  if (!upstream) return fail("Can't reach the Inlet API. Try again in a moment.", 502);

  if (upstream.status === 204) return new Response(null, { status: 204 });
  return new Response(await upstream.text(), {
    status: upstream.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

/** Plain names and IDs only, so a request cannot climb out of its part of the API. */
export const isPlainPath = (path: string[]) => path.every((part) => /^[\w-]+$/.test(part));
