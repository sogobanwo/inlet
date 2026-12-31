import { redirect } from "next/navigation";
import { MemberProvider } from "@/components/providers/member-provider";
import { QueryProvider } from "@/components/providers/query-provider";
import { Sidebar } from "@/components/shell/sidebar";
import { Topbar } from "@/components/shell/topbar";
import { getMember } from "@/lib/session";

export default async function ConsoleLayout({ children }: { children: React.ReactNode }) {
  const member = await getMember();
  if (!member) redirect("/signin");

  return (
    <MemberProvider member={member}>
      <QueryProvider>
        <div className="flex min-h-screen bg-bg text-ink">
          <Sidebar />
          <div className="flex min-w-0 flex-1 flex-col">
            <Topbar />
            <main className="flex w-full max-w-[1360px] flex-col gap-5 p-4 sm:p-6">{children}</main>
          </div>
        </div>
      </QueryProvider>
    </MemberProvider>
  );
}
