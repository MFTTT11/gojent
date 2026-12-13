package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ijaidev/gojent/codjent/internal/provider"
	"github.com/ijaidev/gojent/codjent/internal/provider/presets"
)

type formField int

const (
	fieldName formField = iota
	fieldFormat
	fieldBaseURL
	fieldAPIKey
	fieldModels
	fieldHeaders
	fieldCount
)

type formState struct {
	editingID     string
	savedBaseURL  string
	savedFormat   provider.Format
	pendingReload bool
	apiKeySet     bool
	clearAPIKey   bool
	disabled      bool

	preset    *presets.Preset
	focus     formField
	formatIdx int

	nameInput    textinput.Model
	baseURLInput textinput.Model
	apiKeyInput  textinput.Model

	models            []provider.ModelInfo
	defaultModel      string
	headers           []provider.Header
	retainedHeaderSet map[string]bool
}

func newFormInputs() (nameInput, baseURLInput, apiKeyInput textinput.Model) {
	nameInput = textinput.New()
	nameInput.Placeholder = "e.g. OpenRouter, OpenAI, Ollama Local"
	nameInput.CharLimit = 80
	nameInput.Width = 52

	baseURLInput = textinput.New()
	baseURLInput.Placeholder = "https://api.openai.com/v1"
	baseURLInput.CharLimit = 0
	baseURLInput.Width = 52

	apiKeyInput = textinput.New()
	apiKeyInput.Placeholder = "paste API key (write-only, masked)"
	apiKeyInput.EchoMode = textinput.EchoPassword
	apiKeyInput.EchoCharacter = '•'
	apiKeyInput.CharLimit = 0
	apiKeyInput.Width = 52
	return nameInput, baseURLInput, apiKeyInput
}

func formatIndex(format provider.Format) int {
	for index, f := range provider.Formats() {
		if f == format {
			return index
		}
	}
	return 0
}

func (m *Model) openNewPresetForm(preset presets.Preset) {
	nameIn, baseIn, keyIn := newFormInputs()
	nameIn.SetValue(preset.Name)
	baseIn.SetValue(preset.BaseURL)
	if preset.Local {
		keyIn.Placeholder = "optional for local endpoints"
	} else if envName := preset.DetectedEnvVar(); envName != "" {
		keyIn.Placeholder = fmt.Sprintf("paste API key ($%s detected in env)", envName)
	}

	cloned := preset.Clone()
	defaults := cloned.RecommendedModels()
	defaultModel := cloned.DefaultModel
	if defaultModel == "" && len(defaults) > 0 {
		defaultModel = defaults[0].ID
	}

	defaultHeaders := slices.Clone(cloned.Headers)
	if defaultHeaders == nil {
		defaultHeaders = []provider.Header{}
	}

	m.invalidateDiscovery()
	m.form = formState{
		preset:       &cloned,
		focus:        fieldAPIKey,
		formatIdx:    formatIndex(cloned.Format),
		nameInput:    nameIn,
		baseURLInput: baseIn,
		apiKeyInput:  keyIn,
		models:       defaults,
		defaultModel: defaultModel,
		headers:      defaultHeaders,
	}
	if cloned.Local {
		m.form.focus = fieldModels
	}
	m.syncInputWidths()
	m.syncFormFocus()
	m.mode = viewProviderForm
	m.clearNotice()
}

func (m *Model) openNewCustomForm() {
	nameIn, baseIn, keyIn := newFormInputs()
	m.invalidateDiscovery()
	m.form = formState{
		focus:        fieldName,
		formatIdx:    formatIndex(provider.FormatOpenAICompletion),
		nameInput:    nameIn,
		baseURLInput: baseIn,
		apiKeyInput:  keyIn,
		models:       []provider.ModelInfo{},
		headers:      []provider.Header{},
	}
	m.syncInputWidths()
	m.syncFormFocus()
	m.mode = viewProviderForm
	m.clearNotice()
}

func (m *Model) openEditForm(cfg provider.Config) {
	nameIn, baseIn, keyIn := newFormInputs()
	nameIn.SetValue(cfg.Name)
	baseIn.SetValue(cfg.BaseURL)
	if cfg.APIKeySet {
		keyIn.Placeholder = "stored (leave blank to keep, Ctrl+K to clear)"
	}

	var matched *presets.Preset
	if p, ok := m.matchPresetForConfig(cfg); ok {
		matched = &p
	}

	retained := make(map[string]bool, len(cfg.Headers))
	for _, h := range cfg.Headers {
		retained[strings.ToLower(strings.TrimSpace(h.Name))] = true
	}

	m.invalidateDiscovery()
	m.form = formState{
		editingID:         cfg.ID,
		savedBaseURL:      cfg.BaseURL,
		savedFormat:       cfg.Format,
		apiKeySet:         cfg.APIKeySet,
		disabled:          cfg.Disabled,
		preset:            matched,
		focus:             fieldName,
		formatIdx:         formatIndex(cfg.Format),
		nameInput:         nameIn,
		baseURLInput:      baseIn,
		apiKeyInput:       keyIn,
		models:            provider.CloneModelInfos(cfg.Models),
		defaultModel:      cfg.DefaultModel,
		headers:           slices.Clone(cfg.Headers),
		retainedHeaderSet: retained,
	}
	m.syncInputWidths()
	m.syncFormFocus()
	m.mode = viewProviderForm
	m.clearNotice()
}

func (m *Model) syncFormFocus() {
	m.form.nameInput.Blur()
	m.form.baseURLInput.Blur()
	m.form.apiKeyInput.Blur()
	switch m.form.focus {
	case fieldName:
		m.form.nameInput.Focus()
	case fieldBaseURL:
		m.form.baseURLInput.Focus()
	case fieldAPIKey:
		m.form.apiKeyInput.Focus()
	}
}

func normalizeBaseURLForCompare(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// effectiveDiscoveryHeaders excludes retained headers from an existing saved
// provider if the operator edited the base URL without saving yet, preventing
// unsaved-destination header egress during live model discovery.
func (m *Model) effectiveDiscoveryHeaders() []provider.Header {
	savedBase := normalizeBaseURLForCompare(m.form.savedBaseURL)
	curBase := normalizeBaseURLForCompare(m.form.baseURLInput.Value())
	sameTarget := m.form.editingID == "" || (curBase == savedBase && m.currentFormat() == m.form.savedFormat)
	if sameTarget {
		return slices.Clone(m.form.headers)
	}
	filtered := make([]provider.Header, 0, len(m.form.headers))
	for _, h := range m.form.headers {
		if m.form.retainedHeaderSet != nil && m.form.retainedHeaderSet[strings.ToLower(strings.TrimSpace(h.Name))] {
			continue
		}
		filtered = append(filtered, h)
	}
	return filtered
}

func (m *Model) currentFormat() provider.Format {
	formats := provider.Formats()
	if m.form.formatIdx < 0 || m.form.formatIdx >= len(formats) {
		return formats[0]
	}
	return formats[m.form.formatIdx]
}

func (m *Model) updateProviderForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.invalidateDiscovery()
		m.mode = viewDashboard
		m.clearNotice()
		return m, nil
	case "ctrl+s":
		return m.saveProviderForm()
	case "tab", "down":
		m.form.focus = (m.form.focus + 1) % fieldCount
		m.syncFormFocus()
		return m, nil
	case "shift+tab", "up":
		m.form.focus = (m.form.focus - 1 + fieldCount) % fieldCount
		m.syncFormFocus()
		return m, nil
	case "ctrl+k":
		if m.form.apiKeySet {
			m.form.clearAPIKey = !m.form.clearAPIKey
			m.form.pendingReload = false
			if m.form.clearAPIKey {
				m.form.apiKeyInput.SetValue("")
			}
			return m, nil
		}
	case "ctrl+f":
		m.form.pendingReload = false
		m.openModelPicker()
		cmd := m.triggerModelDiscovery()
		return m, cmd
	}

	switch m.form.focus {
	case fieldName:
		if msg.String() == "enter" {
			m.form.focus = fieldFormat
			m.syncFormFocus()
			return m, nil
		}
		prev := m.form.nameInput.Value()
		var cmd tea.Cmd
		m.form.nameInput, cmd = m.form.nameInput.Update(msg)
		if m.form.nameInput.Value() != prev {
			m.form.pendingReload = false
		}
		return m, cmd
	case fieldFormat:
		formats := provider.Formats()
		switch msg.String() {
		case "left", "h":
			m.form.formatIdx = (m.form.formatIdx - 1 + len(formats)) % len(formats)
			m.form.pendingReload = false
		case "right", "l", " ":
			m.form.formatIdx = (m.form.formatIdx + 1) % len(formats)
			m.form.pendingReload = false
		case "enter":
			m.form.focus = fieldBaseURL
			m.syncFormFocus()
		}
		return m, nil
	case fieldBaseURL:
		if msg.String() == "enter" {
			m.form.focus = fieldAPIKey
			m.syncFormFocus()
			return m, nil
		}
		prev := m.form.baseURLInput.Value()
		var cmd tea.Cmd
		m.form.baseURLInput, cmd = m.form.baseURLInput.Update(msg)
		if m.form.baseURLInput.Value() != prev {
			m.form.pendingReload = false
		}
		return m, cmd
	case fieldAPIKey:
		if msg.String() == "enter" {
			m.form.focus = fieldModels
			m.syncFormFocus()
			return m, nil
		}
		prev := m.form.apiKeyInput.Value()
		var cmd tea.Cmd
		m.form.apiKeyInput, cmd = m.form.apiKeyInput.Update(msg)
		if m.form.apiKeyInput.Value() != prev {
			m.form.pendingReload = false
		}
		if strings.TrimSpace(m.form.apiKeyInput.Value()) != "" {
			m.form.clearAPIKey = false
		}
		return m, cmd
	case fieldModels:
		if msg.String() == "enter" || msg.String() == " " {
			m.form.pendingReload = false
			m.openModelPicker()
			return m, nil
		}
	case fieldHeaders:
		if msg.String() == "enter" || msg.String() == " " {
			m.form.pendingReload = false
			m.openHeadersEditor()
			return m, nil
		}
	}
	return m, nil
}

func (m *Model) saveProviderForm() (tea.Model, tea.Cmd) {
	if m.form.pendingReload && m.form.editingID != "" {
		if err := m.catalog.Reload(m.ctx); err != nil {
			m.setNotice(noticeErr, fmt.Sprintf("Provider saved, but catalog reload failed (press Ctrl+S to retry): %v", err))
			return m, nil
		}
		savedID := m.form.editingID
		m.form.pendingReload = false
		m.reloadConfigs()
		for index := range m.configs {
			if m.configs[index].ID == savedID {
				m.cursor = index
				break
			}
		}
		m.mode = viewDashboard
		m.setNotice(noticeOK, fmt.Sprintf("Saved provider %q.", strings.TrimSpace(m.form.nameInput.Value())))
		return m, nil
	}

	apiKey := strings.TrimSpace(m.form.apiKeyInput.Value())
	clearKey := m.form.clearAPIKey && apiKey == ""
	input := provider.ConfigInput{
		Name:         m.form.nameInput.Value(),
		Format:       m.currentFormat(),
		BaseURL:      m.form.baseURLInput.Value(),
		DefaultModel: m.form.defaultModel,
		Models:       provider.CloneModelInfos(m.form.models),
		Headers:      slices.Clone(m.form.headers),
		APIKey:       apiKey,
		ClearAPIKey:  clearKey,
	}

	creating := m.form.editingID == ""
	var (
		saved provider.Config
		err   error
	)
	if creating {
		saved, err = m.catalog.Create(m.ctx, input)
	} else {
		saved, err = m.catalog.Update(m.ctx, m.form.editingID, input)
	}
	if err != nil {
		if creating && saved.ID != "" {
			// Persistence committed before snapshot reload failed: retain the
			// committed ID so retrying reloads instead of creating a duplicate.
			m.form.editingID = saved.ID
			m.form.apiKeySet = saved.APIKeySet
			m.form.clearAPIKey = false
			m.form.apiKeyInput.SetValue("")
			m.form.pendingReload = true
			m.setNotice(noticeErr, fmt.Sprintf("Provider saved, but catalog reload failed (press Ctrl+S to retry): %v", err))
			return m, nil
		}
		m.setNotice(noticeErr, fmt.Sprintf("Cannot save provider: %v", err))
		return m, nil
	}

	m.reloadConfigs()
	for index := range m.configs {
		if m.configs[index].ID == saved.ID {
			m.cursor = index
			break
		}
	}
	m.mode = viewDashboard
	if creating {
		m.setNotice(noticeOK, fmt.Sprintf("Created provider %q with %d model(s).", saved.Name, len(saved.Models)))
	} else {
		m.setNotice(noticeOK, fmt.Sprintf("Updated provider %q (%d model(s)).", saved.Name, len(saved.Models)))
	}
	return m, nil
}

func (m *Model) viewProviderForm() string {
	var b strings.Builder
	cw := m.contentWidth()

	crumb := "New Provider"
	if m.form.editingID != "" {
		crumb = "Edit Provider"
		if name := strings.TrimSpace(m.form.nameInput.Value()); name != "" {
			crumb = "Edit · " + name
		}
	} else if m.form.preset != nil {
		crumb = "New · " + m.form.preset.Name
	}

	b.WriteString(m.renderBreadcrumbHeader([]string{"Providers", crumb}, "SQLite · live ACP sync"))
	b.WriteString(m.renderNotice())

	if m.isWide() {
		leftW, rightW := m.splitWidths()
		formW := leftW + 4
		sideW := cw - 2 - formW
		if sideW < 30 {
			formW, sideW = leftW, rightW
		}
		b.WriteString(m.styles.joinSplitPanels(
			m.renderProviderFormBody(formW), formW,
			m.renderProviderFormSummaryBody(sideW), sideW,
		))
	} else {
		b.WriteString(m.styles.panel.Width(cw - 2).Render(m.renderProviderFormBody(cw)))
	}

	b.WriteString("\n\n")
	hints := []keyHint{
		{key: "Tab/↑/↓", label: "move"},
		{key: "←/→", label: "format"},
		{key: "Enter", label: "next / open"},
		{key: "Ctrl+F", label: "probe /models"},
	}
	if m.form.apiKeySet {
		hints = append(hints, keyHint{key: "Ctrl+K", label: "clear key"})
	}
	hints = append(hints,
		keyHint{key: "Ctrl+S", label: "save"},
		keyHint{key: "Esc", label: "cancel"},
	)
	b.WriteString(m.styles.renderKeyBar(cw, hints))
	return b.String()
}

func (m *Model) renderProviderFormBody(outerW int) string {
	innerW := panelInnerWidth(outerW)
	fieldW := max(20, innerW-17)

	inW := max(18, fieldW-4)
	nameView := m.form.nameInput
	nameView.Prompt = ""
	nameView.Width = inW
	baseView := m.form.baseURLInput
	baseView.Prompt = ""
	baseView.Width = inW
	keyView := m.form.apiKeyInput
	keyView.Prompt = ""
	keyView.Width = inW

	labelCell := func(f formField, text string) string {
		if m.form.focus == f {
			return m.styles.labelFocus.Render("▌ " + text)
		}
		return m.styles.label.Render("  " + text)
	}
	boxStyle := func(f formField) lipgloss.Style {
		if m.form.focus == f {
			return m.styles.inputBoxFocus.Width(fieldW)
		}
		return m.styles.inputBox.Width(fieldW)
	}

	var rows strings.Builder
	rows.WriteString(m.styles.renderSectionBar("Connection & Auth", "write-only credentials", innerW) + "\n")
	rows.WriteString(m.styles.renderRule(innerW) + "\n\n")

	rows.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, labelCell(fieldName, "Name"), boxStyle(fieldName).Render(nameView.View())) + "\n\n")

	formatChips := make([]string, 0, len(provider.Formats()))
	for index, f := range provider.Formats() {
		if index == m.form.formatIdx {
			formatChips = append(formatChips, m.styles.pillActive.Render(string(f)))
		} else {
			formatChips = append(formatChips, m.styles.pill.Render(string(f)))
		}
	}
	fmtContent := strings.Join(formatChips, " ")
	if lipgloss.Width(fmtContent) > fieldW-2 {
		fmtContent = m.styles.pillActive.Render("‹ "+string(m.currentFormat())+" ›") + "  " + m.styles.subtle.Render("←/→ to switch")
	}
	rows.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, labelCell(fieldFormat, "Wire Format"), boxStyle(fieldFormat).Render(fmtContent)) + "\n\n")

	rows.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, labelCell(fieldBaseURL, "Base URL"), boxStyle(fieldBaseURL).Render(baseView.View())) + "\n\n")

	keyLine := keyView.View()
	switch {
	case m.form.clearAPIKey:
		keyLine += "\n" + m.styles.pillDanger.Render("✕ will clear stored key on save")
	case m.form.apiKeySet && strings.TrimSpace(m.form.apiKeyInput.Value()) == "":
		keyLine += "\n" + m.styles.badgeOK.Render("● stored key kept") + " " + m.styles.subtle.Render("(Ctrl+K to clear)")
	}
	rows.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, labelCell(fieldAPIKey, "API Key"), boxStyle(fieldAPIKey).Render(keyLine)) + "\n\n")

	rows.WriteString(m.styles.renderSectionBar("Capabilities", "press Enter to configure", innerW) + "\n")
	rows.WriteString(m.styles.renderRule(innerW) + "\n\n")

	// Models interactive row
	modelMain := fmt.Sprintf("%d selected", len(m.form.models))
	modelSub := ""
	if len(m.form.models) == 0 {
		modelMain = "none selected"
		modelSub = " — Enter to pick · Ctrl+F probe"
	} else if m.form.defaultModel != "" {
		modelSub = " · ★ " + m.form.defaultModel
	}
	modelFocus := m.form.focus == fieldModels
	modelValStyle := m.styles.normal
	if len(m.form.models) == 0 {
		modelValStyle = m.styles.badgeWarn
	} else if modelFocus {
		modelValStyle = m.styles.strong
	}
	modelAction := "Enter ▸"
	modelContentW := max(12, innerW-lipgloss.Width(modelAction)-4)
	modelLine := m.styles.renderSelectableRow(innerW, modelFocus,
		rowSeg{text: padRightPlain("Models", 11) + " ", style: m.styles.muted},
		rowSeg{text: padRightPlain(modelMain+modelSub, max(8, modelContentW-11)) + " ", style: modelValStyle},
		rowSeg{text: modelAction, style: m.styles.accent},
	)
	rows.WriteString(modelLine + "\n")

	// Headers interactive row
	headerFocus := m.form.focus == fieldHeaders
	headerMain := fmt.Sprintf("%d configured", len(m.form.headers))
	if len(m.form.headers) == 0 {
		headerMain = "0 configured (static / dynamic)"
	}
	headerValStyle := m.styles.muted
	if len(m.form.headers) > 0 {
		headerValStyle = m.styles.normal
	}
	if headerFocus {
		headerValStyle = m.styles.strong
	}
	headerAction := "Enter ▸"
	headerContentW := max(12, innerW-lipgloss.Width(headerAction)-4)
	headerLine := m.styles.renderSelectableRow(innerW, headerFocus,
		rowSeg{text: padRightPlain("Headers", 11) + " ", style: m.styles.muted},
		rowSeg{text: padRightPlain(headerMain, max(8, headerContentW-11)) + " ", style: headerValStyle},
		rowSeg{text: headerAction, style: m.styles.accent},
	)
	rows.WriteString(headerLine)

	return rows.String()
}

func (m *Model) renderProviderFormSummaryBody(outerW int) string {
	innerW := panelInnerWidth(outerW)
	var b strings.Builder

	nameTrim := strings.TrimSpace(m.form.nameInput.Value())
	var statusPill string
	switch {
	case nameTrim == "":
		statusPill = m.styles.pillWarn.Render("⚠ needs name")
	case len(m.form.models) == 0:
		statusPill = m.styles.pillWarn.Render("⚠ 0 models")
	default:
		statusPill = m.styles.pillOK.Render("● ready to save")
	}

	title := m.styles.strong.Render("Live Preview")
	gap := max(1, innerW-lipgloss.Width(title)-lipgloss.Width(statusPill))
	b.WriteString(title + strings.Repeat(" ", gap) + statusPill + "\n")
	b.WriteString(m.styles.renderRule(innerW) + "\n")

	const kw = 8
	b.WriteString(m.styles.renderKV("Name", fallbackString(nameTrim, "(unnamed)"), kw, innerW) + "\n")
	b.WriteString(m.styles.renderKV("Format", string(m.currentFormat()), kw, innerW) + "\n")

	keyStatus := "not set"
	switch {
	case strings.TrimSpace(m.form.apiKeyInput.Value()) != "":
		keyStatus = "new key entered (masked)"
	case m.form.clearAPIKey:
		keyStatus = "will be cleared"
	case m.form.apiKeySet:
		keyStatus = "stored (write-only)"
	}
	b.WriteString(m.styles.renderKV("API Key", keyStatus, kw, innerW) + "\n")

	b.WriteString("\n" + m.styles.renderRule(innerW) + "\n")
	b.WriteString(m.styles.section.Render(fmt.Sprintf("Selected Models (%d)", len(m.form.models))) + "\n")
	if len(m.form.models) == 0 {
		b.WriteString(m.styles.muted.Render("Press Ctrl+F to probe /models or select Models and press Enter.") + "\n")
	} else {
		maxShow := 6
		shown := 0
		if m.form.defaultModel != "" {
			b.WriteString(m.styles.badgeStar.Render("★ ") + m.styles.strong.Render(truncatePlain(m.form.defaultModel, innerW-2)) + "\n")
			shown++
		}
		for _, info := range m.form.models {
			if info.ID == m.form.defaultModel {
				continue
			}
			if shown >= maxShow {
				break
			}
			b.WriteString(m.styles.muted.Render(truncatePlain("· "+info.ID, innerW)) + "\n")
			shown++
		}
		if len(m.form.models) > shown {
			b.WriteString(m.styles.subtle.Render(fmt.Sprintf("  +%d more model(s)", len(m.form.models)-shown)) + "\n")
		}
	}

	if len(m.form.headers) > 0 {
		b.WriteString("\n" + m.styles.renderRule(innerW) + "\n")
		b.WriteString(m.styles.section.Render(fmt.Sprintf("Custom Headers (%d)", len(m.form.headers))) + "\n")
		for i, h := range m.form.headers {
			if i >= 4 {
				b.WriteString(m.styles.subtle.Render(fmt.Sprintf("  +%d more header(s)", len(m.form.headers)-i)) + "\n")
				break
			}
			tag := "static"
			if headerIsMasked(h) {
				tag = "secret"
			} else if h.Dynamic {
				tag = "dynamic"
			}
			b.WriteString(m.styles.muted.Render(truncatePlain(fmt.Sprintf("· %s [%s]", h.Name, tag), innerW)) + "\n")
		}
	}

	return strings.TrimRight(b.String(), "\n")
}
