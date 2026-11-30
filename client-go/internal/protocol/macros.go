package protocol

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type Macro struct {
	Name      string `json:"name"`
	Body      string `json:"body"`
	Icon      string `json:"icon,omitempty"`
	Character bool   `json:"char,omitempty"`
	Risky     bool   `json:"risky,omitempty"`
}

var macroBlocks = regexp.MustCompile("(?s)```wowmacro([^\n]*)\n(.*?)```")
var iconOption = regexp.MustCompile(`(?i)\bicon\s*=\s*"?([^\s"]+)"?`)
var scopeOption = regexp.MustCompile(`(?i)\bscope\s*=\s*"?(\w+)"?`)
var nameOption = regexp.MustCompile(`(?i)\bname\s*=\s*"([^"]*)"`)
var validIcon = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
var numericIcon = regexp.MustCompile(`^\d{1,9}$`)
var riskyMacro = regexp.MustCompile(`(?im)^\s*/(run|script|click|console|dump)\b`)

func ExtractMacros(text string) (string, []Macro) {
	var macros []Macro
	text = macroBlocks.ReplaceAllStringFunc(text, func(block string) string {
		parts := macroBlocks.FindStringSubmatch(block)
		header := parts[1]
		m := Macro{}
		if icon := iconOption.FindStringSubmatch(header); icon != nil {
			if validIcon.MatchString(icon[1]) {
				m.Icon = icon[1]
			}
			header = iconOption.ReplaceAllString(header, " ")
		}
		if scope := scopeOption.FindStringSubmatch(header); scope != nil {
			m.Character = strings.HasPrefix(strings.ToLower(scope[1]), "char")
			header = scopeOption.ReplaceAllString(header, " ")
		}
		header = nameOption.ReplaceAllString(header, "${1}")
		header = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '"' || r == '|' {
				return -1
			}
			return r
		}, header)
		m.Name = plainLabel(header, 16)
		lines := strings.Split(strings.ReplaceAll(parts[2], "\r", ""), "\n")
		for i, s := range lines {
			lines[i] = strings.TrimRightFunc(s, unicode.IsSpace)
		}
		m.Body = strings.Trim(strings.Join(lines, "\n"), "\n")
		m.Risky = riskyMacro.MatchString(m.Body)
		show := m.Name
		if show == "" {
			show = "?"
		}
		readable := fmt.Sprintf("Macro \"%s\":\n%s", show, m.Body)
		switch {
		case m.Name == "", m.Body == "":
			return readable + "\n[bridge] Macro requires a name and body."
		case len(m.Body) > 255:
			return readable + "\n[bridge] Macro exceeds the 255-byte limit."
		case len(macros) >= 6:
			return readable + "\n[bridge] Only the first six macros receive buttons."
		}
		macros = append(macros, m)
		return readable
	})
	return text, macros
}
func writeMacros(b *strings.Builder, macros []Macro) {
	if len(macros) == 0 {
		return
	}
	b.WriteString(" macros = {")
	for _, m := range macros {
		icon := "nil"
		if numericIcon.MatchString(m.Icon) {
			v, _ := strconv.Atoi(m.Icon)
			icon = strconv.Itoa(v)
		} else if m.Icon != "" {
			icon = LuaStr(m.Icon)
		}
		fmt.Fprintf(b, "{ name = %s, body = %s, icon = %s, char = %t, risky = %t },", LuaStr(m.Name), LuaStr(m.Body), icon, m.Character, m.Risky)
	}
	b.WriteString("},")
}

func WithoutMacros(text string) string {
	return strings.TrimSpace(macroBlocks.ReplaceAllString(text, ""))
}
