<script setup lang="ts">
import { usePreferredReducedMotion } from "@vueuse/core";
import { computed, onMounted, shallowRef } from "vue";
import { setReducedMotion, useReducedMotion } from "../shared/composables/useReducedMotion";

defineProps<{ pauseLabel: string; playLabel: string }>();

const mounted = shallowRef(false);
const reduced = useReducedMotion();
const preferred = usePreferredReducedMotion();
const visible = computed(() => mounted.value && preferred.value !== "reduce");

onMounted(() => {
  mounted.value = true;
});
</script>

<template>
  <button
    v-if="visible"
    type="button"
    class="grid size-8 cursor-pointer place-items-center rounded-full bg-[oklch(94%_0.01_165)] text-[oklch(17%_0.02_170)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[oklch(76%_0.15_155)]"
    :aria-label="reduced ? playLabel : pauseLabel"
    @click="setReducedMotion(!reduced)"
  >
    <svg v-if="reduced" viewBox="0 0 10 10" class="size-3" fill="currentColor" aria-hidden="true">
      <path d="M2.5 1l6 4-6 4z" />
    </svg>
    <svg v-else viewBox="0 0 10 10" class="size-3" fill="currentColor" aria-hidden="true">
      <rect x="1.5" y="1" width="2.5" height="8" rx=".5" />
      <rect x="6" y="1" width="2.5" height="8" rx=".5" />
    </svg>
  </button>
</template>
