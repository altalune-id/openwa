<script setup lang="ts">
defineProps<{ title: string; items: { id: string; q: string; a: string; link?: string }[] }>();
</script>

<template>
  <div class="mx-auto max-w-3xl">
    <h2 class="text-center font-display text-display-2 font-extrabold">{{ title }}</h2>
    <div class="join join-vertical mt-10 w-full bg-base-100">
      <details
        v-for="item in items"
        :id="`faq-${item.id}`"
        :key="item.id"
        class="collapse scroll-mt-28 collapse-plus join-item border border-base-300"
      >
        <summary class="collapse-title min-h-14 py-4 text-lg leading-[1.4] font-semibold">
          {{ item.q }}
        </summary>
        <div class="collapse-content">
          <p>
            {{ item.a
            }}<template v-if="item.link"
              >{{ " "
              }}<a class="link link-primary break-all" :href="item.link">{{
                item.link
              }}</a></template
            >
          </p>
        </div>
      </details>
    </div>
  </div>
</template>
