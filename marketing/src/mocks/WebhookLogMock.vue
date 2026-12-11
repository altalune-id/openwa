<script setup lang="ts">
import type { SiteCopy } from "../content/types";

const props = defineProps<{ copy: SiteCopy["mocks"]["webhook"] }>();

type Kind = "key" | "str" | "muted" | "plain";
const t = (kind: Kind, text: string) => ({ kind, text });
const kinds: Record<Kind, string> = {
  key: "text-code-key",
  str: "text-code-str",
  muted: "text-code-muted",
  plain: "",
};
const lines = () => [
  [t("key", "X-Gopenwa-Event-Type"), t("plain", ": message.received")],
  [t("muted", "X-Gopenwa-Signature: v1=9f2b6c0e…")],
  [],
  [t("muted", "{")],
  [t("key", '  "type"'), t("muted", ":"), t("str", ' "message.received"'), t("muted", ",")],
  [t("key", '  "data"'), t("muted", ": {")],
  [t("key", '    "message"'), t("muted", ": {")],
  [t("key", '      "body"'), t("muted", ":"), t("str", ` "${props.copy.body}"`)],
  [t("muted", "    }")],
  [t("muted", "  }")],
  [t("muted", "}")],
];
</script>

<template>
  <div
    role="img"
    :aria-label="copy.alt"
    class="flex flex-col overflow-hidden rounded-box border border-base-300 bg-base-100 shadow-card"
  >
    <ul aria-hidden="true" class="divide-y divide-base-300 font-mono text-xs">
      <li
        v-for="(row, i) in copy.rows"
        :key="i"
        data-row
        class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-[11px]"
      >
        <span
          class="inline-flex h-5 items-center rounded px-2"
          :class="
            row.code < 300 ? 'bg-success text-success-content' : 'bg-error text-error-content'
          "
          >{{ row.code }}</span
        >
        <span class="font-medium">{{ row.event }}</span>
        <span v-if="row.retried" class="inline-flex h-5 items-center rounded bg-base-200 px-2">{{
          copy.retryLabel
        }}</span>
        <span class="ms-auto text-base-content/70">{{ row.ms }} ms</span>
      </li>
    </ul>
    <div
      aria-hidden="true"
      data-body
      class="flex-1 overflow-x-auto bg-neutral px-4 py-3.5 font-mono text-[12.5px] leading-[1.65] whitespace-pre text-neutral-content"
    >
      <div v-for="(line, i) in lines()" :key="i" class="min-h-[1.65em]">
        <span v-for="(tok, j) in line" :key="j" :class="kinds[tok.kind]">{{ tok.text }}</span>
      </div>
    </div>
    <div
      aria-hidden="true"
      class="border-t border-base-300 px-4 py-2.5 font-mono text-xs text-base-content/70"
    >
      {{ copy.attempts }}
    </div>
  </div>
</template>
