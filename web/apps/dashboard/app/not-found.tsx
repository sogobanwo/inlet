import Link from "next/link";
import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { EnvBand } from "@/components/shell/env-band";

export default function NotFound() {
  return (
    <div className="flex min-h-screen bg-bg text-ink">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <EnvBand />
        <Topbar />
        <main className="flex min-h-[60vh] flex-1 items-center justify-center p-6">
          <div className="max-w-[32em] text-center">
            <div className="mb-5 font-mono text-[0.8125rem] text-muted">
              status: 404 · route unresolved
            </div>
            <div className="mb-2.5 font-display text-[clamp(3.5rem,10vw,6rem)] leading-[0.9] tracking-[-0.03em] text-primary">
              404
            </div>
            <div className="mb-3 font-display text-[1.75rem] tracking-[-0.015em]">
              No route matched this memo
            </div>
            <div className="mb-6 text-[0.9375rem] leading-relaxed text-muted">
              This page went to the ops queue. It does not exist, or you do not have access in this
              environment.
            </div>
            <div className="flex flex-wrap justify-center gap-3">
              <Link
                href="/dashboard"
                className="rounded-[9px] bg-primary px-4 py-[9px] text-sm font-medium text-primary-ink transition-[filter] hover:brightness-[1.06]"
              >
                Back to overview
              </Link>
              <Link
                href="https://github.com/sogobanwo/inlet/issues"
                className="rounded-[9px] border border-line bg-surface px-4 py-[9px] text-sm font-medium text-ink transition-colors hover:border-primary"
              >
                Contact support
              </Link>
            </div>
          </div>
        </main>
      </div>
    </div>
  );
}
