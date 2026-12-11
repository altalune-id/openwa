<script setup lang="ts">
import type { SiteCopy } from "../content";
import FaqList from "../components/FaqList.vue";

defineProps<{ copy: SiteCopy["faq"] }>();
</script>

<template>
  <section id="faq" class="section-x section-y border-t border-base-300">
    <p
      class="mx-auto mb-3 max-w-3xl text-center font-mono text-eyebrow text-base-content/70 uppercase"
    >
      {{ copy.eyebrow }}
    </p>
    <FaqList :title="copy.title" :items="copy.items" />
  </section>
</template>
