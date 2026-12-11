<script setup lang="ts">
import { reactive, useTemplateRef } from "vue";
import type { Mode, StoryCopy } from "../content/types";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { useTimeline } from "../shared/composables/useTimeline";

withDefaults(defineProps<{ copy: StoryCopy; mode?: Mode }>(), { mode: "api" });

const emit = defineEmits<{ cycle: [] }>();
const LOOP_MS = 9000;

type Step = "accepted" | "sent" | "delivered" | "reply" | "lit";

const final = { accepted: true, sent: true, delivered: true, reply: true, lit: true };
type Line = "request" | "deliver" | "webhook";

const state = reactive({ ...final, sending: false, playing: false, flow: null as Line | null });

const root = useTemplateRef<HTMLElement>("root");
const show = (step: Step, flow: Line | null) => () => Object.assign(state, { [step]: true, flow });

useTimeline({
  loop: [
    {
      at: 0,
      run: () =>
        Object.assign(state, {
          accepted: false,
          sent: false,
          delivered: false,
          reply: false,
          lit: false,
          sending: true,
          playing: true,
          flow: "request",
        }),
    },
    { at: 1100, run: show("accepted", null) },
    { at: 1700, run: show("sent", "deliver") },
    { at: 2600, run: show("delivered", null) },
    { at: 4200, run: show("reply", "webhook") },
    { at: 5000, run: show("lit", null) },
    { at: LOOP_MS - 1, run: () => emit("cycle") },
  ],
  loopMs: LOOP_MS,
  inView: useInView(root),
  reduced: useReducedMotion(),
  onReset: () => Object.assign(state, final, { sending: false, playing: false, flow: null }),
});

const step = (on: boolean, motion: string) =>
  on ? (state.playing ? motion : "") : "story-pending";
const scrolledOff = (i: number) => (i === 0 && state.sent) || (i === 1 && state.reply);
const bubble = "max-w-[88%] rounded-lg px-2.5 py-1.5";
const inBubble = `${bubble} self-start rounded-bl-[2px] bg-[var(--story-in)]`;
const outBubble = `${bubble} self-end rounded-br-[2px] bg-[var(--story-out)]`;
const aiBubble = `${bubble} self-end rounded-br-[2px] bg-[var(--story-ai)]`;
</script>

<template>
  <div
    ref="root"
    role="img"
    :aria-label="copy.alt[mode]"
    class="story-stage relative isolate overflow-hidden rounded-box shadow-stage"
  >
    <div aria-hidden="true" class="story-grid absolute inset-x-[-25%] bottom-0 -z-10 h-3/4"></div>
    <div aria-hidden="true" class="story-glow absolute inset-0 -z-10"></div>
    <div
      aria-hidden="true"
      class="grid grid-cols-1 px-4 pt-[52px] pb-4 sm:px-6 sm:pb-6 md:grid-cols-[minmax(0,1fr)_13rem] md:gap-x-10"
    >
      <div
        data-part="app"
        data-card="app"
        class="flex flex-col rounded-xl border border-[var(--story-line)] bg-[var(--story-card)] p-4 font-mono text-xs leading-5 md:col-start-1 md:row-start-1"
        :class="[
          state.sending && state.playing && 'story-sending',
          mode === 'api' ? 'min-h-[188px]' : 'min-h-[150px]',
        ]"
      >
        <p class="mb-2 text-[10px] tracking-widest text-[var(--story-muted)] uppercase">
          {{ copy.source[mode] }}
        </p>
        <template v-if="mode === 'api'">
          <p data-bar="endpoint" class="h-5 truncate whitespace-nowrap">
            <span class="sm:hidden"><span class="text-code-key">POST</span> …/messages</span
            ><span class="hidden sm:inline"
              ><span class="text-code-key">POST</span> /devices/{device}/messages</span
            >
          </p>
          <p data-bar="auth" class="h-5 truncate whitespace-nowrap text-[var(--story-muted)]">
            Authorization: Bearer ••••••••••
          </p>
          <p class="mt-1 whitespace-pre-wrap">{</p>
          <p class="ps-3">
            <span class="text-code-key">"to"</span>:
            <span class="text-code-str">"628123456789"</span>,
          </p>
          <p class="ps-3">
            <span class="text-code-key">"text"</span>:
            <span class="text-code-str">"{{ copy.sent.text }}"</span>
          </p>
          <p>}</p>
        </template>
        <div
          v-else-if="mode === 'inbox'"
          class="flex flex-1 flex-col justify-center gap-1.5 font-sans leading-[1.4]"
        >
          <div class="flex items-center gap-2 pb-1">
            <span class="size-6 shrink-0 rounded-full bg-[var(--story-in)]"></span>
            <span class="font-mono text-[11px]">{{ copy.contact }}</span>
          </div>
          <span :class="inBubble">{{ copy.history[3]!.text }}</span>
          <div class="mt-1 flex items-center gap-2">
            <span
              class="min-w-0 flex-1 truncate rounded-full border border-[var(--story-line)] bg-[var(--story-bg)] px-3 py-[7px]"
              >{{ copy.sent.text }}</span
            >
            <span
              class="grid size-[30px] shrink-0 place-items-center rounded-full bg-[var(--story-green)] text-[var(--story-green-ink)]"
            >
              <svg
                viewBox="0 0 24 24"
                class="size-3.5"
                fill="none"
                stroke="currentColor"
                stroke-width="2.4"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path d="M5 12h14M13 6l6 6-6 6" />
              </svg>
            </span>
          </div>
        </div>
        <div v-else class="flex flex-1 flex-col justify-center gap-2 font-sans leading-[1.4]">
          <span class="max-w-[95%] self-start text-[var(--story-soft)]">{{
            copy.ai.newMessage
          }}</span>
          <span :class="aiBubble">{{ copy.ai.prompt }}</span>
          <span
            class="max-w-[95%] self-start text-[var(--story-soft)]"
            :class="step(state.accepted, 'story-bubble')"
            >{{ copy.ai.ack }}</span
          >
        </div>
      </div>

      <div
        data-part="request"
        data-line="request"
        class="story-link relative flex h-14 items-center justify-center md:hidden"
        :class="state.flow === 'request' && 'is-flowing'"
      >
        <span class="story-wire absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2"></span>
        <svg
          viewBox="0 0 12 8"
          class="absolute bottom-0 left-1/2 h-2 w-3 -translate-x-1/2 text-[var(--story-wire)] md:hidden"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M1 1.5 6 6.5 11 1.5" />
        </svg>
        <span
          data-step="accepted"
          class="relative badge badge-sm border-0 bg-[var(--story-green)] font-mono whitespace-nowrap text-[var(--story-green-ink)]"
          :class="step(state.accepted, 'story-pop')"
          >{{ copy.badge[mode] }}</span
        >
      </div>

      <div
        data-part="deliver"
        class="relative flex h-[88px] items-center justify-center md:col-start-1 md:row-start-3 md:h-[104px]"
      >
        <span
          aria-hidden="true"
          class="absolute top-1/2 right-[calc(50%+2.125rem)] hidden -translate-y-1/2 badge badge-sm border-0 bg-[var(--story-green)] font-mono whitespace-nowrap text-[var(--story-green-ink)] md:inline-flex"
          :class="step(state.accepted, 'story-pop')"
          >{{ copy.badge[mode] }}</span
        >
        <span
          class="story-wire absolute inset-y-0 left-1/2 hidden w-0.5 -translate-x-1/2 md:block"
        ></span>
        <div
          data-line="deliver"
          class="story-link absolute inset-0 flex items-center justify-center"
          :class="state.flow === 'deliver' && 'is-flowing'"
        >
          <span
            class="story-wire story-wire-turn absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2 md:inset-y-auto md:top-1/2 md:right-[-2.5rem] md:left-[calc(50%+1.5rem)] md:h-0.5 md:w-auto md:translate-x-0 md:-translate-y-1/2"
          ></span>
          <span
            data-step="delivered"
            class="absolute top-1/2 left-[calc(50%+2rem)] -translate-y-1/2 md:left-[calc(75%+2rem)] md:-translate-x-1/2 md:-translate-y-[140%] badge badge-sm border-0 bg-[var(--story-green)] font-mono whitespace-nowrap text-[var(--story-green-ink)]"
            :class="step(state.delivered, 'story-pop')"
            >{{ copy.delivered }}</span
          >
        </div>
        <svg
          viewBox="0 0 12 8"
          class="absolute bottom-0 left-1/2 h-2 w-3 -translate-x-1/2 text-[var(--story-wire)] md:hidden"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M1 1.5 6 6.5 11 1.5" />
        </svg>
        <span
          data-hub
          class="relative z-10 grid size-10 place-items-center rounded-full bg-[var(--story-green)] text-[var(--story-green-ink)] shadow-[0_0_24px_-6px_var(--story-green)] md:size-12 md:shadow-[0_0_32px_-6px_var(--story-green)]"
        >
          <span
            class="story-orbit absolute -inset-1.5 hidden rounded-full border border-dashed border-[var(--story-green)]/60 md:block"
          ></span>
          <svg
            data-glyph="whatsapp"
            viewBox="0 0 24 24"
            class="size-[18px] md:size-[22px]"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d="M3 21l1.65-3.8a9 9 0 1 1 3.4 2.9L3 21" />
            <path
              d="M9 10a.5.5 0 0 0 1 0V9a.5.5 0 0 0-1 0v1a5 5 0 0 0 5 5h1a.5.5 0 0 0 0-1h-1a.5.5 0 0 0 0 1"
            />
          </svg>
        </span>
      </div>

      <div
        data-part="phone"
        class="mx-auto w-full max-w-[16rem] rounded-[2rem] border-4 border-[oklch(31%_0.01_170)] bg-[oklch(13%_0.01_170)] p-2 md:col-start-2 md:row-span-5 md:row-start-1 md:max-w-none md:self-center"
      >
        <div class="flex items-center gap-2 rounded-t-[1.4rem] bg-[var(--story-card)] px-3 py-2.5">
          <span
            data-avatar
            class="grid size-7 shrink-0 place-items-center rounded-full bg-[var(--story-in)] text-[var(--story-muted)]"
          >
            <svg viewBox="0 0 16 16" class="size-4" fill="currentColor">
              <circle cx="8" cy="5.5" r="3" />
              <path d="M2.5 14c.6-3 2.8-4.5 5.5-4.5s4.9 1.5 5.5 4.5z" />
            </svg>
          </span>
          <div class="min-w-0 leading-tight *:leading-[inherit]">
            <p class="truncate text-xs font-semibold">{{ copy.contact }}</p>
            <p class="text-[10px] text-[var(--story-green)]">{{ copy.online }}</p>
          </div>
        </div>
        <div
          data-chat
          class="flex h-[236px] flex-col justify-end gap-1.5 overflow-hidden px-2 py-3 text-[11px] leading-snug"
        >
          <div
            v-for="(m, i) in copy.history"
            :key="i"
            data-history
            class="max-w-[85%] overflow-hidden rounded-xl px-2.5 transition-[max-height,padding,opacity] duration-700 ease-[cubic-bezier(.22,1,.36,1)]"
            :class="[
              m.dir === 'out'
                ? 'self-end bg-[var(--story-out)]'
                : 'self-start bg-[var(--story-in)]',
              scrolledOff(i) ? 'max-h-0 py-0 opacity-0' : 'max-h-40 py-1.5',
            ]"
          >
            {{ m.text }}
            <span
              data-time
              class="ms-1 inline-flex items-center gap-0.5 align-bottom text-[10px] text-[var(--story-time)]"
              >{{ m.time
              }}<svg
                v-if="m.dir === 'out'"
                viewBox="0 0 18 10"
                class="h-2.5 w-3.5 text-[var(--story-green)]"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
              >
                <path d="M1 5.5 4 8.5 10 1.5M7 8.5 13 1.5" /></svg
            ></span>
          </div>
          <div
            data-step="sent"
            class="max-w-[85%] self-end rounded-xl bg-[var(--story-out)] px-2.5 py-1.5"
            :class="[step(state.sent, 'story-bubble'), !state.sent && 'hidden']"
          >
            {{ copy.sent.text }}
            <span
              data-time
              class="ms-1 inline-flex items-center gap-0.5 align-bottom text-[10px] text-[var(--story-time)]"
              >{{ copy.sent.time
              }}<svg
                viewBox="0 0 18 10"
                class="h-2.5 w-3.5 text-[var(--story-green)]"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
              >
                <path
                  :d="state.delivered ? 'M1 5.5 4 8.5 10 1.5M7 8.5 13 1.5' : 'M1 5.5 4 8.5 10 1.5'"
                /></svg
            ></span>
          </div>
          <div
            data-step="reply"
            class="max-w-[85%] self-start rounded-xl bg-[var(--story-in)] px-2.5 py-1.5"
            :class="[step(state.reply, 'story-bubble'), !state.reply && 'hidden']"
          >
            {{ copy.reply.text }}
            <span data-time class="ms-1 align-bottom text-[10px] text-[var(--story-time)]">{{
              copy.reply.time
            }}</span>
          </div>
        </div>
        <div
          class="mx-1 mb-1 rounded-full bg-[var(--story-card)] px-3 py-2 text-[11px] text-[var(--story-muted)]"
        >
          {{ copy.inputPlaceholder }}
        </div>
      </div>

      <div
        data-part="webhook-line"
        data-line="webhook"
        class="story-link relative h-10 md:col-start-1 md:row-start-4 md:h-0"
        :class="state.flow === 'webhook' && 'is-flowing'"
      >
        <span class="story-wire absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2"></span>
        <svg
          viewBox="0 0 12 8"
          class="absolute bottom-0 left-1/2 h-2 w-3 -translate-x-1/2 text-[var(--story-wire)] md:hidden"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M1 1.5 6 6.5 11 1.5" />
        </svg>
      </div>

      <div
        data-part="webhook"
        data-card="webhook"
        class="flex flex-col rounded-xl border border-[var(--story-line)] bg-[var(--story-card)] p-4 font-mono text-xs leading-5 md:col-start-1 md:row-start-5"
        :class="mode === 'api' ? 'min-h-[284px]' : 'min-h-[220px]'"
      >
        <p class="mb-2 text-[10px] tracking-widest text-[var(--story-muted)] uppercase">
          {{ copy.dest[mode] }}
        </p>
        <template v-if="mode === 'api'">
          <p data-bar="event" class="h-5 truncate whitespace-nowrap">
            <span class="text-code-key">X-Gopenwa-Event-Type</span>: message.received
          </p>
          <p data-bar="signature" class="h-5 truncate whitespace-nowrap text-[var(--story-muted)]">
            X-Gopenwa-Signature: v1=9f2b6c0e…
          </p>
          <p class="mt-1 text-[var(--story-muted)]">{</p>
          <p class="ps-3">
            <span class="text-code-key">"type"</span
            ><span class="text-[var(--story-muted)]">:</span>
            <span class="text-code-str">"message.received"</span>,
          </p>
          <p class="ps-3"><span class="text-code-key">"data"</span>: {</p>
          <p class="ps-6"><span class="text-code-key">"message"</span>: {</p>
          <p
            data-step="lit"
            class="story-line -mx-1 rounded px-1 ps-10"
            :class="state.lit && 'is-lit bg-[var(--story-lit)]'"
          >
            <span class="text-code-key">"body"</span>:
            <span class="text-code-str">"{{ copy.reply.text }}"</span>
          </p>
          <p class="ps-6 text-[var(--story-muted)]">}</p>
          <p class="ps-3 text-[var(--story-muted)]">}</p>
          <p class="text-[var(--story-muted)]">}</p>
        </template>
        <div
          v-else-if="mode === 'inbox'"
          class="flex flex-1 flex-col justify-center gap-1.5 font-sans leading-[1.4]"
        >
          <div class="flex items-center gap-2 pb-1">
            <span class="size-6 shrink-0 rounded-full bg-[var(--story-in)]"></span>
            <span class="font-mono text-[11px]">{{ copy.contact }}</span>
          </div>
          <span
            v-for="(m, i) in copy.history"
            :key="i"
            :class="m.dir === 'out' ? outBubble : inBubble"
            >{{ m.text }}</span
          >
          <span :class="[outBubble, step(state.sent, 'story-bubble')]">{{ copy.sent.text }}</span>
          <span
            data-step="lit"
            class="story-line"
            :class="[
              inBubble,
              step(state.lit, 'story-bubble'),
              state.lit && 'is-lit ring-2 ring-[var(--story-lit)]',
            ]"
            >{{ copy.reply.text }}</span
          >
        </div>
        <div v-else class="flex flex-1 flex-col justify-center gap-2 font-sans leading-[1.4]">
          <span class="max-w-[95%] self-start text-[var(--story-soft)]">{{
            copy.ai.newMessage
          }}</span>
          <span :class="aiBubble">{{ copy.ai.prompt }}</span>
          <span class="max-w-[95%] self-start text-[var(--story-soft)]">{{ copy.ai.ack }}</span>
          <span
            class="max-w-[95%] self-start font-mono text-[11px] text-[var(--story-green)]"
            :class="step(state.sent, 'story-bubble')"
            >{{ copy.ai.status }}</span
          >
          <span :class="[aiBubble, step(state.lit, 'story-bubble')]">{{ copy.ai.ask }}</span>
          <span
            data-step="lit"
            class="story-line max-w-[95%] self-start rounded-md px-2.5 py-1.5"
            :class="[step(state.lit, 'story-bubble'), state.lit && 'is-lit bg-[var(--story-lit)]']"
            >{{ copy.ai.report }}</span
          >
        </div>
      </div>
    </div>
  </div>
</template>
