<script setup lang="ts">
defineProps<{
  apps: { name: string; href: string }[];
  legal: { label: string; href: string }[];
  resources: { label: string; href: string }[];
  tagline: string;
  copyright: string;
  note?: string;
  localeHref: string;
  localeLabel: string;
  columnTitles: { apps: string; legal: string; resources: string };
}>();

defineSlots<{ brand?(): unknown }>();

const ring = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary";
</script>

<template>
  <footer class="border-t border-base-300 bg-base-200">
    <div class="mx-auto max-w-[1152px] px-[clamp(1rem,2vw,1.5rem)] py-16">
      <div data-columns class="flex flex-wrap justify-between gap-x-10 gap-y-8 text-sm">
        <div class="max-w-[320px] flex-[1_1_260px]">
          <slot name="brand" />
          <p class="text-base-content/80">{{ tagline }}</p>
        </div>
        <nav
          v-for="col in [
            { title: columnTitles.apps, items: apps.map((a) => ({ label: a.name, href: a.href })) },
            { title: columnTitles.legal, items: legal },
            { title: columnTitles.resources, items: resources },
          ]"
          :key="col.title"
          data-column
          class="flex flex-col gap-2"
        >
          <h2 data-footer-title class="mb-1 text-sm font-semibold text-base-content/70 uppercase">
            {{ col.title }}
          </h2>
          <a
            v-for="item in col.items"
            :key="item.href"
            :href="item.href"
            class="rounded-sm text-base-content hover:underline"
            :class="ring"
            >{{ item.label }}</a
          >
        </nav>
      </div>
      <div
        class="mt-10 flex flex-wrap items-center justify-between gap-4 border-t border-base-300 pt-6 text-sm"
      >
        <p>{{ copyright }}</p>
        <p v-if="note" data-note class="text-base-content/80">{{ note }}</p>
        <a :href="localeHref" class="rounded-sm text-base-content hover:underline" :class="ring">{{
          localeLabel
        }}</a>
      </div>
    </div>
  </footer>
</template>
