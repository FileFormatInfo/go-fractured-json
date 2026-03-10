package fracturedjson

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
)

// Formatter writes JSON in a FracturedJson-like human-friendly layout.
type Formatter struct {
	Options Options
}

// NewFormatter creates a formatter with recommended defaults.
func NewFormatter() *Formatter {
	return &Formatter{Options: RecommendedOptions()}
}

// Reformat reads JSON text and writes formatted JSON text.
func (f *Formatter) Reformat(input string, startingDepth int) (string, error) {
	if f == nil {
		f = NewFormatter()
	}
	if f.Options.CommentPolicy == CommentPreserve {
		if strings.Contains(input, "//") || strings.Contains(input, "/*") {
			return strings.ReplaceAll(strings.TrimRight(input, "\r\n"), "\n", f.eol()), nil
		}
	}
	node, meta, err := parseJSON(input, f.Options)
	if err != nil {
		return "", err
	}
	lines := f.formatNode(node, startingDepth)

	if f.Options.CommentPolicy == CommentPreserve && len(meta.Comments) > 0 {
		prefix := make([]string, 0, len(meta.Comments)+1)
		prefix = append(prefix, meta.Comments...)
		prefix = append(prefix, lines...)
		lines = prefix
	}

	out := strings.Join(lines, f.eol())
	if f.Options.PreserveBlankLines {
		out = strings.Repeat(f.eol(), meta.LeadingBlanks) + out + strings.Repeat(f.eol(), meta.TrailingBlanks)
	}

	return out, nil
}

// Serialize marshals obj to JSON and then formats it.
func (f *Formatter) Serialize(obj any, startingDepth int) (string, error) {
	raw, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	return f.Reformat(string(raw), startingDepth)
}

// Minify removes all unnecessary whitespace.
func (f *Formatter) Minify(input string) (string, error) {
	node, _, err := parseJSON(input, f.Options)
	if err != nil {
		return "", err
	}
	return f.inlineNode(node), nil
}

func (f *Formatter) eol() string {
	switch f.Options.JsonEolStyle {
	case EolCRLF:
		return "\r\n"
	case EolLF:
		return "\n"
	default:
		if runtime.GOOS == "windows" {
			return "\r\n"
		}
		return "\n"
	}
}

func (f *Formatter) indent(depth int) string {
	if depth < 0 {
		depth = 0
	}
	if f.Options.UseTabToIndent {
		return f.Options.PrefixString + strings.Repeat("\t", depth)
	}
	return f.Options.PrefixString + strings.Repeat(" ", depth*f.Options.IndentSpaces)
}

func (f *Formatter) availableLineSpace(depth int, prefixLen int) int {
	space := f.Options.MaxTotalLineLength - len(f.indent(depth)) - prefixLen
	if space < 10 {
		return 10
	}
	return space
}

func (f *Formatter) formatNode(n *Node, depth int) []string {
	if n.Kind != KindArray && n.Kind != KindObject {
		return []string{f.indent(depth) + f.inlineNode(n)}
	}

	if depth > f.Options.AlwaysExpandDepth && n.Complexity <= f.Options.MaxInlineComplexity {
		inline := f.inlineNode(n)
		if len(inline) <= f.availableLineSpace(depth, 0) {
			return []string{f.indent(depth) + inline}
		}
	}

	if n.Kind == KindArray && depth >= f.Options.AlwaysExpandDepth {
		table := f.formatTableArray(n, depth)
		if table != nil {
			return table
		}
	}

	if n.Kind == KindArray && f.canCompactArray(n, depth) {
		compact := f.formatCompactArray(n, depth)
		if compact != nil {
			return compact
		}
	}

	if n.Kind == KindArray {
		return f.formatExpandedArray(n, depth)
	}
	return f.formatExpandedObject(n, depth)
}

func (f *Formatter) inlineNode(n *Node) string {
	switch n.Kind {
	case KindNull:
		return "null"
	case KindBool:
		if n.Bool {
			return "true"
		}
		return "false"
	case KindNumber:
		return n.Number
	case KindString:
		b, _ := json.Marshal(n.String)
		return string(b)
	case KindArray:
		if len(n.Array) == 0 {
			return "[]"
		}
		pad := f.bracketPad(n)
		sep := ","
		if f.Options.CommaPadding {
			sep = ", "
		}
		parts := make([]string, 0, len(n.Array))
		for _, c := range n.Array {
			parts = append(parts, f.inlineNode(c))
		}
		if pad {
			return "[ " + strings.Join(parts, sep) + " ]"
		}
		return "[" + strings.Join(parts, sep) + "]"
	case KindObject:
		if len(n.Object) == 0 {
			return "{}"
		}
		pad := f.bracketPad(n)
		sep := ","
		if f.Options.CommaPadding {
			sep = ", "
		}
		colon := ":"
		if f.Options.ColonPadding {
			colon = ": "
		}
		parts := make([]string, 0, len(n.Object))
		for _, m := range n.Object {
			k, _ := json.Marshal(m.Name)
			parts = append(parts, string(k)+colon+f.inlineNode(m.Value))
		}
		if pad {
			return "{ " + strings.Join(parts, sep) + " }"
		}
		return "{" + strings.Join(parts, sep) + "}"
	default:
		return "null"
	}
}

func (f *Formatter) bracketPad(n *Node) bool {
	if n.Complexity >= 2 {
		return f.Options.NestedBracketPadding
	}
	if n.Complexity == 1 {
		return f.Options.SimpleBracketPadding
	}
	return false
}

func (f *Formatter) canCompactArray(n *Node, depth int) bool {
	if len(n.Array) < f.Options.MinCompactArrayRowItems {
		return false
	}
	if n.Complexity > f.Options.MaxCompactArrayComplexity {
		return false
	}
	if depth <= f.Options.AlwaysExpandDepth {
		return false
	}
	for _, c := range n.Array {
		if c.Complexity > f.Options.MaxInlineComplexity {
			return false
		}
	}
	return true
}

func (f *Formatter) formatCompactArray(n *Node, depth int) []string {
	items := make([]string, len(n.Array))
	for i, c := range n.Array {
		items[i] = f.inlineNode(c)
	}

	sep := ","
	if f.Options.CommaPadding {
		sep = ", "
	}
	lineLimit := f.availableLineSpace(depth+1, 0)
	rows := make([]string, 0)
	current := ""
	countInRow := 0

	for _, item := range items {
		if current == "" {
			current = item
			countInRow = 1
			continue
		}
		candidate := current + sep + item
		if len(candidate) > lineLimit {
			rows = append(rows, current)
			current = item
			countInRow = 1
			continue
		}
		current = candidate
		countInRow++
	}
	if current != "" {
		rows = append(rows, current)
	}

	if len(rows) < 2 {
		return nil
	}

	lines := []string{f.indent(depth) + "["}
	for i, row := range rows {
		suffix := ""
		if i < len(rows)-1 {
			suffix = ","
		}
		lines = append(lines, f.indent(depth+1)+row+suffix)
	}
	lines = append(lines, f.indent(depth)+"]")
	return lines
}

func (f *Formatter) formatExpandedArray(n *Node, depth int) []string {
	if len(n.Array) == 0 {
		return []string{f.indent(depth) + "[]"}
	}
	lines := []string{f.indent(depth) + "["}
	for i, c := range n.Array {
		childLines := f.formatNode(c, depth+1)
		if i < len(n.Array)-1 {
			childLines[len(childLines)-1] += ","
		}
		lines = append(lines, childLines...)
	}
	lines = append(lines, f.indent(depth)+"]")
	return lines
}

func (f *Formatter) formatExpandedObject(n *Node, depth int) []string {
	if len(n.Object) == 0 {
		return []string{f.indent(depth) + "{}"}
	}

	keyTokens := make([]string, len(n.Object))
	minLen := -1
	maxLen := -1
	for i, m := range n.Object {
		b, _ := json.Marshal(m.Name)
		keyTokens[i] = string(b)
		l := len(keyTokens[i])
		if minLen < 0 || l < minLen {
			minLen = l
		}
		if l > maxLen {
			maxLen = l
		}
	}
	alignKeys := maxLen-minLen <= f.Options.MaxPropNamePadding
	colonPad := ""
	if f.Options.ColonPadding {
		colonPad = " "
	}

	if tableLines, ok := f.tryFormatObjectValueArrayTable(n, depth, keyTokens, alignKeys, colonPad); ok {
		return tableLines
	}

	lines := []string{f.indent(depth) + "{"}
	for i, m := range n.Object {
		key := keyTokens[i]
		pad := 0
		if alignKeys {
			pad = maxLen - len(key)
		}

		keyPart := key
		if f.Options.ColonBeforePropNamePadding {
			keyPart += ":" + strings.Repeat(" ", pad)
		} else {
			keyPart += strings.Repeat(" ", pad) + ":"
		}
		keyPrefix := f.indent(depth+1) + keyPart + colonPad

		childInline := ""
		canInline := m.Value.Complexity <= f.Options.MaxInlineComplexity && depth+1 > f.Options.AlwaysExpandDepth
		if canInline {
			childInline = f.inlineNode(m.Value)
			if len(keyPart)+len(colonPad)+len(childInline) > f.availableLineSpace(depth+1, 0) {
				canInline = false
			}
		}

		if canInline {
			line := keyPrefix + childInline
			if i < len(n.Object)-1 {
				line += ","
			}
			lines = append(lines, line)
			continue
		}

		childLines := f.formatNode(m.Value, depth+1)
		if len(childLines) == 0 {
			return []string{fmt.Sprintf("%sinvalid child", f.indent(depth+1))}
		}
		firstTrimmed := strings.TrimPrefix(childLines[0], f.indent(depth+1))
		lines = append(lines, keyPrefix+firstTrimmed)
		if len(childLines) > 1 {
			lines = append(lines, childLines[1:]...)
		}
		if i < len(n.Object)-1 {
			lines[len(lines)-1] += ","
		}
	}

	lines = append(lines, f.indent(depth)+"}")
	return lines
}

func (f *Formatter) tryFormatObjectValueArrayTable(n *Node, depth int, keyTokens []string, alignKeys bool, colonPad string) ([]string, bool) {
	if len(n.Object) < 2 {
		return nil, false
	}
	for _, m := range n.Object {
		if m.Value.Kind != KindArray || m.Value.Complexity > f.Options.MaxTableRowComplexity {
			return nil, false
		}
		for _, ch := range m.Value.Array {
			if ch.Complexity > f.Options.MaxTableRowComplexity {
				return nil, false
			}
		}
	}

	maxCols := 0
	for _, m := range n.Object {
		if len(m.Value.Array) > maxCols {
			maxCols = len(m.Value.Array)
		}
	}
	if maxCols == 0 {
		return nil, false
	}

	cols := make([]tableColumn, maxCols)
	for c := 0; c < maxCols; c++ {
		vals := make([]string, len(n.Object))
		numCol := true
		for r, m := range n.Object {
			if c >= len(m.Value.Array) {
				vals[r] = ""
				numCol = false
				continue
			}
			cell := m.Value.Array[c]
			vals[r] = f.inlineNode(cell)
			if !isNumericOrNullNode(cell) {
				numCol = false
			}
		}
		cols[c] = buildColumn(vals, numCol, f.Options.NumberListAlignment)
	}

	maxKeyLen := 0
	if alignKeys {
		for _, k := range keyTokens {
			if len(k) > maxKeyLen {
				maxKeyLen = len(k)
			}
		}
	}

	lines := []string{f.indent(depth) + "{"}
	preserveRight := false
	for _, row := range n.Object {
		if len(row.Value.Array) < maxCols {
			preserveRight = true
			break
		}
	}
	for i := range n.Object {
		cells := make([]string, maxCols)
		present := make([]bool, maxCols)
		for c := 0; c < len(n.Object[i].Value.Array); c++ {
			cells[c] = cols[c].cells[i]
			present[c] = true
		}
		arrInner := joinSparseTableParts(cells, present, cols, f.Options, preserveRight)
		arrVal := "[" + arrInner + "]"

		key := keyTokens[i]
		pad := 0
		if alignKeys {
			pad = maxKeyLen - len(key)
		}
		keyPart := key
		if f.Options.ColonBeforePropNamePadding {
			keyPart += ":" + strings.Repeat(" ", pad)
		} else {
			keyPart += strings.Repeat(" ", pad) + ":"
		}

		line := f.indent(depth+1) + keyPart + colonPad + arrVal
		if i < len(n.Object)-1 {
			line += ","
		}
		if len(line)-len(f.indent(depth+1)) > f.availableLineSpace(depth+1, 0) {
			return nil, false
		}
		lines = append(lines, line)
	}

	lines = append(lines, f.indent(depth)+"}")
	return lines, true
}

// Reformat is a convenience wrapper over Formatter.Reformat with recommended defaults.
func Reformat(input string) (string, error) {
	return NewFormatter().Reformat(input, 0)
}

// Serialize is a convenience wrapper over Formatter.Serialize with recommended defaults.
func Serialize(obj any) (string, error) {
	return NewFormatter().Serialize(obj, 0)
}

// Minify is a convenience wrapper over Formatter.Minify with recommended defaults.
func Minify(input string) (string, error) {
	return NewFormatter().Minify(input)
}
