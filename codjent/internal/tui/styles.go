package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type keyHint struct {
	key   string
	label string
}

type theme struct {
	// Adaptive color tokens for consistent, bleed-free composition.
	accentColor    lipgloss.AdaptiveColor
	accentAltColor lipgloss.AdaptiveColor
	textColor      lipgloss.AdaptiveColor
	mutedColor     lipgloss.AdaptiveColor
	subtleColor    lipgloss.AdaptiveColor
	borderColor    lipgloss.AdaptiveColor
	surfaceBg      lipgloss.AdaptiveColor
	selectedBg     lipgloss.AdaptiveColor
	okColor        lipgloss.AdaptiveColor
	warnColor      lipgloss.AdaptiveColor
	errColor       lipgloss.AdaptiveColor
	errBg          lipgloss.AdaptiveColor
	okBg           lipgloss.AdaptiveColor
	infoBg         lipgloss.AdaptiveColor
	brandFg        lipgloss.AdaptiveColor

	// Core layout styles.
	app        lipgloss.Style
	appCompact lipgloss.Style
	brandBadge lipgloss.Style
	tabActive  lipgloss.Style
	tabIdle    lipgloss.Style
	crumb      lipgloss.Style
	crumbCur   lipgloss.Style
	metaPill   lipgloss.Style
	divider    lipgloss.Style

	header        lipgloss.Style
	subtitle      lipgloss.Style
	panel         lipgloss.Style
	panelFocus    lipgloss.Style
	panelDanger   lipgloss.Style
	inspector     lipgloss.Style
	section       lipgloss.Style
	tableHeader   lipgloss.Style
	selected      lipgloss.Style
	normal        lipgloss.Style
	strong        lipgloss.Style
	muted         lipgloss.Style
	subtle        lipgloss.Style
	accent        lipgloss.Style
	badgeOK       lipgloss.Style
	badgeWarn     lipgloss.Style
	badgeMuted    lipgloss.Style
	badgeStar     lipgloss.Style
	badgeInfo     lipgloss.Style
	pill          lipgloss.Style
	pillActive    lipgloss.Style
	pillOK        lipgloss.Style
	pillWarn      lipgloss.Style
	pillDanger    lipgloss.Style
	errBanner     lipgloss.Style
	okBanner      lipgloss.Style
	infoBanner    lipgloss.Style
	keyCap        lipgloss.Style
	keyLabel      lipgloss.Style
	help          lipgloss.Style
	label         lipgloss.Style
	labelFocus    lipgloss.Style
	inputBox      lipgloss.Style
	inputBoxFocus lipgloss.Style
	danger        lipgloss.Style
}

func defaultTheme() theme {
	accentColor := lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#7AA2F7"}
	accentAltColor := lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#7DCFFF"}
	textColor := lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#E6EDF3"}
	mutedColor := lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#8B95A7"}
	subtleColor := lipgloss.AdaptiveColor{Light: "#94A3B8", Dark: "#5A657A"}
	borderColor := lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#2D3648"}
	surfaceBg := lipgloss.AdaptiveColor{Light: "#F1F5F9", Dark: "#171D29"}
	selectedBg := lipgloss.AdaptiveColor{Light: "#DBEAFE", Dark: "#222E46"}
	okColor := lipgloss.AdaptiveColor{Light: "#059669", Dark: "#4ADE80"}
	warnColor := lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	errColor := lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	errBg := lipgloss.AdaptiveColor{Light: "#FEF2F2", Dark: "#2B181E"}
	okBg := lipgloss.AdaptiveColor{Light: "#ECFDF5", Dark: "#142921"}
	infoBg := lipgloss.AdaptiveColor{Light: "#EFF6FF", Dark: "#162238"}
	brandFg := lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#0B1020"}

	return theme{
		accentColor:    accentColor,
		accentAltColor: accentAltColor,
		textColor:      textColor,
		mutedColor:     mutedColor,
		subtleColor:    subtleColor,
		borderColor:    borderColor,
		surfaceBg:      surfaceBg,
		selectedBg:     selectedBg,
		okColor:        okColor,
		warnColor:      warnColor,
		errColor:       errColor,
		errBg:          errBg,
		okBg:           okBg,
		infoBg:         infoBg,
		brandFg:        brandFg,

		app:        lipgloss.NewStyle().Padding(1, 2),
		appCompact: lipgloss.NewStyle().Padding(0, 1),

		brandBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(brandFg).
			Background(accentColor).
			Padding(0, 1),
		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(textColor).
			Background(selectedBg).
			Padding(0, 1),
		tabIdle: lipgloss.NewStyle().
			Foreground(mutedColor).
			Padding(0, 1),
		crumb: lipgloss.NewStyle().
			Foreground(mutedColor),
		crumbCur: lipgloss.NewStyle().
			Bold(true).
			Foreground(textColor),
		metaPill: lipgloss.NewStyle().
			Foreground(mutedColor).
			Background(surfaceBg).
			Padding(0, 1),
		divider: lipgloss.NewStyle().
			Foreground(borderColor),

		header: lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor),
		subtitle: lipgloss.NewStyle().
			Foreground(mutedColor),
		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderColor).
			Padding(1, 2),
		panelFocus: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accentColor).
			Padding(1, 2),
		panelDanger: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(errColor).
			Padding(1, 2),
		inspector: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderColor).
			Padding(1, 2),
		section: lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor),
		tableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(subtleColor),
		selected: lipgloss.NewStyle().
			Bold(true).
			Background(selectedBg).
			Foreground(textColor),
		normal: lipgloss.NewStyle().
			Foreground(textColor),
		strong: lipgloss.NewStyle().
			Bold(true).
			Foreground(textColor),
		muted: lipgloss.NewStyle().
			Foreground(mutedColor),
		subtle: lipgloss.NewStyle().
			Foreground(subtleColor),
		accent: lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor),
		badgeOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(okColor),
		badgeWarn: lipgloss.NewStyle().
			Bold(true).
			Foreground(warnColor),
		badgeMuted: lipgloss.NewStyle().
			Foreground(mutedColor),
		badgeStar: lipgloss.NewStyle().
			Bold(true).
			Foreground(warnColor),
		badgeInfo: lipgloss.NewStyle().
			Bold(true).
			Foreground(accentAltColor),
		pill: lipgloss.NewStyle().
			Foreground(mutedColor).
			Background(surfaceBg).
			Padding(0, 1),
		pillActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(brandFg).
			Background(accentColor).
			Padding(0, 1),
		pillOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(okColor).
			Background(okBg).
			Padding(0, 1),
		pillWarn: lipgloss.NewStyle().
			Bold(true).
			Foreground(warnColor).
			Background(surfaceBg).
			Padding(0, 1),
		pillDanger: lipgloss.NewStyle().
			Bold(true).
			Foreground(errColor).
			Background(errBg).
			Padding(0, 1),
		errBanner: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(errColor).
			Background(errBg).
			Foreground(errColor).
			Padding(0, 1),
		okBanner: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(okColor).
			Background(okBg).
			Foreground(okColor).
			Padding(0, 1),
		infoBanner: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(accentColor).
			Background(infoBg).
			Foreground(accentColor).
			Padding(0, 1),
		keyCap: lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor).
			Background(surfaceBg).
			Padding(0, 1),
		keyLabel: lipgloss.NewStyle().
			Foreground(mutedColor),
		help: lipgloss.NewStyle().
			Foreground(mutedColor),
		label: lipgloss.NewStyle().
			Width(15).
			Foreground(mutedColor),
		labelFocus: lipgloss.NewStyle().
			Width(15).
			Bold(true).
			Foreground(accentColor),
		inputBox: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(borderColor).
			PaddingLeft(1),
		inputBoxFocus: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(accentColor).
			PaddingLeft(1),
		danger: lipgloss.NewStyle().
			Bold(true).
			Foreground(errColor),
	}
}

// rowSeg represents one styled span inside a selectable list row.
// Composing rows from segments lets every segment inherit selectedBg so there
// are never ANSI-reset gaps across highlighted rows.
type rowSeg struct {
	text  string
	style lipgloss.Style
}

func (t theme) renderSelectableRow(width int, selected bool, segs ...rowSeg) string {
	if width < 8 {
		width = 8
	}
	var b strings.Builder
	used := 0

	lead := "  "
	leadStyle := t.normal
	if selected {
		lead = "▌ "
		leadStyle = lipgloss.NewStyle().Bold(true).Foreground(t.accentColor).Background(t.selectedBg)
	}
	b.WriteString(leadStyle.Render(lead))
	used += lipgloss.Width(lead)

	for i := range segs {
		seg := &segs[i]
		if seg.text == "" {
			continue
		}
		rem := width - used
		if rem <= 0 {
			break
		}
		txt := truncatePlain(seg.text, rem)
		st := seg.style
		if selected {
			st = st.Background(t.selectedBg)
		}
		b.WriteString(st.Render(txt))
		used += lipgloss.Width(txt)
	}

	if used < width {
		pad := strings.Repeat(" ", width-used)
		if selected {
			b.WriteString(lipgloss.NewStyle().Background(t.selectedBg).Render(pad))
		} else {
			b.WriteString(pad)
		}
	}
	return b.String()
}

func (t theme) renderKeyBar(maxWidth int, hints []keyHint) string {
	if maxWidth < 30 {
		maxWidth = 30
	}
	var lines []string
	var cur strings.Builder
	curW := 0

	for _, h := range hints {
		item := t.keyCap.Render(h.key) + " " + t.keyLabel.Render(h.label)
		itemW := lipgloss.Width(item)
		sep := "  "
		sepW := 2
		if curW > 0 && curW+sepW+itemW > maxWidth {
			lines = append(lines, cur.String())
			cur.Reset()
			curW = 0
		}
		if curW > 0 {
			cur.WriteString(sep)
			curW += sepW
		}
		cur.WriteString(item)
		curW += itemW
	}
	if curW > 0 {
		lines = append(lines, cur.String())
	}
	return strings.Join(lines, "\n")
}

func (t theme) renderRule(width int) string {
	if width <= 0 {
		return ""
	}
	return t.divider.Render(strings.Repeat("─", width))
}

func (t theme) renderSectionBar(left, right string, width int) string {
	leftStr := t.section.Render(left)
	if right == "" {
		return leftStr
	}
	rightStr := t.muted.Render(right)
	gap := width - lipgloss.Width(leftStr) - lipgloss.Width(rightStr)
	if gap < 1 {
		return leftStr + " " + rightStr
	}
	return leftStr + strings.Repeat(" ", gap) + rightStr
}

func (t theme) renderKV(key, val string, keyWidth, maxWidth int) string {
	k := t.muted.Render(padRightPlain(key, keyWidth))
	rem := maxWidth - keyWidth - 1
	if rem < 8 {
		rem = 8
	}
	return k + " " + truncatePlain(val, rem)
}

// truncatePlain truncates plain (non-ANSI) text to at most maxCols visual cells,
// appending an ellipsis when clipped.
func truncatePlain(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxCols {
		return s
	}
	if maxCols == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > maxCols-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

// padRightPlain truncates or right-pads plain text to exactly width visual cells.
func padRightPlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = truncatePlain(s, width)
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// formatContextCompact formats token context sizes like 1048576 -> "1M", 128000 -> "128k".
func formatContextCompact(tokens int) string {
	if tokens <= 0 {
		return ""
	}
	if tokens >= 1_000_000 {
		if tokens%1_000_000 == 0 || tokens/100_000 == 10 {
			return fmt.Sprintf("%dM ctx", tokens/1_000_000)
		}
		return fmt.Sprintf("%.1fM ctx", float64(tokens)/1_000_000)
	}
	if tokens >= 1000 {
		return fmt.Sprintf("%dk ctx", tokens/1000)
	}
	return fmt.Sprintf("%d ctx", tokens)
}

// joinSplitPanels renders two bordered panels side-by-side with equalized outer height.
func (t theme) joinSplitPanels(leftContent string, leftOuterW int, rightContent string, rightOuterW int) string {
	leftRaw := t.panel.Width(leftOuterW - 2).Render(leftContent)
	rightRaw := t.inspector.Width(rightOuterW - 2).Render(rightContent)
	h := max(lipgloss.Height(leftRaw), lipgloss.Height(rightRaw))
	// lipgloss Height applies inside the 2-row border.
	innerH := max(1, h-2)
	left := t.panel.Width(leftOuterW - 2).Height(innerH).Render(leftContent)
	right := t.inspector.Width(rightOuterW - 2).Height(innerH).Render(rightContent)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
}

func compactURLDisplay(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	return strings.TrimRight(s, "/")
}

// renderScrollBar returns a compact position indicator like "Showing 1–16 of 406  ━━──────".
func renderScrollBar(offset, visible, total int) string {
	if total <= visible || total <= 0 {
		return ""
	}
	end := min(total, offset+visible)
	const barLen = 8
	thumbStart := (offset * barLen) / total
	thumbSize := max(1, (visible*barLen)/total)
	if thumbStart+thumbSize > barLen {
		thumbStart = barLen - thumbSize
	}
	var bar strings.Builder
	for i := range barLen {
		if i >= thumbStart && i < thumbStart+thumbSize {
			bar.WriteRune('━')
		} else {
			bar.WriteRune('─')
		}
	}
	return fmt.Sprintf("Showing %d–%d of %d  %s", offset+1, end, total, bar.String())
}
