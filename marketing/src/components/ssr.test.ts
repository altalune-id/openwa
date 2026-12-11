// @vitest-environment node
import { createSSRApp, h, type Component } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it } from "vite-plus/test";
import AiSetupSwitch from "./AiSetupSwitch.vue";
import FaqList from "./FaqList.vue";
import PhraseRotator from "./PhraseRotator.vue";

async function render(
  component: Component,
  props: Record<string, unknown> = {},
  slots: Record<string, () => unknown> = {},
) {
  return renderToString(createSSRApp({ render: () => h(component, props, slots) }));
}

describe("section components render on the server", () => {
  it("PhraseRotator renders on the server, no data-inview", async () => {
    const html = await render(PhraseRotator, { phrases: ["a", "b"] });
    expect(html).toContain('<span class="sr-only">a</span>');
    expect(html).not.toContain("data-inview");
  });

  it("AiSetupSwitch renders Chat app on the server", async () => {
    const html = await render(AiSetupSwitch, {
      url: "https://x.test/mcp",
      setup: {
        groupLabel: "G",
        chat: { tab: "Chat", body: "B", copy: "Copy link", success: "S", idle: "I" },
        coding: { tab: "Code", body: "B2", copy: "Copy prompt", success: "S2" },
        manual: "M",
        prompt: "P",
      },
    });
    expect(html).toContain("https://x.test/mcp");
    expect(html).toContain("Copy link");
    expect(html).not.toContain("Copy prompt");
  });

  it("FaqList renders on the server", async () => {
    const faq = await render(FaqList, { title: "F", items: [{ q: "Q", a: "A" }] });
    expect(faq).not.toContain("data-inview");
    expect(faq).toContain("<details");
  });
});
