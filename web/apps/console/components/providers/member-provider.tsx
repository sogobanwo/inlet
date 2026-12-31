"use client";

import { createContext, useContext } from "react";
import type { Member } from "@/lib/types";

const MemberContext = createContext<Member | null>(null);

export function MemberProvider({ member, children }: { member: Member; children: React.ReactNode }) {
  return <MemberContext.Provider value={member}>{children}</MemberContext.Provider>;
}

/** The signed-in person. The API enforces roles; these only hide what would fail. */
export function useMember() {
  const member = useContext(MemberContext);
  if (!member) throw new Error("useMember needs a MemberProvider");
  return {
    ...member,
    canOperate: member.role === "superadmin" || member.role === "ops",
    canManageTeam: member.role === "superadmin",
  };
}
