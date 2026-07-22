import {
  defineConfig,
  defineDocs,
  frontmatterSchema,
  metaSchema,
} from "fumadocs-mdx/config";

// Points the loader at src/content/docs and gives every MDX file the
// standard title / description frontmatter. meta.json sidecars declare
// folder titles and ordering.
export const docs = defineDocs({
  dir: "src/content/docs",
  docs: {
    schema: frontmatterSchema,
    // Expose the processed markdown so the .md routes and the
    // "Copy as markdown" action can read it.
    postprocess: { includeProcessedMarkdown: true },
  },
  meta: {
    schema: metaSchema,
  },
});

export default defineConfig({
  mdxOptions: {
    rehypeCodeOptions: {
      themes: {
        light: "github-light-default",
        dark: "github-dark-default",
      },
    },
  },
});
