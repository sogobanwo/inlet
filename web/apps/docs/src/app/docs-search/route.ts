import { createFromSource } from "fumadocs-core/search/server";
import { source } from "@/lib/source";

// Search index built from the same loader the page tree uses.
export const { GET } = createFromSource(source);
