"use client";

import { createContext, useCallback, useContext, useMemo, useState } from "react";

interface TenantScope {
  name: string;
  id: string;
}

interface TenantContextValue {
  scoped: TenantScope | null;
  enterTenant: (scope: TenantScope) => void;
  exitTenant: () => void;
}

const TenantContext = createContext<TenantContextValue>({
  scoped: null,
  enterTenant: () => {},
  exitTenant: () => {},
});

/**
 * Tenant scope for cross-tenant drill-in. Entering a tenant shows a persistent
 * banner; every scoped lookup is audited. Session-only, never persisted.
 */
export function TenantProvider({ children }: { children: React.ReactNode }) {
  const [scoped, setScoped] = useState<TenantScope | null>(null);

  const enterTenant = useCallback((scope: TenantScope) => setScoped(scope), []);
  const exitTenant = useCallback(() => setScoped(null), []);

  const value = useMemo(
    () => ({ scoped, enterTenant, exitTenant }),
    [scoped, enterTenant, exitTenant],
  );

  return <TenantContext.Provider value={value}>{children}</TenantContext.Provider>;
}

export function useTenantScope() {
  return useContext(TenantContext);
}
