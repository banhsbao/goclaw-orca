export const LOGIN_AGENTS = ["claude", "codex", "opencode", "devin"] as const;
export type LoginAgent = (typeof LOGIN_AGENTS)[number];

export type LoginState = "starting" | "awaiting_browser" | "awaiting_input" | "succeeded" | "failed" | "expired";

const ACTIVE_STATES: readonly LoginState[] = ["starting", "awaiting_browser", "awaiting_input"];
const LABEL_AGENTS: readonly string[] = ["opencode", "devin"];
export const LOGIN_POLL_INTERVAL = 2000;

export function isLoginActive(state?: LoginState): boolean {
  return !!state && ACTIVE_STATES.includes(state);
}

export function agentSupportsLabel(agent: string): boolean {
  return LABEL_AGENTS.includes(agent);
}

export function isSignedOutHealth(error?: string): boolean {
  return (error ?? "").trim().toLowerCase() === "not signed in";
}

export function fallbackLoginCommand(agent: string, label: string): string {
  const base = `orca account add --agent ${agent}`;
  const trimmed = label.trim();
  if (!trimmed || !agentSupportsLabel(agent)) return base;
  return `${base} --label ${JSON.stringify(trimmed)}`;
}
