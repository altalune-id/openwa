import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { webhookLogSample } from "./samples";
import WebhookLogMock from "./WebhookLogMock.vue";

const meta: Meta<typeof WebhookLogMock> = {
  title: "Mocks/WebhookLogMock",
  component: WebhookLogMock,
  args: { copy: webhookLogSample },
};
export default meta;

export const Default: StoryObj<typeof WebhookLogMock> = {};
