import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { EnvBand } from "@/components/shell/env-band";

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-screen bg-bg text-ink">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <EnvBand />
        <Topbar />
        <main className="flex w-full max-w-[1320px] flex-col gap-5 p-6">{children}</main>
      </div>
    </div>
  );
}
