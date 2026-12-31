"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Drawer } from "@/components/ui/drawer";
import { Btn } from "@/components/ui/kit";
import { Brand, Nav } from "./nav";

export function Topbar() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  return (
    <>
      <header className="sticky top-0 z-30 flex items-center gap-3 border-b border-hair bg-bg px-4 py-3 sm:px-6">
        <Btn variant="secondary" className="px-3 nav:hidden" onClick={() => setOpen(true)}>Menu</Btn>
        <form
          role="search"
          className="min-w-0 max-w-[560px] flex-1"
          onSubmit={(e) => {
            e.preventDefault();
            const q = String(new FormData(e.currentTarget).get("q")).trim();
            if (q) router.push(`/transfers?q=${encodeURIComponent(q)}`);
          }}
        >
          <input
            name="q"
            type="search"
            aria-label="Find a transfer"
            placeholder="Find a transfer by hash, memo, address or customer email"
            className="h-10 w-full rounded-[9px] border border-line bg-surface px-3 text-sm text-ink outline-none placeholder:text-muted focus:border-primary"
          />
        </form>
      </header>
      <Drawer open={open} onClose={() => setOpen(false)} width={300} header={<Brand />}>
        <div className="flex min-h-[calc(100dvh-7rem)] flex-col gap-4">
          <Nav onNavigate={() => setOpen(false)} />
        </div>
      </Drawer>
    </>
  );
}
