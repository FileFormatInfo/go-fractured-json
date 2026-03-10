package fracturedjson

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type tableColumn struct {
	isNumber bool
	width    int
	cells    []string
}

func (f *Formatter) formatTableArray(n *Node, depth int) []string {
	if n.Kind != KindArray || len(n.Array) < 2 {
		return nil
	}
	if n.Complexity > f.Options.MaxTableRowComplexity+1 {
		return nil
	}

	if rows, ok := f.tableRowsForArrayRows(n.Array); ok {
		return f.packTableRows(rows, depth)
	}

	if rows, ok := f.tableRowsForObjectRows(n.Array); ok {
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

	return nil
}

func (f *Formatter) packTableRows(rows []string, depth int) []string {
	if len(rows) == 0 {
		return nil
	}
	lineLimit := f.availableLineSpace(depth+1, 0)
	if lineLimit > 4 {
		lineLimit -= 2
	}
	sep := ","
	if f.Options.CommaPadding {
		sep = ", "
	}

	packed := make([]string, 0)
	if len(rows) <= 2 {
		packed = append(packed, rows...)
		lines := []string{f.indent(depth) + "["}
		for i, row := range packed {
			suffix := ""
			if i < len(packed)-1 {
				suffix = ","
			}
			lines = append(lines, f.indent(depth+1)+row+suffix)
		}
		lines = append(lines, f.indent(depth)+"]")
		return lines
	}

	current := ""
	for _, row := range rows {
		if current == "" {
			current = row
			continue
		}
		candidate := current + sep + row
		if len(candidate) > lineLimit {
			packed = append(packed, current)
			current = row
			continue
		}
		current = candidate
	}
	if current != "" {
		packed = append(packed, current)
	}

	lines := []string{f.indent(depth) + "["}
	for i, row := range packed {
		suffix := ""
		if i < len(packed)-1 {
			suffix = ","
		}
		lines = append(lines, f.indent(depth+1)+row+suffix)
	}
	lines = append(lines, f.indent(depth)+"]")
	return lines
}

func (f *Formatter) tableRowsForArrayRows(rows []*Node) ([]string, bool) {
	for _, r := range rows {
		if r.Kind != KindArray || len(r.Array) == 0 || r.Complexity > f.Options.MaxTableRowComplexity {
			return nil, false
		}
	}
	width := len(rows[0].Array)
	for _, r := range rows {
		if len(r.Array) != width {
			return nil, false
		}
	}

	cols := make([]tableColumn, width)
	for c := 0; c < width; c++ {
		colCells := make([]string, len(rows))
		numberCol := true
		for r := 0; r < len(rows); r++ {
			cell := rows[r].Array[c]
			if cell.Complexity > f.Options.MaxTableRowComplexity {
				return nil, false
			}
			colCells[r] = f.inlineNode(cell)
			if !isNumericOrNullNode(cell) {
				numberCol = false
			}
		}
		cols[c] = buildColumn(colCells, numberCol, f.Options.NumberListAlignment)
	}

	out := make([]string, len(rows))
	for r := 0; r < len(rows); r++ {
		parts := make([]string, 0, width)
		for c := 0; c < width; c++ {
			parts = append(parts, cols[c].cells[r])
		}
		out[r] = "[" + joinTableParts(parts, cols, f.Options) + "]"
	}
	return out, true
}

func (f *Formatter) tableRowsForObjectRows(rows []*Node) ([]string, bool) {
	for _, r := range rows {
		if r.Kind != KindObject || len(r.Object) == 0 || r.Complexity > f.Options.MaxTableRowComplexity {
			return nil, false
		}
	}
	keys := make([]string, 0)
	seen := make(map[string]bool)
	for _, r := range rows {
		for _, m := range r.Object {
			if !seen[m.Name] {
				seen[m.Name] = true
				keys = append(keys, m.Name)
			}
		}
	}

	keyTokens := make([]string, len(keys))
	for i, k := range keys {
		b, _ := json.Marshal(k)
		keyTokens[i] = string(b)
	}

	rowVals := make([][]*Node, len(rows))
	for r := range rows {
		rowVals[r] = make([]*Node, len(keys))
		idxByName := make(map[string]*Node, len(rows[r].Object))
		for _, m := range rows[r].Object {
			idxByName[m.Name] = m.Value
		}
		for c, k := range keys {
			rowVals[r][c] = idxByName[k]
		}
	}

	valCols := make([]tableColumn, len(keys))
	for c := 0; c < len(keys); c++ {
		colNodes := make([]*Node, len(rows))
		allObjects := true
		numCol := true
		for r := 0; r < len(rows); r++ {
			cell := rowVals[r][c]
			colNodes[r] = cell
			if cell == nil {
				allObjects = false
				continue
			}
			if cell.Complexity > f.Options.MaxTableRowComplexity {
				return nil, false
			}
			if cell.Kind != KindObject {
				allObjects = false
			}
			if !isNumericOrNullNode(cell) {
				numCol = false
			}
		}

		if allObjects {
			if vals, ok := f.formatObjectColumnValues(colNodes); ok {
				valCols[c] = buildColumn(vals, false, f.Options.NumberListAlignment)
				continue
			}
		}

		vals := make([]string, len(rows))
		for r := 0; r < len(rows); r++ {
			if colNodes[r] == nil {
				vals[r] = ""
				continue
			}
			vals[r] = f.inlineNode(colNodes[r])
		}
		valCols[c] = buildColumn(vals, numCol, f.Options.NumberListAlignment)
	}

	colon := ":"
	if f.Options.ColonPadding {
		colon = ": "
	}

	preserveRight := false
	for rr := 0; rr < len(rows); rr++ {
		for c := 0; c < len(keys); c++ {
			if rowVals[rr][c] == nil {
				preserveRight = true
				break
			}
		}
		if preserveRight {
			break
		}
	}

	out := make([]string, len(rows))
	for r := 0; r < len(rows); r++ {
		cells := make([]string, len(keys))
		present := make([]bool, len(keys))
		rowCols := make([]tableColumn, len(keys))
		for c := 0; c < len(keys); c++ {
			rowCols[c] = tableColumn{isNumber: valCols[c].isNumber, width: len(keyTokens[c]) + len(colon) + valCols[c].width}
			if rowVals[r][c] == nil {
				continue
			}
			cells[c] = keyTokens[c] + colon + valCols[c].cells[r]
			present[c] = true
		}
		inner := joinSparseTableParts(cells, present, rowCols, f.Options, preserveRight)
		if inner == "" {
			return nil, false
		}
		if f.bracketPad(rows[r]) {
			out[r] = "{ " + inner + " }"
		} else {
			out[r] = "{" + inner + "}"
		}
	}
	return out, true
}

func (f *Formatter) formatObjectColumnValues(nodes []*Node) ([]string, bool) {
	keys := make([]string, 0)
	seen := make(map[string]bool)
	for _, n := range nodes {
		if n == nil || n.Kind != KindObject {
			return nil, false
		}
		for _, m := range n.Object {
			if !seen[m.Name] {
				seen[m.Name] = true
				keys = append(keys, m.Name)
			}
		}
	}
	if len(keys) == 0 {
		return nil, false
	}

	keyTokens := make([]string, len(keys))
	for i, k := range keys {
		b, _ := json.Marshal(k)
		keyTokens[i] = string(b)
	}

	rowVals := make([][]*Node, len(nodes))
	for r := range nodes {
		rowVals[r] = make([]*Node, len(keys))
		byName := make(map[string]*Node)
		for _, m := range nodes[r].Object {
			byName[m.Name] = m.Value
		}
		for c, k := range keys {
			rowVals[r][c] = byName[k]
		}
	}

	valCols := make([]tableColumn, len(keys))
	for c := 0; c < len(keys); c++ {
		vals := make([]string, len(nodes))
		numCol := true
		for r := 0; r < len(nodes); r++ {
			cell := rowVals[r][c]
			if cell == nil {
				vals[r] = ""
				continue
			}
			if cell.Complexity > f.Options.MaxTableRowComplexity {
				return nil, false
			}
			vals[r] = f.inlineNode(cell)
			if !isNumericOrNullNode(cell) {
				numCol = false
			}
		}
		valCols[c] = buildColumn(vals, numCol, f.Options.NumberListAlignment)
	}

	colon := ":"
	if f.Options.ColonPadding {
		colon = ": "
	}

	preserveRight := false
	for rr := range nodes {
		for c := 0; c < len(keys); c++ {
			if rowVals[rr][c] == nil {
				preserveRight = true
				break
			}
		}
		if preserveRight {
			break
		}
	}

	out := make([]string, len(nodes))
	for r := range nodes {
		cells := make([]string, len(keys))
		present := make([]bool, len(keys))
		rowCols := make([]tableColumn, len(keys))
		for c := 0; c < len(keys); c++ {
			rowCols[c] = tableColumn{isNumber: valCols[c].isNumber, width: len(keyTokens[c]) + len(colon) + valCols[c].width}
			if rowVals[r][c] == nil {
				continue
			}
			cells[c] = keyTokens[c] + colon + valCols[c].cells[r]
			present[c] = true
		}
		inner := joinSparseTableParts(cells, present, rowCols, f.Options, preserveRight)
		if inner == "" {
			return nil, false
		}
		out[r] = "{" + inner + "}"
	}

	return out, true
}

func joinSparseTableParts(cells []string, present []bool, cols []tableColumn, opts Options, preserveRightPadding bool) string {
	if len(cells) == 0 {
		return ""
	}
	sepLen := 1
	if opts.CommaPadding {
		sepLen = 2
	}

	colStart := make([]int, len(cells))
	for i := 1; i < len(cells); i++ {
		colStart[i] = colStart[i-1] + cols[i-1].width + sepLen
	}

	var b strings.Builder
	curLen := 0
	prevCol := -1
	lastPresent := -1
	for i := len(present) - 1; i >= 0; i-- {
		if present[i] {
			lastPresent = i
			break
		}
	}
	if lastPresent < 0 {
		return ""
	}
	for i := 0; i < len(cells); i++ {
		if !present[i] {
			continue
		}
		cell := cells[i]
		if len(cell) < cols[i].width {
			cell += strings.Repeat(" ", cols[i].width-len(cell))
		}
		if prevCol == -1 {
			b.WriteString(cell)
			curLen += len(cell)
			prevCol = i
			continue
		}

		placement := opts.TableCommaPlacement
		if placement == CommaBeforePaddingExceptNumbers && !cols[prevCol].isNumber {
			placement = CommaBeforePadding
		}
		if placement == CommaBeforePaddingExceptNumbers && cols[prevCol].isNumber {
			placement = CommaAfterPadding
		}

		if placement == CommaBeforePadding {
			current := b.String()
			trimmed := strings.TrimRight(current, " ")
			if len(trimmed) != len(current) {
				b.Reset()
				b.WriteString(trimmed)
				curLen = len(trimmed)
			}
			b.WriteString(",")
			curLen++
			if opts.CommaPadding {
				b.WriteString(" ")
				curLen++
			}
			if curLen < colStart[i] {
				pad := colStart[i] - curLen
				b.WriteString(strings.Repeat(" ", pad))
				curLen += pad
			}
		} else {
			if curLen < colStart[i]-sepLen {
				pad := (colStart[i] - sepLen) - curLen
				b.WriteString(strings.Repeat(" ", pad))
				curLen += pad
			}
			b.WriteString(",")
			curLen++
			if opts.CommaPadding {
				b.WriteString(" ")
				curLen++
			}
		}
		b.WriteString(cell)
		curLen += len(cell)
		prevCol = i
	}

	if preserveRightPadding || lastPresent < len(cols)-1 {
		totalWidth := colStart[len(cols)-1] + cols[len(cols)-1].width
		if curLen < totalWidth {
			b.WriteString(strings.Repeat(" ", totalWidth-curLen))
		}
		return b.String()
	}

	return strings.TrimRight(b.String(), " ")
}

func joinTableParts(parts []string, cols []tableColumn, opts Options) string {
	if len(parts) == 0 {
		return ""
	}
	commaPad := ""
	if opts.CommaPadding {
		commaPad = " "
	}
	var b strings.Builder
	for i := 0; i < len(parts); i++ {
		placement := opts.TableCommaPlacement
		if i < len(parts)-1 {
			if placement == CommaBeforePaddingExceptNumbers && !cols[i].isNumber {
				placement = CommaBeforePadding
			}
			if placement == CommaBeforePaddingExceptNumbers && cols[i].isNumber {
				placement = CommaAfterPadding
			}
		}

		part := parts[i]
		if i == len(parts)-1 {
			b.WriteString(strings.TrimRight(part, " "))
			continue
		}

		if placement == CommaBeforePadding {
			trimmed := strings.TrimRight(part, " ")
			padCount := len(part) - len(trimmed)
			b.WriteString(trimmed)
			b.WriteString(",")
			if padCount > 0 {
				b.WriteString(strings.Repeat(" ", padCount))
			}
			b.WriteString(commaPad)
			continue
		}

		b.WriteString(part)
		b.WriteString(",")
		if commaPad != "" {
			b.WriteString(commaPad)
		}
	}
	return b.String()
}

func buildColumn(values []string, numeric bool, mode NumberListAlignment) tableColumn {
	col := tableColumn{isNumber: numeric, cells: make([]string, len(values))}
	copy(col.cells, values)
	if !numeric {
		for _, v := range values {
			if len(v) > col.width {
				col.width = len(v)
			}
		}
		for i, v := range col.cells {
			col.cells[i] = v + strings.Repeat(" ", col.width-len(v))
		}
		return col
	}

	if mode == NumberNormalize {
		norm, ok := normalizeNumberColumn(values)
		if ok {
			col.cells = norm
			values = norm
		} else {
			mode = NumberLeft
		}
	}

	switch mode {
	case NumberRight:
		for _, v := range values {
			if len(v) > col.width {
				col.width = len(v)
			}
		}
		for i, v := range values {
			col.cells[i] = strings.Repeat(" ", col.width-len(v)) + v
		}
	case NumberDecimal:
		leftMax := 0
		rightMax := 0
		leftParts := make([]string, len(values))
		rightParts := make([]string, len(values))
		for i, v := range values {
			l, r := decimalParts(v)
			leftParts[i] = l
			rightParts[i] = r
			if len(l) > leftMax {
				leftMax = len(l)
			}
			if len(r) > rightMax {
				rightMax = len(r)
			}
		}
		for i := range values {
			l := strings.Repeat(" ", leftMax-len(leftParts[i])) + leftParts[i]
			r := rightParts[i] + strings.Repeat(" ", rightMax-len(rightParts[i]))
			if r == "" {
				col.cells[i] = l
			} else {
				col.cells[i] = l + r
			}
			if len(col.cells[i]) > col.width {
				col.width = len(col.cells[i])
			}
		}
	default:
		for _, v := range values {
			if len(v) > col.width {
				col.width = len(v)
			}
		}
		for i, v := range values {
			col.cells[i] = v + strings.Repeat(" ", col.width-len(v))
		}
	}
	return col
}

func isNumericOrNullNode(n *Node) bool {
	return n.Kind == KindNumber || n.Kind == KindNull
}

func decimalParts(s string) (string, string) {
	if s == "null" {
		return "null", ""
	}
	idxE := strings.IndexAny(s, "eE")
	mantissa := s
	exponent := ""
	if idxE >= 0 {
		mantissa = s[:idxE]
		exponent = s[idxE:]
	}
	idxDot := strings.IndexByte(mantissa, '.')
	if idxDot < 0 {
		return mantissa, exponent
	}
	return mantissa[:idxDot], mantissa[idxDot:] + exponent
}

func normalizeNumberColumn(values []string) ([]string, bool) {
	maxFrac := 0
	floatVals := make([]float64, len(values))
	isNull := make([]bool, len(values))
	for i, v := range values {
		if v == "null" {
			isNull[i] = true
			continue
		}
		dot := strings.IndexByte(v, '.')
		if dot >= 0 {
			fracPart := v[dot+1:]
			if idx := strings.IndexAny(fracPart, "eE"); idx >= 0 {
				fracPart = fracPart[:idx]
			}
			fracLen := len(strings.TrimRight(fracPart, "0"))
			if fracLen > maxFrac {
				maxFrac = fracLen
			}
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, false
		}
		floatVals[i] = n
	}

	if maxFrac > 9 {
		return nil, false
	}

	out := make([]string, len(values))
	for i := range values {
		if isNull[i] {
			out[i] = "null"
			continue
		}
		out[i] = strconv.FormatFloat(floatVals[i], 'f', maxFrac, 64)
	}
	return out, true
}
