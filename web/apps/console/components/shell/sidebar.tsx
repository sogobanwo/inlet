import { Brand, Nav } from "./nav";

export function Sidebar() {
  return (
    <aside className="sticky top-0 hidden h-screen w-[236px] flex-none flex-col gap-4 overflow-y-auto border-r border-hair bg-surface px-3 py-5 nav:flex">
      <div className="px-2">
        <Brand />
      </div>
      <Nav />
    </aside>
  );
}
