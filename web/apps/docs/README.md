# @inlet/docs

Inlet developer documentation, built with [Fumadocs](https://fumadocs.dev) on
Next.js 16. Served at `/docs` on the main address.

## Structure

```
src/
  app/
    (docs)/docs/[[...slug]]/   the docs pages, rendered from MDX
    llms.mdx/docs/[[...slug]]/ raw markdown route (reached via .md rewrite)
    api/search/                search index endpoint
    layout.tsx                 root layout, fonts, RootProvider
    globals.css                brand tokens mapped to fumadocs --color-fd-*
  content/docs/                the documentation, as MDX
    getting-started/
    concepts/
    api/
    sdk/
  components/
    docs/page-actions.tsx      copy page / copy for LLM / view as markdown
    mdx/install-command.tsx    package-manager install tabs
  lib/
    source.ts                  the fumadocs source loader
    layout.config.tsx          shared nav and links
    get-llm-text.ts            renders a page as markdown for the .md route
source.config.ts               fumadocs-mdx collection + shiki themes
```

## Develop

```
pnpm dev:docs        # from the repo root, serves on :3030
```

`fumadocs-mdx` runs on predev, prebuild, and postinstall to generate the
`.source` collection the loader reads. It is gitignored.

## Writing docs

Add an MDX file under `src/content/docs/` and list it in the folder's
`meta.json` to place it in the sidebar. Frontmatter needs a `title` and a
`description`. The MDX components (`Callout`, `Steps`, `Tabs`, `Cards`,
`TypeTable`, `InstallCommand`) are available in every file without an import.

Any page is also served as raw markdown by appending `.md` to its URL, for use
by LLMs and scrapers.
