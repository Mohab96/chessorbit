/**
 * Fetch wrapper: always sends session cookies, throws ApiError on !ok, and
 * transparently routes to the in-memory mock backend when mock mode is active.
 */
import { initDataSource } from "./dataSource";
import { ApiError } from "./errors";
import { mockRequest } from "./mocks";

export type ApiFetchInit = Omit<RequestInit, "body"> & { body?: unknown };

export async function apiFetch<T>(path: string, init: ApiFetchInit = {}): Promise<T> {
  const mode = await initDataSource();

  let body: BodyInit | undefined;
  const headers = new Headers(init.headers);
  if (init.body !== undefined) {
    if (
      typeof init.body === "string" ||
      init.body instanceof FormData ||
      init.body instanceof Blob ||
      init.body instanceof URLSearchParams
    ) {
      body = init.body as BodyInit;
    } else {
      body = JSON.stringify(init.body);
      if (!headers.has("Content-Type")) headers.set("Content-Type", "application/json");
    }
  }

  if (mode === "mock") {
    return mockRequest<T>(path, {
      ...init,
      body: typeof body === "string" ? body : body ? JSON.stringify(init.body) : undefined,
    });
  }

  const res = await fetch(path, {
    ...init,
    body,
    headers,
    credentials: "include",
  });

  if (!res.ok) {
    let message = res.statusText || `HTTP ${res.status}`;
    let detail: string | undefined;
    try {
      const data = (await res.json()) as { error?: string; detail?: string };
      if (data.error) message = data.error;
      detail = data.detail;
    } catch {
      // non-JSON error body — keep the status text
    }
    throw new ApiError(res.status, message, detail);
  }

  if (res.status === 204) return undefined as T;
  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

/** Convenience wrappers. */
export const api = {
  get: <T>(path: string, init?: ApiFetchInit) => apiFetch<T>(path, { ...init, method: "GET" }),
  post: <T>(path: string, body?: unknown, init?: ApiFetchInit) =>
    apiFetch<T>(path, { ...init, method: "POST", body }),
  patch: <T>(path: string, body?: unknown, init?: ApiFetchInit) =>
    apiFetch<T>(path, { ...init, method: "PATCH", body }),
  del: <T>(path: string, body?: unknown, init?: ApiFetchInit) =>
    apiFetch<T>(path, { ...init, method: "DELETE", body }),
};
