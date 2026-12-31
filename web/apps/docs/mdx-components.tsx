import defaultMdxComponents from "fumadocs-ui/mdx";
import { Tab, Tabs } from "fumadocs-ui/components/tabs";
import { Steps, Step } from "fumadocs-ui/components/steps";
import { Callout } from "fumadocs-ui/components/callout";
import { Card, Cards } from "fumadocs-ui/components/card";
import { TypeTable } from "fumadocs-ui/components/type-table";
import { InstallCommand } from "@/components/mdx/install-command";

/**
 * The MDX component map for the whole docs corpus. Every MDX file
 * picks these up without an explicit import.
 *
 *   - <InstallCommand package="inlet-stellar" /> renders npm / pnpm / yarn tabs.
 *   - <Tabs>/<Tab> for code variations (TypeScript vs curl, etc.).
 *   - <Steps>/<Step> for ordered procedures.
 *   - <Callout type=...> for info / warn / error notes.
 *   - <Cards>/<Card> for link grids.
 *   - <TypeTable> for documenting object shapes.
 */
export function getMDXComponents(
  components?: Record<string, React.ComponentType<unknown>>,
) {
  return {
    ...defaultMdxComponents,
    Tab,
    Tabs,
    Steps,
    Step,
    Callout,
    Card,
    Cards,
    TypeTable,
    InstallCommand,
    ...components,
  };
}
