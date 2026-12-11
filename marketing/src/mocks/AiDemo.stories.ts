import type { Meta, StoryObj } from "@storybook/vue3-vite";
import AiDemo from "./AiDemo.vue";
import { demoSample, statusLabels } from "./samples";

const meta: Meta<typeof AiDemo> = {
  title: "Mocks/AiDemo",
  component: AiDemo,
  args: { copy: demoSample, status: statusLabels },
  render: (args) => ({
    components: { AiDemo },
    setup: () => ({ args }),
    template: `<div class="max-w-3xl p-6"><AiDemo v-bind="args" /></div>`,
  }),
};
export default meta;

export const Default: StoryObj<typeof AiDemo> = {};
export const ReducedMotion: StoryObj<typeof AiDemo> = { globals: { motion: "reduce" } };
