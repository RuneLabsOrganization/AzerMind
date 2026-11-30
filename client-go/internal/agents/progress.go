package agents

import (
	"regexp"
	"strings"
)

var commandName = regexp.MustCompile(`^[\w.\-]+$`)

func shellRule(command string) string {
	words := strings.Fields(command)
	if len(words) > 0 && commandName.MatchString(words[0]) {
		return "Bash(" + words[0] + ":*)"
	}
	return "Bash"
}
func toolLine(name string, input map[string]any) string {
	file := base(str(input["file_path"]))
	switch name {
	case "Bash":
		return "$ " + firstLine(str(input["command"]))
	case "Read":
		return "read " + file
	case "Edit":
		return "edit " + file
	case "Write":
		return "write " + file
	case "Grep":
		return "grep " + str(input["pattern"])
	case "Glob":
		return "glob " + str(input["pattern"])
	case "WebSearch":
		return "search: " + str(input["query"])
	case "WebFetch":
		return "fetch " + str(input["url"])
	case "Agent":
		return "agent: " + snippet(str(input["description"]))
	default:
		return name
	}
}

type grokTool struct{ line, rule string }

func parseGrokTool(event map[string]any) grokTool {
	input := child(event, "rawInput")
	name := str(event["toolName"])
	if name == "" {
		name = str(event["title"])
	}
	field := func(names ...string) string {
		for _, key := range names {
			if v := str(input[key]); v != "" {
				return v
			}
		}
		return ""
	}
	file := base(field("target_file", "file_path", "path", "file", "filename", "target_directory"))
	kind := str(event["kind"])
	switch name {
	case "run_terminal_command":
		kind = "execute"
	case "read_file":
		kind = "read"
	case "write", "search_replace":
		kind = "edit"
	case "list_dir":
		kind = "list"
	case "grep":
		kind = "search"
	case "web_search":
		kind = "websearch"
	case "web_fetch":
		kind = "fetch"
	case "spawn_subagent":
		kind = "agent"
	case "todo_write":
		kind = "think"
	}
	switch kind {
	case "execute":
		cmd := field("command", "cmd", "script")
		return grokTool{"$ " + firstLine(cmd), shellRule(cmd)}
	case "read":
		return grokTool{"read " + file, "Read"}
	case "list":
		return grokTool{"ls " + file, "Read"}
	case "move", "write", "edit", "delete":
		return grokTool{"edit " + file, "Edit"}
	case "search":
		return grokTool{"grep " + field("pattern", "query", "regex"), "Grep"}
	case "websearch":
		return grokTool{"search: " + field("query", "q"), "WebSearch"}
	case "fetch":
		return grokTool{"fetch " + field("url"), "WebFetch"}
	case "think":
		return grokTool{"todo list", ""}
	case "agent":
		return grokTool{"agent: " + snippet(field("description", "prompt", "task")), ""}
	default:
		return grokTool{name, ""}
	}
}
func grokDenied(event map[string]any) bool {
	status := strings.ToLower(str(event["status"]))
	if status == "denied" || status == "refused" || status == "rejected" {
		return true
	}
	var parts []string
	for _, b := range asList(event["content"]) {
		v := obj(b)
		msg := str(v["text"])
		if msg == "" {
			msg = str(child(v, "content")["text"])
		}
		parts = append(parts, msg)
	}
	text := strings.ToLower(strings.Join(parts, "\n"))
	if strings.Contains(text, "was not executed:") {
		return true
	}
	return (status == "failed" || status == "error") && (strings.Contains(text, "denied by permission") || strings.Contains(text, "blocked this action") || strings.Contains(text, "permission denied") || strings.Contains(text, "permission policy"))
}
func agyLine(v map[string]any) string {
	name := str(v["tool_name"])
	in := child(child(v, "tool_info"), "parameters")
	file := ""
	for _, k := range []string{"AbsolutePath", "TargetFile", "file_path", "path"} {
		if x := str(in[k]); x != "" {
			file = base(x)
			break
		}
	}
	switch name {
	case "view_file":
		return "read " + file
	case "write_to_file", "replace_file_content", "multi_replace_file_content", "sed_file":
		return "edit " + file
	case "run_command":
		return "$ " + firstLine(str(in["CommandLine"]))
	case "grep_search":
		return "grep: " + str(in["Query"])
	case "list_dir":
		if file == "" {
			file = str(in["DirectoryPath"])
		}
		return "ls " + file
	case "search_web":
		q := str(in["query"])
		if q == "" {
			q = str(in["Query"])
		}
		return "search: " + q
	case "read_url_content":
		return "fetch " + str(in["url"])
	default:
		return name
	}
}
