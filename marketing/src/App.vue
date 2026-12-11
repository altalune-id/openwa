<script setup lang="ts">
import { useHead } from "@unhead/vue";
import jakarta from "@fontsource-variable/plus-jakarta-sans/files/plus-jakarta-sans-latin-wght-normal.woff2?url";
import jetbrains from "@fontsource-variable/jetbrains-mono/files/jetbrains-mono-latin-wght-normal.woff2?url";
import "./styles/main.css";

useHead({
  link: [jakarta, jetbrains].map((href) => ({
    rel: "preload",
    as: "font",
    type: "font/woff2",
    href,
    crossorigin: "",
  })),
});
</script>

<template>
  <RouterView />
</template>
