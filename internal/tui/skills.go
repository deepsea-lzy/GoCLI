package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gocli/internal/commands"
	"gocli/internal/memory"
	"gocli/internal/prompt"
	"gocli/internal/skills"
)

func (m *Model) loadSkillsAndBuildPrompt(wd string) string {
	catalog := skills.LoadCatalog(wd)
	m.skillCatalog = catalog

	skillsDir := filepath.Join(wd, ".gocli", "skills")
	skillSection := ""
	if catalog != nil {
		metas := catalog.List()
		if len(metas) > 0 {
			var sb strings.Builder
			sb.WriteString("## Available Skills\n\n")
			sb.WriteString(fmt.Sprintf("Skills are installed at: %s\n", skillsDir))
			sb.WriteString("When creating new skills, always place them under this directory as <skill-name>/SKILL.md.\n\n")
			sb.WriteString("Only Skill names and one-line descriptions are listed below. To activate a Skill on demand call the LoadSkill tool with {name: \"<skill-name>\"}. After activation the Skill's full SOP gets pinned to the environment context, and any tools the Skill declares get registered. Users can also invoke a Skill directly with /<name>.\n\n")
			sb.WriteString("If the user pastes a Skill URL (skills.sh, github.com tree URL, or raw SKILL.md URL) and asks to install / add / get it, call the InstallSkill tool with {url: \"<url>\"} — the new Skill becomes available immediately afterwards.\n\n")
			for _, meta := range metas {
				desc := meta.Description
				if len(desc) > 200 {
					desc = desc[:200] + "…"
				}
				sb.WriteString(fmt.Sprintf("- /%s: %s\n", meta.Name, desc))
			}
			skillSection = sb.String()
		}
	}

	for _, cmd := range commands.LoadUserCommands(wd) {
		if m.cmdRegistry.HasConflict(cmd) {
			continue
		}
		m.cmdRegistry.Register(cmd)
	}

	m.instructionsContent = m.loadCustomInstructions(wd)
	m.memoryContent = memory.LoadAutoMemoryPrompt(wd)

	env := prompt.DetectEnvironment(wd)
	if m.selectedProvider != nil {
		env.Model = m.selectedProvider.Model
	}

	return prompt.BuildSystemPrompt(env, prompt.BuildOptions{
		SkillSection: skillSection,
	})
}

func (m *Model) wireSkillsToAgent() {
	if m.skillCatalog == nil || m.ag == nil {
		return
	}
	for _, meta := range m.skillCatalog.List() {
		m.registerSkillCommand(meta.Name)

		if skill := m.skillCatalog.Get(meta.Name); skill != nil && skill.IsDirectory {
			_, _ = skills.RegisterDirectoryTools(skill, m.registry)
		}
	}
	m.registry.Register(&skills.LoadSkillTool{
		Catalog: m.skillCatalog,
		Host:    m,
	})
	m.registry.Register(&skills.InstallSkillTool{
		Catalog: m.skillCatalog,
		OnInstalled: func(name string) {

			m.registerSkillCommand(name)
			if skill := m.skillCatalog.Get(name); skill != nil && skill.IsDirectory {
				_, _ = skills.RegisterDirectoryTools(skill, m.registry)
			}
		},
	})
}

func (m *Model) registerSkillCommand(name string) {
	if m.skillCatalog == nil || m.cmdRegistry == nil {
		return
	}
	if m.cmdRegistry.Find(name) != nil {
		return
	}
	meta := m.skillCatalog.Get(name)
	if meta == nil {
		return
	}
	cmd := &commands.Command{
		Name:        name,
		Description: meta.Meta.Description + " [skill]",
	}
	if meta.Meta.IsFork() {
		cmd.Type = commands.TypeSkillFork
		cmd.Handler = func(ctx *commands.Context) string {

			return ""
		}
	} else {
		cmd.Type = commands.TypePrompt
		captured := name
		cmd.Handler = func(ctx *commands.Context) string {
			skill, err := m.skillCatalog.GetFull(captured)
			if err != nil && skill == nil {
				return fmt.Sprintf("[skill error] %v", err)
			}
			body, runErr := skills.RunInline(context.Background(), skill, ctx.Args, m)
			if runErr != nil {
				return fmt.Sprintf("[skill error] %v", runErr)
			}
			if m.ag != nil {
				m.ag.RecoveryState.RecordSkillInvocation(skill.Meta.Name, body)
			}
			return body
		}
	}
	m.cmdRegistry.Register(cmd)
}
