import type { source } from "./source";

type Page = ReturnType<typeof source.getPage> & {};

/** Render a docs page as plain markdown with a small title header. */
export async function getLLMText(page: NonNullable<Page>): Promise<string> {
  const processed = await page.data.getText("processed");
  return `# ${page.data.title}\n\n${page.data.description ?? ""}\n\n${processed}`;
}
