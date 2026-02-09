package components

import (
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"

	tuistyles "github.com/codegentic/codegentic/internal/tui/styles"
)

// MessageKind identifies how a message should be rendered.
type MessageKind string

const (
	MessageUser      MessageKind = "user"
	MessageAssistant MessageKind = "assistant"
	MessageToolCall  MessageKind = "tool_call"
	MessageSystem    MessageKind = "system"
)

// ToolStatus describes tool execution status parsed from a tool message.
type ToolStatus string

const (
	ToolStatusSuccess ToolStatus = "success"
	ToolStatusRunning ToolStatus = "running"
	ToolStatusError   ToolStatus = "error"
)

// ToolEvent is parsed from a tool message payload.
type ToolEvent struct {
	Name    string
	Status  ToolStatus
	Summary string
}

// Message is one chat entry.
type Message struct {
	Kind      MessageKind
	Content   string
	Timestamp time.Time
}

// MessageRendererOptions configures participant labels and layout behavior.
type MessageRendererOptions struct {
	UserName      string
	AssistantName string
}

// MessageRenderer renders chat messages with style + markdown support.
type MessageRenderer struct {
	theme   tuistyles.Theme
	options MessageRendererOptions
}

// NewMessageRenderer returns a message renderer.
func NewMessageRenderer(theme tuistyles.Theme, opts ...MessageRendererOptions) MessageRenderer {
	options := MessageRendererOptions{
		UserName:      "You",
		AssistantName: "Codegentic",
	}
	if len(opts) > 0 {
		if strings.TrimSpace(opts[0].UserName) != "" {
			options.UserName = strings.TrimSpace(opts[0].UserName)
		}
		if strings.TrimSpace(opts[0].AssistantName) != "" {
			options.AssistantName = strings.TrimSpace(opts[0].AssistantName)
		}
	}

	return MessageRenderer{
		theme:   theme,
		options: options,
	}
}

// Render turns one message into styled text.
func (r MessageRenderer) Render(msg Message, width int) string {
	switch msg.Kind {
	case MessageUser:
		return r.renderUser(msg, width)
	case MessageAssistant:
		return r.renderAssistant(msg, width)
	case MessageToolCall:
		return r.renderTool(msg, width)
	case MessageSystem:
		return r.renderSystem(msg, width)
	default:
		return r.theme.System.MaxWidth(max(1, width)).Render(msg.Content)
	}
}

func (r MessageRenderer) renderUser(msg Message, width int) string {
	contentWidth := max(1, width)
	bubbleWidth := bubbleWidthFor(contentWidth)

	head := lipgloss.JoinHorizontal(
		lipgloss.Top,
		r.theme.UserLabel.Render(r.labelForKind(MessageUser)),
		r.theme.Canvas.Render("  "),
		r.theme.SystemLabel.Render(timestamp(msg.Timestamp)),
	)
	body := r.theme.User.Render(strings.TrimSpace(msg.Content))
	block := renderWithBorder(r.theme.Canvas, r.theme.UserBorder, joinBody(head, body), bubbleWidth)
	return placeBlock(contentWidth, lipgloss.Right, block)
}

func (r MessageRenderer) renderAssistant(msg Message, width int) string {
	contentWidth := max(1, width)
	bubbleWidth := bubbleWidthFor(contentWidth)

	content := strings.TrimSpace(msg.Content)
	rendered, err := markdown(content, max(10, bubbleWidth-6))
	if err == nil {
		content = rendered
	}

	head := lipgloss.JoinHorizontal(
		lipgloss.Top,
		r.theme.AssistantLabel.Render(r.labelForKind(MessageAssistant)),
		r.theme.Canvas.Render("  "),
		r.theme.SystemLabel.Render(timestamp(msg.Timestamp)),
	)
	body := r.theme.Assistant.Render(content)
	block := renderWithBorder(r.theme.Canvas, r.theme.AssistantBorder, joinBody(head, body), bubbleWidth)
	return placeBlock(contentWidth, lipgloss.Left, block)
}

func (r MessageRenderer) renderTool(msg Message, width int) string {
	contentWidth := max(1, width)
	event := ClassifyToolContent(msg.Content)

	statusStyle := r.theme.ToolSuccess
	statusLabel := "DONE"
	detailStyle := r.theme.PanelLabel
	detailPrefix := "->"
	switch event.Status {
	case ToolStatusRunning:
		statusStyle = r.theme.ToolWarning
		statusLabel = "RUNNING"
		detailStyle = r.theme.ToolWarning
		detailPrefix = "...>"
	case ToolStatusError:
		statusStyle = r.theme.ToolError
		statusLabel = "ERROR"
		detailStyle = r.theme.ToolError
		detailPrefix = "!!>"
	}

	head := lipgloss.JoinHorizontal(
		lipgloss.Top,
		r.theme.ToolLabel.Render(strings.ToUpper(r.labelForKind(MessageToolCall))),
		r.theme.Panel.Render("  "),
		r.theme.PanelLabel.Render(timestamp(msg.Timestamp)),
	)
	line := lipgloss.JoinHorizontal(
		lipgloss.Top,
		r.theme.ToolLabel.Bold(true).Render(event.Name),
		r.theme.PanelLabel.Render("  "),
		statusStyle.Render("["+statusLabel+"]"),
	)

	content := line
	if contentWidth >= 56 && event.Summary != "" {
		details := detailStyle.Render(detailPrefix + " " + strings.TrimSpace(event.Summary))
		content = lipgloss.JoinVertical(lipgloss.Left, line, details)
	}

	block := lipgloss.JoinVertical(lipgloss.Left, head, content)
	return r.theme.ToolCall.MaxWidth(contentWidth).Render(block)
}

func (r MessageRenderer) renderSystem(msg Message, width int) string {
	head := lipgloss.JoinHorizontal(
		lipgloss.Top,
		r.theme.SystemLabel.Render(strings.ToUpper(r.labelForKind(MessageSystem))),
		r.theme.Canvas.Render("  "),
		r.theme.SystemLabel.Render(timestamp(msg.Timestamp)),
	)
	body := r.theme.System.Render(strings.TrimSpace(msg.Content))
	return r.theme.System.MaxWidth(max(1, width)).Render(joinBody(head, body))
}

func (r MessageRenderer) labelForKind(kind MessageKind) string {
	switch kind {
	case MessageUser:
		return r.options.UserName
	case MessageAssistant:
		return r.options.AssistantName
	case MessageToolCall:
		return "tool"
	case MessageSystem:
		return "system"
	default:
		return "message"
	}
}

func bubbleWidthFor(contentWidth int) int {
	if contentWidth < 1 {
		return 1
	}
	// On narrow terminals, alignment is hard to read; keep full width.
	if contentWidth < 50 {
		return contentWidth
	}

	bubbleWidth := contentWidth - 8
	if contentWidth < 64 {
		bubbleWidth = contentWidth - 6
	}
	if bubbleWidth > 72 {
		bubbleWidth = 72
	}
	if bubbleWidth < 34 {
		bubbleWidth = contentWidth - 4
	}
	if bubbleWidth < 20 {
		return contentWidth
	}
	return bubbleWidth
}

func placeBlock(width int, align lipgloss.Position, block string) string {
	width = max(1, width)
	// Avoid awkward alignment when the terminal is very narrow.
	if width < 50 {
		return block
	}
	return lipgloss.PlaceHorizontal(width, align, block)
}

func markdown(content string, wrap int) (string, error) {
	style := compactASCIIStyle()
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(wrap),
	)
	if err != nil {
		return "", err
	}

	rendered, err := renderer.Render(content)
	if err != nil {
		return "", err
	}
	return normalizeRenderedMarkdown(rendered), nil
}

// ClassifyToolContent parses a tool message and returns structured status details.
func ClassifyToolContent(content string) ToolEvent {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		trimmed = "tool_call"
	}

	lower := strings.ToLower(trimmed)
	event := ToolEvent{
		Name:    extractToolName(trimmed),
		Status:  ToolStatusSuccess,
		Summary: trimmed,
	}

	switch {
	case strings.HasPrefix(lower, "error"):
		event.Status = ToolStatusError
		event.Summary = strings.TrimSpace(strings.TrimPrefix(trimmed, "error"))
	case strings.HasPrefix(lower, "running"):
		event.Status = ToolStatusRunning
		event.Summary = strings.TrimSpace(strings.TrimPrefix(trimmed, "running"))
	default:
		if strings.HasPrefix(event.Summary, event.Name) {
			event.Summary = strings.TrimSpace(strings.TrimPrefix(event.Summary, event.Name))
		}
	}

	if event.Summary == "" {
		event.Summary = trimmed
	}
	return event
}

func extractToolName(content string) string {
	parts := strings.Fields(content)
	if len(parts) == 0 {
		return "tool_call"
	}

	if parts[0] == "error" || parts[0] == "running" {
		if len(parts) > 1 && validToolName(parts[1]) {
			return parts[1]
		}
		return "tool_call"
	}

	if validToolName(parts[0]) {
		return parts[0]
	}

	return "tool_call"
}

func validToolName(value string) bool {
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return value != ""
}

func renderWithBorder(padStyle, borderStyle lipgloss.Style, body string, width int) string {
	bodyLines := compactBorderBodyLines(body)
	borderLines := make([]string, 0, len(bodyLines))
	for range bodyLines {
		borderLines = append(borderLines, "|")
	}

	line := lipgloss.JoinHorizontal(
		lipgloss.Top,
		padStyle.Render(" "),
		borderStyle.Render(strings.Join(borderLines, "\n")),
		padStyle.Render(" "),
		strings.Join(bodyLines, "\n"),
	)
	return lipgloss.NewStyle().MaxWidth(max(1, width)).Render(line)
}

func compactBorderBodyLines(body string) []string {
	lines := strings.Split(body, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}

	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}

	trimmed := make([]string, 0, end-start)
	for _, line := range lines[start:end] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		trimmed = append(trimmed, line)
	}
	if len(trimmed) == 0 {
		return []string{""}
	}
	return trimmed
}

func joinBody(header, content string) string {
	if strings.TrimSpace(content) == "" {
		return header
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, content)
}

func timestamp(ts time.Time) string {
	if ts.IsZero() {
		return "--:--"
	}
	return ts.Format("15:04")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func compactASCIIStyle() ansi.StyleConfig {
	style := styles.ASCIIStyleConfig
	zero := uint(0)

	clearMarkdownBackgrounds(&style)
	style.Document.BlockPrefix = ""
	style.Document.BlockSuffix = ""
	style.Document.Margin = &zero
	style.Heading.BlockSuffix = ""
	style.CodeBlock.Margin = &zero

	return style
}

func clearMarkdownBackgrounds(style *ansi.StyleConfig) {
	clearPrimitiveBackground(&style.Document.StylePrimitive)
	clearPrimitiveBackground(&style.BlockQuote.StylePrimitive)
	clearPrimitiveBackground(&style.Paragraph.StylePrimitive)
	clearPrimitiveBackground(&style.List.StyleBlock.StylePrimitive)
	clearPrimitiveBackground(&style.Heading.StylePrimitive)
	clearPrimitiveBackground(&style.H1.StylePrimitive)
	clearPrimitiveBackground(&style.H2.StylePrimitive)
	clearPrimitiveBackground(&style.H3.StylePrimitive)
	clearPrimitiveBackground(&style.H4.StylePrimitive)
	clearPrimitiveBackground(&style.H5.StylePrimitive)
	clearPrimitiveBackground(&style.H6.StylePrimitive)
	clearPrimitiveBackground(&style.Text)
	clearPrimitiveBackground(&style.Strikethrough)
	clearPrimitiveBackground(&style.Emph)
	clearPrimitiveBackground(&style.Strong)
	clearPrimitiveBackground(&style.HorizontalRule)
	clearPrimitiveBackground(&style.Item)
	clearPrimitiveBackground(&style.Enumeration)
	clearPrimitiveBackground(&style.Task.StylePrimitive)
	clearPrimitiveBackground(&style.Link)
	clearPrimitiveBackground(&style.LinkText)
	clearPrimitiveBackground(&style.Image)
	clearPrimitiveBackground(&style.ImageText)
	clearPrimitiveBackground(&style.Code.StylePrimitive)
	clearPrimitiveBackground(&style.CodeBlock.StyleBlock.StylePrimitive)
	clearPrimitiveBackground(&style.Table.StyleBlock.StylePrimitive)
	clearPrimitiveBackground(&style.DefinitionList.StylePrimitive)
	clearPrimitiveBackground(&style.DefinitionTerm)
	clearPrimitiveBackground(&style.DefinitionDescription)
	clearPrimitiveBackground(&style.HTMLBlock.StylePrimitive)
	clearPrimitiveBackground(&style.HTMLSpan.StylePrimitive)

	if style.CodeBlock.Chroma == nil {
		return
	}
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Text)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Error)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Comment)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.CommentPreproc)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Keyword)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.KeywordReserved)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.KeywordNamespace)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.KeywordType)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Operator)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Punctuation)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Name)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameBuiltin)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameTag)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameAttribute)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameClass)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameConstant)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameDecorator)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameException)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameFunction)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.NameOther)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Literal)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.LiteralNumber)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.LiteralDate)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.LiteralString)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.LiteralStringEscape)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.GenericDeleted)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.GenericEmph)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.GenericInserted)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.GenericStrong)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.GenericSubheading)
	clearPrimitiveBackground(&style.CodeBlock.Chroma.Background)
}

func clearPrimitiveBackground(p *ansi.StylePrimitive) {
	p.BackgroundColor = nil
	p.Inverse = nil
}

func normalizeRenderedMarkdown(rendered string) string {
	lines := strings.Split(rendered, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}

	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}

	trimmed := make([]string, 0, end-start)
	for _, line := range lines[start:end] {
		trimmed = append(trimmed, strings.TrimRight(line, " \t"))
	}
	return strings.Join(trimmed, "\n")
}
