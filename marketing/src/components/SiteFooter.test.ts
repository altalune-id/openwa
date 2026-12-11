import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import SiteFooter from "./SiteFooter.vue";

const props = {
  apps: [
    { name: "A", href: "https://x.test/a/" },
    { name: "B", href: "https://x.test/b/" },
  ],
  legal: [{ label: "Terms", href: "https://x.test/terms" }],
  resources: [{ label: "GitHub", href: "https://github.com/x" }],
  tagline: "Tagline",
  copyright: "© 2026 x",
  localeHref: "/id/",
  localeLabel: "Bahasa Indonesia",
  columnTitles: { apps: "Apps", legal: "Legal", resources: "Resources" },
};

describe("SiteFooter", () => {
  it("renders every entry as a real link", () => {
    const hrefs = mount(SiteFooter, { props })
      .findAll("a")
      .map((a) => a.attributes("href"));
    for (const href of [
      "https://x.test/a/",
      "https://x.test/b/",
      "https://x.test/terms",
      "https://github.com/x",
      "/id/",
    ])
      expect(hrefs).toContain(href);
  });

  it("lays the brand and three titled columns in one wrapping row, spaced between", () => {
    const w = mount(SiteFooter, { props });
    expect(w.find("[data-columns]").classes()).toEqual(
      expect.arrayContaining(["flex", "flex-wrap", "justify-between"]),
    );
    expect(w.findAll("[data-column]")).toHaveLength(3);
    expect(w.findAll("[data-footer-title]").map((h) => h.text())).toEqual([
      "Apps",
      "Legal",
      "Resources",
    ]);
  });

  it("renders an optional note and the brand slot", () => {
    const w = mount(SiteFooter, {
      props: { ...props, note: "Trademarks." },
      slots: { brand: "<p data-b>Brand</p>" },
    });
    expect(w.find("[data-note]").text()).toBe("Trademarks.");
    expect(w.find("[data-b]").exists()).toBe(true);
  });
});
