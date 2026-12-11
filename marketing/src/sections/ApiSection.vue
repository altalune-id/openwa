<script setup lang="ts">
import TypingCodeCard from "../components/TypingCodeCard.vue";
import type { SiteCopy } from "../content";
import WebhookLogMock from "../mocks/WebhookLogMock.vue";
import SectionHeading from "./SectionHeading.vue";

defineProps<{ copy: SiteCopy["api"]; webhooks: SiteCopy["webhooks"]; mocks: SiteCopy["mocks"] }>();
</script>

<template>
  <section id="api" class="section-x section-y border-t border-base-300">
    <div class="grid grid-cols-1 gap-x-[clamp(2rem,4vw,3.5rem)] gap-y-6 min-[1000px]:grid-cols-2">
      <div class="min-w-0 min-[1000px]:col-start-1 min-[1000px]:row-start-1">
        <SectionHeading :eyebrow="copy.eyebrow" :title="copy.title" />
        <p class="mt-4 text-lead text-pretty text-base-content/80">{{ copy.body }}</p>
        <ul class="mt-6 flex flex-col gap-2">
          <li v-for="point in copy.points" :key="point" class="flex items-start gap-2">
            <svg
              class="mt-[3px] size-[18px] shrink-0 text-primary"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2.4"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M5 12l4 4 10-10" />
            </svg>
            <span>{{ point }}</span>
          </li>
        </ul>
      </div>
      <TypingCodeCard
        class="min-w-0 min-[1000px]:col-start-1 min-[1000px]:row-start-2"
        :tabs="copy.tabs"
        :ariaLabel="copy.ariaLabel"
      />
      <div id="webhooks" class="min-w-0 min-[1000px]:col-start-2 min-[1000px]:row-start-1">
        <SectionHeading :eyebrow="webhooks.eyebrow" :title="webhooks.title" />
        <p class="mt-4 text-lead text-pretty text-base-content/80">{{ webhooks.body }}</p>
      </div>
      <WebhookLogMock
        class="min-w-0 min-[1000px]:col-start-2 min-[1000px]:row-start-2"
        :copy="mocks.webhook"
      />
    </div>
  </section>
</template>
