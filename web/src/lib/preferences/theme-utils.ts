import type { ResolvedThemeMode, ThemeMode } from "./theme";

const DARK_QUERY = "(prefers-color-scheme: dark)";

export function resolveThemeMode(mode: ThemeMode, prefersDark: boolean): ResolvedThemeMode {
  if (mode !== "system") return mode;
  return prefersDark ? "dark" : "light";
}

export function applyThemeMode(mode: ThemeMode, prefersDark: boolean): ResolvedThemeMode {
  const resolved = resolveThemeMode(mode, prefersDark);
  if (typeof document === "undefined") return resolved;
  const doc = document.documentElement;
  doc.setAttribute("data-theme-mode", mode);
  doc.setAttribute("data-resolved-theme", resolved);
  doc.classList.add("disable-transitions");
  doc.classList.toggle("dark", resolved === "dark");
  doc.style.colorScheme = resolved;
  requestAnimationFrame(() => {
    doc.classList.remove("disable-transitions");
  });
  return resolved;
}

export function applyThemePreset(value: string) {
  document.documentElement.setAttribute("data-theme-preset", value);
}

export function subscribeToSystemTheme(onChange: (prefersDark: boolean) => void): () => void {
  const media = typeof window === "undefined" ? undefined : window.matchMedia?.(DARK_QUERY);
  onChange(media?.matches ?? false);
  if (!media) return () => undefined;

  const listener = (event: MediaQueryListEvent) => {
    onChange(event.matches);
  };

  // addEventListener is missing on older Safari; keep both paths working.
  if (typeof media.addEventListener === "function") {
    media.addEventListener("change", listener);
    return () => media.removeEventListener("change", listener);
  }
  const legacy = media as MediaQueryList & {
    addListener?: (fn: (event: MediaQueryListEvent) => void) => void;
    removeListener?: (fn: (event: MediaQueryListEvent) => void) => void;
  };
  legacy.addListener?.(listener);
  return () => legacy.removeListener?.(listener);
}
