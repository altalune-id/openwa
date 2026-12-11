<script setup lang="ts">
import { shallowRef } from "vue";
import PhraseRotator from "../components/PhraseRotator.vue";
import type { SiteCopy } from "../content";
import GatewayStory from "../mocks/GatewayStory.vue";
import { modes } from "../mocks/modes";
import StagePauseButton from "../components/StagePauseButton.vue";
import { track } from "../shared/track";
import { site } from "../site";

defineProps<{ copy: SiteCopy["hero"]; mocks: SiteCopy["mocks"]; nav: SiteCopy["nav"] }>();

const active = shallowRef(0);
const picked = shallowRef(false);
const run = shallowRef(0);

function pick(i: number) {
  picked.value = true;
  active.value = i;
  run.value++;
}

function next() {
  if (!picked.value) active.value = (active.value + 1) % modes.length;
}

function focusCopy() {
  track("hero_add_to_ai_click");
  window.dispatchEvent(new CustomEvent("ai-setup:open"));
}

function openBanRisk() {
  const item = document.getElementById("faq-ban");
  if (item instanceof HTMLDetailsElement) item.open = true;
}
</script>

<template>
  <section
    id="top"
    class="section-x flex flex-wrap items-center gap-x-12 gap-y-10 pt-[clamp(1.75rem,2.5vw,2.25rem)] pb-[clamp(3rem,4vw,3.5rem)]"
  >
    <div data-hero-text class="min-w-0 flex-[1_1_520px]">
      <h1
        class="font-display text-[clamp(2.5rem,4.2vw,3.75rem)] leading-[1.05] font-bold tracking-[-0.04em]"
      >
        {{ copy.prefix }}<br />
        <PhraseRotator class="max-sm:text-[0.82em]" :phrases="copy.phrases" :index="active" />
      </h1>
      <span class="sr-only">{{ copy.phrases.slice(1).join(", ") }}</span>
      <p class="mt-6 max-w-2xl text-lead text-pretty text-base-content/80">{{ copy.sub }}</p>
      <div class="mt-6 flex flex-wrap gap-3">
        <a class="btn btn-primary" :href="site.loginUrl">{{ copy.primaryCta }}</a>
        <a class="btn btn-outline h-auto min-h-10 py-2" href="#connect" @click="focusCopy">{{
          copy.secondaryCta
        }}</a>
      </div>
      <p class="mt-3 text-sm text-base-content/70">{{ copy.ctaNote }}</p>
      <div class="mt-5 flex flex-wrap items-center gap-x-4 gap-y-2.5">
        <ul class="flex flex-wrap gap-x-4 gap-y-2 font-mono text-xs text-base-content/80">
          <li
            v-for="item in copy.trust.filter((t) => !t.href)"
            :key="item.label"
            class="flex items-center gap-1.5"
          >
            <svg
              class="size-3.5 shrink-0 text-primary"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2.6"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M5 12l4 4 10-10" />
            </svg>
            {{ item.label }}
          </li>
        </ul>
        <a
          v-for="item in copy.trust.filter((t) => t.href)"
          :key="item.label"
          data-risk
          class="inline-flex focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-base-content h-7 items-center gap-1.5 rounded-full border border-warning/40 bg-[color-mix(in_oklab,var(--color-warning)_10%,var(--color-base-100))] ps-2 pe-2.5 font-mono text-xs text-base-content hover:bg-[color-mix(in_oklab,var(--color-warning)_18%,var(--color-base-100))]"
          :href="item.href"
          @click="openBanRisk"
        >
          <svg
            class="size-3.5 shrink-0 text-warning"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2.4"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M12 3 2 21h20L12 3z" />
            <path d="M12 10v5M12 18h.01" />
          </svg>
          {{ item.label }}
          <svg
            class="size-3 shrink-0 opacity-70"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2.4"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M5 12h14M13 6l6 6-6 6" />
          </svg>
        </a>
      </div>
    </div>
    <div class="relative max-w-3xl min-w-0 flex-[1_1_480px] min-[1100px]:max-w-[576px]">
      <GatewayStory :key="run" :copy="mocks.story" :mode="modes[active]" @cycle="next" />
      <div
        role="group"
        :aria-label="mocks.story.tabs.label"
        data-modes
        class="absolute top-3 left-3 z-20 flex rounded-full border border-[oklch(33%_0.02_170)] bg-[oklch(21.5%_0.02_170)] p-[3px]"
      >
        <button
          v-for="(mode, i) in modes"
          :key="mode"
          type="button"
          class="h-[26px] cursor-pointer rounded-full px-3 font-mono text-[11px] transition-colors duration-300 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[oklch(76%_0.15_155)]"
          :class="
            i === active
              ? 'bg-[oklch(76%_0.15_155)] text-[oklch(20%_0.04_160)]'
              : 'text-[oklch(80%_0.015_170)]'
          "
          :aria-pressed="i === active ? 'true' : 'false'"
          @click="pick(i)"
        >
          {{ mocks.story.tabs.names[mode] }}
        </button>
      </div>
      <div data-stage-pause class="absolute top-3 right-3 z-20">
        <StagePauseButton :pause-label="nav.pauseLabel" :play-label="nav.playLabel" />
      </div>
    </div>
  </section>
</template>
