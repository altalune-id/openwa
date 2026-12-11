<script setup lang="ts">
import type { SiteCopy } from "../content";
import QueueMock from "../mocks/QueueMock.vue";
import SectionHeading from "./SectionHeading.vue";

defineProps<{ copy: SiteCopy["pacing"]; mocks: SiteCopy["mocks"] }>();
</script>

<template>
  <section id="pacing" class="section-x section-y border-t border-base-300">
    <div class="flex flex-wrap items-center gap-x-16 gap-y-10">
      <div class="min-w-0 flex-[5_1_320px]">
        <SectionHeading :eyebrow="copy.eyebrow" :title="copy.title" />
        <p class="mt-4 text-lead">{{ copy.body }}</p>
        <div
          role="note"
          class="mt-6 flex items-start gap-3 rounded-box border border-warning/25 bg-[color-mix(in_oklab,var(--color-warning)_8%,var(--color-base-100))] px-4 py-3 text-sm leading-normal"
        >
          <svg
            class="size-5 shrink-0 text-warning"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M12 3 2 21h20L12 3z" />
            <path d="M12 10v5M12 18h.01" />
          </svg>
          <span>{{ copy.warning }}</span>
        </div>
      </div>
      <QueueMock class="min-w-0 flex-[7_1_480px]" :copy="mocks.queue" :status="mocks.status" />
    </div>
  </section>
</template>
