<script setup lang="ts">
defineProps<{ eyebrow: string; title: string }>();
</script>

<template>
  <div>
    <p class="font-mono text-eyebrow text-base-content/70 uppercase">{{ eyebrow }}</p>
    <h2 class="mt-3 font-display text-display-2 font-bold text-balance">{{ title }}</h2>
  </div>
</template>
