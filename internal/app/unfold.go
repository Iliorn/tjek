package app

import (
	"strings"

	"github.com/Iliorn/tjek/todo"
)

// The task row under the cursor shows its whole title: what the title column
// cannot hold goes on in lines of its own under the row, at the pane's full
// width. The rows above it stay put, so in a list that is not scrolling the
// cursor steps one line per key.
//
// The renderers and the scroll clamp both read the lines a title takes from
// the functions here, so the rows drawn are the rows the cursor is kept inside.

// titleUnfoldMax is the most lines a title goes on for under its row. With the
// row itself that is about 145 characters in a 45-column window.
const titleUnfoldMax = 4

// titleUnfoldCap is titleUnfoldMax for a list of rows lines: never more than
// half of them, so a short pane still shows the selected row's neighbours.
func titleUnfoldCap(rows int) int { return max(min(titleUnfoldMax, rows/2), 0) }

// unfoldTitle splits a title into the part drawn in the row, at most firstW
// cells, and up to maxLines lines of at most restW cells for under it. A title
// that fits, or one with no lines to go on in, comes back clipped to the row.
func unfoldTitle(title string, firstW, restW, maxLines int) (first string, rest []string) {
	if maxLines <= 0 || firstW <= 0 || restW <= 0 || runeLen(title) <= firstW {
		return truncate(title, firstW), nil
	}
	clean := cleanText(title)
	first = wrapText(clean, firstW)[0]
	left := strings.TrimLeft(string([]rune(clean)[runeLen(first):]), " ")
	return first, clampLines(wrapText(left, restW), maxLines)
}

// taskTitleLeadW and historyTitleLeadW are what a task row and a history row
// draw before the title: the gutter and the status box.
const taskTitleLeadW = 6

var historyTitleLeadW = runeLen(cursorGap) + 4

// taskRowTitle is a task row's title cell and the lines under it, which are
// none unless cols.unfold allows some.
func (m *model) taskRowTitle(t *todo.Todo, cols listCols) (label string, rest []string) {
	prefix, text, badges := m.taskRowLabelIn(t, cols.deps)
	// One gap inside the column keeps a clipped title off the column after it.
	avail := cols.titleW - listColGap
	if firstW := avail - runeLen(prefix) - runeLen(badges); cols.unfold > 0 && firstW > 0 {
		text, rest = unfoldTitle(text, firstW, m.termWidth-8-taskTitleLeadW, cols.unfold)
	}
	return fitTaskRowLabel(prefix, text, badges, avail), rest
}

// subtaskRowTitle is taskRowTitle for a subtask row, whose title runs to the
// pane's edge: the row draws none of the list's other columns.
func (m *model) subtaskRowTitle(sub *todo.Todo, cols listCols) (label string, rest []string) {
	mark := ""
	if sub.IsTimerRunning() {
		mark = "⧗ "
	}
	// The row has no tag column to say it, and dim like its siblings it would
	// not be found among them.
	if sub.Status == todo.Pending && sub.Mine() {
		mark += mineMark + " "
	}
	lead := runeLen(cursorGap) + subtaskRowLeadW
	titleW := max(m.termWidth-8-lead-runeLen(mark), cols.titleW-subtaskIndentW, 10)
	first, rest := unfoldTitle(sub.Title, titleW, m.termWidth-8-lead, cols.unfold)
	return mark + first, rest
}

// historyRowTitle is taskRowTitle for a completed task's row.
func (m *model) historyRowTitle(t *todo.Todo, cols listCols) (label string, rest []string) {
	return unfoldTitle(t.Title, cols.titleW-listColGap, m.termWidth-8-historyTitleLeadW, cols.unfold)
}

// unfoldedLines draws the rest of the selected row's title, indented to where
// the title starts and in the selection's colours to the pane's edge.
func (m *model) unfoldedLines(rest []string, indent int) string {
	var b strings.Builder
	for _, line := range rest {
		s := strings.Repeat(" ", indent) + line
		b.WriteString(fastSelectedRow.render(s) +
			selectedRowTail(fastSelectedRow, runeLen(s), m.termWidth-8) + "\n")
	}
	return b.String()
}

// selectedUnfold is how many lines the selected title takes under its row in
// the list panel (the Tasks list, its history, or the list beside or above a
// task opened from a group), given at most maxLines. The panes under the Tags
// and Projects lists window themselves (groupPane).
func (m model) selectedUnfold(maxLines int) int {
	if maxLines <= 0 || m.cursor < 0 {
		return 0
	}
	if m.sideBySide() {
		listW, _ := sideColumns(m.termWidth - 6)
		m.termWidth = listW + 6
	}
	var rest []string
	switch tasks, drilled := m.drillTaskList(); {
	case drilled:
		if m.cursor >= len(tasks) {
			return 0
		}
		cols, nested := m.groupTaskCols(tasks, m.tab == tabTags, m.cursor)
		cols.unfold = maxLines
		if nested[m.cursor] {
			_, rest = m.subtaskRowTitle(&tasks[m.cursor], cols)
		} else {
			_, rest = m.taskRowTitle(&tasks[m.cursor], cols)
		}
	case m.showHistory:
		done := m.completedTodos()
		if m.cursor >= len(done) {
			return 0
		}
		cols := m.historyCols(done)
		cols.unfold = maxLines
		_, rest = m.historyRowTitle(&done[m.cursor], cols)
	default:
		row := m.visibleActiveWindow(m.cursor, m.cursor+1)
		if len(row) == 0 {
			return 0
		}
		cols := m.activeCols()
		cols.unfold = maxLines
		if row[0].ParentID != "" {
			_, rest = m.subtaskRowTitle(&row[0], cols)
		} else {
			_, rest = m.taskRowTitle(&row[0], cols)
		}
	}
	return len(rest)
}

// clampTaskListOffset keeps the selected task and the lines its title takes
// inside the list panel. Near the end of a list the offset may leave up to
// titleUnfoldMax lines blank: filling them would move every row, the cursor's
// with them, each time it stepped between a long title and a short one.
func (m *model) clampTaskListOffset(listLen int) {
	visible := m.taskListRows()
	under := m.selectedUnfold(titleUnfoldCap(visible))
	if last := m.cursor - (visible - under) + 1; m.listOffset < last {
		m.listOffset = last
	}
	m.listOffset = max(min(min(m.listOffset, m.cursor), listLen-visible+titleUnfoldMax), 0)
}
