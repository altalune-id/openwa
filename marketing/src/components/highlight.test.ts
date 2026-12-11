import { describe, expect, it } from "vite-plus/test";
import { highlight } from "./highlight";
import { curlCode as curl } from "../content/code";

const curlCode = curl("Hello");

const webhookCode = '{ "type": "message.received", "data": { "message": { "body": "hi" } } }';
const mcpCode =
  '> Tell Budi his order is ready.\nmessage_send {"to":"628111222333"}\nstatus: queued';

const join = (lines: ReturnType<typeof highlight>) =>
  lines.map((tokens) => tokens.map((t) => t.text).join("")).join("\n");

describe("highlight", () => {
  it.each([
    ["bash", curlCode],
    ["json", webhookCode],
    ["text", mcpCode],
  ] as const)("gives back the %s input exactly", (lang, code) => {
    expect(join(highlight(code, lang))).toBe(code);
  });

  it("marks JSON keys, strings and numbers", () => {
    const tokens = highlight('{ "to": "628", "n": 3, "u": "https://x.test/a" }', "json").flat();
    expect(tokens.find((t) => t.text === '"to"')?.kind).toBe("key");
    expect(tokens.find((t) => t.text === '"628"')?.kind).toBe("str");
    expect(tokens.find((t) => t.text === "3")?.kind).toBe("url");
    expect(tokens.find((t) => t.text === '"https://x.test/a"')?.kind).toBe("url");
  });

  it("marks curl flags, the URL and quoted strings", () => {
    const tokens = highlight(curlCode, "bash").flat();
    expect(tokens.find((t) => t.text === "-X")?.kind).toBe("key");
    expect(tokens.find((t) => t.text === '"$BASE/devices/$DEVICE/messages"')?.kind).toBe("url");
    expect(tokens.find((t) => t.text === "'Content-Type: application/json'")?.kind).toBe("str");
    expect(tokens.find((t) => t.text === "\\")?.kind).toBe("muted");
  });

  it("marks the prompt sign and the tool name in the MCP text", () => {
    const tokens = highlight(mcpCode, "text").flat();
    expect(tokens[0]).toEqual({ text: ">", kind: "muted" });
    expect(tokens.find((t) => t.text === "message_send")?.kind).toBe("key");
  });
});
