"use client";

import { createContext, useContext, useEffect, useState } from "react";

import { type StoreApi, useStore } from "zustand";

import {
  applyContentLayout,
  applyFont,
  applyNavbarStyle,
  applySidebarCollapsible,
  applySidebarVariant,
} from "@/lib/preferences/layout-utils";
import { PREFERENCE_DEFAULTS, PREFERENCE_VALUES, type PreferenceKey } from "@/lib/preferences/preferences-config";
import { persistPreference } from "@/lib/preferences/preferences-storage";
import { applyThemeMode, applyThemePreset, subscribeToSystemTheme } from "@/lib/preferences/theme-utils";

import { createPreferencesStore, type PreferencesState } from "./preferences-store";

const PreferencesStoreContext = createContext<StoreApi<PreferencesState> | null>(null);

function readDomState(): Partial<PreferencesState> {
  const root = document.documentElement;
  function read<K extends PreferenceKey>(key: K) {
    const raw = root.getAttribute(`data-${key.replaceAll("_", "-")}`);
    return PREFERENCE_VALUES[key].find((value) => value === raw) ?? PREFERENCE_DEFAULTS[key];
  }

  return {
    themeMode: read("theme_mode"),
    resolvedThemeMode: root.classList.contains("dark") ? "dark" : "light",
    themePreset: read("theme_preset"),
    font: read("font"),
    contentLayout: read("content_layout"),
    navbarStyle: read("navbar_style"),
    sidebarVariant: read("sidebar_variant"),
    sidebarCollapsible: read("sidebar_collapsible"),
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
    store.setState(readDomState());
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
