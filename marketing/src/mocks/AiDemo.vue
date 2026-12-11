<script setup lang="ts">
import { shallowRef, useTemplateRef } from "vue";
import type { SiteCopy } from "../content/types";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { useTimeline } from "../shared/composables/useTimeline";
import type { StatusLabels } from "./status";

defineProps<{ copy: SiteCopy["mocks"]["demo"]; status: StatusLabels }>();

const STEP_MS = 1150;
const STEPS = 10;
const FINAL = STEPS - 1;

const step = shallowRef(FINAL);
const root = useTemplateRef<HTMLElement>("root");

useTimeline({
  loop: Array.from({ length: STEPS }, (_, i) => ({ at: i * STEP_MS, run: () => (step.value = i) })),
  loopMs: STEPS * STEP_MS,
  inView: useInView(root),
  reduced: useReducedMotion(),
  onReset: () => (step.value = FINAL),
});

const show = (from: number) =>
  step.value >= from ? "opacity-100 translate-y-0" : "opacity-0 translate-y-2";
const state = () => (step.value >= 4 ? "read" : step.value >= 3 ? "delivered" : "sent");
const fade = "transition-[opacity,translate] duration-450 ease-[cubic-bezier(.22,1,.36,1)]";
</script>

<template>
  <div
    ref="root"
    role="img"
    :aria-label="copy.alt"
    class="grid overflow-hidden rounded-box border border-base-300 bg-base-100 shadow-card min-[560px]:grid-cols-2"
  >
    <div
      aria-hidden="true"
      class="flex min-h-[260px] flex-col gap-2.5 bg-[oklch(17%_0.02_170)] p-[18px] text-[oklch(94%_0.01_165)]"
    >
      <div
        class="flex items-center gap-2 font-mono text-[11px] tracking-widest text-code-key uppercase"
      >
        <span class="size-2 rounded-full bg-[oklch(76%_0.15_155)]"></span>{{ copy.label }}
      </div>
      <div class="flex flex-1 flex-col justify-end gap-2.5 text-sm leading-[1.45]">
        <div
          class="max-w-[88%] self-end rounded-lg rounded-br-[2px] bg-[oklch(30%_0.02_170)] px-3 py-2"
          :class="[fade, show(1)]"
        >
          {{ copy.prompt }}
        </div>
        <div class="max-w-[88%] self-start text-[oklch(86%_0.01_165)]" :class="[fade, show(2)]">
          {{ copy.ack }}
        </div>
        <div
          class="max-w-[88%] self-end rounded-lg rounded-br-[2px] bg-[oklch(30%_0.02_170)] px-3 py-2"
          :class="[fade, show(6)]"
        >
          {{ copy.ask }}
        </div>
        <div class="max-w-[88%] self-start text-[oklch(86%_0.01_165)]" :class="[fade, show(7)]">
          {{ copy.report }}
        </div>
      </div>
    </div>
    <div aria-hidden="true" class="flex min-h-[260px] min-w-0 flex-col">
      <div class="flex items-center gap-2.5 border-b border-base-300 px-4 py-3">
        <span
          class="grid size-8 shrink-0 place-items-center rounded-full bg-base-300 text-[13px] font-bold"
          >{{ copy.contact.charAt(0) }}</span
        >
        <div class="min-w-0 leading-tight *:leading-[inherit]">
          <p class="text-sm font-semibold">{{ copy.contact }}</p>
          <p class="font-mono text-[11px] text-base-content/70">WhatsApp · {{ copy.phone }}</p>
        </div>
      </div>
      <div class="flex flex-1 flex-col justify-end gap-2 bg-base-200 p-4 text-sm">
        <div
          class="max-w-[85%] self-start rounded-lg rounded-bl-[2px] border border-base-300 bg-base-100 px-3 py-2"
        >
          {{ copy.question }} <span class="ms-1 text-[10px] text-base-content/70">09:12</span>
        </div>
        <div
          data-out
          class="max-w-[85%] self-end rounded-lg rounded-br-[2px] bg-primary px-3 py-2 text-primary-content"
          :class="[fade, show(2)]"
        >
          {{ copy.answer }}
          <span class="ms-1 inline-flex items-center gap-[3px] text-[10px] whitespace-nowrap"
            >09:13
            <svg
              viewBox="0 0 16 10"
              class="h-2.5 w-4"
              :class="state() === 'read' && 'text-[oklch(86%_0.1_240)]'"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M1 5.5 3.8 8 9 2" />
              <path v-if="state() !== 'sent'" d="M5.4 7.6 5.8 8 11.4 2" />
            </svg>
            <span data-status class="font-mono">{{ status[state()] }}</span></span
          >
        </div>
        <div
          class="max-w-[85%] self-start rounded-lg rounded-bl-[2px] border border-base-300 bg-base-100 px-3 py-2"
          :class="[fade, show(5)]"
        >
          {{ copy.reply }} <span class="ms-1 text-[10px] text-base-content/70">09:15</span>
        </div>
      </div>
    </div>
  </div>
</template>
