package squarecli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	expectedClaudeMD = "# CLAUDE.md\n\n@AGENTS.md\n"
	maxAgentsMDBytes = 24000
)

func TestAgentInstructionsContract(t *testing.T) {
	agentsBytes, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if len(bytes.TrimSpace(agentsBytes)) == 0 {
		t.Fatal("AGENTS.md must not be empty")
	}
	if len(agentsBytes) > maxAgentsMDBytes {
		t.Fatalf("AGENTS.md is %d bytes; must stay under %d bytes", len(agentsBytes), maxAgentsMDBytes)
	}

	claudeBytes, err := os.ReadFile("CLAUDE.md")
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	if string(claudeBytes) != expectedClaudeMD {
		t.Fatalf("CLAUDE.md must be the thin import:\nwant: %q\ngot:  %q", expectedClaudeMD, string(claudeBytes))
	}
}

func TestAgentSkillsContract(t *testing.T) {
	skillsDir := filepath.Join(".agents", "skills")
	claudeSkillsPath := filepath.Join(".claude", "skills")

	info, err := os.Stat(skillsDir)
	if os.IsNotExist(err) {
		if _, lerr := os.Lstat(claudeSkillsPath); lerr == nil {
			t.Fatalf("%s exists without %s", claudeSkillsPath, skillsDir)
		}
		return
	}
	if err != nil {
		t.Fatalf("stat %s: %v", skillsDir, err)
	}
	if !info.IsDir() {
		t.Fatalf("%s must be a directory", skillsDir)
	}

	target, err := os.Readlink(claudeSkillsPath)
	if err != nil {
		t.Fatalf("%s must be a relative symlink to ../.agents/skills: %v", claudeSkillsPath, err)
	}
	if target != "../.agents/skills" {
		t.Fatalf("%s symlink target = %q; want %q", claudeSkillsPath, target, "../.agents/skills")
	}

	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		t.Fatalf("read %s: %v", skillsDir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillFile := filepath.Join(skillsDir, entry.Name(), "SKILL.md")
		data, err := os.ReadFile(skillFile)
		if err != nil {
			t.Fatalf("read %s: %v", skillFile, err)
		}
		fm, ok := extractFrontMatter(string(data))
		if !ok {
			t.Fatalf("%s missing YAML front matter", skillFile)
		}
		var meta struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if err := yaml.Unmarshal([]byte(fm), &meta); err != nil {
			t.Fatalf("parse front matter in %s: %v", skillFile, err)
		}
		if meta.Name != entry.Name() {
			t.Fatalf("%s front matter name = %q; want %q", skillFile, meta.Name, entry.Name())
		}
		if strings.TrimSpace(meta.Description) == "" {
			t.Fatalf("%s front matter description must be non-empty", skillFile)
		}
	}
}

func TestGitignoreIgnoresLocalClaudeSettings(t *testing.T) {
	cmd := exec.Command("git", "check-ignore", "-q", "--no-index", ".claude/settings.local.json")
	if err := cmd.Run(); err != nil {
		t.Fatalf(".gitignore must ignore .claude/settings.local.json: %v", err)
	}
}

func TestNoClaudeSkillPathsOrDirectPassCLI(t *testing.T) {
	out, err := exec.Command("git", "ls-files").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}

	forbiddenSkillPaths := []string{
		".claude/" + "skills/",
		"~/.claude/" + "skills/",
	}
	passCLI := "pass-" + "cli"
	sessionEnv := "PROTON_PASS_" + "SESSION_DIR"

	for _, rel := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if rel == "" || rel == "agent_contract_test.go" || rel == "api/openapi/square-api.json" {
			continue
		}
		info, err := os.Lstat(rel)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)

		for _, forbidden := range forbiddenSkillPaths {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s references forbidden path %q; use .agents/skills/ or ~/.agents/skills/", rel, forbidden)
			}
		}
		if strings.Contains(text, sessionEnv) {
			t.Errorf("%s references %s; remove it and use agent-pass", rel, sessionEnv)
		}
		if !strings.HasSuffix(rel, ".md") && strings.Contains(text, passCLI) {
			t.Errorf("%s invokes %s directly; use ~/.agents/skills/secrets/scripts/agent-pass", rel, passCLI)
		}
	}
}

func TestAgentDocsMarkdownLint(t *testing.T) {
	mdlintPath := findMdlint()
	if mdlintPath == "" {
		t.Skip("mdlint not installed in this environment")
	}

	cmd := exec.Command(mdlintPath, "check", "AGENTS.md", "CLAUDE.md")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mdlint check AGENTS.md CLAUDE.md failed: %v\n%s", err, string(out))
	}
}

func findMdlint() string {
	if p, err := exec.LookPath("mdlint"); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidate := filepath.Join(home, ".agents", "skills", "markdown", "scripts", "mdlint")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return ""
}

func extractFrontMatter(content string) (string, bool) {
	if !strings.HasPrefix(content, "---\n") {
		return "", false
	}
	rest := content[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx == -1 {
		return "", false
	}
	return rest[:idx], true
}
