import { notFound } from "next/navigation";
import { source } from "@/lib/source";
import { getLLMText } from "@/lib/get-llm-text";

/**
 * Serves any docs page as plain markdown. Reached by appending `.md` to a
 * docs URL, which next.config rewrites here. Kept off the /docs path so it
 * does not collide with the catch-all page route.
 */
export const dynamic = "force-static";
export const revalidate = false;

type RouteContext = {
  params: Promise<{ slug?: string[] }>;
};

export async function GET(_req: Request, context: RouteContext) {
  const params = context?.params ? await context.params : undefined;
  const page = source.getPage(params?.slug);
  if (!page) notFound();

  return new Response(await getLLMText(page), {
    headers: {
      "Content-Type": "text/markdown; charset=utf-8",
      "Cache-Control": "public, max-age=300, s-maxage=86400",
    },
  });
}

export function generateStaticParams() {
  return source.generateParams();
}
