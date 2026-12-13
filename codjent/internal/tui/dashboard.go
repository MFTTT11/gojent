package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ijaidev/gojent/codjent/internal/provider"
)

func (m *Model) updateDashboard(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.confirmDelete {
		switch msg.String() {
		case "y", "Y", "enter":
			target := m.deleteTarget
			m.confirmDelete = false
			m.deleteTarget = provider.Config{}
			if err := m.catalog.Delete(m.ctx, target.ID); err != nil {
				m.setNotice(noticeErr, fmt.Sprintf("Cannot delete %q: %v", target.Name, err))
				return m, nil
			}
			m.reloadConfigs()
			m.setNotice(noticeOK, fmt.Sprintf("Deleted provider %q.", target.Name))
			return m, nil
		case "n", "N", "esc":
			m.confirmDelete = false
			m.deleteTarget = provider.Config{}
			m.clearNotice()
			return m, nil
		}
		return m, nil
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
		}
	case "down", "j":
		if m.cursor < len(m.configs)-1 {
			m.cursor++
			m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
		}
	case "pgup":
		if m.cursor > 0 {
			m.cursor = max(0, m.cursor-m.dashboardPageSize())
			m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
		}
	case "pgdown":
		if len(m.configs) > 0 {
			m.cursor = min(len(m.configs)-1, m.cursor+m.dashboardPageSize())
			m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
		}
	case "home", "g":
		m.cursor = 0
		m.offset = 0
	case "end", "G":
		if len(m.configs) > 0 {
			m.cursor = len(m.configs) - 1
			m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
		}
	case "a":
		m.openPresetPicker()
	case "c":
		m.openNewCustomForm()
	case "enter", "e":
		if len(m.configs) > 0 {
			m.openEditForm(m.configs[m.cursor])
		}
	case "m":
		if len(m.configs) > 0 {
			m.openEditForm(m.configs[m.cursor])
			m.openModelPicker()
		}
	case "t", " ":
		if len(m.configs) > 0 {
			m.toggleSelectedDisabled()
		}
	case "d", "x":
		if len(m.configs) > 0 {
			m.confirmDelete = true
			m.deleteTarget = m.configs[m.cursor]
			m.clearNotice()
		}
	case "r":
		if !m.refreshing {
			cmd := m.triggerCatalogRefresh()
			return m, cmd
		}
	case "M", "tab":
		if m.mcpStore != nil {
			m.openMCPView()
		}
	}
	return m, nil
}

func (m *Model) toggleSelectedDisabled() {
	cfg := m.configs[m.cursor]
	wantDisabled := !cfg.Disabled
	wasInUse := m.inUse[cfg.ID]
	if _, err := m.catalog.SetDisabled(m.ctx, cfg.ID, wantDisabled); err != nil {
		m.setNotice(noticeErr, fmt.Sprintf("Update failed: %v", err))
		return
	}
	m.reloadConfigs()
	if wantDisabled {
		if wasInUse {
			m.setNotice(noticeOK, fmt.Sprintf("Disabled provider %q (hidden from ACP; existing threads will need another model if resumed).", cfg.Name))
		} else {
			m.setNotice(noticeOK, fmt.Sprintf("Disabled provider %q (hidden from ACP).", cfg.Name))
		}
	} else {
		m.setNotice(noticeOK, fmt.Sprintf("Enabled provider %q (available in ACP).", cfg.Name))
	}
}

func (m *Model) viewDashboard() string {
	var b strings.Builder
	cw := m.contentWidth()

	b.WriteString(m.renderTopNavBar(viewDashboard, m.catalogStatusLabel()))
	b.WriteString(m.renderNotice())

	if m.confirmDelete {
		b.WriteString(m.viewDeleteProviderModal(cw))
		return b.String()
	}

	if len(m.configs) == 0 {
		b.WriteString(m.viewEmptyDashboard(cw))
		b.WriteString(m.footerGap())
		hints := []keyHint{
			{key: "a", label: "add preset"},
			{key: "c", label: "custom provider"},
			{key: "r", label: "refresh catalog"},
		}
		if m.mcpStore != nil {
			hints = append(hints, keyHint{key: "Tab/M", label: "mcp servers"})
		}
		hints = append(hints, keyHint{key: "q", label: "quit"})
		b.WriteString(m.styles.renderKeyBar(cw, hints))
		return b.String()
	}

	if m.isWide() {
		leftW, rightW := m.splitWidths()
		leftBody := m.renderProviderListBody(leftW)
		rightBody := m.renderProviderInspectorBody(rightW, m.configs[m.cursor])
		b.WriteString(m.styles.joinSplitPanels(leftBody, leftW, rightBody, rightW))
	} else {
		b.WriteString(m.panelStyle().Width(cw - 2).Render(m.renderProviderListBody(cw)))
		b.WriteString("\n")
		b.WriteString(m.renderCompactProviderStrip(cw, m.configs[m.cursor]))
	}

	b.WriteString(m.footerGap())
	b.WriteString(m.dashboardKeyBar(cw))
	return b.String()
}

func (m *Model) dashboardKeyBar(cw int) string {
	hints := []keyHint{
		{key: "↑/↓", label: "nav"},
		{key: "a", label: "preset"},
		{key: "c", label: "custom"},
		{key: "Enter", label: "edit"},
		{key: "m", label: "models"},
		{key: "t", label: "toggle"},
		{key: "d", label: "delete"},
		{key: "r", label: "refresh"},
	}
	if m.mcpStore != nil {
		hints = append(hints, keyHint{key: "Tab/M", label: "mcp"})
	}
	hints = append(hints, keyHint{key: "q", label: "quit"})
	return m.styles.renderKeyBar(cw, hints)
}

func (m *Model) viewEmptyDashboard(cw int) string {
	innerW := panelInnerWidth(cw)
	var card strings.Builder
	card.WriteString(m.styles.strong.Render("No providers configured yet") + "\n")
	card.WriteString(m.styles.muted.Render(truncatePlain("Configure one or more LLM providers locally in SQLite to expose them immediately over ACP.", innerW)) + "\n\n")
	card.WriteString(m.styles.renderRule(innerW) + "\n\n")

	step1 := m.styles.pillActive.Render("1") + "  " + m.styles.strong.Render("Pick a preset") + " " + m.styles.muted.Render(fmt.Sprintf("(%d built-in: OpenAI, Anthropic, Google, OpenRouter, Ollama…)", len(m.presetCatalog.Providers)))
	step2 := m.styles.pill.Render("2") + "  " + m.styles.strong.Render("Paste API key") + " " + m.styles.muted.Render("(write-only, masked, never echoed in JSON or logs)")
	step3 := m.styles.pill.Render("3") + "  " + m.styles.strong.Render("Save with Ctrl+S") + " " + m.styles.muted.Render("(live-synced to running ACP sessions)")

	card.WriteString(step1 + "\n")
	card.WriteString(step2 + "\n")
	card.WriteString(step3 + "\n\n")

	actions := m.styles.keyCap.Render("a") + " " + m.styles.strong.Render("Add from Preset") + "    " +
		m.styles.keyCap.Render("c") + " " + m.styles.strong.Render("Add Custom Endpoint")
	card.WriteString(actions)

	return m.panelStyle().Width(cw - 2).Render(card.String())
}

func (m *Model) viewDeleteProviderModal(cw int) string {
	modalW := min(cw, 74)
	innerW := panelInnerWidth(modalW)

	var body strings.Builder
	body.WriteString(m.styles.danger.Render(fmt.Sprintf("⚠ Delete provider %q?", m.deleteTarget.Name)) + "\n\n")
	body.WriteString(m.styles.normal.Render("This permanently removes the provider configuration and stored API key.") + "\n")
	if m.inUse[m.deleteTarget.ID] {
		body.WriteString("\n")
		warnBox := lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(m.styles.warnColor).
			Foreground(m.styles.warnColor).
			PaddingLeft(1).
			Width(innerW).
			Render("Warning: referenced by existing threads — history stays readable, and resumed threads will need another model.")
		body.WriteString(warnBox + "\n")
	}
	body.WriteString("\n" + m.styles.renderRule(innerW) + "\n\n")
	body.WriteString(
		m.styles.pillDanger.Render("y / Enter · Confirm delete") + "   " +
			m.styles.pill.Render("n / Esc · Cancel"),
	)
	return m.styles.panelDanger.Width(modalW - 2).Render(body.String())
}

func (m *Model) renderProviderListBody(outerW int) string {
	innerW := panelInnerWidth(outerW)
	activeCount, totalModels := 0, 0
	for i := range m.configs {
		if !m.configs[i].Disabled && len(m.configs[i].Models) > 0 {
			activeCount++
		}
		totalModels += len(m.configs[i].Models)
	}
	summary := fmt.Sprintf("%d active · %d models", activeCount, totalModels)

	var list strings.Builder
	list.WriteString(m.styles.renderSectionBar(fmt.Sprintf("Configured Providers (%d)", len(m.configs)), summary, innerW) + "\n")
	list.WriteString(m.styles.renderRule(innerW) + "\n")

	// Column layout adapts to pane width.
	statusW := 11
	modelsW := 7
	nameW := 18
	if innerW < 64 {
		nameW = 16
	}
	defaultW := innerW - 2 - statusW - 1 - nameW - 2 - modelsW - 2
	if defaultW < 10 {
		defaultW = 10
		nameW = max(10, innerW-2-statusW-1-modelsW-2-defaultW-2)
	}

	hdr := "  " +
		padRightPlain("STATUS", statusW) + " " +
		padRightPlain("PROVIDER", nameW) + "  " +
		padRightPlain("MODELS", modelsW) + "  " +
		padRightPlain("DEFAULT MODEL", defaultW)
	list.WriteString(m.styles.tableHeader.Render(truncatePlain(hdr, innerW)) + "\n")

	pageSize := m.dashboardPageSize()
	m.offset = clampOffset(m.cursor, m.offset, len(m.configs), pageSize)
	end := min(len(m.configs), m.offset+pageSize)
	for index := m.offset; index < end; index++ {
		cfg := m.configs[index]
		list.WriteString(m.renderProviderRow(cfg, index == m.cursor, innerW, statusW, nameW, modelsW, defaultW) + "\n")
	}

	if scroll := renderScrollBar(m.offset, pageSize, len(m.configs)); scroll != "" {
		list.WriteString("\n" + m.styles.muted.Render(scroll))
	}

	return strings.TrimRight(list.String(), "\n")
}

func (m *Model) renderProviderRow(cfg provider.Config, selected bool, innerW, statusW, nameW, modelsW, defaultW int) string {
	var statusText string
	var statusStyle lipgloss.Style
	switch {
	case cfg.Disabled:
		statusText = "○ disabled"
		statusStyle = m.styles.badgeMuted
	case len(cfg.Models) == 0:
		statusText = "⚠ 0 models"
		statusStyle = m.styles.badgeWarn
	default:
		statusText = "● active"
		statusStyle = m.styles.badgeOK
	}

	nameStyle := m.styles.normal
	if selected {
		nameStyle = m.styles.strong
	}
	if cfg.Disabled {
		nameStyle = m.styles.muted
	}

	modelCount := fmt.Sprintf("%d", len(cfg.Models))
	if m.inUse[cfg.ID] {
		modelCount += " ·"
	}

	defaultText := "—"
	defaultStyle := m.styles.subtle
	if cfg.DefaultModel != "" {
		defaultText = "★ " + cfg.DefaultModel
		defaultStyle = m.styles.badgeStar
		if cfg.Disabled {
			defaultStyle = m.styles.muted
		}
	}

	return m.styles.renderSelectableRow(innerW, selected,
		rowSeg{text: padRightPlain(statusText, statusW) + " ", style: statusStyle},
		rowSeg{text: padRightPlain(cfg.Name, nameW) + "  ", style: nameStyle},
		rowSeg{text: padRightPlain(modelCount, modelsW) + "  ", style: m.styles.muted},
		rowSeg{text: truncatePlain(defaultText, defaultW), style: defaultStyle},
	)
}

func (m *Model) renderProviderInspectorBody(outerW int, cfg provider.Config) string {
	innerW := panelInnerWidth(outerW)
	var b strings.Builder

	// Title + status pill
	var pill string
	switch {
	case cfg.Disabled:
		pill = m.styles.pill.Render("○ disabled")
	case len(cfg.Models) == 0:
		pill = m.styles.pillWarn.Render("⚠ no models")
	default:
		pill = m.styles.pillOK.Render("● active")
	}
	titleW := max(8, innerW-lipgloss.Width(pill)-1)
	title := m.styles.strong.Render(truncatePlain(cfg.Name, titleW))
	gap := max(1, innerW-lipgloss.Width(title)-lipgloss.Width(pill))
	b.WriteString(title + strings.Repeat(" ", gap) + pill + "\n")
	b.WriteString(m.styles.renderRule(innerW) + "\n")

	// Core metadata key-values
	const kw = 8
	b.WriteString(m.styles.renderKV("ID", cfg.ID, kw, innerW) + "\n")
	b.WriteString(m.styles.renderKV("Format", string(cfg.Format), kw, innerW) + "\n")

	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = "(provider default)"
	} else {
		baseURL = compactURLDisplay(baseURL)
	}
	b.WriteString(m.styles.renderKV("Endpoint", baseURL, kw, innerW) + "\n")

	keyState := m.styles.muted.Render("○ not set")
	if cfg.APIKeySet {
		keyState = m.styles.badgeOK.Render("● configured") + " " + m.styles.subtle.Render("(write-only)")
	}
	b.WriteString(m.styles.muted.Render(padRightPlain("API Key", kw)) + " " + keyState + "\n")

	if len(cfg.Headers) == 0 {
		b.WriteString(m.styles.renderKV("Headers", "none", kw, innerW) + "\n")
	} else {
		names := make([]string, 0, len(cfg.Headers))
		for _, h := range cfg.Headers {
			tag := h.Name
			if headerIsMasked(h) {
				tag += " (secret)"
			} else if h.Dynamic {
				tag += " (dyn)"
			}
			names = append(names, tag)
		}
		b.WriteString(m.styles.renderKV("Headers", fmt.Sprintf("%d · %s", len(cfg.Headers), strings.Join(names, ", ")), kw, innerW) + "\n")
	}

	if m.inUse[cfg.ID] {
		b.WriteString("\n" + m.styles.pillWarn.Render("⚠ in use by existing threads") + "\n")
	}

	// Models preview
	b.WriteString("\n" + m.styles.renderRule(innerW) + "\n")
	b.WriteString(m.styles.section.Render(fmt.Sprintf("Enabled Models (%d)", len(cfg.Models))) + "\n")
	if len(cfg.Models) == 0 {
		b.WriteString(m.styles.muted.Render("No models enabled. Press m to pick or probe.") + "\n")
	} else {
		maxShow := 6
		shown := 0
		// Show default model first if present.
		if cfg.DefaultModel != "" {
			b.WriteString(m.styles.badgeStar.Render("★ ") + m.styles.strong.Render(truncatePlain(cfg.DefaultModel, innerW-2)) + "\n")
			shown++
		}
		for _, info := range cfg.Models {
			if info.ID == cfg.DefaultModel {
				continue
			}
			if shown >= maxShow {
				break
			}
			line := "· " + info.ID
			if len(info.ReasoningLevels) > 0 {
				line += "  " + formatModelReasoningSummary(info.ReasoningLevels)
			}
			b.WriteString(m.styles.muted.Render(truncatePlain(line, innerW)) + "\n")
			shown++
		}
		if len(cfg.Models) > shown {
			b.WriteString(m.styles.subtle.Render(truncatePlain(fmt.Sprintf("  +%d more · press m to manage", len(cfg.Models)-shown), innerW)) + "\n")
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m *Model) renderCompactProviderStrip(cw int, cfg provider.Config) string {
	keyText := "key: none"
	if cfg.APIKeySet {
		keyText = "key: set"
	}
	parts := []string{
		fmt.Sprintf("[%s]", cfg.Format),
		keyText,
		fmt.Sprintf("%d header(s)", len(cfg.Headers)),
	}
	if m.inUse[cfg.ID] {
		parts = append(parts, "in use")
	}
	if cfg.BaseURL != "" {
		parts = append(parts, cfg.BaseURL)
	}
	text := "Selected: " + cfg.Name + " · " + strings.Join(parts, " · ")
	return m.styles.metaPill.Width(cw).Render(truncatePlain(text, cw-2))
}

func (m *Model) dashboardPageSize() int {
	cw := m.contentWidth()
	keyRows := lipgloss.Height(m.dashboardKeyBar(cw))
	// Non-row vertical chrome: root pad + top bar + notice + panel chrome +
	// section/rule/header (3) + scrollbar (2) + compact strip (1 if narrow) +
	// footer gap + wrapped key bar.
	chrome := 2 + 3 + m.noticeRows() + 4 + 3 + 2 + 1 + keyRows
	if m.isCompact() {
		chrome = 0 + 2 + m.noticeRows() + 2 + 3 + 2 + 0 + keyRows
	}
	if !m.isWide() {
		chrome++ // compact selected-provider strip
	}
	return m.listPageSize(chrome, 16)
}

func shortDate(iso string) string {
	if len(iso) >= 10 {
		return iso[:10]
	}
	return iso
}
