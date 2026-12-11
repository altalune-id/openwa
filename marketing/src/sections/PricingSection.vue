<script setup lang="ts">
import type { SiteCopy } from "../content";

defineProps<{ copy: SiteCopy["pricing"] }>();
</script>

<template>
  <section id="pricing" class="section-x border-t border-base-300 bg-base-200 py-12 text-center">
    <p class="font-mono text-eyebrow text-base-content/70 uppercase">{{ copy.eyebrow }}</p>
    <p class="mx-auto mt-3 max-w-3xl text-lead font-semibold">{{ copy.body }}</p>
  </section>
</template>
