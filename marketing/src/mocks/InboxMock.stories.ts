import type { Meta, StoryObj } from "@storybook/vue3-vite";
import InboxMock from "./InboxMock.vue";
import { inboxSample } from "./samples";

const meta: Meta<typeof InboxMock> = {
  title: "Mocks/InboxMock",
  component: InboxMock,
  args: { copy: inboxSample },
};
export default meta;

export const Default: StoryObj<typeof InboxMock> = {};
