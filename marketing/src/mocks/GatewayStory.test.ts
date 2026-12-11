import { mount, type VueWrapper } from "@vue/test-utils";
import { createSSRApp, defineComponent, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { en } from "../content/en";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { hydrationWarnings } from "../shared/testing/hydrate";
import GatewayStory from "./GatewayStory.vue";

const copy = en.mocks.story;
const steps = ["accepted", "sent", "delivered", "reply", "lit"] as const;
const shown = (w: VueWrapper, step: string) =>
  !w.find(`[data-step="${step}"]`).classes().includes("story-pending") &&
  (step !== "lit" || w.find('[data-step="lit"]').classes().includes("is-lit"));

describe("GatewayStory", () => {
  let restore: () => void;

  beforeEach(async () => {
    vi.useFakeTimers();
    mount(defineComponent({ setup: () => () => h("div") })).unmount();
    await vi.runAllTimersAsync();
    restore = installIntersectionObserver();
  });

  afterEach(() => {
    restore();
    setReducedMotion(false);
    localStorage.clear();
    delete document.documentElement.dataset.motion;
    vi.useRealTimers();
  });

  it("hydrates without a mismatch", async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(GatewayStory, { copy })).toEqual([]);
  });

  it("renders the final frame on the server", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(GatewayStory, { copy }) }));
    const esc = (t: string) => t.replace(/'/g, "&#39;");
    for (const m of copy.history) expect(html).toContain(esc(m.text));
    for (const text of [copy.sent.text, copy.reply.text, copy.badge.api, copy.delivered])
      expect(html).toContain(esc(text));
    expect(html).not.toContain("story-pending");
    expect(html).not.toContain("story-pop");
    expect(html).toContain("is-lit");
  });

  it("uses the real endpoint and webhook headers, and the same texts as the phone", () => {
    const w = mount(GatewayStory, { props: { copy } });
    const app = w.find("[data-card=app]").text();
    expect(app).toContain("POST /devices/{device}/messages");
    expect(app).toContain("Authorization: Bearer");
    expect(app).toContain(copy.sent.text);
    const hook = w.find("[data-card=webhook]").text();
    expect(hook).toContain("X-Gopenwa-Event-Type: message.received");
    expect(hook).toContain("X-Gopenwa-Signature: v1=");
    expect(w.find('[data-step="lit"]').text()).toContain(copy.reply.text);
  });

  it("plays the story in order once in view", async () => {
    const w = mount(GatewayStory, { props: { copy } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    for (const step of steps) expect(shown(w, step), step).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    for (const step of steps) expect(shown(w, step), step).toBe(false);
    const at = { accepted: 1100, sent: 1700, delivered: 2600, reply: 4200, lit: 5000 };
    let now = 0;
    for (const step of steps) {
      await vi.advanceTimersByTimeAsync(at[step] - now - 1);
      expect(shown(w, step), `${step} early`).toBe(false);
      await vi.advanceTimersByTimeAsync(1);
      expect(shown(w, step), step).toBe(true);
      now = at[step];
    }
    w.unmount();
  });

  it("shows the final frame and stops when reduced motion turns on mid-story", async () => {
    const w = mount(GatewayStory, { props: { copy } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await vi.advanceTimersByTimeAsync(2000);
    setReducedMotion(true);
    await nextTick();
    for (const step of steps) expect(shown(w, step), step).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it("starts no timer under reduced motion", async () => {
    setReducedMotion(true);
    const w = mount(GatewayStory, { props: { copy } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });
  it("runs a dash along each line only during its part of the story", async () => {
    const w = mount(GatewayStory, { props: { copy } });
    const flowing = () =>
      ["request", "deliver", "webhook"].filter((l) =>
        w.find(`[data-line="${l}"]`).classes().includes("is-flowing"),
      );
    expect(flowing()).toEqual([]);
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(flowing()).toEqual(["request"]);
    await vi.advanceTimersByTimeAsync(1700);
    expect(flowing()).toEqual(["deliver"]);
    await vi.advanceTimersByTimeAsync(4200 - 1700);
    expect(flowing()).toEqual(["webhook"]);
    await vi.advanceTimersByTimeAsync(5000 - 4200);
    expect(flowing()).toEqual([]);
    w.unmount();
  });

  it("folds away the two oldest phone bubbles once the sent message and the reply arrive", () => {
    const rows = mount(GatewayStory, { props: { copy } }).findAll("[data-history]");
    expect(rows.map((r) => r.classes().includes("max-h-0"))).toEqual([true, true, false, false]);
  });

  it("draws the WhatsApp glyph on the hub", () => {
    expect(
      mount(GatewayStory, { props: { copy } }).find('[data-hub] [data-glyph="whatsapp"]').exists(),
    ).toBe(true);
  });

  it("gives the contact an avatar and pins the chat to the bottom", () => {
    const w = mount(GatewayStory, { props: { copy } });
    expect(w.find("[data-avatar] svg").exists()).toBe(true);
    expect(w.find("[data-chat]").classes()).toEqual(
      expect.arrayContaining(["flex-col", "justify-end"]),
    );
  });
  it("prints chat times at 10px in the high-contrast time color", () => {
    const times = mount(GatewayStory, { props: { copy } }).findAll("[data-time]");
    expect(times.length).toBe(copy.history.length + 2);
    for (const t of times)
      expect(t.classes()).toEqual(
        expect.arrayContaining(["text-[10px]", "text-[var(--story-time)]"]),
      );
  });
  it("puts each pill on the line it explains", () => {
    const w = mount(GatewayStory, { props: { copy } });
    for (const line of ["request", "deliver", "webhook"])
      expect(w.find(`[data-line="${line}"]`).exists(), line).toBe(true);
    expect(w.find('[data-line="request"] [data-step="accepted"]').exists()).toBe(true);
    expect(w.find('[data-line="deliver"] [data-step="delivered"]').exists()).toBe(true);
  });

  it("reads top to bottom on mobile: app, line, hub, phone, line, webhook", () => {
    const w = mount(GatewayStory, { props: { copy } });
    const order = w.findAll("[data-part]").map((el) => el.attributes("data-part"));
    expect(order).toEqual(["app", "request", "deliver", "phone", "webhook-line", "webhook"]);
    expect(w.find("[data-hub]").classes()).toEqual(expect.arrayContaining(["grid", "size-10"]));
    expect(w.find("[data-hub]").classes()).not.toContain("hidden");
  });

  it.each(["inbox", "ai"] as const)(
    "swaps both cards and the badge in %s mode, keeping the phone",
    (mode) => {
      const w = mount(GatewayStory, { props: { copy, mode } });
      expect(w.attributes("aria-label")).toBe(copy.alt[mode]);
      expect(w.find("[data-card=app]").text()).toContain(copy.source[mode]);
      expect(w.find("[data-card=webhook]").text()).toContain(copy.dest[mode]);
      expect(w.find('[data-step="accepted"]').text()).toBe(copy.badge[mode]);
      expect(w.find("[data-bar]").exists()).toBe(false);
      expect(w.find('[data-step="sent"]').text()).toContain(copy.sent.text);
      expect(w.find('[data-step="lit"]').text()).toContain(copy.reply.text);
    },
  );

  it("asks for the next mode once per loop, just before it restarts", async () => {
    const w = mount(GatewayStory, { props: { copy } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await vi.advanceTimersByTimeAsync(8998);
    expect(w.emitted("cycle")).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    expect(w.emitted("cycle")).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(9000);
    expect(w.emitted("cycle")).toHaveLength(2);
    w.unmount();
  });
  it("keeps every endpoint and header bar on one line: short label below sm, ellipsis from sm", () => {
    const w = mount(GatewayStory, { props: { copy } });
    const bars = w.findAll("[data-bar]");
    expect(bars.length).toBe(4);
    for (const bar of bars) {
      expect(bar.classes()).toEqual(
        expect.arrayContaining(["truncate", "whitespace-nowrap", "h-5"]),
      );
      expect(bar.classes()).not.toContain("break-all");
    }
    const post = w.find('[data-bar="endpoint"]');
    expect(post.find(".sm\\:hidden").text()).toBe("POST …/messages");
    expect(post.find(".hidden.sm\\:inline").text()).toBe("POST /devices/{device}/messages");
  });
});
