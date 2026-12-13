import type { ReactNode } from "react";
import { Navigate } from "react-router-dom";
import { useAuthStore, type Role } from "../stores/auth";

export default function RoleRoute({ roles, children }: { roles: Role[]; children: ReactNode }) {
  const user = useAuthStore((state) => state.user);
  if (!user) return null;
  if (!roles.includes(user.role)) return <Navigate to="/" replace />;
  return <>{children}</>;
}
