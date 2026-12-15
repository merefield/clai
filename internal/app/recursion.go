package app

import (
	"path"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Inspect real command positions, including pipelines and substitutions. Do
// not evaluate expansions or interpret ordinary arguments as shell source.
// Bash -n remains the syntax authority. The executable also checks its live
// ancestry for calls hidden behind wrappers, expansions or scripts.
func invokesCLAI(command string) bool {
	tree, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return false
	}
	for node := range syntax.Preorder(tree) {
		if call, ok := node.(*syntax.CallExpr); ok && callsCLAI(call.Args) {
			return true
		}
	}
	return false
}

func callsCLAI(args []*syntax.Word) bool {
	for len(args) > 0 {
		name := strings.ToLower(path.Base(literalParts(args[0].Parts)))
		args = args[1:]
		switch name {
		case "clai", "clai.exe":
			return true
		case "env", "sudo", "command", "exec":
		default:
			return false
		}
		for len(args) > 0 {
			option := literalParts(args[0].Parts)
			if !strings.HasPrefix(option, "-") {
				break
			}
			args = args[1:]
			if option == "--" {
				break
			}
			if name == "command" && strings.ContainsAny(option, "vV") {
				return false // command -v and -V only inspect a name
			}
			switch name + " " + option {
			case "env -u", "env --unset", "env -C", "env --chdir", "sudo -u", "sudo -g", "sudo --user", "sudo --group", "exec -a":
				if len(args) > 0 {
					args = args[1:]
				}
			}
		}
		if name == "env" || name == "sudo" {
			for len(args) > 0 && strings.Contains(literalParts(args[0].Parts), "=") {
				args = args[1:]
			}
		}
	}
	return false
}

func literalParts(parts []syntax.WordPart) string {
	var value strings.Builder
	for _, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			value.WriteString(p.Value)
		case *syntax.SglQuoted:
			value.WriteString(p.Value)
		case *syntax.DblQuoted:
			value.WriteString(literalParts(p.Parts))
		default:
			return ""
		}
	}
	return value.String()
}
