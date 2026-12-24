import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { TenantBand } from "@/components/shell/tenant-band";

export default function ConsoleLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-screen bg-bg text-ink">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <TenantBand />
        <Topbar />
        <main className="flex w-full max-w-[1360px] flex-col gap-5 p-6">{children}</main>
      </div>
    </div>
  );
}
