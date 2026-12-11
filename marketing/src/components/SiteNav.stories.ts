import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { copy } from "../content";
import { site } from "../site";
import BrandMark from "./BrandMark.vue";
import SiteNav from "./SiteNav.vue";

const c = copy.en;

const meta: Meta = {
  title: "Components/SiteNav",
  parameters: { layout: "fullscreen" },
  render: () => ({
    components: { SiteNav, BrandMark },
    setup: () => ({ c, site }),
    template: `
      <div class="min-h-96">
        <SiteNav
          app-name="GOpenWA"
          :links="c.nav.links"
          :cta-label="c.nav.cta"
          :cta-href="site.loginUrl"
          :locales="[
            { code: 'EN', href: '#', hreflang: 'en', name: 'English', current: true },
            { code: 'ID', href: '#', hreflang: 'id', name: 'Bahasa Indonesia', current: false },
          ]"
          :locale-label="c.nav.languageLabel"
          :theme-label="c.nav.themeLabel"
          :menu-label="c.nav.menuLabel"
          :github="{ href: site.githubUrl, label: c.nav.githubLabel }"
        >
          <template #logo><BrandMark class="size-6 shrink-0" /></template>
        </SiteNav>
      </div>`,
  }),
};
export default meta;

export const Desktop: StoryObj = {};
export const Mobile: StoryObj = { globals: { viewport: { value: "mobile" } } };
export const MenuOpen: StoryObj = {
  globals: { viewport: { value: "mobile" } },
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("details")?.setAttribute("open", "");
  },
};
