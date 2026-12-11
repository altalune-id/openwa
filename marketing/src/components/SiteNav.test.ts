import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { describe, expect, it } from "vite-plus/test";
import SiteNav from "./SiteNav.vue";

const props = {
  appName: "App",
  links: [
    { label: "API", href: "#api" },
    { label: "FAQ", href: "#faq" },
  ],
  ctaLabel: "Get started",
  ctaHref: "https://app.example.com/login",
  locales: [
    { code: "EN", href: "/app/", hreflang: "en", name: "English", current: true },
    { code: "ID", href: "/app/id/", hreflang: "id", name: "Bahasa Indonesia", current: false },
  ],
  localeLabel: "Language",
  themeLabel: "Toggle theme",
  menuLabel: "Menu",
  github: { href: "https://github.com/example/app", label: "App on GitHub" },
};

describe("SiteNav", () => {
  it("renders real links for the CTA, sections, locales and GitHub", () => {
    const hrefs = mount(SiteNav, { props })
      .findAll("a")
      .map((a) => a.attributes("href"));
    for (const href of [
      "#top",
      "#api",
      "#faq",
      "/app/",
      "/app/id/",
      props.ctaHref,
      props.github.href,
    ])
      expect(hrefs).toContain(href);
  });

  it("keeps the CTA in the bar at every width: 36px below 640, 40px above", () => {
    const cta = mount(SiteNav, { props }).find("[data-cta]");
    expect(cta.classes()).toEqual(expect.arrayContaining(["h-9", "sm:h-10"]));
    expect(cta.classes().some((c) => c.includes("hidden"))).toBe(false);
  });

  it("is 52px tall below 640 and 60px above, translucent and blurred", () => {
    const nav = mount(SiteNav, { props }).find("nav");
    expect(nav.classes()).toEqual(
      expect.arrayContaining([
        "min-h-[52px]",
        "sm:min-h-[60px]",
        "backdrop-blur-sm",
        "bg-[color-mix(in_oklch,var(--color-base-100)_85%,transparent)]",
      ]),
    );
  });

  it("pads the header 10px below 640, then clamp(16px,2vw,24px)", () => {
    expect(mount(SiteNav, { props }).find("header").classes()).toEqual(
      expect.arrayContaining(["px-2.5", "pt-2.5", "sm:px-[clamp(1rem,2vw,1.5rem)]", "sm:pt-4"]),
    );
  });

  it("puts the menu button last, on the right, and only below lg", () => {
    const w = mount(SiteNav, { props });
    const right = w.find(".ms-auto");
    expect(right.element.lastElementChild).toBe(w.find("[data-menu]").element);
    expect(w.find("[data-menu]").classes()).toContain("lg:hidden");
    expect(w.find("[data-links]").classes()).toEqual(expect.arrayContaining(["hidden", "lg:flex"]));
    expect(w.find("[data-cluster]").classes()).toEqual(
      expect.arrayContaining(["hidden", "lg:flex"]),
    );
  });

  it("marks the current locale", () => {
    const current = mount(SiteNav, { props }).findAll('[data-locales] a[aria-current="true"]');
    expect(current.map((a) => a.text())).toEqual(["EN"]);
  });

  it("gives mobile menu links 48px touch targets", () => {
    const links = mount(SiteNav, { props }).findAll("[data-panel] > a");
    for (const a of links) expect(a.classes()).toContain("h-12");
  });

  it("labels the mobile menu and closes it on a link click", async () => {
    const w = mount(SiteNav, { props, attachTo: document.body });
    const menu = w.find("[data-menu]").element as HTMLDetailsElement;
    expect(w.find("summary").attributes("aria-label")).toBe("Menu");
    menu.open = true;
    await w.find("[data-panel] a").trigger("click");
    expect(menu.open).toBe(false);
    w.unmount();
  });

  it("closes the menu on Escape and returns focus to the summary", async () => {
    const w = mount(SiteNav, { props, attachTo: document.body });
    const menu = w.find("[data-menu]").element as HTMLDetailsElement;
    menu.open = true;
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await nextTick();
    expect(menu.open).toBe(false);
    expect(document.activeElement).toBe(w.find("summary").element);
    w.unmount();
  });

  it("closes the menu on an outside click", async () => {
    const w = mount(SiteNav, { props, attachTo: document.body });
    const menu = w.find("[data-menu]").element as HTMLDetailsElement;
    menu.open = true;
    document.body.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    await nextTick();
    expect(menu.open).toBe(false);
    w.unmount();
  });
});
