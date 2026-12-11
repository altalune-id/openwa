import { createHead } from "@unhead/vue/client";
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { copy } from "../content";
import { site } from "../site";
import HomePage from "./HomePage.vue";

const order = [
  "top",
  "inbox",
  "ai",
  "pacing",
  "api",
  "open-source",
  "pricing",
  "faq",
  "get-started",
];

function pmStrings(locale: "en" | "id"): string[] {
  const c = copy[locale];
  return [
    c.nav.cta,
    c.hero.prefix,
    ...c.hero.phrases,
    c.hero.sub,
    c.hero.primaryCta,
    c.hero.secondaryCta,
    c.api.title,
    c.api.body,
    c.webhooks.title,
    c.webhooks.body,
    c.inbox.title,
    c.inbox.body,
    c.pacing.title,
    c.pacing.body,
    c.pacing.warning,
    c.ai.title,
    c.ai.body,
    c.ai.trust,
    c.ai.ask.prefix,
    c.footer.trademarks,
    ...c.ai.steps.flatMap((s) => [s.title, s.body ?? ""]),
    c.ai.exampleReply,
    c.webhooks.eyebrow,
    c.pricing.eyebrow,
    c.faq.eyebrow,
    c.openSource.title,
    c.openSource.cloud.title,
    c.openSource.cloud.body,
    ...c.openSource.cloud.points,
    c.openSource.selfHost.title,
    c.openSource.selfHost.needs,
    ...c.openSource.selfHost.options.flatMap((o) => [o.label, o.detail]),
    c.pricing.body,
    ...c.faq.items.flatMap((item) => [item.q, item.a]),
    c.finalCta.title,
    c.finalCta.cta,
    c.finalCta.github,
    c.hero.ctaNote,
    c.ai.setup.chat.body,
    c.ai.setup.chat.idle,
    c.footer.tagline,
    c.footer.disclaimer,
  ];
}

describe.each(["en", "id"] as const)("HomePage %s", (locale) => {
  const c = copy[locale];
  const wrapper = mount(HomePage, { props: { locale }, global: { plugins: [createHead()] } });

  it("starts with a skip link to a focusable main", () => {
    const first = wrapper.find("a");
    expect(first.attributes("href")).toBe("#main");
    expect(first.text()).toBe(c.nav.skipLabel);
    expect(first.classes()).toEqual(expect.arrayContaining(["sr-only", "focus:not-sr-only"]));
    const main = wrapper.find("main");
    expect(main.attributes("id")).toBe("main");
    expect(main.attributes("tabindex")).toBe("-1");
  });

  it("orders the sections as planned", () => {
    expect(wrapper.findAll("main section[id]").map((s) => s.attributes("id"))).toEqual(order);
  });

  it("links the primary CTA to the login page", () => {
    const primary = wrapper.findAll("a").filter((a) => a.text() === c.hero.primaryCta);
    expect(primary.length).toBeGreaterThan(0);
    for (const a of primary) expect(a.attributes("href")).toBe(site.loginUrl);
  });

  it("puts one copy button in step 1 and frames steps 2 and 3 as hidden pictures", () => {
    const secondary = wrapper.findAll("a").filter((a) => a.text() === c.hero.secondaryCta);
    expect(secondary.map((a) => a.attributes("href"))).toEqual(["#connect"]);
    expect(wrapper.findAll("main [data-copy]")).toHaveLength(1);
    const steps = wrapper.findAll("#ai [data-step]");
    expect(steps).toHaveLength(3);
    expect(steps[0]!.attributes("id")).toBe("connect");
    expect(steps[0]!.find("[data-copy]").attributes("aria-label")).toBe(c.ai.setup.chat.copy);
    expect(steps[0]!.text()).toContain(site.mcpUrl);
    for (const step of steps.slice(1)) {
      const mock = step.find("[data-step-mock]");
      expect(mock.attributes("aria-hidden")).toBe("true");
      expect(mock.find("button, a, [tabindex]").exists()).toBe(false);
    }
  });

  it("puts the API and webhook halves in one section, webhooks anchored inside it", () => {
    const api = wrapper.find("#api");
    expect(api.find("#webhooks h2").text()).toBe(c.webhooks.title);
    expect(api.findAll('[role="tab"]').map((t) => t.text())).toEqual(
      c.api.tabs.map((t) => t.label),
    );
  });

  it("offers the cloud and three linked ways to self-host, and links GitHub", () => {
    const section = wrapper.find("#open-source");
    expect(section.find("code").exists()).toBe(false);
    const hrefs = section.findAll("[data-option] a").map((a) => a.attributes("href"));
    expect(hrefs).toEqual([site.selfHostUrl, `${site.deployGuideUrl}#docker`, site.releasesUrl]);
    expect(section.find(`a[href="${site.githubUrl}"]`).text()).toBe(c.openSource.github);
    expect(section.find(`a[href="${site.loginUrl}"]`).text()).toBe(c.openSource.cloud.cta);
  });

  it("uses the primary green on the final CTA too", () => {
    const cta = wrapper.findAll("#get-started a").find((a) => a.text() === c.finalCta.cta)!;
    expect(cta.classes()).toContain("btn-primary");
    expect(cta.classes()).not.toContain("btn-accent");
  });

  it("gives the nav and hero primary CTAs the same variant and size", () => {
    const nav = wrapper.findAll("header a").find((a) => a.text() === c.nav.cta)!;
    const hero = wrapper.findAll("#top a").find((a) => a.text() === c.hero.primaryCta)!;
    const look = (cls: string[]) =>
      cls.filter((k) => /^btn-(primary|accent|outline|ghost|xs|sm|md|lg|xl)$/.test(k)).sort();
    expect(look(nav.classes())).toEqual(look(hero.classes()));
  });

  it("stretches the two open-source cards to one height, CTA pinned low", () => {
    const grid = wrapper.find("#open-source [data-cards]");
    expect(grid.classes()).toContain("items-stretch");
    expect(grid.find(".card-actions").classes()).toContain("mt-auto");
  });

  it("links GitHub and both languages from the nav", () => {
    const header = wrapper.find("header");
    expect(header.find(`a[href="${site.githubUrl}"]`).exists()).toBe(true);
    const hrefs = header.findAll("a[hreflang]").map((a) => a.attributes("hreflang"));
    expect(hrefs).toEqual(expect.arrayContaining(["en", "id"]));
  });

  it("puts a pause button in the corner of every looping stage", () => {
    for (const id of ["#top"]) {
      const button = wrapper.find(`${id} [data-stage-pause] button`);
      expect(button.exists(), id).toBe(true);
      expect(button.attributes("aria-label")).toBe(c.nav.pauseLabel);
    }
  });

  it("draws the nav and footer marks inline, never the fixed-color SVG file", () => {
    expect(wrapper.find("header svg.text-brand").exists()).toBe(true);
    expect(wrapper.find("footer svg.text-brand").exists()).toBe(true);
    expect(wrapper.html()).not.toContain("openwa-mark-16.svg");
  });

  it("links to sign-in from the AI section", () => {
    expect(wrapper.find(`#ai a[href="${site.loginUrl}"]`).text()).toBe(c.ai.linkCta);
  });

  it("keeps MCP out of every heading", () => {
    for (const h of wrapper.findAll("h1, h2, h3")) expect(h.text()).not.toMatch(/MCP/);
  });

  it("draws no decorative divider", () => {
    expect(wrapper.html()).not.toMatch(/meander/i);
  });

  it("renders every pm string verbatim", () => {
    const text = wrapper.text().replace(/\s+/g, " ");
    for (const s of pmStrings(locale)) expect(text).toContain(s.replace(/\s+/g, " "));
  });

  it("puts the trademark line in the footer note", () => {
    expect(wrapper.find("footer [data-note]").text()).toBe(c.footer.trademarks);
  });

  it("puts the disclaimer in the footer", () => {
    expect(wrapper.find("footer").text()).toContain(c.footer.disclaimer);
  });

  it("links the footer apps to site.apps", () => {
    const hrefs = wrapper
      .find("footer")
      .findAll("a")
      .map((a) => a.attributes("href"));
    for (const app of site.apps) expect(hrefs).toContain(app.href);
  });
});
