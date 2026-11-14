import { describe, expect, it } from "vitest";
import { buildQuotaWindows, clampPercent, quotaLevel, type OrcaQuotaWindow, type OrcaRateLimit } from "../orca-quota-helpers";

const win = (usedPercent: number): OrcaQuotaWindow => ({ usedPercent, windowMinutes: 300, resetsAt: 0, resetDescription: "" });
const base: OrcaRateLimit = { provider: "claude", status: "ok", error: null, updatedAt: 1 };

describe("quotaLevel", () => {
  it("maps percent to level at the 70 and 90 boundaries", () => {
    expect(quotaLevel(0)).toBe("normal");
    expect(quotaLevel(69.9)).toBe("normal");
    expect(quotaLevel(70)).toBe("warning");
    expect(quotaLevel(89.9)).toBe("warning");
    expect(quotaLevel(90)).toBe("destructive");
    expect(quotaLevel(100)).toBe("destructive");
  });
});

describe("clampPercent", () => {
  it("clamps to 0-100 and handles non-finite values", () => {
    expect(clampPercent(-5)).toBe(0);
    expect(clampPercent(140)).toBe(100);
    expect(clampPercent(42)).toBe(42);
    expect(clampPercent(Number.NaN)).toBe(0);
  });
});

describe("buildQuotaWindows", () => {
  it("returns present windows in display order and skips null or absent ones", () => {
    const limit: OrcaRateLimit = { ...base, weekly: win(10), session: win(50), monthly: null };
    expect(buildQuotaWindows(limit).map((w) => w.key)).toEqual(["session", "weekly"]);
    expect(buildQuotaWindows({ ...base, fableWeekly: win(1) }).map((w) => w.key)).toEqual(["fableWeekly"]);
    expect(buildQuotaWindows(base)).toEqual([]);
  });
});
