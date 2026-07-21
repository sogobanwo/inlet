import Link from "next/link";
import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { TenantBand } from "@/components/shell/tenant-band";

export default function NotFound() {
  return (
    <div className="flex min-h-screen bg-bg text-ink">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <TenantBand />
        <Topbar />
        <main className="flex min-h-[60vh] flex-1 items-center justify-center p-6">
          <div className="max-w-[32em] text-center">
            <div className="mb-4 font-mono text-[0.8125rem] text-muted">
              status: 404 · route unresolved
            </div>
            <div className="mb-2.5 font-display text-[1.75rem] tracking-[-0.015em] text-ink">
              Page not found
            </div>
            <div className="mx-auto mb-[22px] max-w-[30em] text-[0.9375rem] leading-relaxed text-muted">
              This view does not exist, or your role cannot reach it.
            </div>
            <Link
              href="/overview"
              className="inline-block rounded-[9px] border border-line bg-bg px-3.5 py-[9px] text-sm font-medium text-ink"
            >
              Back to overview
            </Link>
          </div>
        </main>
      </div>
    </div>
  );
}
