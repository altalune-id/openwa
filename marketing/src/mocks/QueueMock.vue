<script setup lang="ts">
import { shallowRef, useTemplateRef } from "vue";
import type { SiteCopy } from "../content/types";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { useTimeline } from "../shared/composables/useTimeline";
import type { StatusLabels } from "./status";

defineProps<{ copy: SiteCopy["mocks"]["queue"]; status: StatusLabels }>();

const TICK_MS = 300;
const TICKS = 30;
const PER_ROW = 7;
const TYPING_TICKS = 4;
const FINAL = Number.POSITIVE_INFINITY;

const tick = shallowRef(FINAL);
const root = useTemplateRef<HTMLElement>("root");

useTimeline({
  loop: Array.from({ length: TICKS }, (_, i) => ({ at: i * TICK_MS, run: () => (tick.value = i) })),
  loopMs: TICKS * TICK_MS,
  inView: useInView(root),
  reduced: useReducedMotion(),
  onReset: () => (tick.value = FINAL),
});

function row(i: number) {
  const start = i * PER_ROW;
  const sent = tick.value >= start + TYPING_TICKS;
  const typing = !sent && tick.value >= start;
  return { sent, typing, reached: tick.value >= start };
}
</script>

<template>
  <div
    ref="root"
    role="img"
    :aria-label="copy.alt"
    class="card card-border bg-base-100 shadow-card"
  >
    <div aria-hidden="true">
      <div class="flex items-center gap-2 border-b border-base-300 px-5 py-3.5">
        <span class="font-semibold">{{ copy.title }}</span>
        <span class="ms-auto inline-flex items-center gap-2 font-mono text-xs">
          <span class="relative inline-flex">
            <span class="status status-success"></span>
            <span class="status status-success absolute inset-0 animate-live-dot"></span>
          </span>
          {{ copy.live }}
        </span>
      </div>
      <ol class="flex flex-col px-5 py-3">
        <li v-for="(r, i) in copy.rows" :key="i" data-row class="flex flex-col">
          <div v-if="r.gap" class="flex h-[26px] items-center gap-2.5 ps-[15px]">
            <span
              class="w-0.5 self-stretch bg-[repeating-linear-gradient(to_bottom,var(--color-base-300)_0_3px,transparent_3px_6px)]"
            ></span>
            <span
              class="font-mono text-[11px] transition-colors duration-300"
              :class="row(i).reached ? 'text-primary' : 'text-base-content/70'"
              >+{{ r.gap }}</span
            >
          </div>
          <div
            class="-mx-2.5 flex items-center gap-3 rounded-md px-2.5 py-2 transition-colors duration-300"
            :class="
              row(i).typing &&
              'bg-[color-mix(in_oklab,var(--color-primary)_8%,var(--color-base-100))]'
            "
          >
            <span
              class="grid size-8 shrink-0 place-items-center rounded-full bg-base-300 text-[13px] font-bold"
              >{{ r.name.charAt(0) }}</span
            >
            <div class="min-w-0 flex-1 leading-[1.35] *:leading-[inherit]">
              <p class="text-sm font-semibold">{{ r.name }}</p>
              <p class="truncate text-[13px] text-base-content/70">{{ r.msg }}</p>
            </div>
            <span
              data-chip
              class="inline-flex h-6 min-w-[92px] shrink-0 items-center justify-center gap-1.5 rounded border px-2 font-mono text-[11px] transition-colors duration-300"
              :class="
                row(i).sent
                  ? 'border-transparent bg-[color-mix(in_oklab,var(--color-success)_14%,var(--color-base-100))] text-success'
                  : row(i).typing
                    ? 'border-primary text-primary'
                    : 'border-base-300 text-base-content/70'
              "
            >
              <span v-if="row(i).typing" class="inline-flex gap-0.5">
                <span
                  v-for="d in 3"
                  :key="d"
                  class="size-1 rounded-full bg-current"
                  :class="tick % 3 === d - 1 ? 'opacity-100' : 'opacity-35'"
                ></span>
              </span>
              <svg
                v-if="row(i).sent"
                viewBox="0 0 16 10"
                class="h-2.5 w-4 shrink-0"
                fill="none"
                stroke="currentColor"
                stroke-width="1.7"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path d="M1 5.5 3.8 8 9 2" />
              </svg>
              {{ row(i).sent ? status.sent : row(i).typing ? copy.typing : status.queued }}
            </span>
          </div>
        </li>
      </ol>
      <div class="flex flex-wrap gap-2 border-t border-base-300 px-5 py-3 font-mono text-xs">
        <span
          v-for="chip in copy.chips"
          :key="chip"
          class="inline-flex h-[22px] items-center rounded bg-base-200 px-2"
          >{{ chip }}</span
        >
      </div>
    </div>
  </div>
</template>
