import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import CopyPromptBar from "./CopyPromptBar.vue";

const props = {
  prompt:
    "Add App to this tool as a remote connector: https://app.example.com/mcp, then sign me in.",
  copyLabel: "Copy prompt",
  hint: "Paste into your AI.",
  successHint: "Prompt copied.",
  manualHint: "Copy did not work here. Select the text above and copy it.",
};

describe("CopyPromptBar", () => {
  let writeText: ReturnType<typeof vi.fn>;
  const original = Object.getOwnPropertyDescriptor(navigator, "clipboard");

  beforeEach(() => {
    vi.useFakeTimers();
    writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
  });
  afterEach(() => {
    vi.useRealTimers();
    if (original) Object.defineProperty(navigator, "clipboard", original);
    else delete (navigator as { clipboard?: unknown }).clipboard;
  });

  it("shows the text on one line beside one labeled icon button", () => {
    const wrapper = mount(CopyPromptBar, { props });
    const code = wrapper.find("[data-prompt]");
    expect(code.text()).toBe(props.prompt);
    expect(code.attributes("title")).toBe(props.prompt);
    expect(code.classes()).toEqual(expect.arrayContaining(["truncate", "whitespace-nowrap"]));
    const buttons = wrapper.findAll("button");
    expect(buttons).toHaveLength(1);
    expect(buttons[0]!.attributes("aria-label")).toBe(props.copyLabel);
    expect(buttons[0]!.text()).toBe("");
    expect(buttons[0]!.find("svg").exists()).toBe(true);
  });

  it("puts the idle hint in a status line under the bar", () => {
    const note = mount(CopyPromptBar, { props }).find("[data-note]");
    expect(note.attributes("role")).toBe("status");
    expect(note.text()).toBe(props.hint);
  });

  it("copies the exact prompt, says so, and resets the icon after 2200ms", async () => {
    const wrapper = mount(CopyPromptBar, { props });
    await wrapper.find("button").trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith(props.prompt);
    expect(wrapper.find("button").classes()).toContain("text-primary");
    expect(wrapper.find("[data-note]").text()).toBe(props.successHint);
    expect(wrapper.emitted("copied")).toHaveLength(1);
    vi.advanceTimersByTime(2200);
    await flushPromises();
    expect(wrapper.find("button").classes()).not.toContain("text-primary");
    expect(wrapper.find("[data-note]").text()).toBe(props.successHint);
  });

  it("falls back to execCommand when the clipboard API is missing", async () => {
    Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });
    const exec = vi.fn(() => {
      expect((document.activeElement as HTMLTextAreaElement).value).toBe(props.prompt);
      return true;
    });
    Object.defineProperty(document, "execCommand", { value: exec, configurable: true });
    const wrapper = mount(CopyPromptBar, { props, attachTo: document.body });
    await wrapper.find("button").trigger("click");
    await flushPromises();
    expect(exec).toHaveBeenCalledWith("copy");
    expect(wrapper.find("[data-note]").text()).toBe(props.successHint);
    expect(document.querySelectorAll("textarea")).toHaveLength(0);
    wrapper.unmount();
  });

  it("shows a selected manual box when both copy paths fail, never claiming success", async () => {
    Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });
    Object.defineProperty(document, "execCommand", {
      value: vi.fn(() => false),
      configurable: true,
    });
    const wrapper = mount(CopyPromptBar, { props, attachTo: document.body });
    await wrapper.find("button").trigger("click");
    await flushPromises();
    expect(wrapper.emitted("copied")).toBeUndefined();
    expect(wrapper.find("[data-note]").text()).toBe(props.manualHint);
    const box = wrapper.find("textarea").element as HTMLTextAreaElement;
    expect(box.value).toBe(props.prompt);
    expect(box.readOnly).toBe(true);
    expect([box.selectionStart, box.selectionEnd]).toEqual([0, props.prompt.length]);
    wrapper.unmount();
  });

  it("gives the button a visible focus ring in every theme", () => {
    expect(mount(CopyPromptBar, { props }).find("button").classes()).toContain(
      "focus-visible:outline-base-content",
    );
  });
});
