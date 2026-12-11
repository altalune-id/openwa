import { mount, type VueWrapper } from "@vue/test-utils";
import { createSSRApp, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { curlCode } from "../content/code";
import type { CodeTab } from "../content/types";
import { hydrationWarnings } from "../shared/testing/hydrate";
import { codeTabs } from "./samples";
import TypingCodeCard from "./TypingCodeCard.vue";

const tabs: CodeTab[] = [
  { id: "curl", label: "curl", regionLabel: "curl example", lang: "bash", code: curlCode("Hi") },
  {
    id: "json",
    label: "message.received",
    regionLabel: "Webhook body",
    lang: "json",
    code: '{ "type": "message.received" }',
  },
  { id: "mcp", label: "MCP", regionLabel: "MCP call", lang: "text", code: "> Tell Budi." },
];
const props = { tabs, ariaLabel: "Examples" };
const selected = (w: VueWrapper) =>
  w.findAll('[role="tab"]').findIndex((t) => t.attributes("aria-selected") === "true");

describe("TypingCodeCard", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("hydrates without a mismatch", async () => {
    expect(await hydrationWarnings(TypingCodeCard, props)).toEqual([]);
  });

  it("renders tab 1 with its full code on the server", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(TypingCodeCard, props) }));
    const el = document.createElement("div");
    el.innerHTML = html;
    expect(el.querySelector('[aria-selected="true"]')?.textContent?.trim()).toBe("curl");
    expect(el.querySelector("pre")?.textContent).toBe(curlCode("Hi"));
  });

  it("wires tab roles and selection", () => {
    const w = mount(TypingCodeCard, { props });
    const tablist = w.find('[role="tablist"]');
    expect(tablist.attributes("aria-label")).toBe("Examples");
    const tabEls = w.findAll('[role="tab"]');
    expect(tabEls.map((t) => t.attributes("tabindex"))).toEqual(["0", "-1", "-1"]);
    const panel = w.find('[role="tabpanel"]');
    expect(panel.attributes("aria-labelledby")).toBe(tabEls[0]!.attributes("id"));
  });

  it("moves selection and focus with the arrow, Home and End keys", async () => {
    const w = mount(TypingCodeCard, { props, attachTo: document.body });
    const tab = (i: number) => w.findAll('[role="tab"]')[i]!;
    await tab(0).trigger("keydown", { key: "ArrowRight" });
    expect(selected(w)).toBe(1);
    expect(document.activeElement).toBe(tab(1).element);
    await tab(1).trigger("keydown", { key: "End" });
    expect(selected(w)).toBe(2);
    await tab(2).trigger("keydown", { key: "ArrowRight" });
    expect(selected(w)).toBe(0);
    await tab(0).trigger("keydown", { key: "ArrowLeft" });
    expect(selected(w)).toBe(2);
    await tab(2).trigger("keydown", { key: "Home" });
    expect(selected(w)).toBe(0);
    w.unmount();
  });

  it("stays on the picked tab: no timer, no auto-advance", async () => {
    vi.useFakeTimers();
    const w = mount(TypingCodeCard, { props });
    await w.findAll('[role="tab"]')[1]!.trigger("click");
    expect(vi.getTimerCount()).toBe(0);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(selected(w)).toBe(1);
    vi.useRealTimers();
  });

  it("locks the code area to the tallest tab's lines, as a labeled scroll region", async () => {
    const w = mount(TypingCodeCard, { props });
    const tallest = Math.max(...tabs.map((t) => ("code" in t ? t.code.split("\n").length : 1)));
    for (let i = 0; i < tabs.length; i++) {
      await w.findAll('[role="tab"]')[i]!.trigger("click");
      const pre = w.find("pre");
      expect(pre.attributes("style")).toContain(`--lines: ${tallest}`);
      expect(pre.classes()).toEqual(
        expect.arrayContaining(["h-[calc(var(--lines)*1lh+2rem)]", "overflow-auto"]),
      );
      expect(pre.attributes("tabindex")).toBe("0");
      expect(pre.attributes("aria-label")).toBe((tabs[i] as { regionLabel: string }).regionLabel);
    }
  });

  it("draws a chat tab as bubbles at the same height as the code", async () => {
    const w = mount(TypingCodeCard, { props: { ...props, tabs: codeTabs } });
    await w.findAll('[role="tab"]')[1]!.trigger("click");
    expect(w.find("pre").exists()).toBe(false);
    const chat = w.find("[data-chat]");
    const tab = codeTabs[1]!;
    expect("chat" in tab).toBe(true);
    if (!("chat" in tab)) return;
    expect(chat.findAll("span").map((s) => s.text())).toEqual(tab.chat.map((l) => l.text));
    const first = codeTabs[0]!;
    if ("code" in first)
      expect(chat.attributes("style")).toContain(`--lines: ${first.code.split("\n").length}`);
  });

  it("keeps inactive tabs at opacity 80 or more", () => {
    const w = mount(TypingCodeCard, { props });
    for (const tab of w.findAll('[role="tab"]')) {
      for (const cls of tab.classes()) {
        const value = cls.match(/opacity-(\d+)|\/(\d+)$/);
        const n = value?.[1] ?? value?.[2];
        if (n) expect(Number(n)).toBeGreaterThanOrEqual(80);
      }
    }
  });

  it("shows a visible scroll cue: a thin always-on scrollbar", () => {
    const pre = mount(TypingCodeCard, { props }).find("pre");
    expect(pre.classes()).toEqual(
      expect.arrayContaining([
        "[scrollbar-width:thin]",
        "[scrollbar-color:var(--color-neutral-content)_transparent]",
      ]),
    );
  });

  it("fades the right edge while the code runs past it, until it fits", async () => {
    const proto = HTMLElement.prototype;
    const size = { scrollWidth: 900, clientWidth: 400, scrollLeft: 0 };
    const spies = (["scrollWidth", "clientWidth"] as const).map((key) =>
      vi.spyOn(proto, key, "get").mockImplementation(() => size[key]),
    );
    const w = mount(TypingCodeCard, { props, attachTo: document.body });
    await nextTick();
    expect(w.find("pre").classes()).toContain("is-clipped");
    size.scrollWidth = 400;
    await w.findAll('[role="tab"]')[2]!.trigger("click");
    await nextTick();
    await nextTick();
    expect(w.find("pre").classes()).not.toContain("is-clipped");
    for (const spy of spies) spy.mockRestore();
    w.unmount();
  });
});
