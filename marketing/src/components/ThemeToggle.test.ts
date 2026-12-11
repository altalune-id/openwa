import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { afterEach, describe, expect, it } from "vite-plus/test";
import ThemeToggle from "./ThemeToggle.vue";

describe("ThemeToggle", () => {
  afterEach(() => {
    localStorage.clear();
    delete document.documentElement.dataset.theme;
  });

  it("is a labeled button that sets data-theme and storage", async () => {
    localStorage.setItem("altalune-theme", "site-light");
    const wrapper = mount(ThemeToggle, { props: { label: "Toggle theme" } });
    await nextTick();
    const button = wrapper.find("button");
    expect(button.attributes("aria-label")).toBe("Toggle theme");
    await button.trigger("click");
    expect(document.documentElement.dataset.theme).toBe("site-dark");
    expect(localStorage.getItem("altalune-theme")).toBe("site-dark");
    await button.trigger("click");
    expect(document.documentElement.dataset.theme).toBe("site-light");
  });

  it("keeps every toggle on the page in step", async () => {
    localStorage.setItem("altalune-theme", "site-light");
    const a = mount(ThemeToggle, { props: { label: "T" } });
    const b = mount(ThemeToggle, { props: { label: "T" } });
    await nextTick();
    await a.find("button").trigger("click");
    expect(b.find("button path").attributes("d")).toBe(a.find("button path").attributes("d"));
  });

  it("rings the button on keyboard focus", () => {
    expect(
      mount(ThemeToggle, { props: { label: "T" } })
        .find("button")
        .classes(),
    ).toEqual(expect.arrayContaining(["focus-visible:outline-2", "focus-visible:outline-primary"]));
  });
});
