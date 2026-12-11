<script setup lang="ts">
import type { SiteCopy } from "../content";
import { site } from "../site";
import SectionHeading from "./SectionHeading.vue";

defineProps<{ copy: SiteCopy["openSource"] }>();

const hrefs = {
  compose: site.selfHostUrl,
  image: `${site.deployGuideUrl}#docker`,
  binary: site.releasesUrl,
};
</script>

<template>
  <section id="open-source" class="section-x section-y border-t border-base-300">
    <div class="flex flex-wrap items-end justify-between gap-6">
      <SectionHeading class="max-w-3xl" :eyebrow="copy.eyebrow" :title="copy.title" />
      <a class="btn btn-outline shrink-0" :href="site.githubUrl">
        <svg class="size-4" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
          <path
            d="M8 0a8 8 0 0 0-2.53 15.59c.4.07.55-.17.55-.38v-1.33c-2.23.48-2.7-1.07-2.7-1.07-.36-.92-.89-1.17-.89-1.17-.73-.5.06-.49.06-.49.8.06 1.23.83 1.23.83.72 1.22 1.87.87 2.33.67.07-.52.28-.87.5-1.07-1.78-.2-3.65-.89-3.65-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.6 7.6 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.28.82 2.15 0 3.07-1.87 3.75-3.66 3.95.29.25.54.73.54 1.48v2.2c0 .21.15.46.55.38A8 8 0 0 0 8 0Z"
          />
        </svg>
        {{ copy.github }}
      </a>
    </div>
    <div data-cards class="mt-10 flex flex-wrap items-stretch gap-6">
      <div class="card card-border min-w-0 flex-[5_1_320px] bg-base-100">
        <div class="card-body gap-4 p-[clamp(1.25rem,2.2vw,2rem)] text-body">
          <h3 class="card-title text-h3 leading-[1.6] font-semibold">{{ copy.cloud.title }}</h3>
          <p class="text-base-content/80">{{ copy.cloud.body }}</p>
          <ul class="flex flex-col gap-2">
            <li v-for="point in copy.cloud.points" :key="point" class="flex items-start gap-2">
              <svg
                class="mt-[3px] size-[18px] shrink-0 text-primary"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2.4"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M5 12l4 4 10-10" />
              </svg>
              <span>{{ point }}</span>
            </li>
          </ul>
          <div class="card-actions mt-auto pt-2">
            <a class="btn btn-primary" :href="site.loginUrl">{{ copy.cloud.cta }}</a>
          </div>
        </div>
      </div>
      <div class="card card-border min-w-0 flex-[7_1_420px] bg-base-100">
        <div class="card-body gap-3 p-[clamp(1.25rem,2.2vw,2rem)] text-body">
          <h3 class="card-title text-h3 leading-[1.6] font-semibold">{{ copy.selfHost.title }}</h3>
          <ul>
            <li
              v-for="option in copy.selfHost.options"
              :key="option.id"
              data-option
              class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b border-base-300 py-3"
            >
              <div class="min-w-0">
                <p class="font-semibold">{{ option.label }}</p>
                <p
                  class="font-mono text-sm leading-[1.6] text-base-content/80"
                  :class="option.id === 'image' ? 'break-all' : 'break-words'"
                >
                  {{ option.detail }}
                </p>
              </div>
              <a
                class="link link-primary shrink-0 text-sm leading-[1.6]"
                :href="hrefs[option.id]"
                >{{ option.link }}</a
              >
            </li>
          </ul>
          <p class="mt-auto text-sm leading-[1.6] text-base-content/80">
            {{ copy.selfHost.needs }}
          </p>
        </div>
      </div>
    </div>
  </section>
</template>
