import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";

const css = readFileSync(resolve(import.meta.dirname, "site-motion.css"), "utf8");
const flat = css.replace(/\s+/g, " ").replace(/\( /g, "(").replace(/,? \)/g, ")");

describe("site-motion.css", () => {
  it("hides pending story steps even where reduced motion forces opacity 1", () => {
    expect(flat).toContain(".story-pending { opacity: 0; visibility: hidden; }");
  });

  it.each([".story-orbit"])("pauses %s off-screen", (selector) => {
    expect(flat).toMatch(
      new RegExp(
        `\\[data-inview="false"\\] ${selector.replace(".", "\\.")}[^{]*\\{ animation-play-state: paused; \\}`,
      ),
    );
  });

  it("has both reduced-motion forms for the story", () => {
    expect(flat).toContain(
      ':root[data-motion="reduce"] :is(.story-pop, .story-bubble, .story-sending, .story-orbit, .story-wire) { animation: none; }',
    );
    expect(flat).toContain(
      '@media (prefers-reduced-motion: reduce) { :root:not([data-motion="full"]) :is(.story-pop, .story-bubble, .story-sending, .story-orbit, .story-wire) { animation: none; }',
    );
  });

  it("draws no offset-path pills any more", () => {
    expect(css).not.toContain("offset-path");
  });
});
