<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";

const props = withDefaults(
  defineProps<{
    phrases: string[];
    intervalMs?: number;
    highlight?: boolean;
    rest?: boolean;
    index?: number;
  }>(),
  {
    intervalMs: 2800,
    highlight: true,
    rest: false,
  },
);

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();
const last = () => props.phrases.length - 1;
const resting = () => (props.rest ? last() : 0);
const active = shallowRef(props.index ?? resting());
let played = false;
let timer: ReturnType<typeof setInterval> | undefined;

function stop() {
  clearInterval(timer);
  timer = undefined;
}

function sync() {
  if (props.index !== undefined) return stop();
  const run = props.phrases.length > 1 && inView.value && !reduced.value && !played;
  if (!run) {
    stop();
    if (reduced.value) active.value = resting();
    return;
  }
  if (timer) return;
  if (props.rest) active.value = 0;
  timer = setInterval(() => {
    active.value = (active.value + 1) % props.phrases.length;
    if (props.rest && active.value === last()) {
      played = true;
      stop();
    }
  }, props.intervalMs);
}

onMounted(() => watch([inView, reduced], sync, { immediate: true }));
watch(
  () => props.index,
  (index) => {
    if (index !== undefined) active.value = index;
  },
);
onBeforeUnmount(stop);
</script>

<template>
  <span ref="root" class="phrase-rotator isolate">
    <span class="sr-only">{{ phrases[rest ? phrases.length - 1 : 0] }}</span>
    <span aria-hidden="true" class="inline-grid max-w-full align-top">
      <span
        v-for="(phrase, i) in phrases"
        :key="phrase"
        data-phrase
        class="col-start-1 row-start-1 justify-self-start"
        :class="i !== active && 'invisible'"
      >
        <span :class="i === active && highlight && 'phrase-highlight'"
          ><template v-for="(word, w) in phrase.split(' ')" :key="w"
            >{{ w ? " " : ""
            }}<span
              class="inline-block"
              :class="i === active && 'animate-rise-in'"
              :style="{ animationDelay: `${w * 60}ms` }"
              >{{ word }}</span
            ></template
          ></span
        >
      </span>
    </span>
  </span>
</template>
