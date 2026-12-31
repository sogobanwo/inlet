import { redirect } from "next/navigation";
import { EnvProvider } from "@/components/providers/env-provider";
import { QueryProvider } from "@/components/providers/query-provider";
import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { EnvBand } from "@/components/shell/env-band";
import { getMe, getSession } from "@/lib/session";

export default async function DashboardLayout({ children }: { children: React.ReactNode }) {
  const session = await getSession();
  if (!session) redirect("/signin");

  const me = session.kind === "member" ? await getMe(session) : null;
  if (session.kind === "member" && !me) redirect("/signin");

  return (
    <EnvProvider env={session.env} demo={session.kind === "demo"} me={me}>
      <QueryProvider>
        <div className="flex min-h-screen bg-bg text-ink">
          <Sidebar />
          <div className="flex min-w-0 flex-1 flex-col">
            <EnvBand />
            <Topbar />
            <main className="flex w-full max-w-[1320px] flex-col gap-5 p-6">{children}</main>
          </div>
        </div>
      </QueryProvider>
    </EnvProvider>
  );
}
