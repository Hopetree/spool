import type { Role } from "../stores/auth";

/** Resource management (hosts, credentials, tools, flows, schedules) is
 * available to admins and operators. System configuration stays admin-only. */
export function canManageAssets(role: Role | undefined | null): boolean {
  return role === "admin" || role === "operator";
}
