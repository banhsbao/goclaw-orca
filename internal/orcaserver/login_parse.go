package orcaserver

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	ansiRe       = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[@-Z\\-_]`)
	urlRe        = regexp.MustCompile(`https?://\S+`)
	deviceCodeRe = regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4,}\b`)
	exitCodeRe   = regexp.MustCompile("exited with code (\\d+)")
	secretRe     = regexp.MustCompile(`[A-Za-z0-9_\-.~+/=]{32,}`)
	promptRe     = regexp.MustCompile(`(?i)paste|authorization code|api key\s*[:>]|token\s*[:>]`)
)

const (
	StateStarting        = "starting"
	StateAwaitingBrowser = "awaiting_browser"
	StateAwaitingInput   = "awaiting_input"
	StateSucceeded       = "succeeded"
	StateFailed          = "failed"
	StateExpired         = "expired"

	maxTailBytes  = 8 << 10
	minWrapLength = 60
)

type loginParsed struct {
	URL          string
	Code         string
	PromptsInput bool
	Exited       bool
	ExitFailed   bool
	LaunchError  bool
}

func stripANSI(s string) string {
	return strings.ReplaceAll(ansiRe.ReplaceAllString(s, ""), "\r", "")
}

func extractJSONResult(text string) ([]byte, bool) {
	text = stripANSI(text)
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		var probe map[string]json.RawMessage
		dec := json.NewDecoder(strings.NewReader(text[i:]))
		if err := dec.Decode(&probe); err != nil {
			continue
		}
		if _, ok := probe["ok"]; !ok {
			continue
		}
		end := i + int(dec.InputOffset())
		return []byte(text[i:end]), true
	}
	return nil, false
}

func parseLoginOutput(text string) loginParsed {
	text = stripANSI(text)
	lines := strings.Split(text, "\n")
	var p loginParsed
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if p.URL == "" {
			if loc := urlRe.FindString(trim); loc != "" {
				url := loc
				for j := i + 1; j < len(lines) && len(trim) >= minWrapLength; j++ {
					next := strings.TrimSpace(lines[j])
					if next == "" || strings.ContainsAny(next, " \t") {
						break
					}
					url += next
					trim = next
				}
				p.URL = url
			}
		}
		if p.Code == "" {
			if !urlRe.MatchString(trim) {
				p.Code = deviceCodeRe.FindString(trim)
			}
		}
		if m := exitCodeRe.FindStringSubmatch(trim); m != nil {
			p.Exited = true
			p.ExitFailed = m[1] != "0"
		}
		if strings.Contains(trim, "Could not launch") {
			p.LaunchError = true
		}
	}
	last := ""
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			last = t
			break
		}
	}
	p.PromptsInput = promptRe.MatchString(last)
	return p
}

func redactTail(text string) string {
	text = secretRe.ReplaceAllString(stripANSI(text), "[redacted]")
	if len(text) > maxTailBytes {
		text = text[len(text)-maxTailBytes:]
	}
	return text
}
