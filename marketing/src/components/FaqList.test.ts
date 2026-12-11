import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import FaqList from "./FaqList.vue";

const items = [
  { id: "one", q: "Q1", a: "A1" },
  { id: "two", q: "Q2", a: "A2:", link: "https://x.test/repo" },
  { id: "three", q: "Q3", a: "A3" },
];

describe("FaqList", () => {
  it("renders one details per item", () => {
    const wrapper = mount(FaqList, { props: { title: "FAQ", items } });
    const details = wrapper.findAll("details");
    expect(details).toHaveLength(3);
    expect(details.map((d) => d.find("summary").text())).toEqual(["Q1", "Q2", "Q3"]);
  });

  it("anchors each question by its id, so a link lands on it without JS", () => {
    const wrapper = mount(FaqList, { props: { title: "FAQ", items } });
    expect(wrapper.findAll("details").map((d) => d.attributes("id"))).toEqual([
      "faq-one",
      "faq-two",
      "faq-three",
    ]);
  });

  it("links only the item that has a link", () => {
    const details = mount(FaqList, { props: { title: "FAQ", items } }).findAll("details");
    expect(details[0]!.find("a").exists()).toBe(false);
    expect(details[1]!.find("p").text()).toBe("A2: https://x.test/repo");
    expect(details[1]!.find("a").attributes("href")).toBe("https://x.test/repo");
  });
});
