"use client";

import { setClientCookie } from "../cookie.client";
import { setLocalStorageValue } from "../local-storage.client";
import { PREFERENCE_PERSISTENCE, type PreferenceKey } from "./preferences-config";

const PREFERENCE_COOKIE_DAYS = 365;

export async function persistPreference(key: PreferenceKey, value: string) {
  const mode = PREFERENCE_PERSISTENCE[key];
  if (mode === "none") return;

  // Mirror every durable preference to localStorage. Cookies are capped, can be
  // cleared independently, and disappear on static exports served from file://;
  // localStorage keeps the choice across reloads while cookies still cover SSR.
  setLocalStorageValue(key, value);
  if (mode === "client-cookie" || mode === "server-cookie") {
    setClientCookie(key, value, PREFERENCE_COOKIE_DAYS);
  }
}
