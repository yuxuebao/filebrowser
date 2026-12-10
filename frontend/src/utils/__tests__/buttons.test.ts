import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import buttons from "../buttons";

function iconFixture() {
  const icon = {
    innerHTML: "check",
    dataset: {} as Record<string, string>,
    style: { opacity: "1" },
    classList: { add: vi.fn(), remove: vi.fn() },
  };
  vi.stubGlobal("document", { querySelector: vi.fn(() => icon) });
  return icon;
}

describe("button state helpers", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("loading remembers the original icon and swaps in the spinner", () => {
    const icon = iconFixture();

    buttons.loading("save");
    expect(icon.dataset.icon).toBe("check");
    expect(icon.style.opacity).toBe("0");

    vi.advanceTimersByTime(100);
    expect(icon.classList.add).toHaveBeenCalledWith("spin");
    expect(icon.innerHTML).toBe("autorenew");
    expect(icon.style.opacity).toBe("1");

    // A second loading call while already spinning is a no-op.
    buttons.loading("save");
    expect(icon.dataset.icon).toBe("check");
  });

  it("done restores the original icon and clears the spinner", () => {
    const icon = iconFixture();
    icon.dataset.icon = "check";
    icon.innerHTML = "autorenew";

    buttons.done("save");
    expect(icon.style.opacity).toBe("0");

    vi.advanceTimersByTime(100);
    expect(icon.classList.remove).toHaveBeenCalledWith("spin");
    expect(icon.innerHTML).toBe("check");
    expect(icon.style.opacity).toBe("1");
  });

  it("success shows a checkmark, then restores the original icon", () => {
    const icon = iconFixture();
    icon.dataset.icon = "check";

    buttons.success("save");
    vi.advanceTimersByTime(100);
    expect(icon.classList.remove).toHaveBeenCalledWith("spin");
    expect(icon.innerHTML).toBe("done");

    vi.advanceTimersByTime(500);
    expect(icon.style.opacity).toBe("0");

    vi.advanceTimersByTime(100);
    expect(icon.innerHTML).toBe("check");
    expect(icon.style.opacity).toBe("1");
  });

  it("missing buttons are reported without throwing", () => {
    const log = vi.spyOn(console, "log").mockImplementation(() => {});
    vi.stubGlobal("document", { querySelector: () => null });

    expect(() => {
      buttons.loading("missing");
      buttons.done("missing");
      buttons.success("missing");
    }).not.toThrow();
    expect(log).toHaveBeenCalledTimes(3);
  });
});
