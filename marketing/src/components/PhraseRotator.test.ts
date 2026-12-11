import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import PhraseRotator from "./PhraseRotator.vue";

const phrases = ["one thing", "two things", "three things"];

function visible(wrapper: ReturnType<typeof mount>) {
  return wrapper
    .findAll("[data-phrase]")
    .filter((p) => !p.classes().includes("invisible"))
    .map((p) => p.text());
}

describe("PhraseRotator", () => {
  let restore: () => void;
  beforeEach(() => {
    vi.useFakeTimers();
    restore = installIntersectionObserver();
    setReducedMotion(false);
  });
  afterEach(() => {
    vi.useRealTimers();
    restore();
    localStorage.clear();
    delete document.documentElement.dataset.motion;
  });

  it("renders phrasing content only", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    expect(wrapper.element.tagName).toBe("SPAN");
    expect(wrapper.find("ul, li, div, p, [aria-live]").exists()).toBe(false);
    expect(wrapper.find(".sr-only").text()).toBe("one thing");
    expect(
      wrapper
        .find('[aria-hidden="true"]')
        .findAll("[data-phrase]")
        .map((p) => p.text()),
    ).toEqual(phrases);
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("puts the highlight on the active text, not the sizing cell", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    const active = wrapper
      .findAll("[data-phrase]")
      .find((p) => !p.classes().includes("invisible"))!;
    expect(active.classes()).not.toContain("phrase-highlight");
    const mark = active.find(".phrase-highlight");
    expect(mark.element.tagName).toBe("SPAN");
    expect(mark.text()).toBe("one thing");
    expect(wrapper.findAll(".phrase-highlight")).toHaveLength(1);
  });

  it("wraps phrases, sizes each to its text and isolates the highlight", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    expect(wrapper.classes()).toContain("isolate");
    expect(wrapper.find('[aria-hidden="true"]').classes()).toEqual(
      expect.arrayContaining(["inline-grid", "max-w-full"]),
    );
    for (const phrase of wrapper.findAll("[data-phrase]")) {
      expect(phrase.classes()).not.toContain("whitespace-nowrap");
      expect(phrase.classes()).toContain("justify-self-start");
    }
  });

  it("advances every interval while in view", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(1000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["two things"]);
    vi.advanceTimersByTime(2000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("starts no timer for one phrase", async () => {
    mount(PhraseRotator, { props: { phrases: ["only"] } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stays on the first phrase with reduced motion", async () => {
    setReducedMotion(true);
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(5000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("does not advance out of view", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    vi.advanceTimersByTime(5000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });
  it("in rest mode shows the last phrase first, plays once through, and rests on it", async () => {
    vi.useFakeTimers();
    const restoreIo = installIntersectionObserver();
    const names = ["A", "B", "C"];
    const w = mount(PhraseRotator, { props: { phrases: names, rest: true, intervalMs: 100 } });
    const active = () =>
      w
        .findAll("[data-phrase]")
        .find((p) => !p.classes().includes("invisible"))!
        .text();
    expect(active()).toBe("C");
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(active()).toBe("A");
    await vi.advanceTimersByTimeAsync(100);
    expect(active()).toBe("B");
    await vi.advanceTimersByTimeAsync(100);
    expect(active()).toBe("C");
    await vi.advanceTimersByTimeAsync(1000);
    expect(active()).toBe("C");
    expect(vi.getTimerCount()).toBeLessThanOrEqual(1);
    w.unmount();
    restoreIo();
    vi.useRealTimers();
  });

  it("in rest mode shows only the last phrase under reduced motion", async () => {
    setReducedMotion(true);
    const restoreIo = installIntersectionObserver();
    const w = mount(PhraseRotator, { props: { phrases: ["A", "B", "C"], rest: true } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    const shown = w.findAll("[data-phrase]").filter((p) => !p.classes().includes("invisible"));
    expect(shown.map((p) => p.text())).toEqual(["C"]);
    w.unmount();
    restoreIo();
    setReducedMotion(false);
  });
});
