<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, shallowRef, useTemplateRef } from "vue";

const props = defineProps<{
  prompt: string;
  copyLabel: string;
  manualHint: string;
  hint?: string;
  successHint?: string;
}>();

const emit = defineEmits<{ copied: [] }>();

const copied = shallowRef(false);
const manual = shallowRef(false);
const done = shallowRef(false);
const manualBox = useTemplateRef<HTMLTextAreaElement>("manualBox");
const button = useTemplateRef<HTMLButtonElement>("button");

defineExpose({ focus: () => button.value?.focus({ preventScroll: true }) });
let timer: ReturnType<typeof setTimeout> | undefined;
const note = computed(() => {
  if (manual.value) return props.manualHint;
  if (done.value && props.successHint) return props.successHint;
  return props.hint ?? "";
});

async function viaClipboardApi(text: string): Promise<boolean> {
  if (!navigator.clipboard?.writeText) return false;
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

function viaExecCommand(text: string): boolean {
  const back = document.activeElement as HTMLElement | null;
  const area = document.createElement("textarea");
  area.value = text;
  area.readOnly = true;
  area.setAttribute("aria-hidden", "true");
  area.style.cssText = "position:fixed;top:0;left:0;opacity:0;pointer-events:none";
  document.body.append(area);
  area.focus();
  area.select();
  area.setSelectionRange(0, text.length);
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  area.remove();
  back?.focus();
  return ok;
}

async function copy() {
  const ok = (await viaClipboardApi(props.prompt)) || viaExecCommand(props.prompt);
  if (!ok) {
    manual.value = true;
    await nextTick();
    manualBox.value?.focus();
    manualBox.value?.setSelectionRange(0, props.prompt.length);
    return;
  }
  manual.value = false;
  done.value = true;
  copied.value = true;
  emit("copied");
  clearTimeout(timer);
  timer = setTimeout(() => (copied.value = false), 2200);
}

onBeforeUnmount(() => clearTimeout(timer));
</script>

<template>
  <div class="w-full">
    <div
      class="flex h-11 min-w-0 items-center overflow-hidden rounded-md border border-base-300 bg-base-100"
    >
      <code
        data-prompt
        :title="prompt"
        class="min-w-0 flex-1 truncate px-3 font-mono text-[13px] whitespace-nowrap"
        >{{ prompt }}</code
      >
      <button
        ref="button"
        type="button"
        data-copy
        class="grid h-full w-11 shrink-0 cursor-pointer place-items-center border-s border-base-300 hover:bg-base-200 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-base-content"
        :class="copied ? 'text-primary' : 'text-base-content'"
        :aria-label="copyLabel"
        :title="copyLabel"
        @click="copy"
      >
        <svg
          v-if="copied"
          viewBox="0 0 24 24"
          class="size-4"
          fill="none"
          stroke="currentColor"
          stroke-width="2.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M5 12l4 4 10-10" />
        </svg>
        <svg
          v-else
          viewBox="0 0 24 24"
          class="size-4"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <rect x="9" y="9" width="12" height="12" rx="2" />
          <path d="M5 15V5a2 2 0 0 1 2-2h10" />
        </svg>
      </button>
    </div>
    <div v-if="manual" data-manual class="mt-3">
      <textarea
        ref="manualBox"
        readonly
        rows="3"
        class="textarea textarea-sm w-full font-mono text-base-content"
        :aria-label="copyLabel"
        :value="prompt"
      ></textarea>
    </div>
    <span
      role="status"
      data-note
      class="mt-3 block min-h-5 text-[13px] leading-5 text-base-content/70"
      >{{ note }}</span
    >
  </div>
</template>
