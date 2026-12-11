<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from "vue";

const props = withDefaults(defineProps<{ href: string; label: string; afterPx?: number }>(), {
  afterPx: 560,
});

const shown = shallowRef(false);

function onScroll() {
  shown.value = window.scrollY > props.afterPx;
}

onMounted(() => {
  window.addEventListener("scroll", onScroll, { passive: true });
  onScroll();
});
onBeforeUnmount(() => window.removeEventListener("scroll", onScroll));
</script>

<template>
  <div
    v-if="shown"
    data-sticky-cta
    class="fixed inset-x-0 bottom-0 z-40 flex border-t border-base-300 bg-base-100/92 px-4 pt-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))] backdrop-blur sm:hidden"
  >
    <a class="btn btn-primary h-11 flex-1 text-[15px]" :href="href">{{ label }}</a>
  </div>
</template>
