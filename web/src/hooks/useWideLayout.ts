import { useEffect, useState } from "react";

function useMediaQuery(query: string): boolean {
  const [matches, setMatches] = useState(() => window.matchMedia(query).matches);

  useEffect(() => {
    const media = window.matchMedia(query);
    const onChange = () => setMatches(media.matches);
    onChange();
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, [query]);

  return matches;
}

/** Tracks whether the viewport is wide enough to show optional list columns. */
export function useWideLayout(minWidth = 1420): boolean {
  return useMediaQuery(`(min-width: ${minWidth}px)`);
}

/** Tracks the phone/tablet layout breakpoint. */
export function useMobileLayout(maxWidth = 768): boolean {
  return useMediaQuery(`(max-width: ${maxWidth}px)`);
}
