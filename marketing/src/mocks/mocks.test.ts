import { mount } from "@vue/test-utils";
import { createSSRApp, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { hydrationWarnings } from "../shared/testing/hydrate";
import AiDemo from "./AiDemo.vue";
import GatewayStory from "./GatewayStory.vue";
import InboxMock from "./InboxMock.vue";
import { modes } from "./modes";
import QueueMock from "./QueueMock.vue";
import {
  demoSample,
  inboxSample,
  queueSample,
  statusLabels,
  storyCopy,
  webhookLogSample,
} from "./samples";
import WebhookLogMock from "./WebhookLogMock.vue";

const queueProps = { copy: queueSample, status: statusLabels };
const demoProps = { copy: demoSample, status: statusLabels };

const pictures = () =>
  [
    ...modes.map(
      (mode) =>
        [mount(GatewayStory, { props: { copy: storyCopy, mode } }), storyCopy.alt[mode]] as const,
    ),
    [mount(QueueMock, { props: queueProps }), queueSample.alt] as const,
    [mount(AiDemo, { props: demoProps }), demoSample.alt] as const,
    [mount(WebhookLogMock, { props: { copy: webhookLogSample } }), webhookLogSample.alt] as const,
  ] as const;

describe("mocks", () => {
  it("hold no interactive element", () => {
    for (const [wrapper] of pictures())
      expect(wrapper.find("button, a, input, [tabindex]").exists()).toBe(false);
  });

  it("label the pictures and hide their insides", () => {
    for (const [wrapper, alt] of pictures()) {
      expect(wrapper.attributes("role")).toBe("img");
      expect(alt.length).toBeGreaterThan(0);
      expect(wrapper.attributes("aria-label")).toBe(alt);
      for (const child of wrapper.element.children)
        expect(child.getAttribute("aria-hidden")).toBe("true");
    }
  });

  it.each([
    ["QueueMock", QueueMock, queueProps],
    ["AiDemo", AiDemo, demoProps],
  ] as const)("%s hydrates without a mismatch", async (_, component, props) => {
    expect(await hydrationWarnings(component, props)).toEqual([]);
  });
});

describe("WebhookLogMock", () => {
  it("shows a 502, then a retried 200, the signed body and the attempts", () => {
    const w = mount(WebhookLogMock, { props: { copy: webhookLogSample } });
    const rows = w.findAll("[data-row]");
    expect(rows[0]!.text()).toContain("502");
    expect(rows[1]!.text()).toContain("200");
    expect(rows[1]!.text()).toContain(webhookLogSample.retryLabel);
    const body = w.find("[data-body]").text();
    expect(body).toContain("X-Gopenwa-Event-Type: message.received");
    expect(body).toContain("X-Gopenwa-Signature: v1=");
    expect(body).toContain(`"body": "${webhookLogSample.body}"`);
    expect(w.text()).toContain(webhookLogSample.attempts);
  });
});

describe("InboxMock", () => {
  it("lets the visitor pick who handles the chat, and hides everything else", async () => {
    const w = mount(InboxMock, { props: { copy: inboxSample } });
    expect(w.attributes("aria-label")).toBe(inboxSample.alt);
    const radios = w.findAll('[data-routes] input[type="radio"]');
    expect(radios.map((r) => r.attributes("aria-label"))).toEqual(["You", "Bot", "AI"]);
    expect(w.find("[data-tag]").text()).toBe("AI");
    expect(w.find("[data-composer]").text()).toBe(inboxSample.composer.ai);
    await radios[0]!.setValue();
    expect(w.find("[data-tag]").exists()).toBe(false);
    expect(w.find("[data-composer]").text()).toBe(inboxSample.composer.you);
    await radios[1]!.setValue();
    expect(w.find("[data-tag]").text()).toBe("Bot");
    for (const part of w.findAll("[data-list], [data-thread]"))
      expect(part.attributes("aria-hidden")).toBe("true");
    expect(w.find("button, a").exists()).toBe(false);
  });

  it("shows the chat list only from 700px", () => {
    const list = mount(InboxMock, { props: { copy: inboxSample } }).find("[data-list]");
    expect(list.classes()).toEqual(expect.arrayContaining(["hidden", "min-[700px]:flex"]));
  });
});

describe("timed mocks", () => {
  let restore: () => void;

  beforeEach(() => {
    vi.useFakeTimers();
    restore = installIntersectionObserver();
  });

  afterEach(() => {
    restore();
    vi.useRealTimers();
  });

  const chips = (w: ReturnType<typeof mount>) => w.findAll("[data-chip]").map((c) => c.text());

  it("QueueMock renders every message sent on the server", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(QueueMock, queueProps) }));
    expect(html.match(new RegExp(`>\\s*${statusLabels.sent}\\s*<`, "g"))).toHaveLength(
      queueSample.rows.length,
    );
  });

  it("QueueMock types each message, then sends it, one at a time", async () => {
    const w = mount(QueueMock, { props: queueProps });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(chips(w)).toEqual(["typing", "Queued", "Queued", "Queued"]);
    await vi.advanceTimersByTimeAsync(4 * 300);
    expect(chips(w)).toEqual(["Sent", "Queued", "Queued", "Queued"]);
    await vi.advanceTimersByTimeAsync(3 * 300);
    expect(chips(w)).toEqual(["Sent", "typing", "Queued", "Queued"]);
    w.unmount();
  });

  it("AiDemo walks the status from sent to read", async () => {
    const w = mount(AiDemo, { props: demoProps });
    expect(w.find("[data-status]").text()).toBe(statusLabels.read);
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await vi.advanceTimersByTimeAsync(2 * 1150);
    expect(w.find("[data-status]").text()).toBe(statusLabels.sent);
    await vi.advanceTimersByTimeAsync(1150);
    expect(w.find("[data-status]").text()).toBe(statusLabels.delivered);
    await vi.advanceTimersByTimeAsync(1150);
    expect(w.find("[data-status]").text()).toBe(statusLabels.read);
    w.unmount();
  });
});
