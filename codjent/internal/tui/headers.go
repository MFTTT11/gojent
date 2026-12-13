package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ijaidev/gojent/codjent/internal/provider"
)

type headerEditorState struct {
	cursor     int
	adding     bool
	addFocus   int // 0=name, 1=secret, 2=dynamic, 3=value
	nameInput  textinput.Model
	valueInput textinput.Model
	secret     bool
	dynamic    bool
}

func (m *Model) openHeadersEditor() {
	nameIn := textinput.New()
	nameIn.Prompt = ""
	nameIn.Placeholder = "e.g. X-Title or X-Session-Id"
	nameIn.CharLimit = 0
	nameIn.Width = 44

	valIn := textinput.New()
	valIn.Prompt = ""
	valIn.Placeholder = "value or {{session.id}} / {{session.resource_id}}"
	valIn.CharLimit = 0
	valIn.Width = 44
	valIn.EchoCharacter = '•'

	m.headers = headerEditorState{
		nameInput:  nameIn,
		valueInput: valIn,
	}
	m.syncInputWidths()
	m.mode = viewHeaders
	m.clearNotice()
}

func headerIsMasked(h provider.Header) bool {
	return h.Secret || provider.IsSensitiveHeaderName(h.Name)
}

func (m *Model) syncHeaderValueMask() {
	if m.headers.secret || provider.IsSensitiveHeaderName(m.headers.nameInput.Value()) {
		m.headers.valueInput.EchoMode = textinput.EchoPassword
	} else {
		m.headers.valueInput.EchoMode = textinput.EchoNormal
	}
}

func (m *Model) updateHeaders(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.headers.adding {
		switch msg.String() {
		case "esc":
			m.headers.adding = false
			m.headers.nameInput.Blur()
			m.headers.valueInput.Blur()
			return m, nil
		case "tab", "down":
			m.headers.addFocus = (m.headers.addFocus + 1) % 4
			m.syncHeaderAddFocus()
			return m, nil
		case "shift+tab", "up":
			m.headers.addFocus = (m.headers.addFocus + 3) % 4
			m.syncHeaderAddFocus()
			return m, nil
		case " ":
			switch m.headers.addFocus {
			case 1:
				m.headers.secret = !m.headers.secret
				m.syncHeaderValueMask()
				return m, nil
			case 2:
				m.headers.dynamic = !m.headers.dynamic
				return m, nil
			}
		case "enter":
			if m.headers.addFocus < 3 {
				m.headers.addFocus++
				m.syncHeaderAddFocus()
				return m, nil
			}
			return m.commitNewHeader()
		}

		var cmd tea.Cmd
		switch m.headers.addFocus {
		case 0:
			m.headers.nameInput, cmd = m.headers.nameInput.Update(msg)
			m.syncHeaderValueMask()
		case 3:
			m.headers.valueInput, cmd = m.headers.valueInput.Update(msg)
		}
		return m, cmd
	}

	switch msg.String() {
	case "esc":
		m.mode = viewProviderForm
		m.syncFormFocus()
		m.clearNotice()
		return m, nil
	case "up", "k":
		if m.headers.cursor > 0 {
			m.headers.cursor--
		}
	case "down", "j":
		if m.headers.cursor < len(m.form.headers)-1 {
			m.headers.cursor++
		}
	case "a":
		m.headers.adding = true
		m.headers.addFocus = 0
		m.headers.nameInput.SetValue("")
		m.headers.valueInput.SetValue("")
		m.headers.secret = false
		m.headers.dynamic = false
		m.syncHeaderValueMask()
		m.syncHeaderAddFocus()
		m.clearNotice()
	case "t", " ":
		if len(m.form.headers) > 0 {
			m.form.headers[m.headers.cursor].Dynamic = !m.form.headers[m.headers.cursor].Dynamic
		}
	case "d", "x":
		if len(m.form.headers) > 0 {
			idx := m.headers.cursor
			removed := m.form.headers[idx].Name
			if m.form.retainedHeaderSet != nil {
				delete(m.form.retainedHeaderSet, strings.ToLower(strings.TrimSpace(removed)))
			}
			m.form.headers = append(m.form.headers[:idx], m.form.headers[idx+1:]...)
			if m.headers.cursor >= len(m.form.headers) && m.headers.cursor > 0 {
				m.headers.cursor--
			}
			m.setNotice(noticeOK, fmt.Sprintf("Removed header %q.", removed))
		}
	}
	return m, nil
}

func (m *Model) commitNewHeader() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.headers.nameInput.Value())
	value := strings.TrimSpace(m.headers.valueInput.Value())
	if name == "" {
		m.setNotice(noticeErr, "Header name is required.")
		return m, nil
	}
	if len(name) > provider.MaxHeaderNameLength {
		m.setNotice(noticeErr, fmt.Sprintf("Header name must be at most %d bytes.", provider.MaxHeaderNameLength))
		return m, nil
	}
	if len(value) > provider.MaxHeaderValueLength {
		m.setNotice(noticeErr, fmt.Sprintf("Header value must be at most %d bytes (got %d).", provider.MaxHeaderValueLength, len(value)))
		return m, nil
	}
	for _, existing := range m.form.headers {
		if strings.EqualFold(strings.TrimSpace(existing.Name), name) {
			m.setNotice(noticeErr, fmt.Sprintf("Header %q already exists; delete it first to replace.", existing.Name))
			return m, nil
		}
	}

	isSecret := m.headers.secret || provider.IsSensitiveHeaderName(name)
	if m.form.retainedHeaderSet != nil {
		delete(m.form.retainedHeaderSet, strings.ToLower(name))
	}
	m.form.headers = append(m.form.headers, provider.Header{
		Name:    name,
		Value:   value,
		Dynamic: m.headers.dynamic,
		Secret:  isSecret,
	})
	m.headers.adding = false
	m.headers.nameInput.SetValue("")
	m.headers.valueInput.SetValue("")
	m.headers.secret = false
	m.headers.dynamic = false
	m.syncHeaderValueMask()
	m.headers.cursor = len(m.form.headers) - 1
	m.setNotice(noticeOK, fmt.Sprintf("Added header %q.", name))
	return m, nil
}

func (m *Model) syncHeaderAddFocus() {
	m.headers.nameInput.Blur()
	m.headers.valueInput.Blur()
	switch m.headers.addFocus {
	case 0:
		m.headers.nameInput.Focus()
	case 3:
		m.headers.valueInput.Focus()
	}
}

func (m *Model) viewHeaders() string {
	var b strings.Builder
	cw := m.contentWidth()
	innerW := panelInnerWidth(cw)

	provName := fallbackString(strings.TrimSpace(m.form.nameInput.Value()), "Provider")
	b.WriteString(m.renderBreadcrumbHeader([]string{"Providers", provName, "Headers"}, "static · dynamic · secret"))
	b.WriteString(m.renderNotice())

	if m.headers.adding {
		modalW := min(cw, 82)
		mInner := panelInnerWidth(modalW)
		fieldW, _ := formFieldAndInputWidth(modalW)

		label := func(idx int, text string) string {
			if m.headers.addFocus == idx {
				return m.styles.labelFocus.Render("▌ " + text)
			}
			return m.styles.label.Render("  " + text)
		}
		box := func(idx int) lipgloss.Style {
			if m.headers.addFocus == idx {
				return m.styles.inputBoxFocus.Width(fieldW)
			}
			return m.styles.inputBox.Width(fieldW)
		}

		isAutoSensitive := provider.IsSensitiveHeaderName(m.headers.nameInput.Value())
		secretText := m.styles.pill.Render("[ ] mask as secret")
		if m.headers.secret || isAutoSensitive {
			txt := "[x] masked secret"
			if isAutoSensitive {
				txt = "[x] masked secret (auto-detected)"
			}
			secretText = m.styles.pillOK.Render(txt)
		}
		modeText := m.styles.pill.Render("[ ] dynamic template")
		if m.headers.dynamic {
			modeText = m.styles.pillOK.Render("[x] dynamic template")
		}

		rowSep := "\n\n"
		if m.isCompact() {
			rowSep = "\n"
		}

		var content strings.Builder
		content.WriteString(m.styles.renderSectionBar("Add HTTP Header", "templates: {{session.id}}, {{session.resource_id}}", mInner) + "\n")
		content.WriteString(m.styles.renderRule(mInner) + rowSep)
		content.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, label(0, "Name"), box(0).Render(m.headers.nameInput.View())) + rowSep)
		content.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, label(1, "Secret"), box(1).Render(secretText)) + rowSep)
		content.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, label(2, "Dynamic"), box(2).Render(modeText)) + rowSep)
		content.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, label(3, "Value"), box(3).Render(m.headers.valueInput.View())) + rowSep)
		content.WriteString(m.styles.renderKeyBar(mInner, []keyHint{
			{key: "Tab", label: "move"},
			{key: "Space", label: "toggle option"},
			{key: "Enter", label: "next / add"},
			{key: "Esc", label: "cancel"},
		}))
		panelSt := m.styles.panelFocus
		if m.isCompact() {
			panelSt = panelSt.Padding(0, 2)
		}
		b.WriteString(panelSt.Width(modalW - 2).Render(content.String()))
		return b.String()
	}

	var content strings.Builder
	content.WriteString(m.styles.renderSectionBar(fmt.Sprintf("Custom Headers (%d)", len(m.form.headers)), "templates: {{session.id}} · {{session.resource_id}}", innerW) + "\n")
	content.WriteString(m.styles.renderRule(innerW) + "\n")

	if len(m.form.headers) == 0 {
		content.WriteString("\n" + m.styles.muted.Render("No custom headers configured yet.") + "\n")
		content.WriteString(m.styles.subtle.Render("Press ") + m.styles.keyCap.Render("a") + m.styles.subtle.Render(" to add a static, dynamic template, or write-only secret header."))
	} else {
		nameW := 24
		modeW := 18
		if innerW < 72 {
			nameW = 18
			modeW = 15
		}
		valW := max(14, innerW-2-nameW-2-modeW-2)

		hdr := "  " +
			padRightPlain("HEADER", nameW) + "  " +
			padRightPlain("VALUE", valW) + "  " +
			padRightPlain("MODE", modeW)
		content.WriteString(m.styles.tableHeader.Render(truncatePlain(hdr, innerW)) + "\n")

		for index, h := range m.form.headers {
			selected := index == m.headers.cursor
			kind := "static"
			kindStyle := m.styles.muted
			if h.Dynamic {
				kind = "dynamic"
				kindStyle = m.styles.badgeInfo
			}
			displayVal := h.Value
			valStyle := m.styles.normal
			if headerIsMasked(h) {
				displayVal = "••••••••"
				valStyle = m.styles.badgeWarn
				kind += ", secret"
				kindStyle = m.styles.badgeWarn
			}
			nameStyle := m.styles.normal
			if selected {
				nameStyle = m.styles.strong
			}
			content.WriteString(m.styles.renderSelectableRow(innerW, selected,
				rowSeg{text: padRightPlain(h.Name, nameW) + "  ", style: nameStyle},
				rowSeg{text: padRightPlain(displayVal, valW) + "  ", style: valStyle},
				rowSeg{text: truncatePlain("["+kind+"]", modeW), style: kindStyle},
			) + "\n")
		}
	}

	b.WriteString(m.panelStyle().Width(cw - 2).Render(strings.TrimRight(content.String(), "\n")))
	b.WriteString(m.footerGap())
	b.WriteString(m.styles.renderKeyBar(cw, []keyHint{
		{key: "↑/↓", label: "navigate"},
		{key: "a", label: "add header"},
		{key: "t", label: "static/dynamic"},
		{key: "d", label: "delete"},
		{key: "Esc", label: "done"},
	}))
	return b.String()
}
