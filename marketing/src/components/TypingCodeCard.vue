<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  shallowRef,
  useId,
  useTemplateRef,
  watch,
} from "vue";
import type { CodeTab } from "../content/types";
import { highlight, type TokenKind } from "./highlight";

const props = defineProps<{ tabs: CodeTab[]; ariaLabel: string }>();

const tokenClass: Record<TokenKind, string> = {
  key: "text-code-key",
  str: "text-code-str",
  url: "text-code-url",
  muted: "text-code-muted",
  plain: "",
};

const uid = useId();
const tabEls = useTemplateRef<HTMLButtonElement[]>("tabEls");
const preEl = useTemplateRef<HTMLPreElement>("preEl");
const selected = shallowRef(0);
const clipped = shallowRef(false);

function measure() {
  const el = preEl.value;
  clipped.value = el ? el.scrollLeft + el.clientWidth < el.scrollWidth - 1 : false;
}

const current = computed(() => props.tabs[selected.value]!);
const tallest = computed(() =>
  Math.max(...props.tabs.map((tab) => ("code" in tab ? tab.code.split("\n").length : 1))),
);
const lines = computed(() => {
  const tab = current.value;
  return "code" in tab ? highlight(tab.code, tab.lang) : [];
});

function choose(index: number, focus = false) {
  selected.value = (index + props.tabs.length) % props.tabs.length;
  if (focus) tabEls.value?.[selected.value]?.focus();
}

function onKey(event: KeyboardEvent) {
  const last = props.tabs.length - 1;
  const next = {
    ArrowRight: selected.value + 1,
    ArrowLeft: selected.value - 1,
    Home: 0,
    End: last,
  }[event.key];
  if (next === undefined) return;
  event.preventDefault();
  choose(next, true);
}

onMounted(() => {
  measure();
  window.addEventListener("resize", measure);
  watch(selected, () => nextTick(measure));
});
onBeforeUnmount(() => window.removeEventListener("resize", measure));
</script>

<template>
  <div class="overflow-hidden rounded-box bg-neutral text-neutral-content">
    <div
      role="tablist"
      :aria-label="ariaLabel"
      class="tabs tabs-border border-b border-neutral-content/15 px-2"
    >
      <button
        v-for="(tab, i) in tabs"
        :id="`${uid}-tab-${i}`"
        ref="tabEls"
        :key="tab.id"
        type="button"
        role="tab"
        class="tab font-mono text-code"
        :class="i === selected ? 'tab-active text-neutral-content' : 'text-neutral-content/80'"
        :aria-selected="i === selected"
        :aria-controls="`${uid}-panel`"
        :tabindex="i === selected ? 0 : -1"
        @click="choose(i)"
        @keydown="onKey"
      >
        {{ tab.label }}
      </button>
    </div>
    <div :id="`${uid}-panel`" role="tabpanel" :aria-labelledby="`${uid}-tab-${selected}`">
      <div
        v-if="'chat' in current"
        data-chat
        :style="{ '--lines': tallest }"
        class="flex min-h-[calc(var(--lines)*1lh+2rem)] flex-col gap-2.5 p-4 font-mono text-code"
      >
        <span
          v-for="(line, i) in current.chat"
          :key="i"
          class="max-w-[85%] font-sans text-sm leading-normal"
          :class="
            line.dir === 'out'
              ? 'self-end rounded rounded-br-none bg-[oklch(30%_0.02_170)] px-3 py-2'
              : 'self-start text-[oklch(86%_0.01_165)]'
          "
          >{{ line.text }}</span
        >
      </div>
      <pre
        v-else
        ref="preEl"
        :key="selected"
        tabindex="0"
        :aria-label="current.regionLabel"
        :style="{ '--lines': tallest }"
        class="h-[calc(var(--lines)*1lh+2rem)] overflow-auto [scrollbar-color:var(--color-neutral-content)_transparent] [scrollbar-width:thin] p-4 font-mono text-code focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
        :class="clipped && 'is-clipped'"
        @scroll="measure"
      ><template v-for="(tokens, i) in lines" :key="i"><span
        v-for="(token, j) in tokens"
        :key="j"
        :class="tokenClass[token.kind]"
      >{{ token.text }}</span>{{ i < lines.length - 1 ? "\n" : "" }}</template></pre>
    </div>
  </div>
</template>
