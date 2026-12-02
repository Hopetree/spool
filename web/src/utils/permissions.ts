import type { Role } from "../stores/auth";

/** Resource management (hosts, credentials, tools, flows, schedules) is
 * available to admins and operators. System configuration stays admin-only. */
export function canManageAssets(role: Role | undefined | null): boolean {
  return role === "admin" || role === "operator";
}

/** Hosts, host groups and credentials are viewable by operators but managed
 * only by admins; credential secrets never leave the server. */
export function canViewSensitiveAssets(role: Role | undefined | null): boolean {
  return role === "admin" || role === "operator";
}

export function canManageSensitiveAssets(role: Role | undefined | null): boolean {
  return role === "admin";
}
