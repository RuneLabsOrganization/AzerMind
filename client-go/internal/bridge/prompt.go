package bridge

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

//go:generate node ../../../tools/build-go-prompt.js
//go:embed prompt_sections.json
var promptBytes []byte
var promptSections struct{ Base, Before, After, Forever, Guide, GuideHeading, Primer string }
var foreverContext = regexp.MustCompile(`(?i)World of Warcraft:\s*Forever`)
var linkedEntity = regexp.MustCompile(`\]\s+(item|spell|quest|npc)\s+([0-9]+)\b`)

func init() {
	if err := json.Unmarshal(promptBytes, &promptSections); err != nil {
		panic(err)
	}
}

func hasGuide(ctx string) bool {
	found := false
	for _, line := range strings.Split(strings.ReplaceAll(ctx, "\r\n", "\n"), "\n") {
		if !found {
			found = line == promptSections.GuideHeading
			continue
		}
		if strings.ContainsAny(line, " \t|\\") {
			return false
		}
		u, err := url.Parse(line)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return false
		}
		return true
	}
	return false
}

func systemPrompt(ctx, primer string) string {
	p := promptSections
	ctx = strings.TrimSpace(ctx)
	if ctx == "" {
		return p.Base
	}
	var b strings.Builder
	b.WriteString(p.Base)
	if foreverContext.MatchString(ctx) {
		b.WriteString(p.Forever)
	}
	if hasGuide(ctx) {
		b.WriteString(p.Guide)
	}
	b.WriteString(p.Before)
	b.WriteString(ctx)
	b.WriteString(p.After)
	if primer = strings.TrimSpace(primer); primer != "" {
		b.WriteString(p.Primer)
		b.WriteString(primer)
	}
	return b.String()
}

func researchPrompt(ctx, text string) string {
	_, links, found := strings.Cut(text, "--- Linked from the game ---")
	if !found || !foreverContext.MatchString(ctx) {
		return text
	}
	seen := map[string]bool{}
	var refs []string
	for _, m := range linkedEntity.FindAllStringSubmatch(links, -1) {
		if strings.Trim(m[2], "0") == "" {
			continue
		}
		ref := "https://www.wowhead.com/forever/" + m[1] + "=" + m[2]
		if !seen[ref] {
			refs = append(refs, ref)
			seen[ref] = true
		}
		if len(refs) >= 20 {
			break
		}
	}
	if len(refs) == 0 {
		return text
	}
	return text + "\n\nReference candidates from linked game IDs (not yet verified):\n" + strings.Join(refs, "\n")
}

var summaryMarker = regexp.MustCompile(`(?im)^[ \t]*(?:#+[ \t]*)?(?:\*\*|__)?[ \t]*TL;?DR[ \t]*:?[ \t]*(?:\*\*|__)?[ \t]*:?[ \t]*`)

func splitSummary(text string) string {
	markers := summaryMarker.FindAllStringIndex(text, -1)
	if len(markers) == 0 {
		return ""
	}
	return strings.TrimSpace(text[markers[len(markers)-1][1]:])
}
