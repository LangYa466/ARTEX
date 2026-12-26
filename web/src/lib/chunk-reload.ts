const CHUNK_URL = /\/_next\/static\/chunks\//;
export const CHUNK_RELOAD_COOLDOWN_MS = 30_000;

// True when a failed load points at a build chunk, which only happens when a
// page is still running scripts cached from a previous deployment.
export function isStaleChunkFailure(source: { filename?: string; message?: string }): boolean {
  if (source.filename && CHUNK_URL.test(source.filename)) return true;
  return !!source.message && CHUNK_URL.test(source.message) && /chunk/i.test(source.message);
}
