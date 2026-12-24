import { loader } from "fumadocs-core/source";
import { docs } from "../../.source";

/**
 * Single entry point for everything that reads the MDX corpus: the
 * page tree (sidebar), search index, slug lookup, and static params.
 * fumadocs-mdx compiles the MDX (via withMDX in next.config.ts); we
 * only wire the generated .source collection into the loader.
 */
export const source = loader({
  baseUrl: "/docs",
  source: docs.toFumadocsSource(),
});
