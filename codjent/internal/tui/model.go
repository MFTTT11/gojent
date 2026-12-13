package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ijaidev/gojent/codjent/internal/mcpcfg"
	"github.com/ijaidev/gojent/codjent/internal/provider"
	"github.com/ijaidev/gojent/codjent/internal/provider/presets"
)

type viewMode int

const (
	viewDashboard viewMode = iota
	viewPresetPicker
	viewProviderForm
	viewModelPicker
	viewHeaders
	viewMCPList
	viewMCPForm
)

type noticeKind int

const (
	noticeNone noticeKind = iota
	noticeInfo
	noticeOK
	noticeErr
)

type notice struct {
	kind noticeKind
	text string
}

type catalogRefreshMsg struct {
	catalog presets.Catalog
	err     error
}

type discoverModelsMsg struct {
	requestID uint64
	models    []provider.ModelInfo
	err       error
}

// Model is the Bubble Tea state machine for Codjent's provider manager.
type Model struct {
	ctx       context.Context
	catalog   Catalog
	presets   PresetManager
	discover  DiscoverFunc
	mcpStore  mcpcfg.Store
	mcpLogin  MCPLoginFunc
	workspace string
	dataDir   string
	styles    theme

	width  int
	height int

	mode   viewMode
	notice notice

	// Persisted providers and usage flags.
	configs []provider.Config
	inUse   map[string]bool
	cursor  int
	offset  int

	// Delete confirmation overlay on dashboard.
	confirmDelete bool
	deleteTarget  provider.Config

	// Preset catalog state.
	presetCatalog presets.Catalog
	presetSource  presets.Source
	refreshing    bool
	spinner       spinner.Model

	// Preset picker state.
	presetFilter textinput.Model
	presetCursor int
	presetOffset int

	// Provider form state.
	form formState

	// Searchable model multi-select state.
	discoverySeq uint64
	modelPicker  modelPickerState

	// Custom headers editor state.
	headers headerEditorState

	// MCP servers management state.
	mcpRows          []mcpRow
	mcpCursor        int
	mcpOffset        int
	mcpConfirmDelete bool
	mcpDeleteTarget  string
	mcpLoggingIn     bool
	mcpForm          mcpFormState
}

// NewModel initializes the TUI model from the persisted catalog and preset
// manager without performing any network calls.
func NewModel(ctx context.Context, opts Options) (*Model, error) {
	if opts.Catalog == nil {
		return nil, errors.New("tui: catalog is required")
	}
	if opts.Presets == nil {
		return nil, errors.New("tui: preset manager is required")
	}
	discover := opts.Discover
	if discover == nil {
		discover = presets.DiscoverModels
	}
	mcpLogin := opts.MCPLogin
	if mcpLogin == nil {
		mcpLogin = func(loginCtx context.Context, store mcpcfg.Store, cfg mcpcfg.ServerConfig, present func(context.Context, string) error) error {
			return mcpcfg.LoginServer(loginCtx, store, cfg, mcpcfg.DefaultOAuthTimeout, &http.Client{Timeout: 30 * time.Second}, present)
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	presetCatalog, source, err := opts.Presets.Load()
	if err != nil {
		return nil, fmt.Errorf("tui: load presets: %w", err)
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	filter := textinput.New()
	filter.Placeholder = "Search presets (openai, openrouter, ollama...)"
	filter.Prompt = ""
	filter.CharLimit = 80
	filter.Width = 48

	m := &Model{
		ctx:           ctx,
		catalog:       opts.Catalog,
		presets:       opts.Presets,
		discover:      discover,
		mcpStore:      opts.MCPStore,
		mcpLogin:      mcpLogin,
		workspace:     strings.TrimSpace(opts.Workspace),
		dataDir:       strings.TrimSpace(opts.DataDir),
		styles:        defaultTheme(),
		width:         100,
		height:        32,
		mode:          viewDashboard,
		inUse:         make(map[string]bool),
		presetCatalog: presetCatalog,
		presetSource:  source,
		spinner:       sp,
		presetFilter:  filter,
	}
	m.reloadConfigs()
	if m.mcpStore != nil {
		m.reloadMCPServers()
	}
	m.syncInputWidths()
	return m, nil
}

// Init satisfies tea.Model.
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update handles Bubble Tea messages across all views.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = typed.Width
		m.height = typed.Height
		m.syncInputWidths()
		m.clampAllOffsets()
		return m, nil
	case spinner.TickMsg:
		if m.refreshing || m.modelPicker.discovering || m.mcpLoggingIn {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(typed)
			return m, cmd
		}
		return m, nil
	case mcpLoginDoneMsg:
		m.mcpLoggingIn = false
		if typed.err != nil {
			m.setNotice(noticeErr, fmt.Sprintf("OAuth login failed for %q: %v", typed.serverName, typed.err))
			return m, nil
		}
		m.reloadMCPServers()
		m.setNotice(noticeOK, fmt.Sprintf("Authenticated MCP server %q.", typed.serverName))
		return m, nil
	case catalogRefreshMsg:
		m.refreshing = false
		if typed.err != nil {
			m.setNotice(noticeErr, fmt.Sprintf("Catalog refresh failed (keeping %s catalog): %v", m.presetSource, typed.err))
			return m, nil
		}
		m.presetCatalog = typed.catalog
		m.presetSource = presets.SourceCached
		total := 0
		for index := range m.presetCatalog.Providers {
			total += len(m.presetCatalog.Providers[index].Models)
		}
		m.setNotice(noticeOK, fmt.Sprintf("Catalog refreshed: %d presets, %d models cached.", len(m.presetCatalog.Providers), total))
		return m, nil
	case discoverModelsMsg:
		if m.mode != viewModelPicker || typed.requestID == 0 || typed.requestID != m.modelPicker.activeDiscoveryID {
			return m, nil
		}
		m.modelPicker.discovering = false
		m.modelPicker.activeDiscoveryID = 0
		if typed.err != nil {
			m.setNotice(noticeErr, fmt.Sprintf("Live discovery failed: %v — press Ctrl+A to add model IDs manually.", typed.err))
			return m, nil
		}
		added := m.mergeDiscoveredModels(typed.models)
		m.setNotice(noticeOK, fmt.Sprintf("Discovered %d model(s) (%d new) from endpoint.", len(typed.models), added))
		return m, nil
	case tea.KeyMsg:
		if typed.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case viewDashboard:
			return m.updateDashboard(typed)
		case viewPresetPicker:
			return m.updatePresetPicker(typed)
		case viewProviderForm:
			return m.updateProviderForm(typed)
		case viewModelPicker:
			return m.updateModelPicker(typed)
		case viewHeaders:
			return m.updateHeaders(typed)
		case viewMCPList:
			return m.updateMCPList(typed)
		case viewMCPForm:
			return m.updateMCPForm(typed)
		}
	default:
		// Route non-key messages (such as Bubbles clipboard paste results and
		// cursor blink ticks) strictly to the currently active focused input.
		if cmd := m.forwardActiveInputMsg(msg); cmd != nil {
			return m, cmd
		}
	}
	return m, nil
}

// View renders the active TUI screen.
func (m *Model) View() string {
	var body string
	switch m.mode {
	case viewDashboard:
		body = m.viewDashboard()
	case viewPresetPicker:
		body = m.viewPresetPicker()
	case viewProviderForm:
		body = m.viewProviderForm()
	case viewModelPicker:
		body = m.viewModelPicker()
	case viewHeaders:
		body = m.viewHeaders()
	case viewMCPList:
		body = m.viewMCPList()
	case viewMCPForm:
		body = m.viewMCPForm()
	}
	if m.isCompact() {
		return m.styles.appCompact.Render(body)
	}
	return m.styles.app.Render(body)
}

func (m *Model) isCompact() bool {
	return m.width < 92 || m.height < 26
}

func (m *Model) isWide() bool {
	return m.width >= 104
}

// contentWidth returns the total outer usable width inside the root padding.
func (m *Model) contentWidth() int {
	pad := 4
	if m.isCompact() {
		pad = 2
	}
	w := m.width - pad
	if w < 56 {
		w = 56
	}
	if w > 144 {
		w = 144
	}
	return w
}

// panelInnerWidth returns the text content width inside a rounded bordered
// panel with Padding(1, 2) (2 border cols + 4 horizontal padding cols = 6).
func panelInnerWidth(outerWidth int) int {
	inner := outerWidth - 6
	if inner < 20 {
		return 20
	}
	return inner
}

// splitWidths divides contentWidth into left list pane + 2-col gap + right inspector pane.
func (m *Model) splitWidths() (leftW, rightW int) {
	total := m.contentWidth()
	gap := 2
	usable := total - gap
	rightW = usable * 38 / 100
	if rightW < 34 {
		rightW = 34
	}
	if rightW > 48 {
		rightW = 48
	}
	leftW = usable - rightW
	return leftW, rightW
}

func (m *Model) panelStyle() lipgloss.Style {
	if m.isCompact() {
		return m.styles.panel.Padding(0, 2)
	}
	return m.styles.panel
}

func (m *Model) headerGap() string {
	if m.isCompact() {
		return "\n"
	}
	return "\n\n"
}

func (m *Model) footerGap() string {
	if m.isCompact() {
		return "\n"
	}
	return "\n\n"
}

func (m *Model) providerFormWidths() (formW, sideW int) {
	cw := m.contentWidth()
	if !m.isWide() {
		return cw, 0
	}
	leftW, rightW := m.splitWidths()
	formW = leftW + 4
	sideW = cw - 2 - formW
	if sideW < 30 {
		return leftW, rightW
	}
	return formW, sideW
}

func formFieldAndInputWidth(outerW int) (fieldW, inputW int) {
	innerW := panelInnerWidth(outerW)
	fieldW = max(20, innerW-17)
	// Subtract left border (1), left padding (1), and textinput cursor cell (1) + 1 margin.
	inputW = max(16, fieldW-4)
	return fieldW, inputW
}

func syncInputWidth(in *textinput.Model, width int) {
	in.Prompt = ""
	if in.Width != width {
		in.Width = width
		in.SetCursor(in.Position())
	}
}

func (m *Model) syncInputWidths() {
	cw := m.contentWidth()

	presetOuterW := cw
	if m.isWide() {
		presetOuterW, _ = m.splitWidths()
	}
	syncInputWidth(&m.presetFilter, max(16, panelInnerWidth(presetOuterW)-8))

	formOuterW, _ := m.providerFormWidths()
	_, provInW := formFieldAndInputWidth(formOuterW)
	syncInputWidth(&m.form.nameInput, provInW)
	syncInputWidth(&m.form.baseURLInput, provInW)
	syncInputWidth(&m.form.apiKeyInput, provInW)

	syncInputWidth(&m.modelPicker.search, max(20, panelInnerWidth(cw)-10))
	customModalW := min(cw, 74)
	syncInputWidth(&m.modelPicker.customInput, max(20, panelInnerWidth(customModalW)-6))

	hdrModalW := min(cw, 82)
	_, hdrInW := formFieldAndInputWidth(hdrModalW)
	syncInputWidth(&m.headers.nameInput, hdrInW)
	syncInputWidth(&m.headers.valueInput, hdrInW)

	mcpCardW := min(cw, 96)
	_, mcpInW := formFieldAndInputWidth(mcpCardW)
	syncInputWidth(&m.mcpForm.nameInput, mcpInW)
	syncInputWidth(&m.mcpForm.targetInput, mcpInW)
	syncInputWidth(&m.mcpForm.argsInput, mcpInW)
	syncInputWidth(&m.mcpForm.secretInput, mcpInW)
	syncInputWidth(&m.mcpForm.scopesInput, mcpInW)
}

func (m *Model) reloadConfigs() {
	m.configs = m.catalog.Configs()
	inUse := make(map[string]bool, len(m.configs))
	for index := range m.configs {
		id := m.configs[index].ID
		used, err := m.catalog.InUse(m.ctx, id)
		if err == nil && used {
			inUse[id] = true
		}
	}
	m.inUse = inUse
	if len(m.configs) == 0 {
		m.cursor = 0
		m.offset = 0
	} else {
		if m.cursor >= len(m.configs) {
			m.cursor = len(m.configs) - 1
		}
		m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
	}
}

func (m *Model) setNotice(kind noticeKind, text string) {
	m.notice = notice{kind: kind, text: text}
}

func (m *Model) clearNotice() {
	m.notice = notice{}
}

func (m *Model) renderNoticeBlock() string {
	if m.notice.kind == noticeNone || m.notice.text == "" {
		return ""
	}
	cw := m.contentWidth()
	var banner lipgloss.Style
	var icon string
	switch m.notice.kind {
	case noticeErr:
		banner = m.styles.errBanner
		icon = "✕ "
	case noticeOK:
		banner = m.styles.okBanner
		icon = "✓ "
	default:
		banner = m.styles.infoBanner
		icon = "ℹ "
	}
	innerW := max(10, cw-banner.GetHorizontalBorderSize())
	return banner.Width(innerW).Render(icon + m.notice.text)
}

func (m *Model) renderNotice() string {
	block := m.renderNoticeBlock()
	if block == "" {
		return ""
	}
	return block + m.headerGap()
}

func (m *Model) noticeRows() int {
	block := m.renderNoticeBlock()
	if block == "" {
		return 0
	}
	extra := 1
	if m.isCompact() {
		extra = 0
	}
	return lipgloss.Height(block) + extra
}

func (m *Model) catalogStatusLabel() string {
	if m.refreshing {
		return m.spinner.View() + " refreshing catalog…"
	}
	label := fmt.Sprintf("catalog: %s", m.presetSource)
	if m.presetCatalog.GeneratedAt != "" {
		label += " · " + shortDate(m.presetCatalog.GeneratedAt)
	}
	return label
}

// renderTopNavBar renders the primary app bar with brand pill, Providers / MCP
// tabs, and right-aligned status metadata.
func (m *Model) renderTopNavBar(activeTab viewMode, rightPill string) string {
	cw := m.contentWidth()
	brand := m.styles.brandBadge.Render("◆ CODJENT")

	provLabel := fmt.Sprintf("Providers (%d)", len(m.configs))
	var tabs string
	if m.mcpStore != nil {
		mcpLabel := fmt.Sprintf("MCP Servers (%d)", len(m.mcpRows))
		if activeTab == viewMCPList {
			tabs = m.styles.tabIdle.Render(provLabel) + " " + m.styles.tabActive.Render(mcpLabel)
		} else {
			tabs = m.styles.tabActive.Render(provLabel) + " " + m.styles.tabIdle.Render(mcpLabel)
		}
	} else {
		tabs = m.styles.tabActive.Render(provLabel)
	}

	left := brand + "  " + tabs
	right := ""
	if rightPill != "" {
		right = m.styles.metaPill.Render(rightPill)
	}

	var bar string
	gap := cw - lipgloss.Width(left) - lipgloss.Width(right)
	if right != "" && gap >= 2 {
		bar = left + strings.Repeat(" ", gap) + right
	} else {
		bar = left
	}
	return bar + "\n" + m.styles.renderRule(cw) + m.headerGap()
}

// fitCrumbs shrinks oversized crumbs (such as long 80-char provider names in any
// position) so the combined breadcrumb text fits within maxCols while preserving
// short screen labels like "Providers", "Edit", "Models", and "Headers".
func fitCrumbs(crumbs []string, sepWidth, maxCols int) []string {
	out := make([]string, len(crumbs))
	copy(out, crumbs)
	if len(out) == 0 || maxCols <= 0 {
		return out
	}
	avail := maxCols - sepWidth*(len(out)-1)
	if avail < len(out) {
		avail = len(out)
	}

	totalWidth := func() int {
		sum := 0
		for _, c := range out {
			sum += lipgloss.Width(c)
		}
		return sum
	}
	for totalWidth() > avail {
		// Shorten the widest crumb so short static labels stay readable.
		widestIdx := 0
		widestW := lipgloss.Width(out[0])
		for i := 1; i < len(out); i++ {
			if w := lipgloss.Width(out[i]); w > widestW {
				widestIdx = i
				widestW = w
			}
		}
		if widestW <= 3 {
			break
		}
		excess := totalWidth() - avail
		target := max(3, widestW-excess)
		// If reducing solely the widest crumb would drop it below a sensible
		// floor while other crumbs are also wide, trim in smaller steps.
		if target < 12 && widestW > 12 {
			target = max(12, widestW-excess)
			if target == widestW {
				target = widestW - 1
			}
		}
		out[widestIdx] = truncatePlain(out[widestIdx], target)
	}
	return out
}

// renderBreadcrumbHeader renders the unified app bar with a breadcrumb trail
// for sub-screens (preset picker, forms, model picker, headers editor).
func (m *Model) renderBreadcrumbHeader(crumbs []string, rightPill string) string {
	cw := m.contentWidth()
	brand := m.styles.brandBadge.Render("◆ CODJENT")
	brandW := lipgloss.Width(brand)

	sep := m.styles.subtle.Render(" › ")
	sepW := lipgloss.Width(" › ")

	right := ""
	rightW := 0
	if rightPill != "" {
		right = m.styles.metaPill.Render(rightPill)
		rightW = lipgloss.Width(right)
	}

	// First try fitting crumbs alongside the right pill; if tight, drop the right pill.
	maxLeft := max(8, cw-brandW-2)
	showRight := false
	if right != "" && maxLeft-rightW-2 >= 24 {
		showRight = true
		maxLeft -= rightW + 2
	}

	fitted := fitCrumbs(crumbs, sepW, maxLeft)
	parts := make([]string, len(fitted))
	for i, c := range fitted {
		if i == len(fitted)-1 {
			parts[i] = m.styles.crumbCur.Render(c)
		} else {
			parts[i] = m.styles.crumb.Render(c)
		}
	}
	left := brand + "  " + strings.Join(parts, sep)

	var bar string
	if showRight {
		gap := cw - lipgloss.Width(left) - rightW
		if gap >= 2 {
			bar = left + strings.Repeat(" ", gap) + right
		} else {
			bar = left
		}
	} else {
		bar = left
	}
	return bar + "\n" + m.styles.renderRule(cw) + m.headerGap()
}

func (m *Model) triggerCatalogRefresh() tea.Cmd {
	m.refreshing = true
	m.setNotice(noticeInfo, "Refreshing provider catalog from upstream...")
	ctx := m.ctx
	mgr := m.presets
	return tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			cat, err := mgr.Refresh(ctx)
			return catalogRefreshMsg{catalog: cat, err: err}
		},
	)
}

func (m *Model) matchPresetForConfig(cfg provider.Config) (presets.Preset, bool) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	for index := range m.presetCatalog.Providers {
		p := m.presetCatalog.Providers[index]
		if p.Format != cfg.Format {
			continue
		}
		presetBase := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		if base != "" && presetBase != "" && strings.EqualFold(base, presetBase) {
			return p.Clone(), true
		}
	}
	// Fallback: match single-format cloud preset when BaseURL is empty (default).
	if base == "" {
		for index := range m.presetCatalog.Providers {
			p := m.presetCatalog.Providers[index]
			if !p.Local && p.Format == cfg.Format {
				return p.Clone(), true
			}
		}
	}
	return presets.Preset{}, false
}

// Configs returns a defensive copy of persisted public provider configs.
func (m *Model) Configs() []provider.Config {
	out := make([]provider.Config, len(m.configs))
	for index := range m.configs {
		out[index] = m.configs[index].Public()
	}
	return out
}

// PresetSource reports whether the active preset catalog is embedded or cached.
func (m *Model) PresetSource() presets.Source {
	return m.presetSource
}

func (m *Model) forwardActiveInputMsg(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.mode {
	case viewPresetPicker:
		if m.presetFilter.Focused() {
			m.presetFilter, cmd = m.presetFilter.Update(msg)
			updated := m.filteredPresets()
			if m.presetCursor >= len(updated) {
				m.presetCursor = max(0, len(updated)-1)
			}
			m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(updated), m.presetPageSize())
		}
	case viewProviderForm:
		switch m.form.focus {
		case fieldName:
			if m.form.nameInput.Focused() {
				prev := m.form.nameInput.Value()
				m.form.nameInput, cmd = m.form.nameInput.Update(msg)
				if m.form.nameInput.Value() != prev {
					m.form.pendingReload = false
				}
			}
		case fieldBaseURL:
			if m.form.baseURLInput.Focused() {
				prev := m.form.baseURLInput.Value()
				m.form.baseURLInput, cmd = m.form.baseURLInput.Update(msg)
				if m.form.baseURLInput.Value() != prev {
					m.form.pendingReload = false
				}
			}
		case fieldAPIKey:
			if m.form.apiKeyInput.Focused() {
				prev := m.form.apiKeyInput.Value()
				m.form.apiKeyInput, cmd = m.form.apiKeyInput.Update(msg)
				if m.form.apiKeyInput.Value() != prev {
					m.form.pendingReload = false
				}
				if strings.TrimSpace(m.form.apiKeyInput.Value()) != "" {
					m.form.clearAPIKey = false
				}
			}
		}
	case viewModelPicker:
		switch {
		case m.modelPicker.addingCustom && m.modelPicker.customInput.Focused():
			m.modelPicker.customInput, cmd = m.modelPicker.customInput.Update(msg)
		case !m.modelPicker.addingCustom && m.modelPicker.search.Focused():
			m.modelPicker.search, cmd = m.modelPicker.search.Update(msg)
			updated := m.filteredModelOptions()
			if m.modelPicker.cursor >= len(updated) {
				m.modelPicker.cursor = max(0, len(updated)-1)
			}
			m.modelPicker.offset = clampOffset(m.modelPicker.cursor, m.modelPicker.offset, len(updated), m.modelPageSize())
		}
	case viewHeaders:
		if m.headers.adding {
			switch m.headers.addFocus {
			case 0:
				if m.headers.nameInput.Focused() {
					m.headers.nameInput, cmd = m.headers.nameInput.Update(msg)
					m.syncHeaderValueMask()
				}
			case 3:
				if m.headers.valueInput.Focused() {
					m.headers.valueInput, cmd = m.headers.valueInput.Update(msg)
				}
			}
		}
	case viewMCPForm:
		switch m.mcpForm.focus {
		case mcpFieldName:
			if m.mcpForm.nameInput.Focused() {
				m.mcpForm.nameInput, cmd = m.mcpForm.nameInput.Update(msg)
			}
		case mcpFieldTarget:
			if m.mcpForm.targetInput.Focused() {
				m.mcpForm.targetInput, cmd = m.mcpForm.targetInput.Update(msg)
			}
		case mcpFieldArgs:
			if m.mcpForm.argsInput.Focused() {
				m.mcpForm.argsInput, cmd = m.mcpForm.argsInput.Update(msg)
			}
		case mcpFieldSecret:
			if m.mcpForm.secretInput.Focused() {
				m.mcpForm.secretInput, cmd = m.mcpForm.secretInput.Update(msg)
			}
		case mcpFieldScopes:
			if m.mcpForm.scopesInput.Focused() {
				m.mcpForm.scopesInput, cmd = m.mcpForm.scopesInput.Update(msg)
			}
		}
	}
	return cmd
}

func (m *Model) listPageSize(chromeRows, maxRows int) int {
	size := m.height - chromeRows
	if size < 4 {
		return 4
	}
	if size > maxRows {
		return maxRows
	}
	return size
}

func (m *Model) clampAllOffsets() {
	m.offset = clampOffset(m.cursor, m.offset, len(m.configs), m.dashboardPageSize())
	choices := m.filteredPresets()
	m.presetOffset = clampOffset(m.presetCursor, m.presetOffset, len(choices), m.presetPageSize())
	filteredModels := m.filteredModelOptions()
	m.modelPicker.offset = clampOffset(m.modelPicker.cursor, m.modelPicker.offset, len(filteredModels), m.modelPageSize())
	m.mcpOffset = clampOffset(m.mcpCursor, m.mcpOffset, len(m.mcpRows), m.mcpPageSize())
}

func clampOffset(cursor, offset, total, pageSize int) int {
	if total <= pageSize || pageSize <= 0 {
		return 0
	}
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+pageSize {
		offset = cursor - pageSize + 1
	}
	maxOffset := total - pageSize
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		return 0
	}
	return offset
}
