import type { ReactNode } from "react";
import { Navigate, Outlet, useLocation } from "react-router";
import { useAuth } from "../model/AuthProvider";
import { SessionRecovery } from "../ui/SessionRecovery";

export function RequireAuth({ children }: { children?: ReactNode }): ReactNode {
  const { user, status } = useAuth();
  const location = useLocation();
  if (status === "restoring" || status === "error") return <SessionRecovery />;
  if (!user) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search + location.hash }} />;
  }
  return children ?? <Outlet />;
}
