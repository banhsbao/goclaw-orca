package orcaserver

import (
	"strings"
	"testing"
)

func TestExtractJSONResultIgnoresShellNoise(t *testing.T) {
	text := "vcs_info: configured unknown backend: 'git'\n\x1b[32m% orca account list --json\x1b[0m\n{\n \"ok\": true,\n \"result\": {\"codex\": {\"accounts\": []}}\n}\n% "
	raw, ok := extractJSONResult(text)
	if !ok || !strings.HasPrefix(string(raw), "{") || !strings.HasSuffix(string(raw), "}") {
		t.Fatalf("raw=%q ok=%v", raw, ok)
	}
}

func TestExtractJSONResultIncomplete(t *testing.T) {
	if _, ok := extractJSONResult("% orca account list --json\n{\n \"ok\": tr"); ok {
		t.Fatal("incomplete json must not parse")
	}
}

func TestParseLoginClaudeWrappedURLAndPrompt(t *testing.T) {
	out := "Opening browser to sign in…\nIf the browser didn't open, visit: https://claude.com/cai/oauth/authorize?code=true&client_id=9d1c250a-e61b-44d9-88ed-59\n44d1962f5e&response_type=code&state=abc\nPaste code here if prompted >"
	p := parseLoginOutput(out)
	if p.URL != "https://claude.com/cai/oauth/authorize?code=true&client_id=9d1c250a-e61b-44d9-88ed-5944d1962f5e&response_type=code&state=abc" {
		t.Fatalf("url = %q", p.URL)
	}
	if !p.PromptsInput {
		t.Fatal("expected input prompt")
	}
}

func TestParseLoginCodexDeviceCode(t *testing.T) {
	p := parseLoginOutput("Open https://auth.openai.com/codex/device\nEnter code: ABCD-12345\n")
	if p.URL != "https://auth.openai.com/codex/device" || p.Code != "ABCD-12345" || p.PromptsInput {
		t.Fatalf("parsed = %+v", p)
	}
}

func TestParseLoginLaunchFailureAndExit(t *testing.T) {
	if !parseLoginOutput("Could not launch `codex`. Is it installed? (spawn codex ENOENT)").LaunchError {
		t.Fatal("launch error not detected")
	}
	p := parseLoginOutput("`claude auth login` exited with code 130.")
	if !p.Exited || !p.ExitFailed {
		t.Fatalf("parsed = %+v", p)
	}
}

func TestParseLoginUnknownShapeIsEmpty(t *testing.T) {
	p := parseLoginOutput("something unexpected\n")
	if p.URL != "" || p.Code != "" || p.PromptsInput || p.Exited {
		t.Fatalf("parsed = %+v", p)
	}
}

func TestRedactTailMasksTokensAndCaps(t *testing.T) {
	tok := strings.Repeat("a1B2", 12)
	got := redactTail("token " + tok + " done\x1b[0m")
	if strings.Contains(got, tok) || !strings.Contains(got, "[redacted]") {
		t.Fatalf("got %q", got)
	}
	if len(redactTail(strings.Repeat("x ", maxTailBytes))) > maxTailBytes {
		t.Fatal("tail not capped")
	}
}
