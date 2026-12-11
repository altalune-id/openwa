<script setup lang="ts">
import AiSetupSwitch from "../components/AiSetupSwitch.vue";
import PhraseRotator from "../components/PhraseRotator.vue";
import type { SiteCopy } from "../content";
import AiDemo from "../mocks/AiDemo.vue";
import { site } from "../site";
import SectionHeading from "./SectionHeading.vue";

defineProps<{ copy: SiteCopy["ai"]; mocks: SiteCopy["mocks"] }>();

const card = "flex min-w-0 flex-col gap-3 rounded-box border p-[clamp(1.25rem,2.2vw,1.75rem)]";
const badge =
  "grid size-8 shrink-0 place-items-center rounded-full bg-primary text-sm font-extrabold text-primary-content";
const stepTitle = "text-h3 font-semibold";
</script>

<template>
  <section id="ai" class="section-x section-y border-t border-base-300 bg-base-200">
    <div class="flex flex-wrap items-stretch gap-x-[clamp(2rem,4vw,4rem)] gap-y-8">
      <div class="flex min-w-0 flex-[5_1_340px] flex-col justify-center">
        <SectionHeading :eyebrow="copy.eyebrow" :title="copy.title" />
        <p class="mt-4 text-lead text-base-content/80">{{ copy.body }}</p>
        <p
          data-ask
          class="mt-6 flex flex-wrap gap-x-[0.3em] text-[clamp(1.25rem,1.8vw,1.625rem)] leading-tight font-bold tracking-[-0.02em]"
        >
          <span>{{ copy.ask.prefix }}</span>
          <span class="text-primary"
            ><PhraseRotator :phrases="copy.ask.names" rest :highlight="false" />.</span
          >
        </p>
        <p class="mt-2 text-sm text-base-content/80">{{ copy.trust }}</p>
        <a class="btn btn-primary mt-5 self-start" :href="site.loginUrl">{{ copy.linkCta }}</a>
      </div>
      <AiDemo class="min-w-0 flex-[7_1_480px]" :copy="mocks.demo" :status="mocks.status" />
    </div>
    <h3 class="mt-12 font-mono text-eyebrow font-normal text-base-content/70 uppercase">
      {{ copy.stepsTitle }}
    </h3>
    <ol
      class="mt-3 grid grid-cols-1 items-stretch gap-[clamp(1rem,1.8vw,1.5rem)] min-[720px]:grid-cols-2 min-[1080px]:grid-cols-3"
    >
      <li
        id="connect"
        data-step
        class="scroll-mt-24 border-primary bg-[color-mix(in_oklab,var(--color-primary)_8%,var(--color-base-100))] shadow-pop ring-2 ring-primary/30 min-[720px]:max-[1079px]:col-span-2"
        :class="card"
      >
        <div class="flex items-center gap-3">
          <span :class="badge" aria-hidden="true">1</span>
          <h4 :class="stepTitle">{{ copy.steps[0]!.title }}</h4>
        </div>
        <AiSetupSwitch :url="site.mcpUrl" :setup="copy.setup" />
      </li>
      <li data-step class="border-base-300 bg-base-100 shadow-card" :class="card">
        <div class="flex items-center gap-3">
          <span :class="badge" aria-hidden="true">2</span>
          <h4 :class="stepTitle">{{ copy.steps[1]!.title }}</h4>
        </div>
        <p class="text-[15px] leading-[1.55] text-base-content/80">{{ copy.steps[1]!.body }}</p>
        <div
          data-step-mock
          aria-hidden="true"
          class="flex min-h-24 flex-1 flex-col items-center justify-center gap-2.5 rounded-box border border-base-300 bg-base-200 px-4 py-3.5"
        >
          <span class="h-2 w-16 rounded-full bg-base-300"></span>
          <span
            class="flex h-8 items-center justify-center self-stretch rounded bg-primary text-[13px] font-semibold text-primary-content"
            >{{ copy.signInButton }}</span
          >
        </div>
      </li>
      <li data-step class="border-base-300 bg-base-100 shadow-card" :class="card">
        <div class="flex items-center gap-3">
          <span :class="badge" aria-hidden="true">3</span>
          <h4 :class="stepTitle">{{ copy.steps[2]!.title }}</h4>
        </div>
        <div
          data-step-mock
          aria-hidden="true"
          class="flex min-h-24 flex-1 flex-col justify-center gap-2 rounded-box border border-base-300 bg-base-200 px-4 py-3.5 text-sm"
        >
          <span
            class="max-w-[90%] self-end rounded rounded-br-none bg-primary px-3.5 py-2 text-primary-content"
            >{{ copy.example }}</span
          >
          <span class="max-w-[90%] self-start rounded rounded-bl-none bg-base-300 px-3.5 py-2">{{
            copy.exampleReply
          }}</span>
        </div>
      </li>
    </ol>
  </section>
</template>
