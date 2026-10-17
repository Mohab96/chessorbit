/**
 * Centralized data-source switch (mock vs. live backend).
 *
 * Mock mode is ON when:
 *   - `VITE_USE_MOCKS=1` is set at build/dev time, OR
 *   - the initial `GET /api/healthz` probe fails (backend not running).
 *
 * The probe runs once, before the app renders (see main.tsx), and the result is
 * cached for the session.
 */
export type DataMode = "live" | "mock";

let mode: DataMode | null = null;
let initPromise: Promise<DataMode> | null = null;

async function probeBackend(): Promise<DataMode> {
  if (import.meta.env.VITE_USE_MOCKS === "1") return "mock";
  const candidates = ["/api/healthz", "/healthz"];
  for (const path of candidates) {
    try {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 2500);
      const res = await fetch(path, {
        credentials: "include",
        signal: controller.signal,
        headers: { Accept: "application/json" },
      });
      clearTimeout(timer);
      if (res.ok) return "live";
    } catch {
      // try the next candidate / fall through to mock
    }
  }
  return "mock";
}

/** Runs the probe once and caches the mode. Safe to call from anywhere. */
export function initDataSource(): Promise<DataMode> {
  if (mode) return Promise.resolve(mode);
  if (!initPromise) {
    initPromise = probeBackend().then((m) => {
      mode = m;
      return m;
    });
  }
  return initPromise;
}

/** `null` until initDataSource() has resolved. */
export function getDataMode(): DataMode | null {
  return mode;
}

export function isMockMode(): boolean {
  return mode === "mock";
}

export function __setDataModeForTests(m: DataMode): void {
  mode = m;
  initPromise = Promise.resolve(m);
}
