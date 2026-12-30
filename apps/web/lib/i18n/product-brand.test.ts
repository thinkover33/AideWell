import { describe, expect, it } from "vitest";
import { activateLocale, i18n } from "./index";
import { brandProductMessages } from "./product-brand";

describe("AideWell display branding", () => {
  it("rebrands standalone names without modifying tool IDs, paths, URLs, or interpolation", () => {
    const input = {
      name: "Kandev starts. Open kandev.",
      text: "在Kandev中打开 {{name}}",
      code: "Run create_task_kandev in kandev/ or ~/.kandev with kandev.exe",
      link: "https://github.com/kdlbs/kandev",
      improveKandev: "Improve Kandev",
      workspaceSourcePlacementKandev: "Inside kandev/",
    };
    expect(brandProductMessages("task", input)).toEqual({
      ...input,
      name: "AideWell starts. Open AideWell.",
      text: "在AideWell中打开 {{name}}",
    });
    expect(input.name).toBe("Kandev starts. Open kandev.");
  });

  it("brands the eager and lazy locale catalogs while preserving the upstream action", async () => {
    try {
      for (const locale of ["en", "zh-cn", "zh-tw", "zh-hk", "pt-pt", "fr", "ja", "ko"]) {
        await activateLocale(locale);
        expect(i18n.t("sidebar:kandevHome")).toContain("AideWell");
        expect(i18n.t("system:aboutTitle")).toContain("AideWell");
        expect(i18n.t("auth:signInToYourKandevAccount")).toContain("AideWell");
        expect(i18n.t("sidebar:improveKandev")).not.toContain("AideWell");
      }
    } finally {
      await activateLocale("en");
    }
  });
});
