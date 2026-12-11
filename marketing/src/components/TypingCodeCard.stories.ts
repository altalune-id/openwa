import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { codeTabs } from "./samples";
import TypingCodeCard from "./TypingCodeCard.vue";

const meta: Meta<typeof TypingCodeCard> = {
  title: "Components/TypingCodeCard",
  component: TypingCodeCard,
  args: { tabs: codeTabs, ariaLabel: "API" },
  render: (args) => ({
    components: { TypingCodeCard },
    setup: () => ({ args }),
    template: `<div class="max-w-3xl p-4"><TypingCodeCard v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof TypingCodeCard>;

export const Curl: Story = { args: { tabs: [codeTabs[0]!] } };
export const YourAi: Story = { args: { tabs: [codeTabs[1]!] } };
export const LongLine390: Story = { globals: { viewport: { value: "mobile" } } };
