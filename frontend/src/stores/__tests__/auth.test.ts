import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/i18n", () => ({
  detectLocale: vi.fn(() => "en"),
  setLocale: vi.fn(),
}));

import { useAuthStore } from "@/stores/auth";

describe("auth store", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("starts logged out with empty jwt and no timer", () => {
    const store = useAuthStore();
    expect(store.isLoggedIn).toBe(false);
    expect(store.jwt).toBe("");
    expect(store.logoutTimer).toBeNull();
  });

  it("tracks login state from the user object", () => {
    const store = useAuthStore();
    store.setUser({ username: "u" } as IUser);
    expect(store.isLoggedIn).toBe(true);
    store.setUser(null as unknown as IUser);
    expect(store.isLoggedIn).toBe(false);
  });

  it("merges partial user updates without dropping existing fields", () => {
    const store = useAuthStore();
    store.setUser({ username: "u", locale: "en" } as IUser);
    store.updateUser({ username: "renamed" });
    expect(store.user?.username).toBe("renamed");
    expect(store.user?.locale).toBe("en");
  });

  it("stores and clears the logout timer", () => {
    const store = useAuthStore();
    store.setLogoutTimer(42);
    expect(store.logoutTimer).toBe(42);
    store.clearUser();
    expect(store.logoutTimer).toBeNull();
    expect(store.isLoggedIn).toBe(false);
  });
});
