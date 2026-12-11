import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { en } from "../content/en";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import HeroSection from "./HeroSection.vue";

const props = { copy: en.hero, mocks: en.mocks, nav: en.nav };

describe("HeroSection", () => {
  it("lets a long secondary CTA wrap inside its border", () => {
    const wrapper = mount(HeroSection, { props });
    const cta = wrapper.findAll("a").find((a) => a.text() === en.hero.secondaryCta)!;
    expect(cta.classes()).toEqual(expect.arrayContaining(["h-auto", "min-h-10", "py-2"]));
  });

  it("keeps one phrase in the h1 and the rest outside it", () => {
    const wrapper = mount(HeroSection, { props });
    const h1 = wrapper.find("h1");
    expect(h1.text()).toContain(en.hero.prefix);
    expect(h1.text()).toContain(en.hero.phrases[0]);
    const rest = wrapper.findAll(".sr-only").filter((el) => !h1.element.contains(el.element));
    const outside = rest.map((el) => el.text()).join(" ");
    for (const phrase of en.hero.phrases.slice(1)) {
      expect(outside).toContain(phrase);
      expect(h1.find(".sr-only").text()).not.toContain(phrase);
    }
  });

  it("wraps copy and stage side by side, the stage capped at 576px from 1100px", () => {
    const wrapper = mount(HeroSection, { props });
    expect(wrapper.find("#top").classes()).toEqual(expect.arrayContaining(["flex", "flex-wrap"]));
    expect(wrapper.find("[data-hero-text]").classes()).toContain("flex-[1_1_520px]");
    expect(wrapper.find("[data-hero-text] .btn-primary").exists()).toBe(true);
  });

  it("switches the stage and the h1 phrase together, API first", async () => {
    const wrapper = mount(HeroSection, { props });
    const buttons = wrapper.findAll("[data-modes] button");
    expect(buttons.map((b) => b.text())).toEqual(["API", "Inbox", "AI"]);
    expect(buttons[0]!.attributes("aria-pressed")).toBe("true");
    await buttons[2]!.trigger("click");
    expect(buttons[2]!.attributes("aria-pressed")).toBe("true");
    expect(wrapper.find('[role="img"]').attributes("aria-label")).toBe(en.mocks.story.alt.ai);
    const active = wrapper
      .findAll("h1 [data-phrase]")
      .find((p) => !p.classes().includes("invisible"))!;
    expect(active.text()).toBe(en.hero.phrases[2]);
  });

  it("links the ban-risk chip to the FAQ", () => {
    const risk = mount(HeroSection, { props }).find("[data-risk]");
    expect(risk.attributes("href")).toBe("#faq-ban");
    expect(risk.text()).toBe(en.hero.trust[2]!.label);
  });

  describe("stage loop", () => {
    let restore: () => void = () => {};
    afterEach(() => {
      restore();
      vi.useRealTimers();
    });

    const pressed = (w: ReturnType<typeof mount>) =>
      w.findAll("[data-modes] button").findIndex((b) => b.attributes("aria-pressed") === "true");
    const badgeShown = (w: ReturnType<typeof mount>) =>
      !w.find('[data-step="accepted"]').classes().includes("story-pending");

    async function inView(w: ReturnType<typeof mount>) {
      await nextTick();
      FakeIntersectionObserver.trigger(true);
      await vi.advanceTimersByTimeAsync(0);
      return w;
    }

    it("moves to the next mode after each loop on its own", async () => {
      vi.useFakeTimers();
      restore = installIntersectionObserver();
      const w = await inView(mount(HeroSection, { props, attachTo: document.body }));
      expect(pressed(w)).toBe(0);
      await vi.advanceTimersByTimeAsync(9000);
      expect(pressed(w)).toBe(1);
      w.unmount();
    });

    it("stays on a picked mode and replays its loop from the start", async () => {
      vi.useFakeTimers();
      restore = installIntersectionObserver();
      const w = await inView(mount(HeroSection, { props, attachTo: document.body }));
      await vi.advanceTimersByTimeAsync(5000);
      expect(badgeShown(w)).toBe(true);
      await w.findAll("[data-modes] button")[2]!.trigger("click");
      await inView(w);
      expect(pressed(w)).toBe(2);
      expect(badgeShown(w)).toBe(false);
      await vi.advanceTimersByTimeAsync(1100);
      expect(badgeShown(w)).toBe(true);
      await vi.advanceTimersByTimeAsync(9000 * 2);
      expect(pressed(w)).toBe(2);
      w.unmount();
    });
  });
});
