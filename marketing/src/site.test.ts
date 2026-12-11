import { describe, expect, it } from "vite-plus/test";
import { isNoindex, pageUrl, site } from "./site";

describe("site", () => {
  it("builds absolute page urls under the base", () => {
    expect(site.pages.map(pageUrl)).toEqual([
      "https://altalune.id/gopenwa/",
      "https://altalune.id/gopenwa/id/",
    ]);
  });

  it("points at the GOpenWA app hosts", () => {
    expect(site.loginUrl).toBe("https://openwa.altalune.id/login");
    expect(site.mcpUrl).toBe("https://openwa.altalune.id/mcp");
    expect(site.githubUrl).toBe("https://github.com/altalune-id/openwa");
    expect(site.deployGuideUrl).toBe(
      "https://github.com/altalune-id/openwa/blob/main/docs/deployment/README.md",
    );
    expect(site.githubRepo).toBe("altalune-id/openwa");
    expect(site.releasesUrl).toBe("https://github.com/altalune-id/openwa/releases");
    expect(site.termsUrl).toBe("https://openwa.altalune.id/terms");
    expect(site.privacyUrl).toBe("https://openwa.altalune.id/privacy");
  });

  it("keeps noindex on unless the value is exactly false", () => {
    expect(isNoindex(undefined)).toBe(true);
    expect(isNoindex("1")).toBe(true);
    expect(isNoindex("")).toBe(true);
    expect(isNoindex("false")).toBe(false);
  });

  it("links every family app absolutely from the origin", () => {
    expect(site.apps.length).toBe(5);
    for (const app of site.apps) {
      expect(app.href.startsWith(`${site.origin}/`)).toBe(true);
      expect(app.href.endsWith("/")).toBe(true);
    }
  });
});
