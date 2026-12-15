import { useAuthStore } from "@/stores/auth";
import { renew, logout } from "@/utils/auth";
import { baseURL, origin } from "@/utils/constants";
import { encodePath } from "@/utils/url";

export class StatusError extends Error {
  constructor(
    message: string,
    public status?: number,
    public is_canceled?: boolean
  ) {
    super(message);
    this.name = "StatusError";
  }
}

export async function fetchURL(
  url: string,
  opts: ApiOpts = {},
  auth = true
): Promise<Response> {
  const authStore = useAuthStore();

  opts = opts || {};
  opts.headers = opts.headers || {};

  const { headers, ...rest } = opts;
  let res;
  try {
    res = await fetch(`${baseURL}${url}`, {
      headers: {
        ...(auth ? { "X-Auth": authStore.jwt } : {}),
        ...headers,
      },
      ...rest,
    });
  } catch (e) {
    // Check if the error is an intentional cancellation
    if (e instanceof Error && e.name === "AbortError") {
      throw new StatusError("000 No connection", 0, true);
    }
    throw new StatusError("000 No connection", 0);
  }

  if (res.status < 200 || res.status > 299) {
    const body = await res.text();
    const error = new StatusError(
      body || `${res.status} ${res.statusText}`,
      res.status
    );

    if (auth && res.status == 401) {
      logout();
    }

    throw error;
  }

  if (auth && res.headers.get("X-Renew-Token") === "true") {
    try {
      await renew(authStore.jwt);
    } catch (e) {
      if (e instanceof StatusError && e.status === 401) {
        logout();
      }
      throw e;
    }
  }

  return res;
}

export async function fetchJSON<T>(url: string, opts?: ApiOpts): Promise<T> {
  const res = await fetchURL(url, opts);

  if (!res.ok) {
    throw new StatusError(`${res.status} ${res.statusText}`, res.status);
  }

  // 204 No Content has no body to parse; callers treat it as an empty result.
  if (res.status === 204) {
    return {} as T;
  }

  return res.json() as Promise<T>;
}

export function removePrefix(url: string): string {
  url = url.split("/").splice(2).join("/");

  if (url === "") url = "/";
  if (url[0] !== "/") url = "/" + url;
  return url;
}

export function createURL(endpoint: string, searchParams = {}): string {
  const prefix = baseURL.endsWith("/") ? baseURL : baseURL + "/";
  const path = endpoint.startsWith("/") ? endpoint.slice(1) : endpoint;
  const url = new URL(prefix + encodePath(path), origin);
  url.search = new URLSearchParams(searchParams).toString();

  return url.toString();
}

export function setSafeTimeout(callback: () => void, delay: number): number {
  const MAX_DELAY = 86_400_000;
  let remaining = delay;

  function scheduleNext(): number {
    if (remaining <= MAX_DELAY) {
      return window.setTimeout(callback, remaining);
    } else {
      return window.setTimeout(() => {
        remaining -= MAX_DELAY;
        scheduleNext();
      }, MAX_DELAY);
    }
  }

  return scheduleNext();
}
