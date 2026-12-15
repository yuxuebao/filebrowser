import { describe, it, expect, vi, beforeEach } from "vitest";

// api/utils.ts reads bare `origin` (a browser global) and window.setTimeout
// at call time. Set the globals before the module graph is imported.
vi.hoisted(() => {
  Object.defineProperty(globalThis, "origin", {
    value: "https://example.com",
    writable: true,
    configurable: true,
  });
  // Node has no `window`; provide one whose setTimeout delegates to the
  // current global (so vi.useFakeTimers() can intercept it).
  if (!("window" in globalThis)) {
    (globalThis as Record<string, unknown>).window = {};
  }
  (globalThis as Record<string, unknown>).window.setTimeout = (
    ...args: Parameters<typeof setTimeout>
  ) => globalThis.setTimeout(...args);
});

// api/utils.ts imports window-bound constants at module load. Stub them so
// the module graph loads in the node test environment.
vi.mock("@/stores/auth", () => ({
  useAuthStore: vi.fn(() => ({ jwt: "test-jwt" })),
}));
vi.mock("@/utils/auth", () => ({
  renew: vi.fn(),
  logout: vi.fn(),
}));
vi.mock("@/utils/constants", () => ({
  baseURL: "/api",
  origin: "https://example.com",
}));
vi.mock("@/utils/url", () => ({
  encodePath: (value: string) =>
    value
      .split("/")
      .map((v) => encodeURIComponent(v))
      .join("/"),
}));

import {
  StatusError,
  fetchURL,
  fetchJSON,
  removePrefix,
  createURL,
  setSafeTimeout,
} from "@/api/utils";
import { renew, logout } from "@/utils/auth";

function mockFetch(opts: {
  status?: number;
  statusText?: string;
  body?: string;
  renew?: boolean;
  reject?: Error;
  headers?: Record<string, string>;
}) {
  const headers = new Headers(opts.headers || {});
  if (opts.renew) headers.set("X-Renew-Token", "true");
  const status = opts.status ?? 200;
  const response = {
    status,
    ok: status >= 200 && status < 300,
    statusText: opts.statusText ?? "OK",
    headers,
    text: vi.fn().mockResolvedValue(opts.body ?? ""),
    json: vi.fn().mockResolvedValue({ ok: true }),
  };
  const spy = vi.fn();
  if (opts.reject) {
    spy.mockRejectedValue(opts.reject);
  } else {
    spy.mockResolvedValue(response);
  }
  vi.stubGlobal("fetch", spy);
  return { spy, response };
}

describe("StatusError", () => {
  it("carries status and cancellation flags", () => {
    const err = new StatusError("boom", 404, true);
    expect(err).toBeInstanceOf(Error);
    expect(err.name).toBe("StatusError");
    expect(err.status).toBe(404);
    expect(err.is_canceled).toBe(true);
  });
});

describe("removePrefix", () => {
  it("drops the first two path segments and normalizes to a leading slash", () => {
    // Callers pass browser URLs whose first segment is the base path and
    // second is the route (e.g. /files), keeping the resource path behind them.
    expect(removePrefix("/files/scope/a/b.txt")).toBe("/scope/a/b.txt");
    expect(removePrefix("/api/share/abc")).toBe("/share/abc");
    expect(removePrefix("/only/two")).toBe("/two");
    expect(removePrefix("/one")).toBe("/");
  });
});

describe("fetchURL", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.unstubAllGlobals();
  });

  it("injects X-Auth header and returns 2xx responses", async () => {
    const { spy } = mockFetch({ status: 200 });
    const res = await fetchURL("/resources", { method: "GET" });
    expect(res.status).toBe(200);
    expect(spy).toHaveBeenCalledWith(
      "/api/resources",
      expect.objectContaining({
        headers: expect.objectContaining({ "X-Auth": "test-jwt" }),
      })
    );
  });

  it("renews the token when X-Renew-Token is true", async () => {
    mockFetch({ status: 200, renew: true });
    await fetchURL("/resources", {});
    expect(renew).toHaveBeenCalledWith("test-jwt");
  });

  it("does not renew on 401 even when X-Renew-Token is set", async () => {
    mockFetch({
      status: 401,
      statusText: "Unauthorized",
      body: "no",
      renew: true,
    });
    await expect(fetchURL("/resources", {})).rejects.toBeInstanceOf(
      StatusError
    );
    expect(renew).not.toHaveBeenCalled();
    expect(logout).toHaveBeenCalled();
  });

  it("does not send X-Auth when auth=false", async () => {
    const { spy } = mockFetch({ status: 200 });
    await fetchURL("/login", { method: "POST" }, false);
    const [, init] = spy.mock.calls[0];
    expect(init.headers).not.toHaveProperty("X-Auth");
  });

  it("does not renew when auth=false", async () => {
    mockFetch({ status: 200, renew: true });
    await fetchURL("/resources", {}, false);
    expect(renew).not.toHaveBeenCalled();
  });

  it("throws StatusError with body on non-2xx", async () => {
    mockFetch({ status: 500, statusText: "Server Error", body: "oops" });
    await expect(fetchURL("/resources", {})).rejects.toMatchObject({
      name: "StatusError",
      status: 500,
      message: "oops",
    });
  });

  it("logs out on 401", async () => {
    mockFetch({ status: 401, statusText: "Unauthorized", body: "no" });
    await expect(fetchURL("/resources", {})).rejects.toBeInstanceOf(
      StatusError
    );
    expect(logout).toHaveBeenCalled();
  });

  it("maps AbortError to a canceled StatusError", async () => {
    mockFetch({
      reject: Object.assign(new Error("aborted"), { name: "AbortError" }),
    });
    await expect(fetchURL("/resources", {})).rejects.toMatchObject({
      status: 0,
      is_canceled: true,
    });
  });

  it("maps network errors to a non-canceled StatusError", async () => {
    mockFetch({ reject: new Error("network down") });
    await expect(fetchURL("/resources", {})).rejects.toMatchObject({
      status: 0,
      is_canceled: undefined,
    });
  });
});

describe("fetchJSON", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.unstubAllGlobals();
  });

  it("parses JSON on 200", async () => {
    mockFetch({ status: 200 });
    await expect(fetchJSON("/api/info")).resolves.toEqual({ ok: true });
  });

  it("returns an empty object on 204", async () => {
    mockFetch({ status: 204 });
    await expect(fetchJSON("/api/no-content")).resolves.toEqual({});
  });
});

describe("createURL", () => {
  it("joins baseURL, encodes each path segment and appends query params", () => {
    const url = createURL("/resources/my file.txt", { q: "a b", page: "2" });
    // createURL normalizes the baseURL/endpoint boundary: a leading slash on
    // the endpoint must not produce a double slash.
    expect(url).toBe(
      "https://example.com/api/resources/my%20file.txt?q=a+b&page=2"
    );
  });
});

describe("setSafeTimeout", () => {
  it("schedules delays above MAX_DELAY in chunks", () => {
    vi.useFakeTimers();
    const callback = vi.fn();
    setSafeTimeout(callback, 86_400_000 * 2 + 1000);
    // one day + one day + remainder requires three nested timers
    vi.advanceTimersByTime(86_400_000);
    vi.advanceTimersByTime(86_400_000);
    vi.advanceTimersByTime(1000);
    expect(callback).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });

  it("schedules short delays directly", () => {
    vi.useFakeTimers();
    const callback = vi.fn();
    setSafeTimeout(callback, 100);
    vi.advanceTimersByTime(100);
    expect(callback).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });
});
