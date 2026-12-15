package app

import (
	"fmt"
	"strings"

	"github.com/merefield/clai/internal/guidance"
	"github.com/merefield/clai/internal/skills"
	"github.com/merefield/clai/internal/ui"
)

func (a *Application) handleContextCommand(args []string) error {
	if len(args) == 1 || args[len(args)-1] == "--help" || args[len(args)-1] == "-h" {
		return a.UI.Guide("Local context and skills", "Inspection needs no API key. Requests can share guidance with your provider.",
			ui.Group{Title: "Inspect", Rows: [][2]string{
				{"clai context show", "List guidance sources. Add --verbose for contents."},
				{"clai skills list", "List skills. Add --all for skipped entries."},
				{"clai skills show NAME", "Show metadata. Add --body for instructions."},
				{"clai skills validate PATH", "Check a local skill."},
				{"clai skills reload", "Refresh the list of available skills."},
			}},
			ui.Group{Title: "Select", Rows: [][2]string{
				{"clai --skill NAME <text>", "Choose a skill. Repeat --skill to use several."},
				{"/skills use NAME", "Select a skill for this session."},
				{"/skills off", "Stop automatic selection for this session."},
				{"/skills list", "List skills inside a session."},
				{"/context show", "Inspect the current session."},
			}})
	}
	if args[0] == "skills" && args[1] == "validate" {
		if len(args) != 3 {
			return fmt.Errorf("usage: clai skills validate PATH")
		}
		metadata, err := skills.Validate(args[2])
		if err != nil {
			return err
		}
		a.UI.Plain("Valid skill: " + metadata.Name + "\n")
		return nil
	}
	if args[0] == "skills" && args[1] == "off" && len(args) == 2 {
		a.selectedSkills, a.skillsOff = nil, true
		a.UI.Info("Skills off for this session.")
		return nil
	}
	guides, catalog, err := a.discoverContext()
	if err != nil {
		return err
	}
	if args[0] == "context" && args[1] == "show" && (len(args) == 2 || (len(args) == 3 && args[2] == "--verbose")) {
		a.UI.Plain("AGENTS guidance (earlier to later precedence):\n")
		if len(guides.Documents) == 0 {
			a.UI.Plain("  none\n")
		}
		if len(args) == 3 {
			a.UI.Info("Verbose output displays local instructions, which may contain private information.")
		}
		for _, document := range guides.Documents {
			a.UI.Plain(fmt.Sprintf("  %s | %d bytes | %s\n", document.Scope, document.Bytes, document.Path))
			if len(args) == 3 {
				a.UI.Plain(document.Content + "\n")
			}
		}
		selected := "none"
		if len(a.selectedSkills) > 0 {
			selected = strings.Join(a.selectedSkills, ", ")
		}
		a.UI.Plain(fmt.Sprintf("Skills: %d available\nSession selection: %s\n", len(catalog.Skills), selected))
		if len(a.selectedSkills) > 0 {
			a.UI.Plain("Session skills were explicitly selected and take precedence over automatic matching.\n")
		} else if a.Config.SkillsEnabled && a.Config.SkillsAutoActivate && a.Config.SkillsMaxActive > 0 && !a.skillsOff {
			a.UI.Plain("CLAI matches skills locally for each request. Run clai skills list to see sources.\n")
		}
		if a.skillsOff {
			a.UI.Plain("Automatic skill activation is off for this session.\n")
		}
		a.UI.Plain("Guidance and activated skill instructions are sent to the configured response provider; inspection does not load reference bodies.\n")
	} else if args[0] == "skills" {
		switch args[1] {
		case "list":
			if len(args) > 3 || (len(args) == 3 && args[2] != "--all") {
				return fmt.Errorf("usage: clai skills list [--all]")
			}
			for _, skill := range catalog.Skills {
				a.UI.Plain(fmt.Sprintf("%s | %s | %s\n  %s\n", skill.Name, skill.Scope, guidance.Display(skill.Path), skill.Description))
			}
			if len(catalog.Skills) == 0 {
				a.UI.Plain("No skills found.\n")
			}
			if len(args) == 3 {
				for _, entry := range catalog.Entries {
					if entry.Status != "available" {
						a.UI.Plain(fmt.Sprintf("%s | %s | %s\n", entry.Status, entry.Path, entry.Detail))
					}
				}
			}
		case "show":
			if len(args) < 3 || len(args) > 4 || (len(args) == 4 && args[3] != "--body") {
				return fmt.Errorf("usage: clai skills show NAME [--body]")
			}
			skill, err := catalog.Find(args[2])
			if err != nil {
				return err
			}
			a.UI.Plain(fmt.Sprintf("%s\n%s\nScope: %s\nSource: %s\nLicense: %s\nCompatibility: %s\n", skill.Name, skill.Description, skill.Scope, guidance.Display(skill.Path), skill.License, skill.Compatibility))
			if len(args) == 4 {
				active, err := skill.Load(a.Config.SkillsFileMaxBytes)
				if err != nil {
					return err
				}
				defer active.Close()
				a.UI.Info("Skill body follows; it may contain private information.")
				a.UI.Plain(active.Body + "\n")
			}
		case "reload":
			if len(args) != 2 {
				return fmt.Errorf("usage: clai skills reload")
			}
			a.UI.Plain(fmt.Sprintf("Reloaded %d skills. Discovery refreshes from disk on every request.\n", len(catalog.Skills)))
		case "use":
			if len(args) < 3 || len(args) > 10 {
				return fmt.Errorf("usage: /skills use NAME [NAME]")
			}
			for _, name := range args[2:] {
				if _, err := catalog.Find(name); err != nil {
					return err
				}
			}
			a.selectedSkills, a.skillsOff = append([]string(nil), args[2:]...), false
			a.UI.Info("Session skills: " + strings.Join(a.selectedSkills, ", "))
		default:
			return fmt.Errorf("unknown skills command; use clai skills --help")
		}
	} else {
		return fmt.Errorf("usage: clai context show [--verbose]")
	}
	for _, warning := range append(guides.Warnings, catalog.Warnings...) {
		a.UI.Error("Local context: " + warning)
	}
	return nil
}
