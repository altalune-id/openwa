<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, shallowRef, useId, useTemplateRef } from "vue";
import { track } from "../shared/track";
import CopyPromptBar from "./CopyPromptBar.vue";

type Tab = "chat" | "coding";

defineProps<{
  url: string;
  setup: {
    groupLabel: string;
    chat: { tab: string; body: string; copy: string; success: string; idle: string };
    coding: { tab: string; body: string; copy: string; success: string };
    manual: string;
    prompt: string;
  };
}>();

const order: Tab[] = ["chat", "coding"];
const active = shallowRef<Tab>("chat");
const ids = { chat: useId(), coding: useId() };
const panelId = useId();
const tabEls = useTemplateRef<HTMLButtonElement[]>("tabEls");
const bar = useTemplateRef<InstanceType<typeof CopyPromptBar>>("bar");

function select(tab: Tab, focusTab = false) {
  if (tab !== active.value && tab === "coding") track("tab_coding_select");
  active.value = tab;
  if (focusTab) nextTick(() => tabEls.value?.[order.indexOf(tab)]?.focus());
}

function onKey(event: KeyboardEvent) {
  const i = order.indexOf(active.value);
  const next: Record<string, number> = {
    ArrowRight: i + 1,
    ArrowLeft: i - 1,
    Home: 0,
    End: order.length - 1,
  };
  if (!(event.key in next)) return;
  event.preventDefault();
  select(order[(next[event.key]! + order.length) % order.length]!, true);
}

async function open() {
  select("chat");
  await nextTick();
  bar.value?.focus();
}

onMounted(() => window.addEventListener("ai-setup:open", open));
onBeforeUnmount(() => window.removeEventListener("ai-setup:open", open));
</script>

<template>
  <div class="flex flex-col gap-3">
    <p class="text-[15px] leading-[1.55] text-pretty">
      {{ setup[active].body }}
    </p>
    <div role="tablist" :aria-label="setup.groupLabel" class="tabs tabs-box w-full p-1">
      <button
        v-for="tab in order"
        :id="ids[tab]"
        ref="tabEls"
        :key="tab"
        type="button"
        role="tab"
        class="tab h-8 flex-1 text-sm"
        :class="active === tab && 'tab-active'"
        :aria-selected="active === tab ? 'true' : 'false'"
        :aria-controls="panelId"
        :tabindex="active === tab ? 0 : -1"
        @click="select(tab)"
        @keydown="onKey"
      >
        {{ setup[tab].tab }}
      </button>
    </div>
    <div :id="panelId" role="tabpanel" :aria-labelledby="ids[active]">
      <CopyPromptBar
        v-if="active === 'chat'"
        key="chat"
        ref="bar"
        :prompt="url"
        :copy-label="setup.chat.copy"
        :manual-hint="setup.manual"
        :hint="setup.chat.idle"
        :success-hint="setup.chat.success"
        @copied="track('copy_link_click')"
      />
      <CopyPromptBar
        v-else
        key="coding"
        ref="bar"
        :prompt="setup.prompt"
        :copy-label="setup.coding.copy"
        :manual-hint="setup.manual"
        :success-hint="setup.coding.success"
        @copied="track('copy_prompt_click')"
      />
    </div>
  </div>
</template>
