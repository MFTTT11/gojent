package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ijaidev/gojent/codjent/internal/provider/presets"
)

type presetChoice struct {
	custom bool
	preset presets.Preset
}

func (m *Model) openPresetPicker() {
	m.mode = viewPresetPicker
	m.presetFilter.SetValue("")
	m.presetFilter.Focus()
	m.presetCursor = 0
	m.presetOffset = 0
	m.syncInputWidths()
	m.clearNotice()
}

func (m *Model) filteredPresets() []presetChoice {
	query := strings.ToLower(strings.TrimSpace(m.presetFilter.Value()))
	choices := make([]presetChoice, 0, len(m.presetCatalog.Providers)+1)
	for index := range m.presetCatalog.Providers {
		p := m.presetCatalog.Providers[index]
		if query != "" {
			haystack := strings.ToLower(p.ID + " " + p.Name + " " + string(p.Format) + " " + p.BaseURL)
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		choices = append(choices, presetChoice{preset: p})
	}
	customHaystack := "custom provider manual endpoint"
	if query == "" || strings.Contains(customHaystack, query) {
		choices = append(choices, presetChoice{custom: true})
	}
	return choices
}

func (m *Model) updatePresetPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	choices := m.filteredPresets()

	switch msg.String() {
	case "esc":
		m.presetFilter.Blur()
		m.mode = viewDashboard
		return m, nil
	case "up":
		if m.presetCursor > 0 {
			m.presetCursor--
			m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), m.presetPageSize())
		}
		return m, nil
	case "down":
		if m.presetCursor < len(choices)-1 {
			m.presetCursor++
			m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), m.presetPageSize())
		}
		return m, nil
	case "pgup":
		if m.presetCursor > 0 {
			m.presetCursor = max(0, m.presetCursor-m.presetPageSize())
			m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), m.presetPageSize())
		}
		return m, nil
	case "pgdown":
		if len(choices) > 0 {
			m.presetCursor = min(len(choices)-1, m.presetCursor+m.presetPageSize())
			m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), m.presetPageSize())
		}
		return m, nil
	case "enter":
		if len(choices) == 0 {
			return m, nil
		}
		if m.presetCursor >= len(choices) {
			m.presetCursor = len(choices) - 1
		}
		chosen := choices[m.presetCursor]
		m.presetFilter.Blur()
		if chosen.custom {
			m.openNewCustomForm()
		} else {
			m.openNewPresetForm(chosen.preset)
		}
		return m, nil
	case "ctrl+r":
		if !m.refreshing {
			cmd := m.triggerCatalogRefresh()
			return m, cmd
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.presetFilter, cmd = m.presetFilter.Update(msg)
	updatedChoices := m.filteredPresets()
	if m.presetCursor >= len(updatedChoices) {
		m.presetCursor = max(0, len(updatedChoices)-1)
	}
	m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(updatedChoices), m.presetPageSize())
	return m, cmd
}

func (m *Model) presetKeyBar(cw int) string {
	return m.styles.renderKeyBar(cw, []keyHint{
		{key: "type", label: "filter"},
		{key: "↑/↓", label: "move"},
		{key: "Enter", label: "select"},
		{key: "Ctrl+R", label: "refresh catalog"},
		{key: "Esc", label: "back"},
	})
}

func (m *Model) presetPageSize() int {
	cw := m.contentWidth()
	keyRows := lipgloss.Height(m.presetKeyBar(cw))
	// Non-row chrome: root pad + breadcrumb + notice + panel chrome +
	// section/search/blank/table-header (4) + scrollbar (2) + footer gap + key bar.
	chrome := 2 + 3 + m.noticeRows() + 4 + 4 + 2 + 1 + keyRows
	if m.isCompact() {
		chrome = 0 + 2 + m.noticeRows() + 2 + 4 + 2 + 0 + keyRows
	}
	return m.listPageSize(chrome, 16)
}

func (m *Model) viewPresetPicker() string {
	var b strings.Builder
	cw := m.contentWidth()

	b.WriteString(m.renderBreadcrumbHeader([]string{"Providers", "Add Provider"}, m.catalogStatusLabel()))
	b.WriteString(m.renderNotice())

	choices := m.filteredPresets()
	if m.presetCursor >= len(choices) && len(choices) > 0 {
		m.presetCursor = len(choices) - 1
	}

	if m.isWide() {
		leftW, rightW := m.splitWidths()
		leftBody := m.renderPresetListBody(leftW, choices)
		var rightBody string
		if len(choices) > 0 {
			rightBody = m.renderPresetInspectorBody(rightW, choices[m.presetCursor])
		} else {
			rightBody = m.styles.muted.Render("No preset selected.")
		}
		b.WriteString(m.styles.joinSplitPanels(leftBody, leftW, rightBody, rightW))
	} else {
		b.WriteString(m.panelStyle().Width(cw - 2).Render(m.renderPresetListBody(cw, choices)))
	}

	b.WriteString(m.footerGap())
	b.WriteString(m.presetKeyBar(cw))
	return b.String()
}

func (m *Model) renderPresetListBody(outerW int, choices []presetChoice) string {
	innerW := panelInnerWidth(outerW)
	var content strings.Builder

	countLabel := fmt.Sprintf("%d options", len(choices))
	content.WriteString(m.styles.renderSectionBar("Choose Provider Preset", countLabel, innerW) + "\n")
	searchLine := m.styles.inputBoxFocus.Width(innerW).Render(m.styles.accent.Render("⌕ ") + m.presetFilter.View())
	content.WriteString(searchLine + "\n\n")

	pageSize := m.presetPageSize()
	if len(choices) == 0 {
		content.WriteString(m.styles.muted.Render("No presets match your filter. Clear search or try 'custom'."))
	} else {
		m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), pageSize)
		end := min(len(choices), m.presetOffset+pageSize)

		nameW := 25
		fmtW := 18
		if innerW < 64 {
			nameW = 20
			fmtW = 17
		}
		metaW := max(8, innerW-2-2-nameW-2-fmtW-2)

		hdr := "  " +
			"  " +
			padRightPlain("PROVIDER", nameW) + "  " +
			padRightPlain("FORMAT", fmtW) + "  " +
			padRightPlain("MODELS", metaW)
		content.WriteString(m.styles.tableHeader.Render(truncatePlain(hdr, innerW)) + "\n")

		for index := m.presetOffset; index < end; index++ {
			choice := &choices[index]
			selected := index == m.presetCursor
			content.WriteString(m.renderPresetRow(choice, selected, innerW, nameW, fmtW, metaW) + "\n")
		}
		if scroll := renderScrollBar(m.presetOffset, pageSize, len(choices)); scroll != "" {
			content.WriteString("\n" + m.styles.muted.Render(scroll))
		}
	}

	return strings.TrimRight(content.String(), "\n")
}

func (m *Model) renderPresetRow(choice *presetChoice, selected bool, innerW, nameW, fmtW, metaW int) string {
	nameStyle := m.styles.normal
	if selected {
		nameStyle = m.styles.strong
	}
	if choice.custom {
		return m.styles.renderSelectableRow(innerW, selected,
			rowSeg{text: "+ ", style: m.styles.accent},
			rowSeg{text: padRightPlain("Custom Provider", nameW) + "  ", style: nameStyle},
			rowSeg{text: padRightPlain("manual", fmtW) + "  ", style: m.styles.muted},
			rowSeg{text: truncatePlain("any endpoint", metaW), style: m.styles.subtle},
		)
	}

	p := &choice.preset
	icon := "◆ "
	iconStyle := m.styles.badgeInfo
	modelSummary := fmt.Sprintf("%d/%d", len(p.RecommendedModels()), len(p.Models))
	if p.Local {
		icon = "◇ "
		iconStyle = m.styles.badgeWarn
		modelSummary = "local"
	}
	if envName := p.DetectedEnvVar(); envName != "" {
		modelSummary += " · $" + envName
	}
	metaStyle := m.styles.muted
	if p.DetectedEnvVar() != "" {
		metaStyle = m.styles.badgeOK
	}

	return m.styles.renderSelectableRow(innerW, selected,
		rowSeg{text: icon, style: iconStyle},
		rowSeg{text: padRightPlain(p.Name, nameW) + "  ", style: nameStyle},
		rowSeg{text: padRightPlain(string(p.Format), fmtW) + "  ", style: m.styles.muted},
		rowSeg{text: truncatePlain(modelSummary, metaW), style: metaStyle},
	)
}

func (m *Model) renderPresetInspectorBody(outerW int, choice presetChoice) string {
	innerW := panelInnerWidth(outerW)
	var b strings.Builder

	if choice.custom {
		b.WriteString(m.styles.strong.Render("Custom Provider") + "\n")
		b.WriteString(m.styles.renderRule(innerW) + "\n\n")
		b.WriteString(m.styles.muted.Render("Connect any OpenAI-compatible, Anthropic, or Google endpoint.") + "\n\n")
		b.WriteString(m.styles.normal.Render("• Choose wire format & base URL") + "\n")
		b.WriteString(m.styles.normal.Render("• Probe /models live (Ctrl+F)") + "\n")
		b.WriteString(m.styles.normal.Render("• Or type model IDs manually") + "\n")
		b.WriteString(m.styles.normal.Render("• Add static/dynamic headers"))
		return b.String()
	}

	p := &choice.preset
	kindPill := m.styles.pill.Render("cloud")
	if p.Local {
		kindPill = m.styles.pillWarn.Render("local")
	}
	titleW := max(8, innerW-lipgloss.Width(kindPill)-1)
	title := m.styles.strong.Render(truncatePlain(p.Name, titleW))
	gap := max(1, innerW-lipgloss.Width(title)-lipgloss.Width(kindPill))
	b.WriteString(title + strings.Repeat(" ", gap) + kindPill + "\n")
	b.WriteString(m.styles.renderRule(innerW) + "\n")

	const kw = 9
	b.WriteString(m.styles.renderKV("Format", string(p.Format), kw, innerW) + "\n")
	b.WriteString(m.styles.renderKV("Endpoint", p.BaseURL, kw, innerW) + "\n")
	if envName := p.DetectedEnvVar(); envName != "" {
		b.WriteString(m.styles.muted.Render(padRightPlain("Env Var", kw)) + " " + m.styles.badgeOK.Render("$"+envName+" detected") + "\n")
	}
	if len(p.Headers) > 0 {
		b.WriteString(m.styles.renderKV("Headers", fmt.Sprintf("%d prebuilt", len(p.Headers)), kw, innerW) + "\n")
	}

	b.WriteString("\n" + m.styles.renderRule(innerW) + "\n")
	if p.Local {
		b.WriteString(m.styles.section.Render("Live Discovery") + "\n")
		b.WriteString(m.styles.muted.Render("Local server models are probed on demand with Ctrl+F or added manually."))
	} else {
		recs := p.RecommendedModels()
		b.WriteString(m.styles.section.Render(fmt.Sprintf("Pre-selected Models (%d of %d)", len(recs), len(p.Models))) + "\n")
		maxShow := 7
		for i, rm := range recs {
			if i >= maxShow {
				b.WriteString(m.styles.subtle.Render(fmt.Sprintf("  +%d more pre-selected", len(recs)-maxShow)) + "\n")
				break
			}
			prefix := "· "
			st := m.styles.muted
			if rm.ID == p.DefaultModel {
				prefix = "★ "
				st = m.styles.badgeStar
			}
			b.WriteString(st.Render(prefix) + m.styles.normal.Render(truncatePlain(rm.ID, innerW-2)) + "\n")
		}
	}

	return strings.TrimRight(b.String(), "\n")
}
