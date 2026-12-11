import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";
import { site } from "../site";
import { copy } from ".";

const doc = readFileSync(
  resolve(import.meta.dirname, "../../../docs/integration/README.md"),
  "utf8",
);
const golden = JSON.parse(doc.match(/```json golden=message_received_v1\n([\s\S]*?)\n```/)![1]!);

const expected = {
  en: {
    aiTab: "Your AI",
    primary: "Link your number",
    nav: "Get started",
    secondary: "Add to your AI",
    aiTitle: "Run GOpenWA by chatting with your AI.",
    aiLine: "Ask your AI to send a WhatsApp message or check new replies.",
    trust: "You sign in; your password never goes to the AI.",
    yourAi: "your AI",
    github: "View on GitHub",
    copy: "Copy prompt",
    copyLink: "Copy link",
    chatSuccess: "Link copied.",
    codeSuccess: "Prompt copied.",
    signIn: "Continue with Altalune",
    example: "Send Budi: your order #1042 is ready.",
    prompt: `Add GOpenWA to this tool as a remote connector: ${site.mcpUrl}, then sign me in.`,
    hello: "Hello from GOpenWA",
    binary: "Single binary",
    unofficial: "unofficial",
    affiliated: "not affiliated",
    ban: "ban",
  },
  id: {
    aiTab: "AI Anda",
    primary: "Tautkan nomor Anda",
    nav: "Mulai",
    secondary: "Tambahkan ke AI Anda",
    aiTitle: "Kelola GOpenWA cukup dengan chat ke asisten AI Anda.",
    aiLine: "Minta asisten AI Anda kirim pesan WhatsApp atau cek balasan terbaru.",
    trust: "Anda masuk sendiri; kata sandi tidak pernah diberikan ke AI.",
    yourAi: "asisten AI Anda",
    github: "Lihat di GitHub",
    copy: "Salin prompt",
    copyLink: "Salin tautan",
    chatSuccess: "Tautan tersalin.",
    codeSuccess: "Prompt tersalin.",
    signIn: "Lanjutkan dengan Altalune",
    example: "Kirim ke Budi: pesanan #1042 sudah siap.",
    prompt: `Tambahkan GOpenWA ke tool ini sebagai konektor remote: ${site.mcpUrl}, lalu minta saya masuk.`,
    hello: "Halo dari GOpenWA",
    binary: "Satu binary",
    unofficial: "tidak resmi",
    affiliated: "tidak berafiliasi",
    ban: "blokir",
  },
};

function strings(value: unknown): string[] {
  if (typeof value === "string") return [value];
  if (Array.isArray(value)) return value.flatMap(strings);
  if (value && typeof value === "object") return Object.values(value).flatMap(strings);
  return [];
}

describe.each(["en", "id"] as const)("copy %s", (locale) => {
  const c = copy[locale];
  const e = expected[locale];
  const all = strings(c);

  it("fits the head limits", () => {
    expect(c.meta.title.length).toBeLessThanOrEqual(60);
    expect(c.meta.description.length).toBeLessThanOrEqual(155);
  });

  it("has 3 phrases, 7 FAQ items and 2 code tabs: curl and your AI", () => {
    expect(c.hero.phrases).toHaveLength(3);
    expect(c.faq.items).toHaveLength(7);
    expect(c.api.tabs.map((t) => t.id)).toEqual(["curl", "ai"]);
  });

  it("numbers the section eyebrows 01 to 08 in page order", () => {
    const eyebrows = [
      c.inbox.eyebrow,
      c.ai.eyebrow,
      c.pacing.eyebrow,
      c.api.eyebrow,
      c.webhooks.eyebrow,
      c.openSource.eyebrow,
      c.pricing.eyebrow,
      c.faq.eyebrow,
    ];
    expect(eyebrows.map((e) => e.slice(0, 2))).toEqual([
      "01",
      "02",
      "03",
      "04",
      "05",
      "06",
      "07",
      "08",
    ]);
  });

  it("orders the hero phrases like the stage modes: API, inbox, AI", () => {
    const names = c.mocks.story.tabs.names;
    expect(c.hero.phrases[0]).toContain("API");
    expect(Object.keys(names)).toEqual(["api", "inbox", "ai"]);
  });

  it("uses the pm CTA labels", () => {
    expect(c.hero.primaryCta).toBe(e.primary);
    expect(c.nav.cta).toBe(e.nav);
    expect(c.hero.ctaNote.length).toBeGreaterThan(0);
    expect(c.finalCta.cta).toBe(e.primary);
    expect(c.hero.secondaryCta).toBe(e.secondary);
    expect(c.finalCta.github).toBe(e.github);
    expect(c.openSource.github).toBe(e.github);
    expect(c.openSource.cloud.cta).toBe(e.primary);
    expect(c.openSource.cloud.points.length).toBeGreaterThanOrEqual(3);
    expect(c.ai.setup.coding.copy).toBe(e.copy);
  });

  it("puts the connect prompt, with the MCP URL, in the copy bar", () => {
    expect(c.ai.setup.prompt).toBe(e.prompt);
    expect(c.ai.setup.chat.copy).toBe(e.copyLink);
    expect(c.ai.setup.chat.success).toBe(e.chatSuccess);
    expect(c.ai.setup.coding.success).toBe(e.codeSuccess);
  });

  it("frames steps 2 and 3 as pictures with the real sign-in label and example", () => {
    expect(c.ai.steps).toHaveLength(3);
    expect(c.ai.steps[0]!.body).toBeUndefined();
    expect(c.ai.steps[2]!.body).toBeUndefined();
    for (const step of c.ai.steps) expect(step.body ?? "").not.toContain(c.ai.example);
    expect(c.ai.signInButton).toBe(e.signIn);
    expect(c.ai.example).toBe(e.example);
  });

  it("lists the three ways to self-host, with real targets, and never the sample password", () => {
    expect(c.openSource.selfHost.options.map((o) => o.id)).toEqual(["compose", "image", "binary"]);
    expect(c.openSource.selfHost.options.map((o) => o.label)).toEqual([
      "Docker Compose",
      "Docker image",
      e.binary,
    ]);
    expect(c.openSource.selfHost.options[1]!.detail).toBe("ghcr.io/altalune-id/openwa");
    expect(c.openSource.selfHost.needs.length).toBeGreaterThan(0);
    for (const s of all) expect(s).not.toContain("change-me");
  });

  it("signs the footer with the build year and altalune.id", () => {
    expect(c.footer.copyright).toBe(`© ${__BUILD_YEAR__} altalune.id`);
  });

  it("sends the documented curl", () => {
    const tab = c.api.tabs[0]!;
    if (!("code" in tab)) throw new Error("curl tab must be code");
    expect(tab.lang).toBe("bash");
    expect(tab.code).toContain('POST "$BASE/devices/$DEVICE/messages"');
    expect(tab.code).toContain('"to": "628111222333"');
    expect(tab.code).toContain(e.hello);
    expect(tab.code).toContain("202 Accepted");
  });

  it("shows a webhook body whose path exists in the documented message.received data", () => {
    expect(golden.message.body).toEqual(expect.any(String));
    expect(c.mocks.webhook.body).toBe(c.mocks.demo.reply);
  });

  it("answers in the AI tab with chat, never an HTTP status", () => {
    const tab = c.api.tabs[1]!;
    expect(tab.label).toBe(e.aiTab);
    if (!("chat" in tab)) throw new Error("AI tab must be chat");
    expect(tab.chat.map((l) => l.dir)).toEqual(["out", "in", "out", "in"]);
    expect(tab.chat[0]!.text).toBe(c.ai.example);
    for (const line of tab.chat) expect(line.text).not.toContain("202");
  });

  it("gives every FAQ item a stable id and links the repo from site.githubUrl", () => {
    expect(c.faq.items.map((i) => i.id)).toEqual([
      "unofficial",
      "ban",
      "bulk",
      "free",
      "code",
      "ai",
      "self-host",
    ]);
    const selfHost = c.faq.items.find((i) => i.id === "self-host")!;
    expect(selfHost.link).toBe(site.githubUrl);
    for (const item of c.faq.items) expect(item.a).not.toContain("https://");
  });

  it("states unofficial, not affiliated and ban risk in FAQ 1, 2 and the footer", () => {
    const q1 = c.faq.items.find((i) => i.id === "unofficial");
    const q2 = c.faq.items.find((i) => i.id === "ban");
    expect(q1!.a.toLowerCase()).toContain(e.unofficial);
    expect(q1!.a.toLowerCase()).toContain(e.affiliated);
    expect(q2!.a.toLowerCase()).toContain(e.ban);
    for (const word of [e.unofficial, e.affiliated, e.ban])
      expect(c.footer.disclaimer.toLowerCase()).toContain(word);
  });

  it("says MCP only in developer detail, never in the hero or a heading", () => {
    const headings = [
      c.meta.title,
      c.meta.ogTitle,
      ...strings(c.hero),
      ...strings(c.nav),
      ...Object.values(c).flatMap((section) =>
        section && typeof section === "object" && "title" in section ? [String(section.title)] : [],
      ),
    ];
    for (const s of headings) expect(s, s).not.toMatch(/MCP/);
  });

  it("tells one story: the app sends what the phone shows, and the reply is what the webhook carries", () => {
    const story = c.mocks.story;
    expect(story.badge.api).toBe("202 Accepted");
    expect(story.ai.prompt).toContain(story.sent.text);
    expect(story.ai.report).toContain(story.reply.text);
    expect(story.history).toHaveLength(4);
    expect(story.sent.text.length).toBeGreaterThan(0);
    expect(story.reply.text.length).toBeGreaterThan(0);
  });

  it("makes no forbidden claim", () => {
    for (const s of all)
      expect(s).not.toMatch(
        /safe from bans|guaranteed delivery|aman dari blokir|dijamin terkirim/i,
      );
  });

  it("says official or resmi only in the allowed forms", () => {
    for (const s of all) {
      const rest = s
        .replace(/unofficial/gi, "")
        .replace(/tidak resmi/gi, "")
        .replace(/official WhatsApp/gi, "")
        .replace(/WhatsApp[^.?!]*resmi/gi, "");
      expect(rest, s).not.toMatch(/official|resmi/i);
    }
  });

  it("names no price", () => {
    for (const s of strings([c.pricing, c.faq]))
      expect(s, s).not.toMatch(/Rp|\$|USD|\d\s?(k|rb)\b/);
  });
  it("speaks of your AI: names only in the rotator and FAQ, jargon only in developer detail", () => {
    expect(c.ai.title).toBe(e.aiTitle);
    expect(c.ai.body).toBe(e.aiLine);
    expect(c.ai.trust).toBe(e.trust);
    expect(c.ai.ask.names).toEqual(["ChatGPT", "Claude", e.yourAi]);
    const visible = [
      ...strings(c.hero),
      ...strings(c.meta.ogTitle),
      c.ai.title,
      c.ai.body,
      c.ai.trust,
      ...strings(c.ai.steps),
      ...strings(c.ai.setup.chat),
      ...strings(c.ai.setup.coding),
      ...Object.values(c).flatMap((section) =>
        section && typeof section === "object" && "title" in section ? [String(section.title)] : [],
      ),
    ];
    for (const s of visible) {
      expect(s, s).not.toMatch(/ChatGPT|Claude|Gemini|AI agent|agen AI|\bMCP\b|OAuth/);
    }
    expect("developers" in c.ai).toBe(false);
    const jargon = all.filter((s) => /\bMCP\b|OAuth/.test(s));
    expect(jargon).toHaveLength(1);
    expect(c.faq.items.map((i) => i.a)).toContain(jargon[0]);
    for (const s of all) expect(s, s).not.toMatch(/Gemini|asks before|bertanya dulu/);
    expect(c.footer.trademarks).toMatch(/trademark|merek dagang/);
  });
  it("names assistants only in the rotator and the trademark note", () => {
    const { ask: _ask, ...ai } = c.ai;
    const { trademarks: _tm, ...footer } = c.footer;
    const rest = strings({ ...c, ai, footer });
    for (const s of rest) expect(s, s).not.toMatch(/ChatGPT|Claude|Cursor|Gemini/);
    expect(c.footer.trademarks).not.toMatch(/Cursor/);
  });

  it("drops the banned patterns", () => {
    for (const s of all)
      expect(s, s).not.toMatch(
        /not a blaster|bukan mesin blast|no server, no updates|tanpa server, tanpa update|from day one|sejak awal/i,
      );
  });

  it("warns about the ban risk next to the hero CTA, linking to the FAQ", () => {
    const risk = c.hero.trust.find((t) => t.href);
    expect(risk?.href).toBe("#faq-ban");
    expect(risk?.label.toLowerCase()).toContain(e.unofficial.split(" ").at(-1)!);
  });
});
