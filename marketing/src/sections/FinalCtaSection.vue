<script setup lang="ts">
import type { SiteCopy } from "../content";
import { site } from "../site";

defineProps<{ copy: SiteCopy["finalCta"]; note: string }>();
</script>

<template>
  <section id="get-started" class="section-x section-y border-t border-base-300">
    <div
      class="relative overflow-hidden rounded-box bg-neutral px-[clamp(1rem,4vw,3rem)] py-[clamp(3.5rem,5vw,4rem)] text-center text-neutral-content"
    >
      <div aria-hidden="true" class="dot-grid absolute inset-0 text-neutral-content/10"></div>
      <div class="relative mx-auto max-w-2xl">
        <h2 class="font-display text-display-2 font-bold">{{ copy.title }}</h2>
        <div class="mt-8 flex flex-wrap items-center justify-center gap-3">
          <a class="btn btn-primary" :href="site.loginUrl">{{ copy.cta }}</a>
          <a
            class="btn btn-outline border-neutral-content/40 text-neutral-content hover:bg-neutral-content/10"
            :href="site.githubUrl"
            >{{ copy.github }}</a
          >
        </div>
        <p class="mt-4 text-sm text-neutral-content/75">{{ note }}</p>
      </div>
    </div>
  </section>
</template>
