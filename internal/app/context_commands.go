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
		a.UI.Message("Valid skill: " + metadata.Name)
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
		if err := a.showContext(guides.Documents, len(catalog.Skills), len(args) == 3); err != nil {
			return err
		}
	} else if args[0] == "skills" {
		switch args[1] {
		case "list":
			if len(args) > 3 || (len(args) == 3 && args[2] != "--all") {
				return fmt.Errorf("usage: clai skills list [--all]")
			}
			for _, skill := range catalog.Skills {
				path := guidance.Display(skill.Path)
				if a.UI.Formatted() {
					a.UI.ListItem(skill.Name+" · "+skill.Scope, path, skill.Description)
				} else {
					a.UI.Plain(fmt.Sprintf("%s | %s | %s\n  %s\n", skill.Name, skill.Scope, path, skill.Description))
				}
			}
			if len(catalog.Skills) == 0 {
				a.UI.Message("No skills found.")
			}
			if len(args) == 3 {
				for _, entry := range catalog.Entries {
					if entry.Status == "available" {
						continue
					}
					if a.UI.Formatted() {
						a.UI.ListItem(entry.Status, entry.Path, entry.Detail)
					} else {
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
			if err := a.showSkill(skill); err != nil {
				return err
			}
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
			a.UI.Message(fmt.Sprintf("Reloaded %d skills. Discovery refreshes from disk on every request.", len(catalog.Skills)))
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

func (a *Application) showContext(documents []guidance.Document, available int, verbose bool) error {
	formatted := a.UI.Formatted()
	if formatted {
		note := "CLAI reads AGENTS.md files in this order. Later files take precedence."
		if len(documents) == 0 {
			note = "No AGENTS.md files are active."
		}
		if err := a.UI.Guide("Local context", note); err != nil {
			return err
		}
	} else {
		a.UI.Plain("AGENTS guidance (earlier to later precedence):\n")
		if len(documents) == 0 {
			a.UI.Plain("  none\n")
		}
	}
	if verbose {
		a.UI.Info("Verbose output displays local instructions, which may contain private information.")
	}
	for _, document := range documents {
		if formatted {
			a.UI.ListItem(fmt.Sprintf("%s · %d bytes", document.Scope, document.Bytes), document.Path)
		} else {
			a.UI.Plain(fmt.Sprintf("  %s | %d bytes | %s\n", document.Scope, document.Bytes, document.Path))
		}
		if verbose {
			a.UI.Plain(document.Content + "\n")
		}
	}

	selected := "none"
	if len(a.selectedSkills) > 0 {
		selected = strings.Join(a.selectedSkills, ", ")
	}
	if formatted {
		a.UI.ListItem(fmt.Sprintf("Skills · %d available", available), "Session selection: "+selected)
	} else {
		a.UI.Plain(fmt.Sprintf("Skills: %d available\nSession selection: %s\n", available, selected))
	}
	switch {
	case len(a.selectedSkills) > 0:
		a.UI.Message("Session skills were explicitly selected and take precedence over automatic matching.")
	case a.skillsOff:
		a.UI.Message("Automatic skill activation is off for this session.")
	case a.Config.SkillsEnabled && a.Config.SkillsAutoActivate && a.Config.SkillsMaxActive > 0:
		a.UI.Message("CLAI matches skills locally for each request. Run clai skills list to see sources.")
	}
	a.UI.Message("Guidance and activated skill instructions are sent to the configured response provider; inspection does not load reference bodies.")
	return nil
}

func (a *Application) showSkill(skill skills.Skill) error {
	path := guidance.Display(skill.Path)
	if !a.UI.Formatted() {
		a.UI.Plain(fmt.Sprintf("%s\n%s\nScope: %s\nSource: %s\nLicense: %s\nCompatibility: %s\n", skill.Name, skill.Description, skill.Scope, path, skill.License, skill.Compatibility))
		return nil
	}
	group := ui.Group{Title: "Skill details", Rows: [][2]string{{"Scope", skill.Scope}, {"Source", path}}}
	if skill.License != "" {
		group.Rows = append(group.Rows, [2]string{"License", skill.License})
	}
	if skill.Compatibility != "" {
		group.Rows = append(group.Rows, [2]string{"Compatibility", skill.Compatibility})
	}
	return a.UI.Guide(skill.Name, skill.Description, group)
}
