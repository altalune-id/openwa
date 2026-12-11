<script setup lang="ts">
import { onClickOutside, onKeyStroke } from "@vueuse/core";
import { useTemplateRef } from "vue";
import GitHubMark from "../shared/components/GitHubMark.vue";
import ThemeToggle from "./ThemeToggle.vue";

defineProps<{
  appName: string;
  links: { label: string; href: string }[];
  ctaLabel: string;
  ctaHref: string;
  locales: { code: string; href: string; hreflang: string; name: string; current: boolean }[];
  localeLabel: string;
  themeLabel: string;
  menuLabel: string;
  github: { href: string; label: string };
}>();

defineSlots<{ logo?(): unknown }>();

const menu = useTemplateRef<HTMLDetailsElement>("menu");
const nav = useTemplateRef<HTMLElement>("nav");

function closeOnLink(event: MouseEvent) {
  if ((event.target as Element).closest("a") && menu.value) menu.value.open = false;
}

function dismiss() {
  if (!menu.value?.open) return;
  menu.value.open = false;
  menu.value.querySelector("summary")?.focus();
}

onKeyStroke("Escape", dismiss);
onClickOutside(nav, dismiss);

const ring = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary";
</script>

<template>
  <header class="sticky top-0 z-50 px-2.5 pt-2.5 sm:px-[clamp(1rem,2vw,1.5rem)] sm:pt-4">
    <nav
      ref="nav"
      aria-label="Main"
      class="relative mx-auto flex min-h-[52px] max-w-[1296px] items-center gap-2 rounded-full border border-base-300 bg-[color-mix(in_oklch,var(--color-base-100)_85%,transparent)] ps-[clamp(0.875rem,1.6vw,1.125rem)] pe-1.5 backdrop-blur-sm sm:min-h-[60px]"
    >
      <a
        href="#top"
        data-brand
        class="flex min-w-0 items-center gap-2 rounded-full text-base font-extrabold text-base-content sm:text-lg"
        :class="ring"
      >
        <slot name="logo" />
        <span data-brand-name class="truncate whitespace-nowrap">{{ appName }}</span>
      </a>
      <ul
        data-links
        class="absolute left-1/2 hidden -translate-x-1/2 gap-1 text-sm font-medium lg:flex"
      >
        <li v-for="link in links" :key="link.href">
          <a
            :href="link.href"
            class="block rounded-full px-3 py-1.5 text-base-content hover:bg-base-200"
            :class="ring"
            >{{ link.label }}</a
          >
        </li>
      </ul>
      <div class="ms-auto flex shrink-0 items-center gap-1.5">
        <div data-cluster class="hidden items-center gap-1.5 lg:flex">
          <a
            :href="github.href"
            :aria-label="github.label"
            class="grid size-8 place-items-center rounded-full text-base-content hover:bg-base-200"
            :class="ring"
            ><GitHubMark class="size-[18px]"
          /></a>
          <div
            role="group"
            :aria-label="localeLabel"
            data-locales
            class="flex rounded-md border border-base-300 p-0.5"
          >
            <a
              v-for="l in locales"
              :key="l.code"
              :href="l.href"
              :hreflang="l.hreflang"
              :lang="l.hreflang"
              :title="l.name"
              :aria-current="l.current ? 'true' : undefined"
              class="grid h-[26px] min-w-[34px] place-items-center rounded px-2 text-xs font-semibold"
              :class="[
                ring,
                l.current ? 'bg-neutral text-neutral-content' : 'text-base-content/70',
              ]"
              >{{ l.code }}</a
            >
          </div>
          <ThemeToggle :label="themeLabel" />
          <span aria-hidden="true" class="mx-1 h-5 w-px bg-base-300"></span>
        </div>
        <a
          :href="ctaHref"
          data-cta
          class="btn btn-primary h-9 min-h-9 rounded-full border-0 px-3.5 text-sm font-semibold whitespace-nowrap sm:h-10 sm:min-h-10 sm:px-[18px]"
          :class="ring"
          >{{ ctaLabel }}</a
        >
        <details ref="menu" data-menu class="lg:hidden" @click="closeOnLink">
          <summary
            :aria-label="menuLabel"
            class="grid size-10 cursor-pointer list-none place-items-center rounded-full text-base-content in-open:bg-base-200 [&::-webkit-details-marker]:hidden"
            :class="ring"
          >
            <svg
              class="size-5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              aria-hidden="true"
            >
              <path class="in-open:hidden" d="M4 7h16M4 12h16M4 17h16" />
              <path class="hidden in-open:block" d="M6 6l12 12M18 6L6 18" />
            </svg>
          </summary>
          <div
            data-panel
            class="absolute inset-x-0 top-full mt-2 flex flex-col rounded-[20px] border border-base-300 bg-base-100 p-2 shadow-pop"
          >
            <a
              v-for="link in links"
              :key="link.href"
              :href="link.href"
              class="flex h-12 items-center rounded-xl px-3.5 font-semibold text-base-content hover:bg-base-200"
              :class="ring"
              >{{ link.label }}</a
            >
            <a
              :href="github.href"
              class="flex h-12 items-center gap-2.5 rounded-xl px-3.5 font-semibold text-base-content hover:bg-base-200"
              :class="ring"
              ><GitHubMark class="size-[18px]" />{{ github.label }}</a
            >
            <div aria-hidden="true" class="mx-2 my-1.5 h-px bg-base-300"></div>
            <div class="flex min-h-12 items-center justify-between gap-3 ps-3.5 pe-1.5">
              <span class="text-sm text-base-content/70">{{ localeLabel }}</span>
              <div
                role="group"
                :aria-label="localeLabel"
                class="flex rounded-md border border-base-300 p-0.5"
              >
                <a
                  v-for="l in locales"
                  :key="l.code"
                  :href="l.href"
                  :hreflang="l.hreflang"
                  :lang="l.hreflang"
                  :title="l.name"
                  :aria-current="l.current ? 'true' : undefined"
                  class="grid h-[26px] min-w-[34px] place-items-center rounded px-2 text-xs font-semibold"
                  :class="[
                    ring,
                    l.current ? 'bg-neutral text-neutral-content' : 'text-base-content/70',
                  ]"
                  >{{ l.code }}</a
                >
              </div>
            </div>
            <div class="flex min-h-12 items-center justify-between gap-3 ps-3.5 pe-1.5">
              <span class="text-sm text-base-content/70">{{ themeLabel }}</span>
              <ThemeToggle :label="themeLabel" size="md" />
            </div>
          </div>
        </details>
      </div>
    </nav>
  </header>
</template>
