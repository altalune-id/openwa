<script lang="ts">
import { shallowRef } from "vue";

const dark = shallowRef(false);
</script>

<script setup lang="ts">
import { onMounted } from "vue";

withDefaults(defineProps<{ label: string; size?: "sm" | "md" }>(), { size: "sm" });

const STORAGE_KEY = "altalune-theme";

function toggle() {
  dark.value = !dark.value;
  const theme = dark.value ? "site-dark" : "site-light";
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(STORAGE_KEY, theme);
  } catch {}
}

onMounted(() => {
  let stored: string | null = null;
  try {
    stored = localStorage.getItem(STORAGE_KEY);
  } catch {}
  if (stored === "site-light" || stored === "site-dark") {
    document.documentElement.dataset.theme = stored;
    dark.value = stored === "site-dark";
    return;
  }
  const current = document.documentElement.dataset.theme;
  dark.value = current
    ? current === "site-dark"
    : window.matchMedia("(prefers-color-scheme: dark)").matches;
});
</script>

<template>
  <button
    type="button"
    data-theme-toggle
    class="grid shrink-0 cursor-pointer place-items-center rounded-full text-base-content hover:bg-base-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
    :class="size === 'sm' ? 'size-8' : 'size-10'"
    :aria-label="label"
    @click="toggle"
  >
    <svg
      v-if="dark"
      class="size-[18px]"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
    </svg>
    <svg
      v-else
      class="size-[18px]"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="4" />
      <path
        d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"
      />
    </svg>
  </button>
</template>
