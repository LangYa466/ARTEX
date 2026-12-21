"use client";

import { createContext, useContext, useEffect, useState } from "react";

import { type StoreApi, useStore } from "zustand";

import { type FontKey, fontRegistry } from "@/lib/fonts/registry";
import {
  CONTENT_LAYOUT_VALUES,
  NAVBAR_STYLE_VALUES,
  SIDEBAR_COLLAPSIBLE_VALUES,
  SIDEBAR_VARIANT_VALUES,
} from "@/lib/preferences/layout";
import {
  applyContentLayout,
  applyFont,
  applyNavbarStyle,
  applySidebarCollapsible,
  applySidebarVariant,
} from "@/lib/preferences/layout-utils";
import { persistPreference } from "@/lib/preferences/preferences-storage";
import { THEME_MODE_VALUES, THEME_PRESET_VALUES } from "@/lib/preferences/theme";
import { applyThemeMode, applyThemePreset, subscribeToSystemTheme } from "@/lib/preferences/theme-utils";

import { createPreferencesStore, type PreferencesState } from "./preferences-store";

const PreferencesStoreContext = createContext<StoreApi<PreferencesState> | null>(null);

const FONT_VALUES = Object.keys(fontRegistry) as FontKey[];

function getSafeValue<T extends string>(raw: string | null, allowed: readonly T[]): T | undefined {
  if (!raw) return undefined;
  return allowed.includes(raw as T) ? (raw as T) : undefined;
}

function readDomState(): Partial<PreferencesState> {
  const root = document.documentElement;

  const themeModeAttr = getSafeValue(root.getAttribute("data-theme-mode"), THEME_MODE_VALUES);
  const resolvedAttr = getSafeValue(root.getAttribute("data-resolved-theme"), ["light", "dark"] as const);
  const resolvedMode = resolvedAttr ?? (root.classList.contains("dark") ? "dark" : "light");

  return {
    themeMode: themeModeAttr ?? resolvedMode,
    resolvedThemeMode: resolvedMode,
    themePreset: getSafeValue(root.getAttribute("data-theme-preset"), THEME_PRESET_VALUES),
    font: getSafeValue(root.getAttribute("data-font"), FONT_VALUES),
    contentLayout: getSafeValue(root.getAttribute("data-content-layout"), CONTENT_LAYOUT_VALUES),
    navbarStyle: getSafeValue(root.getAttribute("data-navbar-style"), NAVBAR_STYLE_VALUES),
    sidebarVariant: getSafeValue(root.getAttribute("data-sidebar-variant"), SIDEBAR_VARIANT_VALUES),
    sidebarCollapsible: getSafeValue(root.getAttribute("data-sidebar-collapsible"), SIDEBAR_COLLAPSIBLE_VALUES),
  };
}

export const PreferencesStoreProvider = ({
  children,
  themeMode,
  themePreset,
  font,
  contentLayout,
  navbarStyle,
}: {
  children: React.ReactNode;
  themeMode: PreferencesState["themeMode"];
  themePreset: PreferencesState["themePreset"];
  font: PreferencesState["font"];
  contentLayout: PreferencesState["contentLayout"];
  navbarStyle: PreferencesState["navbarStyle"];
}) => {
  const [store] = useState<StoreApi<PreferencesState>>(() =>
    createPreferencesStore({
      themeMode,
      themePreset,
      font,
      contentLayout,
      navbarStyle,
    }),
  );

  // Hydrate the store from the boot script's DOM decision before wiring effects.
  useEffect(() => {
    const domState = readDomState();
    store.setState((prev) => ({
      ...prev,
      ...domState,
      isSynced: true,
    }));
  }, [store]);

  useEffect(() => {
    const applyFromMode = (mode: PreferencesState["themeMode"]) => {
      const resolved = applyThemeMode(mode);
      store.setState((prev) => (prev.resolvedThemeMode === resolved ? prev : { ...prev, resolvedThemeMode: resolved }));
      return resolved;
    };

    applyFromMode(store.getState().themeMode);

    // Keep one media listener armed for the whole provider lifetime: when the OS
    // flips dark/light while mode == "system", the DOM and store follow immediately.
    const unsubscribeMedia = subscribeToSystemTheme(() => {
      if (store.getState().themeMode !== "system") return;
      applyFromMode("system");
    });

    const unsubscribeStore = store.subscribe((state, prev) => {
      if (state.themeMode !== prev.themeMode) {
        applyFromMode(state.themeMode);
        void persistPreference("theme_mode", state.themeMode);
      }
      if (state.themePreset !== prev.themePreset) {
        applyThemePreset(state.themePreset);
        void persistPreference("theme_preset", state.themePreset);
      }
      if (state.font !== prev.font) {
        applyFont(state.font);
        void persistPreference("font", state.font);
      }
      if (state.contentLayout !== prev.contentLayout) {
        applyContentLayout(state.contentLayout);
        void persistPreference("content_layout", state.contentLayout);
      }
      if (state.navbarStyle !== prev.navbarStyle) {
        applyNavbarStyle(state.navbarStyle);
        void persistPreference("navbar_style", state.navbarStyle);
      }
      if (state.sidebarVariant !== prev.sidebarVariant) {
        applySidebarVariant(state.sidebarVariant);
        void persistPreference("sidebar_variant", state.sidebarVariant);
      }
      if (state.sidebarCollapsible !== prev.sidebarCollapsible) {
        applySidebarCollapsible(state.sidebarCollapsible);
        void persistPreference("sidebar_collapsible", state.sidebarCollapsible);
      }
    });

    return () => {
      unsubscribeMedia();
      unsubscribeStore();
    };
  }, [store]);

  return <PreferencesStoreContext.Provider value={store}>{children}</PreferencesStoreContext.Provider>;
};

export const usePreferencesStore = <T,>(selector: (state: PreferencesState) => T): T => {
  const store = useContext(PreferencesStoreContext);
  if (!store) throw new Error("Missing PreferencesStoreProvider");
  return useStore(store, selector);
};
