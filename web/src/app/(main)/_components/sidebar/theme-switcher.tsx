"use client";

import { Monitor, Moon, Sun } from "lucide-react";

import { Button } from "@/components/ui/button";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

const THEME_CYCLE = ["light", "dark", "system"] as const;

export function ThemeSwitcher() {
  const themeMode = usePreferencesStore((s) => s.themeMode);
  const resolvedThemeMode = usePreferencesStore((s) => s.resolvedThemeMode);
  const setThemeMode = usePreferencesStore((s) => s.setThemeMode);

  const cycleTheme = () => {
    const currentIndex = THEME_CYCLE.indexOf(themeMode);
    const nextTheme = THEME_CYCLE[(currentIndex + 1) % THEME_CYCLE.length];
    setThemeMode(nextTheme);
  };

  const label = themeMode === "system" ? `System (${resolvedThemeMode})` : themeMode === "dark" ? "Dark" : "Light";

  return (
    <Button size="icon" onClick={cycleTheme} aria-label={`Current theme: ${label}. Click to cycle themes`}>
      {themeMode === "system" ? <Monitor /> : resolvedThemeMode === "dark" ? <Moon /> : <Sun />}
    </Button>
  );
}
