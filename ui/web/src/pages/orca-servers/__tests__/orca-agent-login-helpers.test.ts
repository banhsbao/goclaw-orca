import { describe, expect, it } from "vitest";
import { agentSupportsLabel, fallbackLoginCommand, isLoginActive, isSignedOutHealth } from "../orca-agent-login-helpers";

describe("isLoginActive", () => {
  it("polls only while a login is in progress", () => {
    expect(isLoginActive("starting")).toBe(true);
    expect(isLoginActive("awaiting_browser")).toBe(true);
    expect(isLoginActive("awaiting_input")).toBe(true);
    expect(isLoginActive("succeeded")).toBe(false);
    expect(isLoginActive("failed")).toBe(false);
    expect(isLoginActive("expired")).toBe(false);
    expect(isLoginActive(undefined)).toBe(false);
  });
});

describe("isSignedOutHealth", () => {
  it("matches the not-signed-in health error only", () => {
    expect(isSignedOutHealth("not signed in")).toBe(true);
    expect(isSignedOutHealth(" Not Signed In ")).toBe(true);
    expect(isSignedOutHealth("launch failed")).toBe(false);
    expect(isSignedOutHealth(undefined)).toBe(false);
  });
});

describe("fallbackLoginCommand", () => {
  it("builds the account add command and adds a label only for opencode/devin", () => {
    expect(fallbackLoginCommand("claude", "work")).toBe("orca account add --agent claude");
    expect(fallbackLoginCommand("opencode", " ")).toBe("orca account add --agent opencode");
    expect(fallbackLoginCommand("devin", "team a")).toBe('orca account add --agent devin --label "team a"');
    expect(agentSupportsLabel("codex")).toBe(false);
  });
});
