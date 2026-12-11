import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { copy } from "../content";
import BrandMark from "../components/BrandMark.vue";
import GatewayStory from "../mocks/GatewayStory.vue";
import type { Locale } from "../site";

function card(locale: Locale): StoryObj {
  return {
    globals: { motion: "reduce" },
    render: () => ({
      components: { BrandMark, GatewayStory },
      setup: () => ({ c: copy[locale] }),
      template: `
        <div class="relative grid h-[630px] w-[1200px] grid-cols-[340px_1fr] items-center gap-8 overflow-hidden bg-base-100 pl-12 pr-6">
          <div>
            <p class="flex items-center gap-3 font-display text-3xl font-bold"><BrandMark class="size-10" />GOpenWA</p>
            <h1 class="mt-8 font-display text-[48px] leading-[0.98] font-bold tracking-[-0.04em]">
              {{ c.hero.prefix }}<br /><span class="phrase-highlight relative">{{ c.hero.phrases[2] }}</span>
            </h1>
          </div>
          <GatewayStory :copy="c.mocks.story" mode="ai" />
        </div>`,
    }),
  };
}

const meta: Meta = { title: "Page/OgCard", parameters: { layout: "fullscreen" } };
export default meta;

export const En = card("en");
export const Id = card("id");
