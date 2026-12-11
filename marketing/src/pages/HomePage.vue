<script setup lang="ts">
import { useHead } from "@unhead/vue";
import { computed } from "vue";
import BrandMark from "../components/BrandMark.vue";
import StickyCta from "../components/StickyCta.vue";
import { copy as allCopy } from "../content";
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
import SiteNav from "../components/SiteNav.vue";
import { pageHead } from "../seo";
import { type Locale, site } from "../site";

const props = defineProps<{ locale: Locale }>();

const c = computed(() => allCopy[props.locale]);
const other = computed(() => site.pages.find((page) => page.locale !== props.locale)!);
const localeHref = computed(() => site.base + other.value.path.slice(1));
const localeNames = { en: "English", id: "Bahasa Indonesia" } as const;
const locales = computed(() =>
  site.pages.map((page) => ({
    code: page.locale.toUpperCase(),
    href: site.base + page.path.slice(1),
    hreflang: page.hreflang,
    name: localeNames[page.locale],
    current: page.locale === props.locale,
  })),
);
const github = computed(() => ({ href: site.githubUrl, label: c.value.nav.githubLabel }));

useHead(pageHead(props.locale, __SITE_NOINDEX__));
</script>

<template>
  <a
    href="#main"
    class="btn btn-sm sr-only z-[60] focus:not-sr-only focus:fixed focus:top-4 focus:left-4"
    >{{ c.nav.skipLabel }}</a
  >
  <SiteNav
    app-name="GOpenWA"
    :links="c.nav.links"
    :cta-label="c.nav.cta"
    :cta-href="site.loginUrl"
    :locales="locales"
    :locale-label="c.nav.languageLabel"
    :theme-label="c.nav.themeLabel"
    :menu-label="c.nav.menuLabel"
    :github="github"
  >
    <template #logo><BrandMark class="size-6 shrink-0" /></template>
  </SiteNav>
  <main
    id="main"
    tabindex="-1"
    class="mx-auto max-w-[1392px] border-x border-base-300 outline-none"
  >
    <HeroSection :copy="c.hero" :mocks="c.mocks" :nav="c.nav" />
    <InboxSection :copy="c.inbox" :mocks="c.mocks" />
    <AiSection :copy="c.ai" :mocks="c.mocks" />
    <PacingSection :copy="c.pacing" :mocks="c.mocks" />
    <ApiSection :copy="c.api" :webhooks="c.webhooks" :mocks="c.mocks" />
    <OpenSourceSection :copy="c.openSource" />
    <PricingSection :copy="c.pricing" />
    <FaqSection :copy="c.faq" />
    <FinalCtaSection :copy="c.finalCta" :note="c.hero.ctaNote" />
  </main>
  <div
    aria-hidden="true"
    class="h-[calc(4.5rem+env(safe-area-inset-bottom))] bg-base-200 sm:hidden"
  ></div>
  <StickyCta :href="site.loginUrl" :label="c.hero.primaryCta" />
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[
      { label: c.footer.terms, href: site.termsUrl },
      { label: c.footer.privacy, href: site.privacyUrl },
    ]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    :locale-href="localeHref"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
    :note="c.footer.trademarks"
  >
    <template #brand>
      <p class="mb-2 flex items-center gap-2 font-display text-lg font-bold">
        <BrandMark class="size-[22px]" />GOpenWA
      </p>
      <p class="mb-3 text-sm">{{ c.footer.disclaimer }}</p>
    </template>
  </SiteFooter>
</template>
