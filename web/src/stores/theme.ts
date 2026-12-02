import { create } from "zustand";

export type ThemeMode = "light" | "dark";

const storageKey = "spool.theme";

function readTheme(): ThemeMode {
  return localStorage.getItem(storageKey) === "dark" ? "dark" : "light";
}

function applyTheme(theme: ThemeMode) {
  document.documentElement.dataset.theme = theme;
}

interface ThemeState {
  theme: ThemeMode;
  setTheme: (theme: ThemeMode) => void;
  toggle: () => void;
}

export const useThemeStore = create<ThemeState>((set, get) => ({
  theme: readTheme(),
  setTheme: (theme) => {
    localStorage.setItem(storageKey, theme);
    applyTheme(theme);
    set({ theme });
  },
  toggle: () => get().setTheme(get().theme === "dark" ? "light" : "dark"),
}));

// Apply before the first paint so login and protected pages share the same theme.
applyTheme(useThemeStore.getState().theme);
