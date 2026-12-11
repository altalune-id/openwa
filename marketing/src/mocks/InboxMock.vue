<script setup lang="ts">
import { shallowRef, useId } from "vue";
import type { Route, SiteCopy } from "../content/types";
defineProps<{ copy: SiteCopy["mocks"]["inbox"] }>();

const routes: Route[] = ["you", "bot", "ai"];
const route = shallowRef<Route>("ai");
const name = useId();
const ticks = "M1 5.5 3.8 8 9 2";
const second = "M5.4 7.6 5.8 8 11.4 2";
</script>

<template>
  <div
    role="group"
    :aria-label="copy.alt"
    class="grid min-h-[360px] grid-cols-1 bg-base-100 min-[700px]:grid-cols-[240px_minmax(0,1fr)]"
  >
    <div
      aria-hidden="true"
      data-list
      class="hidden min-w-0 flex-col border-e border-base-300 min-[700px]:flex"
    >
      <div class="flex items-center justify-between px-4 pt-3.5 pb-2.5">
        <span class="font-bold">{{ copy.title }}</span>
        <span class="font-mono text-[11px] text-base-content/70">{{ copy.chats.length }}</span>
      </div>
      <div
        v-for="(chat, i) in copy.chats"
        :key="chat.name"
        class="flex items-center gap-2.5 border-s-2 px-4 py-2.5"
        :class="
          i === 0
            ? 'border-primary bg-[color-mix(in_oklab,var(--color-primary)_8%,var(--color-base-100))]'
            : 'border-transparent'
        "
      >
        <span
          class="grid size-8 shrink-0 place-items-center rounded-full bg-base-300 text-[13px] font-bold"
          >{{ chat.name.charAt(0) }}</span
        >
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-1.5">
            <span class="text-sm font-semibold">{{ chat.name }}</span>
            <span class="ms-auto text-[11px] text-base-content/70">{{ chat.time }}</span>
          </div>
          <div class="flex items-center gap-1 text-xs text-base-content/70">
            <svg
              viewBox="0 0 16 10"
              class="h-2.5 w-4 shrink-0"
              :class="chat.status === 'read' ? 'text-info' : 'text-base-content/70'"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path :d="ticks" />
              <path v-if="chat.status !== 'sent'" :d="second" />
            </svg>
            <span class="truncate">{{ chat.last }}</span>
          </div>
        </div>
      </div>
    </div>
    <div class="flex min-w-0 flex-col">
      <div
        class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-base-300 px-3.5 py-2.5"
      >
        <span
          aria-hidden="true"
          class="grid size-8 shrink-0 place-items-center rounded-full bg-base-300 text-[13px] font-bold"
          >{{ copy.contact.charAt(0) }}</span
        >
        <div aria-hidden="true" class="min-w-0 leading-tight *:leading-[inherit]">
          <p class="text-sm font-semibold">{{ copy.contact }}</p>
          <p class="font-mono text-[11px] whitespace-nowrap text-base-content/70">
            {{ copy.phone }}
          </p>
        </div>
        <div class="ms-auto flex items-center gap-2">
          <span :id="`${name}-label`" class="text-xs text-base-content/70">{{
            copy.handledBy
          }}</span>
          <div
            role="radiogroup"
            :aria-labelledby="`${name}-label`"
            data-routes
            class="tabs tabs-box tabs-xs flex-nowrap"
          >
            <input
              v-for="r in routes"
              :key="r"
              v-model="route"
              type="radio"
              class="tab font-semibold"
              :name="name"
              :value="r"
              :aria-label="copy.routes[r]"
            />
          </div>
        </div>
      </div>
      <div
        aria-hidden="true"
        data-thread
        class="flex flex-1 flex-col justify-end gap-2 bg-base-200 p-4 text-sm"
      >
        <div
          class="max-w-[80%] self-start rounded-lg rounded-bl-[2px] border border-base-300 bg-base-100 px-3 py-2"
        >
          {{ copy.question }} <span class="ms-1 text-[10px] text-base-content/70">10:02</span>
        </div>
        <div class="flex max-w-[80%] flex-col items-end gap-[3px] self-end">
          <span
            v-if="copy.tags[route]"
            data-tag
            class="font-mono text-[10px] tracking-[0.06em] text-primary uppercase"
            >{{ copy.tags[route] }}</span
          >
          <div class="rounded-lg rounded-br-[2px] bg-primary px-3 py-2 text-primary-content">
            {{ copy.answer }}
            <span class="ms-1 inline-flex items-center gap-0.5 text-[10px] opacity-85"
              >10:02
              <svg
                viewBox="0 0 16 10"
                class="h-2.5 w-4"
                fill="none"
                stroke="currentColor"
                stroke-width="1.7"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path :d="ticks" />
                <path :d="second" /></svg
            ></span>
          </div>
        </div>
        <div
          class="flex max-w-[80%] items-center gap-2.5 self-end rounded-lg rounded-br-[2px] bg-primary px-3 py-2 text-[13px] text-primary-content"
        >
          <span
            class="grid h-9 w-8 shrink-0 place-items-center rounded bg-white/20 font-mono text-[9px] font-bold"
            >PDF</span
          >
          <span class="flex min-w-0 flex-col leading-[1.3]">
            <span class="truncate font-semibold">{{ copy.file }}</span>
            <span class="text-[11px] opacity-85">{{ copy.fileMeta }}</span>
          </span>
        </div>
      </div>
      <div aria-hidden="true" class="flex items-center gap-2 border-t border-base-300 px-3 py-2.5">
        <span class="grid size-8 shrink-0 place-items-center text-base-content/70">
          <svg
            viewBox="0 0 24 24"
            class="size-[18px]"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path
              d="M21.4 11.1 12.2 20.3a6 6 0 0 1-8.5-8.5l9.2-9.2a4 4 0 0 1 5.7 5.7l-9.2 9.2a2 2 0 0 1-2.8-2.8l8.5-8.5"
            />
          </svg>
        </span>
        <span
          data-composer
          class="flex h-9 min-w-0 flex-1 items-center truncate rounded-full bg-base-200 px-3 text-[13px] text-base-content/70"
          >{{ copy.composer[route] }}</span
        >
        <span
          class="grid size-9 shrink-0 place-items-center rounded-full bg-primary text-primary-content"
        >
          <svg
            viewBox="0 0 24 24"
            class="size-4"
            fill="none"
            stroke="currentColor"
            stroke-width="2.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d="M5 12h14M13 6l6 6-6 6" />
          </svg>
        </span>
      </div>
    </div>
  </div>
</template>
