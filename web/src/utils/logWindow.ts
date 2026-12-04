/** Keep only the newest lines for rendering while preserving the full list elsewhere. */
export function logWindow<T>(lines: T[], limit: number): { items: T[]; hidden: number } {
  const size = Math.max(1, Math.trunc(limit));
  const hidden = Math.max(0, lines.length - size);
  return { items: hidden > 0 ? lines.slice(hidden) : lines, hidden };
}
