import type { Lang } from "../components/highlight";
import type { Status, StatusLabels } from "../mocks/status";

export type Mode = "api" | "inbox" | "ai";
export type Route = "you" | "bot" | "ai";

export interface ChatLine {
  text: string;
  dir: "in" | "out";
}

export type CodeTab =
  | { id: string; label: string; regionLabel: string; lang: Lang; code: string }
  | { id: string; label: string; chat: ChatLine[] };

export type FaqId = "unofficial" | "ban" | "bulk" | "free" | "code" | "ai" | "self-host";

export interface StoryCopy {
  alt: Record<Mode, string>;
  tabs: { label: string; names: Record<Mode, string> };
  source: Record<Mode, string>;
  dest: Record<Mode, string>;
  badge: Record<Mode, string>;
  delivered: string;
  contact: string;
  online: string;
  inputPlaceholder: string;
  history: { text: string; dir: "in" | "out"; time: string }[];
  sent: { text: string; time: string };
  reply: { text: string; time: string };
  ai: {
    newMessage: string;
    prompt: string;
    ack: string;
    status: string;
    ask: string;
    report: string;
  };
}

export interface SiteCopy {
  meta: { title: string; description: string; ogTitle: string; ogDescription: string };
  nav: {
    links: { label: string; href: string }[];
    cta: string;
    themeLabel: string;
    pauseLabel: string;
    playLabel: string;
    languageLabel: string;
    githubLabel: string;
    localeLabel: string;
    menuLabel: string;
    skipLabel: string;
  };
  hero: {
    prefix: string;
    phrases: string[];
    sub: string;
    primaryCta: string;
    secondaryCta: string;
    ctaNote: string;
    trust: { label: string; href?: string }[];
  };
  inbox: { eyebrow: string; title: string; body: string };
  ai: {
    eyebrow: string;
    title: string;
    body: string;
    trust: string;
    stepsTitle: string;
    linkCta: string;
    ask: { prefix: string; names: string[] };
    steps: { title: string; body?: string }[];
    signInButton: string;
    example: string;
    exampleReply: string;
    setup: {
      groupLabel: string;
      chat: { tab: string; body: string; copy: string; success: string; idle: string };
      coding: { tab: string; body: string; copy: string; success: string };
      manual: string;
      prompt: string;
    };
  };
  pacing: { eyebrow: string; title: string; body: string; warning: string };
  api: {
    eyebrow: string;
    title: string;
    body: string;
    points: string[];
    ariaLabel: string;
    tabs: CodeTab[];
  };
  webhooks: { eyebrow: string; title: string; body: string };
  openSource: {
    eyebrow: string;
    title: string;
    github: string;
    cloud: { title: string; body: string; points: string[]; cta: string };
    selfHost: {
      title: string;
      options: {
        id: "compose" | "image" | "binary";
        label: string;
        detail: string;
        link: string;
      }[];
      needs: string;
    };
  };
  pricing: { eyebrow: string; body: string };
  faq: {
    eyebrow: string;
    title: string;
    items: { id: FaqId; q: string; a: string; link?: string }[];
  };
  finalCta: { title: string; cta: string; github: string };
  footer: {
    tagline: string;
    disclaimer: string;
    trademarks: string;
    columnTitles: { apps: string; legal: string; resources: string };
    terms: string;
    privacy: string;
    github: string;
    copyright: string;
  };
  mocks: {
    story: StoryCopy;
    status: StatusLabels;
    demo: {
      alt: string;
      label: string;
      contact: string;
      phone: string;
      prompt: string;
      ack: string;
      ask: string;
      report: string;
      question: string;
      answer: string;
      reply: string;
    };
    inbox: {
      alt: string;
      title: string;
      contact: string;
      phone: string;
      chats: { name: string; last: string; status: Status; time: string }[];
      question: string;
      answer: string;
      file: string;
      fileMeta: string;
      handledBy: string;
      routes: Record<Route, string>;
      tags: Record<Route, string>;
      composer: Record<Route, string>;
    };
    queue: {
      alt: string;
      title: string;
      live: string;
      typing: string;
      chips: string[];
      rows: { name: string; msg: string; gap: string }[];
    };
    webhook: {
      alt: string;
      retryLabel: string;
      attempts: string;
      body: string;
      rows: { event: string; code: number; ms: number; retried?: boolean }[];
    };
  };
}
