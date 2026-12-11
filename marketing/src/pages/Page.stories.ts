import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { copy } from "../content";
import FaqSection from "../sections/FaqSection.vue";
import FinalCtaSection from "../sections/FinalCtaSection.vue";
import HeroSection from "../sections/HeroSection.vue";
import InboxSection from "../sections/InboxSection.vue";
import PacingSection from "../sections/PacingSection.vue";
import ApiSection from "../sections/ApiSection.vue";
import AiSection from "../sections/AiSection.vue";
import PricingSection from "../sections/PricingSection.vue";
import OpenSourceSection from "../sections/OpenSourceSection.vue";
import SiteFooter from "../components/SiteFooter.vue";
import { site } from "../site";
import HomePage from "./HomePage.vue";

const c = copy.en;
const components = {
  AiSection,
  ApiSection,
  FaqSection,
  FinalCtaSection,
  HeroSection,
  InboxSection,
  OpenSourceSection,
  PacingSection,
  PricingSection,
  SiteFooter,
  HomePage,
};

function story(template: string): StoryObj {
  return {
    render: () => ({
      components,
      setup: () => ({ c, site }),
      template: `<div class="mx-auto max-w-[1392px] border-x border-base-300">${template}</div>`,
    }),
  };
}

const meta: Meta = { title: "Page", parameters: { layout: "fullscreen" } };
export default meta;

export const Hero = story(`<HeroSection :copy="c.hero" :mocks="c.mocks" :nav="c.nav" />`);
export const Inbox = story(`<InboxSection :copy="c.inbox" :mocks="c.mocks" />`);
export const Api = story(`<ApiSection :copy="c.api" :webhooks="c.webhooks" :mocks="c.mocks" />`);
export const Pacing = story(`<PacingSection :copy="c.pacing" :mocks="c.mocks" />`);
export const Ai = story(`<AiSection :copy="c.ai" :mocks="c.mocks" />`);
export const OpenSource = story(`<OpenSourceSection :copy="c.openSource" />`);
export const Pricing = story(`<PricingSection :copy="c.pricing" />`);
export const Faq = story(`<FaqSection :copy="c.faq" />`);
export const FinalCta = story(`<FinalCtaSection :copy="c.finalCta" :note="c.hero.ctaNote" />`);
export const Footer = story(`
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[{ label: c.footer.terms, href: site.termsUrl }, { label: c.footer.privacy, href: site.privacyUrl }]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    locale-href="#"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
  >
    <template #brand><p class="mb-3 text-sm">{{ c.footer.disclaimer }}</p></template>
  </SiteFooter>`);
export const Full: StoryObj = {
  render: () => ({ components, template: `<HomePage locale="en" />` }),
};
export const FullId: StoryObj = {
  render: () => ({ components, template: `<HomePage locale="id" />` }),
};
