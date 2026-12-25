package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ijaidev/gojent/core/tool"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile %s: %v", path, err)
	}
}

func TestLoadStartupInstructionsHierarchyOverrideIgnoreAndBudget(t *testing.T) {
	userHome := t.TempDir()
	repoRoot := t.TempDir()
	subDir := filepath.Join(repoRoot, "pkg", "sub")
	extraDir := t.TempDir()
	outside := t.TempDir()

	// Create .git marker so git root is discovered cleanly.
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	writeFile(t, filepath.Join(userHome, ".agents", "AGENTS.md"), "GLOBAL_RULES")
	writeFile(t, filepath.Join(repoRoot, "AGENTS.md"), "ROOT_RULES")
	writeFile(t, filepath.Join(repoRoot, "CLAUDE.md"), "IGNORED_CLAUDE_RULES")
	writeFile(t, filepath.Join(repoRoot, "pkg", "AGENTS.md"), "PKG_BASE")
	writeFile(t, filepath.Join(repoRoot, "pkg", "AGENTS.override.md"), "PKG_OVERRIDE")
	writeFile(t, filepath.Join(subDir, "AGENTS.md"), "SUB_RULES")
	writeFile(t, filepath.Join(extraDir, "AGENTS.md"), "EXTRA_RULES")

	// Escaping symlink in a second extra dir must be ignored.
	extraEscape := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret.md"), "ESCAPED_CONTENT")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(extraEscape, "AGENTS.md")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	bundle := LoadStartupInstructions(InstructionsConfig{
		Cwd:            subDir,
		AdditionalDirs: []string{extraEscape, extraDir},
		UserHome:       userHome,
	})
	formatted := bundle.Format()

	for _, want := range []string{"GLOBAL_RULES", "ROOT_RULES", "PKG_OVERRIDE", "SUB_RULES", "EXTRA_RULES"} {
		if !strings.Contains(formatted, want) {
			t.Fatalf("formatted instructions missing %q:\n%s", want, formatted)
		}
	}
	for _, forbid := range []string{"PKG_BASE", "IGNORED_CLAUDE_RULES", "ESCAPED_CONTENT"} {
		if strings.Contains(formatted, forbid) {
			t.Fatalf("formatted instructions unexpectedly contained %q:\n%s", forbid, formatted)
		}
	}

	// Verify deterministic global -> root -> pkg -> sub -> extra ordering.
	idxGlobal := strings.Index(formatted, "GLOBAL_RULES")
	idxRoot := strings.Index(formatted, "ROOT_RULES")
	idxPkg := strings.Index(formatted, "PKG_OVERRIDE")
	idxSub := strings.Index(formatted, "SUB_RULES")
	idxExtra := strings.Index(formatted, "EXTRA_RULES")
	if idxGlobal >= idxRoot || idxRoot >= idxPkg || idxPkg >= idxSub || idxSub >= idxExtra {
		t.Fatalf("unexpected order (%d, %d, %d, %d, %d) in:\n%s",
			idxGlobal, idxRoot, idxPkg, idxSub, idxExtra, formatted)
	}

	// Enforce combined byte budget.
	capped := LoadStartupInstructions(InstructionsConfig{
		Cwd:      subDir,
		UserHome: userHome,
		MaxBytes: 30,
	})
	if capped.UsedBytes > 30 {
		t.Fatalf("UsedBytes = %d, want <= 30", capped.UsedBytes)
	}
}

func TestScopedInstructionsLazyDedupAndBudget(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	writeFile(t, filepath.Join(repoRoot, "AGENTS.md"), "ROOT_ONLY")
	writeFile(t, filepath.Join(repoRoot, "core", "AGENTS.md"), "CORE_RULES")
	writeFile(t, filepath.Join(repoRoot, "core", "agent", "file.go"), "package agent\n")

	bundle := LoadStartupInstructions(InstructionsConfig{
		Cwd:      repoRoot,
		UserHome: t.TempDir(),
	})
	if strings.Contains(bundle.Format(), "CORE_RULES") {
		t.Fatalf("startup bundle should not preload nested core/AGENTS.md:\n%s", bundle.Format())
	}

	tracker := bundle.NewScopedTracker()
	first := tracker.ForFile("core/agent/file.go")
	if !strings.Contains(first, "CORE_RULES") || !strings.Contains(first, `path="core/AGENTS.md"`) {
		t.Fatalf("first ForFile = %q, want CORE_RULES", first)
	}
	if second := tracker.ForFile("core/agent/file.go"); second != "" {
		t.Fatalf("second ForFile = %q, want empty (deduplicated)", second)
	}
}

func TestDiscoverSkillsStrictOpenStandardAndPrecedence(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()
	outside := t.TempDir()

	// Valid workspace skills (including collision with user skill).
	writeFile(t, filepath.Join(ws, ".agents", "skills", "review", "SKILL.md"),
		"---\nname: review\ndescription: Workspace review skill.\nlicense: Apache-2.0\ncompatibility: Go 1.25\nmetadata:\n  author: team\nallowed-tools: read_file execute_command\n---\n\nWorkspace body.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "manual-only", "SKILL.md"),
		"---\nname: manual-only\ndescription: Only manually invoked.\ndisable-model-invocation: true\n---\n\nManual body.")

	// User-global skills: one unique, one colliding with workspace "review".
	writeFile(t, filepath.Join(userHome, ".agents", "skills", "review", "SKILL.md"),
		"---\nname: review\ndescription: User review skill.\n---\n\nUser body.")
	writeFile(t, filepath.Join(userHome, ".agents", "skills", "alpha-helper", "SKILL.md"),
		"---\nname: alpha-helper\ndescription: Global alpha helper.\n---\n\nAlpha body.")

	// Non-standard and malformed entries that MUST be skipped.
	writeFile(t, filepath.Join(ws, ".claude", "skills", "claude-only", "SKILL.md"),
		"---\nname: claude-only\ndescription: Ignored claude skill.\n---\n\nIgnored.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "mismatch-dir", "SKILL.md"),
		"---\nname: other-name\ndescription: Mismatched dir.\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "BadUpper", "SKILL.md"),
		"---\nname: BadUpper\ndescription: Uppercase rejected.\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "double--dash", "SKILL.md"),
		"---\nname: double--dash\ndescription: Consecutive hyphens rejected.\n---\n\nBody.")
	writeFile(t, filepath.Join(outside, "escape", "SKILL.md"),
		"---\nname: escape\ndescription: Escaping symlink.\n---\n\nBody.")
	if err := os.Symlink(filepath.Join(outside, "escape"), filepath.Join(ws, ".agents", "skills", "escape")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})
	skills := catalog.Skills()
	if len(skills) != 3 {
		t.Fatalf("skills = %+v, want 3 valid skills", skills)
	}
	// Deterministic sorted order: alpha-helper, manual-only, review.
	if skills[0].Name != "alpha-helper" || skills[1].Name != "manual-only" || skills[2].Name != "review" {
		t.Fatalf("unexpected skill order: %+v", skills)
	}
	if skills[2].Scope != SkillScopeWorkspace || skills[2].Description != "Workspace review skill." {
		t.Fatalf("workspace should override user skill on collision: %+v", skills[2])
	}

	// Tier-1 index omits disable-model-invocation and omits full bodies.
	index := catalog.FormatPromptIndex()
	if !strings.Contains(index, "alpha-helper: Global alpha helper.") || !strings.Contains(index, "review: Workspace review skill.") {
		t.Fatalf("missing expected entries in Tier-1 index:\n%s", index)
	}
	if strings.Contains(index, "manual-only") || strings.Contains(index, "Workspace body.") {
		t.Fatalf("Tier-1 index leaked manual-only or body:\n%s", index)
	}
}

func TestLoadSkillToolContainmentAndPromptExpansion(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()

	writeFile(t, filepath.Join(userHome, ".agents", "skills", "my-skill", "SKILL.md"),
		"---\nname: my-skill\ndescription: User skill with references.\n---\n\nFollow these steps.")
	writeFile(t, filepath.Join(userHome, ".agents", "skills", "my-skill", "references", "guide.md"),
		"Reference guide content.")
	writeFile(t, filepath.Join(userHome, "secret.txt"), "HOME_SECRET")

	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})
	loadTool, err := NewLoadSkillTool(catalog)
	if err != nil {
		t.Fatalf("NewLoadSkillTool: %v", err)
	}
	if !loadTool.Spec().Annotations.ReadOnly {
		t.Fatal("load_skill must be marked ReadOnly")
	}

	// Load SKILL.md body
	res, err := loadTool.Execute(context.Background(), tool.Call{
		ID:        "1",
		Name:      "load_skill",
		Arguments: json.RawMessage(`{"name":"my-skill"}`),
	})
	if err != nil {
		t.Fatalf("load SKILL.md: %v", err)
	}
	if !strings.Contains(res.Text(), "Follow these steps.") {
		t.Fatalf("unexpected SKILL.md output: %s", res.Text())
	}

	// Load references/guide.md
	res, err = loadTool.Execute(context.Background(), tool.Call{
		ID:        "2",
		Name:      "load_skill",
		Arguments: json.RawMessage(`{"name":"my-skill","resource":"references/guide.md"}`),
	})
	if err != nil {
		t.Fatalf("load reference: %v", err)
	}
	if !strings.Contains(res.Text(), "Reference guide content.") {
		t.Fatalf("unexpected reference output: %s", res.Text())
	}

	// Reject traversal outside skill directory
	if _, err := loadTool.Execute(context.Background(), tool.Call{
		ID:        "3",
		Name:      "load_skill",
		Arguments: json.RawMessage(`{"name":"my-skill","resource":"../../../secret.txt"}`),
	}); err == nil {
		t.Fatal("expected traversal to fail closed")
	}

	// Reject non-references/assets path (e.g. scripts/)
	if _, err := loadTool.Execute(context.Background(), tool.Call{
		ID:        "4",
		Name:      "load_skill",
		Arguments: json.RawMessage(`{"name":"my-skill","resource":"scripts/run.sh"}`),
	}); err == nil {
		t.Fatal("expected scripts/ access to fail closed")
	}

	// Explicit $skill expansion vs unrecognized $unknown passthrough
	expanded, matched := ExpandSkillPrompt("$my-skill please check and ignore $unknown", catalog)
	if len(matched) != 1 || matched[0] != "my-skill" {
		t.Fatalf("matched = %v, want [my-skill]", matched)
	}
	if !strings.Contains(expanded, `<skill name="my-skill">`) || !strings.Contains(expanded, "Follow these steps.") {
		t.Fatalf("expanded missing skill body:\n%s", expanded)
	}
	untouched, none := ExpandSkillPrompt("$unknown please check", catalog)
	if len(none) != 0 || untouched != "$unknown please check" {
		t.Fatalf("unrecognized $token was modified: %q (%v)", untouched, none)
	}
}

func TestSkillCatalogLookupMutationIsolation(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()

	writeFile(t, filepath.Join(ws, ".agents", "skills", "review", "SKILL.md"),
		"---\nname: review\ndescription: Review code.\nmetadata:\n  author: team\n  tier: core\nallowed-tools: read_file grep\n---\n\nBody.")

	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})
	got, ok := catalog.Lookup("review")
	if !ok {
		t.Fatal("Lookup(review) = false, want true")
	}

	got.AllowedTools[0] = "mutated_tool"
	got.AllowedTools = append(got.AllowedTools, "extra_tool")
	got.Metadata["author"] = "corrupted"
	got.Metadata["injected"] = "yes"

	again, ok := catalog.Lookup("review")
	if !ok {
		t.Fatal("second Lookup(review) = false, want true")
	}
	if len(again.AllowedTools) != 2 || again.AllowedTools[0] != "read_file" || again.AllowedTools[1] != "grep" {
		t.Fatalf("Lookup AllowedTools mutated: %v", again.AllowedTools)
	}
	if again.Metadata["author"] != "team" || again.Metadata["injected"] != "" {
		t.Fatalf("Lookup Metadata mutated: %v", again.Metadata)
	}

	var nilCatalog *SkillCatalog
	if _, ok := nilCatalog.Lookup("review"); ok {
		t.Fatal("nil catalog Lookup returned true")
	}
}

func TestSkillFrontmatterEdgeCases(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()

	// Block scalars (|, |-, >, >-), YAML list allowed-tools, and quoted scalars with escapes.
	writeFile(t, filepath.Join(ws, ".agents", "skills", "literal-pipe", "SKILL.md"),
		"---\nname: \"literal-pipe\"\ndescription: |\n  Line one.\n  Line two.\nlicense: 'Apache''s 2.0'\ncompatibility: >-\n  Requires Go\n  and git.\nmetadata:\n  note: \"quoted \\\"value\\\"\"\nallowed-tools:\n  - read_file\n  - \"execute_command\"\n  - 'grep'\ndisable-model-invocation: false\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "literal-strip", "SKILL.md"),
		"---\nname: literal-strip\ndescription: |-\n  Stripped line one.\n  Stripped line two.\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "folded-block", "SKILL.md"),
		"---\nname: folded-block\ndescription: >\n  Folded part one\n  and part two.\n---\n\nBody.")

	// Invalid frontmatter entries that must be skipped.
	writeFile(t, filepath.Join(ws, ".agents", "skills", "dup-name", "SKILL.md"),
		"---\nname: dup-name\nname: dup-name\ndescription: Duplicate name.\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "dup-desc", "SKILL.md"),
		"---\nname: dup-desc\ndescription: First.\ndescription: Second.\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "overlong-desc", "SKILL.md"),
		"---\nname: overlong-desc\ndescription: "+strings.Repeat("a", maxSkillDescriptionChars+1)+"\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "overlong-compat", "SKILL.md"),
		"---\nname: overlong-compat\ndescription: Valid desc.\ncompatibility: "+strings.Repeat("b", maxSkillCompatibilityChars+1)+"\n---\n\nBody.")
	writeFile(t, filepath.Join(ws, ".agents", "skills", "bad-disable", "SKILL.md"),
		"---\nname: bad-disable\ndescription: Invalid bool.\ndisable-model-invocation: maybe\n---\n\nBody.")

	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})
	if got := len(catalog.Skills()); got != 3 {
		t.Fatalf("discovered %d skills (%+v), want 3 valid skills", got, catalog.Skills())
	}

	pipeSkill, ok := catalog.Lookup("literal-pipe")
	if !ok {
		t.Fatal("missing literal-pipe")
	}
	if pipeSkill.Description != "Line one.\nLine two." {
		t.Errorf("literal | description = %q", pipeSkill.Description)
	}
	if pipeSkill.License != "Apache's 2.0" {
		t.Errorf("single-quoted license = %q", pipeSkill.License)
	}
	if pipeSkill.Compatibility != "Requires Go and git." {
		t.Errorf("folded >- compatibility = %q", pipeSkill.Compatibility)
	}
	if pipeSkill.Metadata["note"] != `quoted "value"` {
		t.Errorf("escaped metadata note = %q", pipeSkill.Metadata["note"])
	}
	wantTools := []string{"read_file", "execute_command", "grep"}
	if len(pipeSkill.AllowedTools) != len(wantTools) || pipeSkill.AllowedTools[0] != wantTools[0] ||
		pipeSkill.AllowedTools[1] != wantTools[1] || pipeSkill.AllowedTools[2] != wantTools[2] {
		t.Errorf("YAML list AllowedTools = %v, want %v", pipeSkill.AllowedTools, wantTools)
	}
	if pipeSkill.DisableModelInvocation {
		t.Error("DisableModelInvocation = true, want false")
	}

	stripSkill, ok := catalog.Lookup("literal-strip")
	if !ok || stripSkill.Description != "Stripped line one.\nStripped line two." {
		t.Errorf("literal |- skill = %+v, ok=%v", stripSkill, ok)
	}
	foldedSkill, ok := catalog.Lookup("folded-block")
	if !ok || foldedSkill.Description != "Folded part one and part two." {
		t.Errorf("folded > skill = %+v, ok=%v", foldedSkill, ok)
	}
	for _, rejected := range []string{"dup-name", "dup-desc", "overlong-desc", "overlong-compat", "bad-disable"} {
		if _, found := catalog.Lookup(rejected); found {
			t.Errorf("invalid skill %q was unexpectedly loaded", rejected)
		}
	}
}

func TestLoadSkillEdgeCases(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()
	outside := t.TempDir()

	skillDir := filepath.Join(ws, ".agents", "skills", "helper")
	writeFile(t, filepath.Join(skillDir, "SKILL.md"),
		"---\nname: helper\ndescription: Helper skill.\n---\n\nHelper body.")
	writeFile(t, filepath.Join(skillDir, "assets", "template.txt"), "Asset template text.")
	writeFile(t, filepath.Join(outside, "leak.txt"), "OUTSIDE_SECRET")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatalf("mkdir references: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "leak.txt"), filepath.Join(skillDir, "references", "escape.txt")); err != nil {
		t.Fatalf("symlink references/escape.txt: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "leak.txt"), filepath.Join(skillDir, "assets", "escape.txt")); err != nil {
		t.Fatalf("symlink assets/escape.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "assets", "binary.bin"), []byte{0xff, 0xfe, 0x00}, 0o600); err != nil {
		t.Fatalf("write non-utf8 asset: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "huge.txt"), []byte(strings.Repeat("x", maxSkillFileBytes+1)), 0o600); err != nil {
		t.Fatalf("write oversized ref: %v", err)
	}

	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})

	asset, err := catalog.LoadSkill("helper", "assets/template.txt")
	if err != nil {
		t.Fatalf("LoadSkill assets/template.txt: %v", err)
	}
	if asset.Resource != "assets/template.txt" || asset.Content != "Asset template text." {
		t.Fatalf("unexpected asset: %+v", asset)
	}

	for _, tc := range []struct {
		name     string
		catalog  *SkillCatalog
		skill    string
		resource string
	}{
		{name: "nil catalog", catalog: nil, skill: "helper", resource: ""},
		{name: "unknown skill", catalog: catalog, skill: "missing", resource: ""},
		{name: "escaping symlink in references", catalog: catalog, skill: "helper", resource: "references/escape.txt"},
		{name: "escaping symlink in assets", catalog: catalog, skill: "helper", resource: "assets/escape.txt"},
		{name: "non-utf8 file", catalog: catalog, skill: "helper", resource: "assets/binary.bin"},
		{name: "oversized file", catalog: catalog, skill: "helper", resource: "references/huge.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.catalog.LoadSkill(tc.skill, tc.resource); err == nil {
				t.Fatalf("LoadSkill(%q, %q) succeeded, want error", tc.skill, tc.resource)
			}
		})
	}
}

func TestExpandSkillPromptEdgeCases(t *testing.T) {
	ws := t.TempDir()
	userHome := t.TempDir()

	writeFile(t, filepath.Join(ws, ".agents", "skills", "skill", "SKILL.md"),
		"---\nname: skill\ndescription: Demo skill.\n---\n\nSkill steps.")
	catalog := DiscoverSkills(SkillsConfig{Cwd: ws, UserHome: userHome})

	// Punctuation boundaries match ($skill inside parentheses/punctuation).
	expanded, matched := ExpandSkillPrompt("Please run ($skill), then summarize.", catalog)
	if len(matched) != 1 || matched[0] != "skill" {
		t.Fatalf("punctuation matched = %v, want [skill]", matched)
	}
	if !strings.Contains(expanded, `<skill name="skill">`) {
		t.Fatalf("expanded missing skill block:\n%s", expanded)
	}

	// Non-match prefix $skill_extra must not match $skill.
	untouched, matched := ExpandSkillPrompt("Use $skill_extra and foo$skill here.", catalog)
	if len(matched) != 0 || untouched != "Use $skill_extra and foo$skill here." {
		t.Fatalf("non-match prefix expanded unexpectedly: matched=%v text=%q", matched, untouched)
	}

	// Duplicate $skill $skill expands only once.
	deduped, matched := ExpandSkillPrompt("$skill and again $skill!", catalog)
	if len(matched) != 1 || matched[0] != "skill" {
		t.Fatalf("duplicate matched = %v, want single [skill]", matched)
	}
	if count := strings.Count(deduped, `<skill name="skill">`); count != 1 {
		t.Fatalf("skill block count = %d, want 1", count)
	}

	// Nil catalog returns prompt untouched.
	nilExpanded, nilMatched := ExpandSkillPrompt("$skill run", nil)
	if nilMatched != nil || nilExpanded != "$skill run" {
		t.Fatalf("nil catalog = (%q, %v), want untouched", nilExpanded, nilMatched)
	}
}

func TestScopedInstructionsTrackerEdgeCases(t *testing.T) {
	repoRoot := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	writeFile(t, filepath.Join(repoRoot, "AGENTS.md"), "ROOT_RULES")
	writeFile(t, filepath.Join(repoRoot, "pkg", "AGENTS.md"), "PKG_RULES")
	writeFile(t, filepath.Join(repoRoot, "other", "AGENTS.md"), "OTHER_RULES")
	writeFile(t, filepath.Join(outside, "escape.md"), "ESCAPED_SCOPED_RULES")
	if err := os.MkdirAll(filepath.Join(repoRoot, "badlink"), 0o755); err != nil {
		t.Fatalf("mkdir badlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "escape.md"), filepath.Join(repoRoot, "badlink", "AGENTS.md")); err != nil {
		t.Fatalf("symlink badlink/AGENTS.md: %v", err)
	}

	// Nil tracker is a safe no-op.
	var nilTracker *ScopedInstructionsTracker
	if got := nilTracker.ForFile("pkg/newdir/missing.go"); got != "" {
		t.Fatalf("nil tracker ForFile = %q, want empty", got)
	}

	// Non-existent target file inside a brand-new subdirectory still loads ancestor pkg/AGENTS.md.
	bundle := LoadStartupInstructions(InstructionsConfig{
		Cwd:      repoRoot,
		UserHome: t.TempDir(),
	})
	tracker := bundle.NewScopedTracker()
	got := tracker.ForFile("pkg/newsub/deep/future.go")
	if !strings.Contains(got, "PKG_RULES") {
		t.Fatalf("non-existent nested target ForFile = %q, want PKG_RULES", got)
	}

	// Escaping symlink AGENTS.md must be ignored.
	if escaped := tracker.ForFile("badlink/file.go"); strings.Contains(escaped, "ESCAPED_SCOPED_RULES") || escaped != "" {
		t.Fatalf("escaping symlink was loaded: %q", escaped)
	}

	// Combined byte-budget exhaustion stops lazy loading once startup exhausts MaxBytes.
	tightBundle := LoadStartupInstructions(InstructionsConfig{
		Cwd:      repoRoot,
		UserHome: t.TempDir(),
		MaxBytes: len("ROOT_RULES"),
	})
	tightTracker := tightBundle.NewScopedTracker()
	if exhausted := tightTracker.ForFile("other/file.go"); exhausted != "" {
		t.Fatalf("exhausted budget ForFile = %q, want empty", exhausted)
	}
}
