import { site } from "../site";
import { curlCode } from "./code";
import type { SiteCopy } from "./types";

const status = { queued: "Queued", sent: "Sent", delivered: "Delivered", read: "Read" };

export const en: SiteCopy = {
  meta: {
    title: "GOpenWA: WhatsApp API for your apps and your AI",
    description:
      "Link WhatsApp with a QR scan, then reply from one inbox, your AI or a REST API. Free at launch, open source, unofficial.",
    ogTitle: "Answer WhatsApp customers by asking your AI",
    ogDescription:
      "Link WhatsApp with a QR scan, then reply from one inbox, your AI or a REST API. Free at launch, open source, unofficial.",
  },
  nav: {
    links: [
      { label: "API", href: "#api" },
      { label: "Open source", href: "#open-source" },
      { label: "FAQ", href: "#faq" },
    ],
    cta: "Get started",
    themeLabel: "Toggle theme",
    pauseLabel: "Pause animation",
    playLabel: "Play animation",
    languageLabel: "Language",
    githubLabel: "GOpenWA on GitHub",
    localeLabel: "Bahasa Indonesia",
    menuLabel: "Menu",
    skipLabel: "Skip to content",
  },
  hero: {
    prefix: "Answer WhatsApp customers",
    phrases: ["with one API call", "from one inbox", "by asking your AI"],
    sub: "Scan one QR code to link the number your customers already message. Reply from one inbox, ask your AI to send or check replies, or connect the REST API.",
    primaryCta: "Link your number",
    ctaNote: "Free at launch. Sign in, then scan the QR.",
    secondaryCta: "Add to your AI",
    trust: [
      { label: "Free at launch" },
      { label: "Open source (MIT)" },
      { label: "Unofficial: see the ban risk", href: "#faq-ban" },
    ],
  },
  inbox: {
    eyebrow: "01 / INBOX",
    title: "One inbox for every number.",
    body: "Reply, send files, see read ticks, and choose which chats go to your bot or AI.",
  },
  ai: {
    eyebrow: "02 / AI",
    title: "Run GOpenWA by chatting with your AI.",
    body: "Ask your AI to send a WhatsApp message or check new replies.",
    trust: "You sign in; your password never goes to the AI.",
    stepsTitle: "Three steps",
    linkCta: "Link your number",
    ask: { prefix: "Just ask", names: ["ChatGPT", "Claude", "your AI"] },
    steps: [
      { title: "Add it to your AI." },
      {
        title: "Sign in to GOpenWA.",
        body: "Your AI opens a sign-in page. Your password never goes to the AI.",
      },
      { title: "Ask in plain words." },
    ],
    signInButton: "Continue with Altalune",
    example: "Send Budi: your order #1042 is ready.",
    exampleReply: "Queued for Budi.",
    setup: {
      groupLabel: "Add it to your AI.",
      chat: {
        tab: "Chat app",
        body: "In your AI's settings, open Connectors, add a custom connector and paste the link.",
        copy: "Copy link",
        success: "Link copied.",
        idle: "Some apps call this Apps. It may need a paid plan.",
      },
      coding: {
        tab: "Coding tool",
        body: "Paste this prompt into your coding tool. It adds GOpenWA and asks you to sign in.",
        copy: "Copy prompt",
        success: "Prompt copied.",
      },
      manual: "Copy did not work here. Select the text above and copy it.",
      prompt: `Add GOpenWA to this tool as a remote connector: ${site.mcpUrl}, then sign me in.`,
    },
  },
  pacing: {
    eyebrow: "03 / PACING",
    title: "Sends at a person's pace.",
    body: "One message at a time, 1 to 3 seconds apart, typing indicator first.",
    warning: "Pacing lowers the risk; it does not remove it. WhatsApp can still ban any number.",
  },
  api: {
    eyebrow: "04 / API",
    title: "One POST to send. Every reply to your server.",
    body: "One POST queues a message and answers 202. The status then moves to sent, delivered and read, and every reply reaches your server as a signed webhook.",
    points: [
      "REST over HTTPS, bearer keys",
      "Signed webhooks, retried for about 28 hours",
      "Send text, files, reactions and replies",
    ],
    ariaLabel: "API",
    tabs: [
      {
        id: "curl",
        label: "curl",
        regionLabel: "curl example",
        lang: "bash",
        code: curlCode("Hello from GOpenWA"),
      },
      {
        id: "ai",
        label: "Your AI",
        chat: [
          { text: "Send Budi: your order #1042 is ready.", dir: "out" },
          { text: "Queued for Budi.", dir: "in" },
          { text: "Any reply from Budi?", dir: "out" },
          { text: "Budi replied: “Yes please, I'll pick it up at 5.”", dir: "in" },
        ],
      },
    ],
  },
  webhooks: {
    eyebrow: "05 / WEBHOOKS",
    title: "Every message, to your server.",
    body: "Signed webhooks for incoming messages, status and device events, retried for about 28 hours.",
  },
  openSource: {
    eyebrow: "06 / OPEN SOURCE",
    title: "Open source (MIT). Use our cloud, or host it yourself.",
    github: "View on GitHub",
    cloud: {
      title: "GOpenWA Cloud",
      body: "We run it for you. Sign in, scan the QR code with WhatsApp, and send.",
      points: [
        "We run the server and the updates",
        "Free at launch; usage-based pricing later",
        "The same API, webhooks and AI connector",
      ],
      cta: "Link your number",
    },
    selfHost: {
      title: "Host it yourself",
      options: [
        {
          id: "compose",
          label: "Docker Compose",
          detail: "Postgres, NATS and GOpenWA in one file",
          link: "Compose guide",
        },
        {
          id: "image",
          label: "Docker image",
          detail: "ghcr.io/altalune-id/openwa",
          link: "Image docs",
        },
        {
          id: "binary",
          label: "Single binary",
          detail: "One openwa binary per release",
          link: "GitHub Releases",
        },
      ],
      needs: "You bring Postgres, your server and your WhatsApp number.",
    },
  },
  pricing: {
    eyebrow: "07 / PRICING",
    body: "Free at launch. Usage-based pricing comes later, and it will be cheap. We'll tell you first.",
  },
  faq: {
    eyebrow: "08 / FAQ",
    title: "Questions",
    items: [
      {
        id: "unofficial",
        q: "Is this official WhatsApp?",
        a: "No. GOpenWA is an unofficial WhatsApp client, not affiliated with or endorsed by WhatsApp or Meta. You use it at your own risk.",
      },
      {
        id: "ban",
        q: "Can my number get banned?",
        a: "Yes. WhatsApp can ban any linked number. Pacing lowers the risk; nothing removes it. Message only people who opted in. Warm a new number up: a few conversations a day for the first week.",
      },
      {
        id: "bulk",
        q: "Can I use it for bulk marketing?",
        a: "No. It is for conversations. For campaigns, use the official WhatsApp Business Platform.",
      },
      {
        id: "free",
        q: "Is it free?",
        a: "Yes, at launch. Usage-based pricing comes later; we'll tell you before it starts.",
      },
      {
        id: "code",
        q: "Do I need to code?",
        a: "No. Scan the QR, then use the dashboard or your AI.",
      },
      {
        id: "ai",
        q: "Which AI apps work?",
        a: "GOpenWA works with any app or coding tool that supports MCP, with OAuth sign-in. Some apps need a paid plan.",
      },
      {
        id: "self-host",
        q: "Can I host it myself?",
        a: "Yes. GOpenWA is open source under MIT:",
        link: site.githubUrl,
      },
    ],
  },
  finalCta: {
    title: "Scan once. Send from anywhere.",
    cta: "Link your number",
    github: "View on GitHub",
  },
  footer: {
    tagline:
      "GOpenWA links your WhatsApp number with one QR scan, then lets you send and receive from a dashboard, a REST API, or your AI assistant.",
    disclaimer:
      "GOpenWA is an unofficial WhatsApp client, not affiliated with WhatsApp or Meta. Use at your own risk: WhatsApp can ban any linked number.",
    trademarks: "ChatGPT and Claude are trademarks of their owners.",
    columnTitles: { apps: "Apps", legal: "Legal", resources: "Resources" },
    terms: "Terms",
    privacy: "Privacy",
    github: "GitHub",
    copyright: `© ${__BUILD_YEAR__} altalune.id`,
  },
  mocks: {
    story: {
      alt: {
        api: "Your app sends a WhatsApp message through GOpenWA, the customer replies, and the reply reaches your webhook",
        inbox:
          "You reply from the GOpenWA inbox, the customer gets it on WhatsApp, and the reply lands back in the inbox",
        ai: "You ask your AI to reply on WhatsApp through GOpenWA, then it reports the customer's answer",
      },
      tabs: { label: "Ways to answer", names: { api: "API", inbox: "Inbox", ai: "AI" } },
      source: { api: "your app", inbox: "inbox · you reply", ai: "your AI" },
      dest: { api: "your webhook", inbox: "inbox · they reply", ai: "your AI" },
      badge: { api: "202 Accepted", inbox: "queued", ai: "queued" },
      delivered: "delivered",
      contact: "+62 812-3456-7890",
      online: "online",
      inputPlaceholder: "Message",
      history: [
        { text: "Hi! Any news on my order?", dir: "in", time: "09:12" },
        { text: "Checking it for you now", dir: "out", time: "09:13" },
        { text: "Order #4821 has shipped", dir: "out", time: "09:15" },
        { text: "Thanks! When does it arrive?", dir: "in", time: "09:16" },
      ],
      sent: { text: "It arrives tomorrow before 12:00", time: "09:17" },
      reply: { text: "Perfect, I'll be home", time: "09:18" },
      ai: {
        newMessage: "New message: “Thanks! When does it arrive?”",
        prompt: "Reply: “It arrives tomorrow before 12:00”",
        ack: "Queued.",
        status: "Delivered · read",
        ask: "Any reply?",
        report: "They replied: “Perfect, I'll be home”",
      },
    },
    status,
    demo: {
      alt: "Demo: asking your AI to reply to Budi on WhatsApp, then checking his reply.",
      label: "your AI",
      contact: "Budi",
      phone: "+62 811-1222-333",
      prompt: "Reply to Budi: yes, 3 left. Want one?",
      ack: "Queued for Budi.",
      ask: "Any reply from Budi?",
      report: "Budi replied: “Yes please, I'll pick it up at 5.”",
      question: "hi, is it still in stock?",
      answer: "Yes, 3 left. Want one?",
      reply: "Yes please, I'll pick it up at 5.",
    },
    inbox: {
      alt: "The GOpenWA inbox: a chat with Budi, answered by your AI, with a price list sent as a file",
      title: "Inbox",
      contact: "Budi",
      phone: "+62 811-1222-333",
      chats: [
        { name: "Budi", last: "Yes, 3 left. Want one?", status: "read", time: "10:03" },
        { name: "Sari", last: "Your package is on its way.", status: "delivered", time: "09:41" },
        { name: "Andi", last: "Your order #1042 is ready.", status: "sent", time: "09:12" },
      ],
      question: "hi, is it still in stock?",
      answer: "Yes, 3 left. Want one?",
      file: "price-list.pdf",
      fileMeta: "240 KB · 10:03",
      handledBy: "Handled by",
      routes: { you: "You", bot: "Bot", ai: "AI" },
      tags: { you: "", bot: "Bot", ai: "AI" },
      composer: {
        you: "Message",
        bot: "Your bot is handling this chat",
        ai: "Your AI is handling this chat",
      },
    },
    queue: {
      alt: "A send queue: each message waits its turn, shows typing, then sends 1 to 3 seconds after the last",
      title: "Send queue",
      live: "Live",
      typing: "typing",
      chips: ["One at a time", "1 to 3 s apart", "Typing indicator first"],
      rows: [
        { name: "Budi", msg: "Yes, 3 left. Want one?", gap: "" },
        { name: "Sari", msg: "Your package is on its way.", gap: "1.4s" },
        { name: "Andi", msg: "Your order #1042 is ready.", gap: "2.7s" },
        { name: "Budi", msg: "See you at 5.", gap: "1.1s" },
      ],
    },
    webhook: {
      alt: "Webhook deliveries: a 502 retried to a 200, and a signed message.received body",
      retryLabel: "Retried",
      attempts: "8 attempts over about 28 hours",
      body: "Yes please, I'll pick it up at 5.",
      rows: [
        { event: "message.received", code: 502, ms: 3012 },
        { event: "message.received", code: 200, ms: 84, retried: true },
        { event: "message.status", code: 200, ms: 61 },
      ],
    },
  },
};
