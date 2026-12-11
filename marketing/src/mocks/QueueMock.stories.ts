import type { Meta, StoryObj } from "@storybook/vue3-vite";
import QueueMock from "./QueueMock.vue";
import { queueSample, statusLabels } from "./samples";

const meta: Meta<typeof QueueMock> = {
  title: "Mocks/QueueMock",
  component: QueueMock,
  args: { copy: queueSample, status: statusLabels },
  render: (args) => ({
    components: { QueueMock },
    setup: () => ({ args }),
    template: `<div class="max-w-2xl p-6"><QueueMock v-bind="args" /></div>`,
  }),
};
export default meta;

export const Default: StoryObj<typeof QueueMock> = {};
export const ReducedMotion: StoryObj<typeof QueueMock> = { globals: { motion: "reduce" } };
