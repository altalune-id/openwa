<script setup lang="ts">
import type { SiteCopy } from "../content";
import InboxMock from "../mocks/InboxMock.vue";

defineProps<{ copy: SiteCopy["inbox"]; mocks: SiteCopy["mocks"] }>();
</script>

<template>
  <section
    id="inbox"
    class="section-x section-y flex flex-wrap-reverse items-center gap-x-16 gap-y-10 border-t border-base-300"
  >
    <div
      data-visual
      class="min-w-0 flex-[7_1_520px] overflow-hidden rounded-box border border-base-300 bg-base-200 shadow-card"
    >
      <div
        aria-hidden="true"
        class="flex h-10 items-center gap-1.5 border-b border-base-300 px-3.5"
      >
        <span v-for="n in 3" :key="n" class="size-2.5 rounded-full bg-base-300"></span>
      </div>
      <InboxMock :copy="mocks.inbox" />
    </div>
    <div class="min-w-0 flex-[5_1_320px]">
      <p class="mb-3 font-mono text-eyebrow text-base-content/70 uppercase">{{ copy.eyebrow }}</p>
      <h2 class="font-display text-display-2 font-bold text-balance">{{ copy.title }}</h2>
      <p class="mt-4 text-lead text-pretty">{{ copy.body }}</p>
    </div>
  </section>
</template>
