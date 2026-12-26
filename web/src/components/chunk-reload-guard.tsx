"use client";

import * as React from "react";

import { CHUNK_RELOAD_COOLDOWN_MS, isStaleChunkFailure } from "@/lib/chunk-reload";

const RELOAD_KEY = "artex.chunk-reload";

type FailureSource = { filename?: string; message?: string };

// Reloads once when a chunk from a previous deployment fails, so the page loads
// the scripts that belong to the HTML it was just served.
export function ChunkReloadGuard() {
  React.useEffect(() => {
    let storage: Storage | undefined;
    try {
      storage = window.sessionStorage;
    } catch {
      return;
    }
    let lastReload = Number(storage.getItem(RELOAD_KEY) ?? 0);

    const reload = (source: FailureSource) => {
      const now = Date.now();
      if (!isStaleChunkFailure(source) || now - lastReload < CHUNK_RELOAD_COOLDOWN_MS) return;
      lastReload = now;
      storage.setItem(RELOAD_KEY, String(now));
      window.location.reload();
    };
    const onError = (event: ErrorEvent) => reload({ filename: event.filename, message: event.message });
    const onRejection = (event: PromiseRejectionEvent) => {
      const reason: unknown = event.reason;
      if (!(reason instanceof Error)) return;
      reload({ filename: (reason as Error & { filename?: string }).filename, message: reason.message });
    };
    window.addEventListener("error", onError);
    window.addEventListener("unhandledrejection", onRejection);
    return () => {
      window.removeEventListener("error", onError);
      window.removeEventListener("unhandledrejection", onRejection);
    };
  }, []);

  return null;
}
