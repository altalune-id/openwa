import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import BrandMark from "./BrandMark.vue";

describe("BrandMark", () => {
  it("draws the console mark in currentColor, tinted by the theme's brand color", () => {
    const svg = mount(BrandMark).find("svg");
    expect(svg.attributes("stroke")).toBe("currentColor");
    expect(svg.attributes("aria-hidden")).toBe("true");
    expect(svg.classes()).toContain("text-brand");
    expect(svg.findAll("path").map((p) => p.attributes("d"))).toEqual([
      "M5 3h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-9l-4 4v-4H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z",
      "M7.5 10H11l4.5-3M11 10l4.5 3",
    ]);
  });
});
