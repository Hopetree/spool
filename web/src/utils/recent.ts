export interface RecentItem {
  id: string;
  name: string;
  visited_at: number;
}

export type RecentKind = "tools" | "flows";

/** Recent access is browser-local only; it is never stored on the server. */
export const MAX_RECENT_ITEMS = 5;

const storagePrefixes: Record<RecentKind, string> = {
  tools: "spool.recentTools",
  flows: "spool.recentFlows",
};

function storageKey(kind: RecentKind, userKey: string | undefined): string {
  return `${storagePrefixes[kind]}.${userKey || "anonymous"}`;
}

export function loadRecentItems(kind: RecentKind, userKey: string | undefined): RecentItem[] {
  try {
    const raw = localStorage.getItem(storageKey(kind, userKey));
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((item): item is RecentItem => {
        if (!item || typeof item !== "object") return false;
        const record = item as Partial<RecentItem>;
        return typeof record.id === "string" && typeof record.name === "string";
      })
      .slice(0, MAX_RECENT_ITEMS);
  } catch {
    return [];
  }
}

export function recordRecentItem(
  kind: RecentKind,
  userKey: string | undefined,
  item: { id: string; name: string },
): void {
  if (!item.id) return;
  const next: RecentItem[] = [
    { id: item.id, name: item.name, visited_at: Date.now() },
    ...loadRecentItems(kind, userKey).filter((entry) => entry.id !== item.id),
  ].slice(0, MAX_RECENT_ITEMS);
  try {
    localStorage.setItem(storageKey(kind, userKey), JSON.stringify(next));
  } catch {
    // Private mode or full storage: recent items are best-effort only.
  }
}
