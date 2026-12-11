import { createHead as createClientHead } from "@unhead/vue/client";
import { createHead } from "@unhead/vue/server";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it, vi } from "vite-plus/test";
import { copy } from "../content";
import HomePage from "./HomePage.vue";

describe.each(["en", "id"] as const)("HomePage %s", (locale) => {
  it("renders on the server and hydrates without a mismatch", async () => {
    const server = createSSRApp({ render: () => h(HomePage, { locale }) });
    server.use(createHead());
    const html = await renderToString(server);
    expect(html).toContain(copy[locale].hero.prefix);
    expect(html).not.toContain('data-inview="false"');

    const el = document.createElement("div");
    el.innerHTML = html;
    document.body.append(el);
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const client = createSSRApp({ render: () => h(HomePage, { locale }) });
    client.use(createClientHead());
    client.mount(el);
    const messages = [...warn.mock.calls, ...error.mock.calls]
      .flat()
      .map(String)
      .filter((m) => m.includes("Hydration"));
    client.unmount();
    el.remove();
    warn.mockRestore();
    error.mockRestore();
    expect(messages).toEqual([]);
  });
});
