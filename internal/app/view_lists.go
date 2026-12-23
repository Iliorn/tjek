package app

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Iliorn/tjek/rank"
	"github.com/Iliorn/tjek/todo"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// ── Tags list ─────────────────────────────────────────────────────────────────

func (m model) renderTagList() string {
	tags := m.getFilteredTagsForTab()

	if len(tags) == 0 {
		switch {
		case m.tagTabSearchQuery != "":
			return normalStyle.Render(tr("  No tags match your filter."))
		case len(m.cache.tagGroups) > 0:
			return m.nothingOpenNote(tr("  Every tag is finished."))
		}
		return strings.Join([]string{
			normalStyle.Render(tr("  No tags yet. Add tags to tasks in the detail view.")),
			dimStyle.Render(tr("  Tags group related tasks; this tab shows what is open in each.")),
		}, "\n")
	}

	return m.renderGroupRows(groupRows{
		nameHdr:    tr("Tag"),
		keys:       tags,
		sums:       m.cache.tagGroups,
		labelStyle: tagStyle,
		cursor:     m.tagTabCursor,
		start:      m.listOffset,
		count:      m.tagListVisibleRows(),
		label: func(key string) string {
			if key == untaggedKey {
				return tr("(untagged)")
			}
			return "#" + key + m.rankMarkSuffix("#"+key)
		},
		editing: func(key, lead, label string) (string, bool) {
			if m.mode != modeEditTag || m.editingTagName != key {
				return "", false
			}
			return tagSelectedStyle.Render(lead+label+" ") + m.inlineInputView(), true
		},
	})
}

// nothingOpenNote is what a Tags or Projects list says when hiding the
// finished groups has left it empty — which reads as an empty store unless it
// says where the rest went.
func (m model) nothingOpenNote(headline string) string {
	return normalStyle.Render(headline) + "\n" +
		dimStyle.Render(fmt.Sprintf(tr("  %s shows the finished ones."), effectiveKey("history", "h")))
}

// groupRows is one Tags or Projects list to draw.
type groupRows struct {
	nameHdr    string
	keys       []string
	sums       map[string]*groupSummary
	label      func(key string) string
	labelStyle lipgloss.Style
	// cursor is the selected row; start and count window the list.
	cursor, start, count int
	// editing draws the row being renamed in place, when it is this one.
	editing func(key, lead, label string) (string, bool)
}

// renderGroupRows draws a Tags or Projects list: the group, how much is open
// in it, how much of it is done (Taskwarrior's summary), how much is late
// when anything anywhere is, and when it last moved. What to
// do first in a group is its task list's first row, by score, under it.
// A finished group — shown only after h — is drawn dim throughout.
func (m model) renderGroupRows(g groupRows) string {
	b := getBuilder()
	defer putBuilder(b)

	openHdr, lateHdr, lastHdr := tr("Open"), tr("Overdue"), tr("Last")
	labelMax, openW, lateW, lastW := 0, runeLen(openHdr), runeLen(lateHdr), runeLen(lastHdr)
	doneHdr := tr("Done")
	doneW := max(runeLen(doneHdr), len("100%"))
	showLate := false
	for _, key := range g.keys {
		s := g.sums[key]
		labelMax = max(labelMax, runeLen(g.label(key)))
		openW = max(openW, len(strconv.Itoa(s.open)))
		lastW = max(lastW, runeLen(formatSince(s.last, m.frameTime)))
		showLate = showLate || s.overdue > 0
	}
	nameW := contentFitWidth(m.termWidth, labelMax, listColGap, runeLen(g.nameHdr)+listColGap)
	avail := m.termWidth - 8

	// A column that does not fit whole is left out: Last first, then Done,
	// then Overdue. How much is open stays longest.
	showDone, showLast := true, true
	rowW := func() int {
		w := len(cursorGap) + nameW + openW
		if showDone {
			w += listColGap + doneW
		}
		if showLate {
			w += listColGap + lateW
		}
		if showLast {
			w += listColGap + lastW
		}
		return w
	}
	for _, show := range []*bool{&showLast, &showDone, &showLate} {
		if rowW() <= avail {
			break
		}
		*show = false
	}
	// cell is one value right-aligned in its column behind the gap, or nothing
	// when the column is left out.
	cell := func(show bool, v string, w int) string {
		if !show {
			return ""
		}
		return strings.Repeat(" ", listColGap) + padLeft(v, w)
	}

	header := cursorGap + padRight(g.nameHdr, nameW) + padLeft(openHdr, openW) +
		cell(showDone, doneHdr, doneW) + cell(showLate, lateHdr, lateW) + cell(showLast, lastHdr, lastW)
	b.WriteString(headerStyle.Render(padRight(header, avail)) + "\n")

	end := min(g.start+g.count, len(g.keys))
	for i := max(g.start, 0); i < end; i++ {
		key := g.keys[i]
		s := g.sums[key]
		lead := cursorGap
		if i == g.cursor {
			lead = cursorMark
		}
		label := g.label(key)
		if row, ok := g.editing(key, lead, label); ok {
			b.WriteString(row + "\n")
			continue
		}
		name := padRight(truncate(label, nameW-1), nameW)
		open, late := strconv.Itoa(s.open), "─"
		if s.overdue > 0 {
			late = strconv.Itoa(s.overdue)
		}
		if s.finished() {
			open = "─"
		}
		openCell := padLeft(open, openW)
		// Of everything ever in the group, the share that is done.
		total := max(s.open+s.done, 1)
		doneCell := cell(showDone, fmt.Sprintf("%d%%", (s.done*100+total/2)/total), doneW)
		lateCell := cell(showLate, late, lateW)
		lastCell := cell(showLast, formatSince(s.last, m.frameTime), lastW)

		switch {
		case i == g.cursor:
			b.WriteString(selectedStyle.Render(padRight(lead+name+openCell+doneCell+lateCell+lastCell, avail)) + "\n")
		case s.finished():
			b.WriteString(doneCountStyle.Render(lead+name+openCell+doneCell+lateCell+lastCell) + "\n")
		default:
			lateStyle := dimStyle
			if s.overdue > 0 {
				lateStyle = overdueCountStyle
			}
			b.WriteString(g.labelStyle.Render(lead+name) +
				activeCountStyle.Render(openCell) +
				dimStyle.Render(doneCell) +
				lateStyle.Render(lateCell) +
				dimStyle.Render(lastCell) + "\n")
		}
	}
	return b.String()
}

func runeLen(s string) int { return len([]rune(s)) }

// renderGroupTaskRows draws rows from..from+count of a group's task list
// (groupTaskList) with the Tasks tab's own row renderer, so a task reads the
// same wherever you meet it. An open subtask listed under its open parent is
// drawn as the Tasks tab draws an unfolded one. sel is the drill cursor, or -1
// when the list is only a preview. The Project column is left out where every
// row would repeat the same name.
func (m model) renderGroupTaskRows(tasks []todo.Todo, from, count, sel int, showProject bool) []string {
	b := getBuilder()
	defer putBuilder(b)

	cols, nested := m.groupTaskCols(tasks, showProject, sel)
	pos := ""
	if sel >= 0 {
		pos = listPosLabel(sel, len(tasks))
	}
	renderListHeaderTitled(b, m.termWidth, false, cols, pos, tr("Tasks"))

	siblings := make(map[string]int)
	for i := range tasks {
		if nested[i] {
			siblings[tasks[i].ParentID]++
		}
	}
	seen := make(map[string]int)
	end := min(from+count, len(tasks))
	for i := range tasks[:end] {
		t := tasks[i]
		if nested[i] {
			idx := seen[t.ParentID]
			seen[t.ParentID]++
			if i >= from {
				b.WriteString(m.renderSubtaskLine(&t, idx, siblings[t.ParentID], cols, i, sel, sel >= 0))
			}
			continue
		}
		if i >= from {
			b.WriteString(m.renderTaskLineWithSet(&t, i, sel, sel >= 0, m.cache.overdueSet, cols))
		}
	}
	return strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
}

// groupTaskCols sizes the columns of a group's task list to the tasks it holds
// at the model's width, and reports which rows are nested subtasks. sel is the
// drill cursor (-1 for a preview), whose row the dependency view marks the
// neighbours of.
func (m model) groupTaskCols(tasks []todo.Todo, showProject bool, sel int) (listCols, []bool) {
	nested := m.groupNestedRows(tasks)
	deps := m.groupDepsFor(tasks, nested, sel)
	contentMax, tagsMax, projectMax := 0, 0, 0
	hasDue := false
	extraMax := map[string]int{}
	for i := range tasks {
		widenExtraMax(&m, &tasks[i], extraMax)
		// The width each row draws: a task row's whole label (badges
		// included), a subtask row's title behind its indent.
		if nested[i] {
			w := runeLen(tasks[i].Title) + subtaskIndentW
			if tasks[i].IsTimerRunning() {
				w += 2 // the ⧗ in front of the title
			}
			contentMax = max(contentMax, w)
		} else {
			contentMax = max(contentMax, taskRowLabelWidth(m.taskRowLabelIn(&tasks[i], deps)))
		}
		tagsMax = max(tagsMax, rowTagsWidth(tasks[i].Tags))
		hasDue = hasDue || !tasks[i].DueDate.IsZero()
		if showProject {
			projectMax = max(projectMax, runeLen(tasks[i].Project))
		}
	}
	cols := taskListColsShown(m.termWidth, false, contentMax, tagsMax, hasDue, dueColMax(tasks, m.frameTime), projectMax, m.columns, extraMax)
	cols.deps = deps
	return cols, nested
}

// groupFoldNote is the line the done tasks of a group fold into while
// finished work is hidden, or "" when there is nothing folded.
func (m model) groupFoldNote(s *groupSummary) string {
	if m.showFinishedGroups || s == nil || s.done == 0 {
		return ""
	}
	return dimStyle.Render(trCount("  ✓ %d done · %s shows them", s.done, s.done, effectiveKey("history", "h")))
}

// groupPaneHead is the top of the pane under a Tags or Projects list: the
// group's counts, and a small bar of how much of it is done.
func (m model) groupPaneHead(s *groupSummary, availW int) []string {
	if s == nil {
		return nil
	}
	lines := []string{normalStyle.Render(truncate("  "+trCount("%d open", s.open, s.open)+" · "+trCount("%d overdue", s.overdue, s.overdue)+" · "+trCount("%d done", s.done, s.done), availW))}
	if total := s.open + s.done; total > 0 {
		pct := float64(s.done) / float64(total)
		lines = append(lines, "  "+renderProgressBar(pct, groupBarWidth)+normalStyle.Render(fmt.Sprintf(" %3d%%", int(pct*100))))
	}
	return lines
}

// progressEighths maps a sub-cell fill (1–7 eighths) to its block element, so
// a bar moves in eighths of a cell rather than whole cells.
var progressEighths = [8]string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// renderUpdateProgress is the update's download as a bar in
// updateProgressGradient, with the percentage and the megabytes so far; with
// no size from the server, the megabytes alone.
func (m model) renderUpdateProgress() string {
	dl := m.updateDL
	label := activeCountStyle.Render(fmt.Sprintf(tr("Downloading %s"), dl.version) + "  ")
	mb := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/(1<<20)) }
	if dl.total <= 0 {
		return label + normalStyle.Render(mb(dl.done)+" MB")
	}
	pct := math.Min(float64(dl.done)/float64(dl.total), 1)
	return label + renderGradientBar(pct, updateBarWidth, updateProgressGradient) +
		normalStyle.Render(fmt.Sprintf(" %3d%%", int(pct*100))) +
		helpStyle.Render(" · "+mb(dl.done)+" / "+mb(dl.total)+" MB")
}

// updateBarWidth is the download bar's width in cells.
const updateBarWidth = 24

// renderProgressBar draws pct (0–1) as a barW-cell bar in tagProgressGradient,
// the unfilled rest as the faint track. Cells sharing a gradient step render
// as one run.
func renderProgressBar(pct float64, barW int) string {
	return renderGradientBar(pct, barW, tagProgressGradient)
}

// renderGradientBar is renderProgressBar in any gradient, dark to light
// along the filled part.
func renderGradientBar(pct float64, barW int, gradient []lipgloss.Style) string {
	var b strings.Builder
	grad := len(gradient)
	gradAt := func(pos float64) lipgloss.Style {
		return gradient[min(int(pos*float64(grad-1)), grad-1)]
	}
	eighths := min(int(math.Round(pct*float64(barW)*8)), barW*8)
	filled, partial := eighths/8, eighths%8
	run, runIdx := 0, -1
	for j := 0; j < filled; j++ {
		pos := 0.0
		if filled > 1 {
			pos = float64(j) / float64(filled-1)
		}
		idx := min(int(pos*float64(grad-1)), grad-1)
		if idx != runIdx && run > 0 {
			b.WriteString(gradient[runIdx].Render(strings.Repeat("█", run)))
			run = 0
		}
		runIdx = idx
		run++
	}
	if run > 0 {
		b.WriteString(gradient[runIdx].Render(strings.Repeat("█", run)))
	}
	empty := barW - filled
	if partial > 0 && filled < barW {
		// The partial glyph's unfilled part is its background, so it takes
		// the track's tint and the fill runs straight into it.
		b.WriteString(gradAt(float64(filled) / float64(barW)).Inherit(barTrackStyle).Render(progressEighths[partial]))
		empty--
	}
	if empty > 0 {
		b.WriteString(barTrackStyle.Render(strings.Repeat(barTrack, empty)))
	}
	return b.String()
}

// ── Stats ─────────────────────────────────────────────────────────────────────

// statsScopedTodos returns the task set the Stats tab aggregates: everything
// when no search is active, otherwise the top-level tasks matching the query
// (same compileSearch grammar as the Tasks list — #tag, @project, free text).
// Subtasks are dropped from the filtered form; every stats bucket reads
// top-level rows anyway, and the active `/query` chip already tells the user
// the page is scoped.
func (m model) statsScopedTodos() []*todo.Todo {
	all := m.allTodos()
	if m.searchQuery == "" && len(m.cache.outside) == 0 {
		return all
	}
	match := compileSearchWith(m.searchQuery, m.searchEnv())
	scoped := make([]*todo.Todo, 0, len(all))
	for _, t := range all {
		if t.ParentID == "" && !m.cache.outside[t.ID] && match(*t) {
			scoped = append(scoped, t)
		}
	}
	return scoped
}

// statsLabelCell is a Stats label padded to the label column, clipped so at
// least one space is left before the value: a translated label longer than
// the column would otherwise run straight into its number.
// daysBack is the start of the n days that end with today, today among them.
// The Stats windows are the last n days rather than calendar weeks and
// months, so a count does not drop to nothing on a Monday or the 1st.
func daysBack(today time.Time, n int) time.Time { return today.AddDate(0, 0, 1-n) }

// daysAhead is the end, exclusive, of the n days after today: the window of
// the deadlines that follow the ones due today, which are counted on their own.
func daysAhead(today time.Time, n int) time.Time { return today.AddDate(0, 0, n+1) }

func statsLabelCell(label string) string {
	return padRight(truncate(label, statsLabelWidth-1), statsLabelWidth)
}

func (m model) renderStatsList() string {
	b := getBuilder()
	defer putBuilder(b)

	now := m.frameTime
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	weekAhead := daysAhead(today, 7)
	weekAgo := daysBack(today, 7)
	twoWeeksAgo := daysBack(today, 14)
	monthAgo := daysBack(today, 30)
	twoMonthsAgo := daysBack(today, 60)

	var activeTasks, overdueTasks, dueToday, dueThisWeek int
	var doneToday, doneThisWeek, doneThisMonth, doneLastWeek, donePrevMonth int
	var createdThisWeek, createdThisMonth int
	var highPri, medPri, lowPri int
	var timeToDone []time.Duration
	var activeAges []time.Duration
	var oldestAge time.Duration
	oldestTitle := ""
	// Cycle time (start date→completed) of every completed task that had a
	// start date, bucketed by size (index = int(todo.Size)). A task can be
	// created well before it's started, so we measure from StartDate, not
	// CreatedAt; tasks with no start date don't contribute. Feeds the "Cycle
	// time by size" block below.
	var cycleBySize [3][]time.Duration
	var firstCreated time.Time

	scope := m.statsScopedTodos()
	for _, t := range scope {
		if t.ParentID != "" {
			continue
		}
		if firstCreated.IsZero() || t.CreatedAt.Before(firstCreated) {
			firstCreated = t.CreatedAt
		}
		if !t.CreatedAt.Before(weekAgo) {
			createdThisWeek++
		}
		if !t.CreatedAt.Before(monthAgo) {
			createdThisMonth++
		}
		if t.Status == todo.Done {
			if !t.CompletedAt.IsZero() {
				if i := int(t.Size); i >= 0 && i < len(cycleBySize) && !t.StartDate.IsZero() {
					// Skip anomalies where completion predates the start date.
					if d := t.CompletedAt.Sub(t.StartDate); d >= 0 {
						cycleBySize[i] = append(cycleBySize[i], d)
					}
				}
				if !t.CompletedAt.Before(today) {
					doneToday++
				}
				if !t.CompletedAt.Before(weekAgo) {
					doneThisWeek++
				}
				if !t.CompletedAt.Before(twoWeeksAgo) && t.CompletedAt.Before(weekAgo) {
					doneLastWeek++
				}
				if !t.CompletedAt.Before(monthAgo) {
					doneThisMonth++
					timeToDone = append(timeToDone, t.CompletedAt.Sub(t.CreatedAt))
				}
				if !t.CompletedAt.Before(twoMonthsAgo) && t.CompletedAt.Before(monthAgo) {
					donePrevMonth++
				}
			}
		} else {
			activeTasks++
			age := now.Sub(t.CreatedAt)
			activeAges = append(activeAges, age)
			if age > oldestAge {
				oldestAge = age
				oldestTitle = t.Title
			}
			switch {
			case t.IsOverdue():
				overdueTasks++
			case !t.DueDate.IsZero() && t.DueDate.Before(tomorrow):
				dueToday++
			case !t.DueDate.IsZero() && t.DueDate.Before(weekAhead):
				dueThisWeek++
			}
			switch t.Priority {
			case todo.PriorityHigh:
				highPri++
			case todo.PriorityMedium:
				medPri++
			default:
				lowPri++
			}
		}
	}

	// Median cycle time per size, computed once (medianDuration sorts in place).
	var medBySize [3]time.Duration
	var haveMed [3]bool
	for i := range cycleBySize {
		if len(cycleBySize[i]) > 0 {
			medBySize[i] = medianDuration(cycleBySize[i])
			haveMed[i] = true
		}
	}

	availW := m.termWidth - 8
	gradLen := len(statsGradient)

	// Lay sections out in up to three columns when there's room, so the page
	// stays short enough to fit a not-very-tall screen. minColW is only where
	// the search starts: the sections are built as thunks over colW/valW, and
	// the layout below takes the most columns whose lines all fit.
	const gap = 4
	const minColW = 37
	maxCols := (availW + gap) / (minColW + gap)
	if maxCols < 1 {
		maxCols = 1
	}
	if maxCols > 3 {
		maxCols = 3
	}
	var cols, colW, valW int
	setCols := func(n int) {
		cols, colW, valW = n, availW, statsValueWidth
		if n > 1 {
			colW = (availW - (n-1)*gap) / n
			valW = 5
		}
	}

	// stat writes one row sized to colW into sb (bar only if it fits).
	stat := func(sb *strings.Builder, label string, value, total int, showBar bool) {
		labelStr := statsLabelCell("  " + label)
		valStr := fmt.Sprintf("%d", value)
		barW := colW - statsLabelWidth - valW - 6
		if barW > statsBarWidth {
			barW = statsBarWidth
		}
		if !showBar || total <= 0 || barW < 6 {
			sb.WriteString(detailLabelStyle.Render(labelStr) + normalStyle.Render(valStr) + "\n")
			return
		}
		pct := float64(value) / float64(total)
		filled := int(pct * float64(barW))
		if filled > barW {
			filled = barW
		}
		var bar strings.Builder
		bar.Grow(barW * 4)
		for j := 0; j < filled; j++ {
			pos := 0.0
			if filled > 1 {
				pos = float64(j) / float64(filled-1)
			}
			gradIdx := int(pos * float64(gradLen-1))
			if gradIdx >= gradLen {
				gradIdx = gradLen - 1
			}
			bar.WriteString(statsGradient[gradIdx].Render("█"))
		}
		// The track shares one style for its whole run, so it costs one Render
		// call rather than one per cell (ARCHITECTURE.md, "Group same-style
		// runs").
		if empty := barW - filled; empty > 0 {
			bar.WriteString(barTrackStyle.Render(strings.Repeat(barTrack, empty)))
		}
		// Rounded, not truncated: 6 of 9 is 67%, and truncating each share of
		// a breakdown makes its rows add up to less than 100.
		sb.WriteString(detailLabelStyle.Render(labelStr) + normalStyle.Render(padRight(valStr, valW)) +
			bar.String() + dimStyle.Render(fmt.Sprintf(" %3.0f%%", pct*100)) + "\n")
	}

	section := func(build func(*strings.Builder)) func() string {
		return func() string {
			var sb strings.Builder
			build(&sb)
			return strings.TrimRight(sb.String(), "\n")
		}
	}

	workload := section(func(sb *strings.Builder) {
		sb.WriteString(statsHeaderStyle.Render(tr("  Workload")) + "\n")
		if overdueTasks > 0 {
			sb.WriteString(detailLabelStyle.Render(statsLabelCell("  "+tr("Overdue"))) +
				overdueCountStyle.Render(fmt.Sprintf("%d", overdueTasks)) + "\n")
		} else {
			stat(sb, tr("Overdue"), 0, 0, false)
		}
		stat(sb, tr("Due today"), dueToday, 0, false)
		stat(sb, tr("Due next 7 days"), dueThisWeek, 0, false)
		stat(sb, tr("Active total"), activeTasks, 0, false)
		// How often a completed task sat in the engine's top-5 at close —
		// the feedback loop for tuning the sequence biases. Hidden until
		// rank-stamped completions exist.
		if hits, rated := rank.HitStats(scope, rank.HitWindow); rated > 0 {
			stat(sb, tr("Seq hit (top-5)"), hits, rated, true)
		}
	})

	// flowSection renders a created/completed/net-backlog block with a trend
	// comparison against the previous equal-length period.
	flowSection := func(title, vsLabel string, created, completed, prevCompleted int) func() string {
		return section(func(sb *strings.Builder) {
			sb.WriteString(statsHeaderStyle.Render("  "+title) + "\n")
			stat(sb, tr("Created"), created, 0, false)
			stat(sb, tr("Completed"), completed, 0, false)
			net := created - completed
			netLabel := detailLabelStyle.Render(statsLabelCell(tr("  Net backlog")))
			switch {
			case net > 0:
				sb.WriteString(netLabel + overdueCountStyle.Render(fmt.Sprintf(tr("+%d ▲ growing"), net)) + "\n")
			case net < 0:
				sb.WriteString(netLabel + activeCountStyle.Render(fmt.Sprintf(tr("%d ▼ shrinking"), net)) + "\n")
			default:
				sb.WriteString(netLabel + dimStyle.Render(tr("±0 → steady")) + "\n")
			}
			trendArrow := "→"
			if completed > prevCompleted {
				trendArrow = "↑"
			} else if completed < prevCompleted {
				trendArrow = "↓"
			}
			sb.WriteString(detailLabelStyle.Render(statsLabelCell("  "+vsLabel)) +
				normalStyle.Render(fmt.Sprintf(tr("%d done vs %d  %s"), completed, prevCompleted, trendArrow)) + "\n")
		})
	}

	flow := flowSection(tr("Flow (last 7 days)"), tr("vs the 7 before"), createdThisWeek, doneThisWeek, doneLastWeek)
	flow30 := flowSection(tr("Flow (last 30 days)"), tr("vs prior 30d"), createdThisMonth, doneThisMonth, donePrevMonth)

	throughput := section(func(sb *strings.Builder) {
		sb.WriteString(statsHeaderStyle.Render(tr("  Throughput")) + "\n")
		ttdLabel := detailLabelStyle.Render(statsLabelCell(tr("  Time to done (30d)")))
		if len(timeToDone) > 0 {
			sb.WriteString(ttdLabel + normalStyle.Render(tr("median ")+formatDaysCompact(medianDuration(timeToDone))) + "\n")
		} else {
			sb.WriteString(ttdLabel + dimStyle.Render(tr("none yet")) + "\n")
		}
		if len(activeAges) > 0 {
			sb.WriteString(detailLabelStyle.Render(statsLabelCell(tr("  Median active age"))) +
				normalStyle.Render(formatDaysCompact(medianDuration(activeAges))) + "\n")
			// The title takes what the column has left after its age. In a
			// multi-column layout it asks for at least statsOldestMinW, which
			// overflows a column too narrow to say which task it is — and an
			// overflowing line is what sends the layout down a column.
			age := " (" + formatDaysCompact(oldestAge) + ")"
			oldestW := colW - statsLabelWidth - len([]rune(age))
			if want := min(len([]rune(oldestTitle)), statsOldestMinW); cols > 1 && oldestW < want {
				oldestW = want
			}
			sb.WriteString(detailLabelStyle.Render(statsLabelCell(tr("  Oldest active"))) +
				normalStyle.Render(truncate(oldestTitle, oldestW)) +
				dimStyle.Render(age) + "\n")
		}
	})

	priority := func() string { return "" }
	if activeTasks > 0 {
		priority = section(func(sb *strings.Builder) {
			sb.WriteString(statsHeaderStyle.Render(tr("  Active by priority")) + "\n")
			stat(sb, tr("↑ High"), highPri, activeTasks, true)
			stat(sb, tr("→ Medium"), medPri, activeTasks, true)
			stat(sb, tr("↓ Low"), lowPri, activeTasks, true)
		})
	}

	velocity := section(func(sb *strings.Builder) {
		sb.WriteString(statsHeaderStyle.Render(tr("  Completion velocity")) + "\n")
		stat(sb, tr("Today"), doneToday, 0, false)
		stat(sb, tr("Last 7 days"), doneThisWeek, 0, false)
		stat(sb, tr("Last 30 days"), doneThisMonth, 0, false)
		if doneThisWeek > 0 {
			sb.WriteString(detailLabelStyle.Render(statsLabelCell(tr("  Avg (7d)"))) +
				normalStyle.Render(fmt.Sprintf(tr("%.1f tasks/day"), float64(doneThisWeek)/7.0)) + "\n")
		}
	})

	// Size rows share one order (Small, Medium, Large) across both size blocks.
	sizeRows := []struct {
		label string
		idx   int
	}{
		{tr("Small"), int(todo.SizeSmall)},
		{tr("Medium"), int(todo.SizeMedium)},
		{tr("Large"), int(todo.SizeLarge)},
	}

	// Median calendar time from start date to completion, per size — the "how
	// long does a task of this size actually take once started" cue that feeds
	// the estimate. Only started+completed tasks contribute.
	cycleTime := section(func(sb *strings.Builder) {
		sb.WriteString(statsHeaderStyle.Render(tr("  Cycle time by size")) + "\n")
		for _, s := range sizeRows {
			label := detailLabelStyle.Render(statsLabelCell("  " + s.label))
			if haveMed[s.idx] {
				sb.WriteString(label + normalStyle.Render(formatDaysCompact(medBySize[s.idx])) +
					dimStyle.Render(fmt.Sprintf(" (n=%d)", len(cycleBySize[s.idx]))) + "\n")
			} else {
				sb.WriteString(label + dimStyle.Render(tr("none yet")) + "\n")
			}
		}
	})

	// When the list runs empty if the last 30 days go on: the open tasks over
	// how many it shrank by a day, tasks added counted against tasks closed. How
	// long a closed task took says nothing here, since the ones that lie waiting
	// are not among them. A list younger than 30 days is read over its own days,
	// and one younger than a week has no pace yet.
	projection := func() string { return "" }
	if activeTasks > 0 {
		projection = section(func(sb *strings.Builder) {
			sb.WriteString(statsHeaderStyle.Render(tr("  Projected backlog clear")) + "\n")
			paceLabel := detailLabelStyle.Render(statsLabelCell(tr("  Net pace (30d)")))
			clearLabel := detailLabelStyle.Render(statsLabelCell(tr("  Projected clear")))
			const window, minDays = 30, 7
			days := window
			if firstCreated.After(monthAgo) {
				days = int(math.Ceil(tomorrow.Sub(firstCreated).Hours() / 24))
			}
			if days < minDays {
				sb.WriteString(clearLabel + dimStyle.Render(tr("none yet")) + "\n")
				return
			}
			net := createdThisMonth - doneThisMonth
			sb.WriteString(paceLabel + normalStyle.Render(fmt.Sprintf(tr("%+.1f tasks/day"), float64(net)/float64(days))) + "\n")
			if net >= 0 {
				sb.WriteString(clearLabel + overdueCountStyle.Render(tr("not at this pace")) + "\n")
				return
			}
			left := time.Duration(float64(activeTasks*days) / float64(-net) * 24 * float64(time.Hour))
			sb.WriteString(clearLabel + normalStyle.Render("~"+formatDaysCompact(left)) + "\n")
		})
	}

	for n := maxCols; n > 1; n-- {
		setCols(n)
		var columns [][]string
		if n == 3 {
			// Keep the two Flow windows together in the middle column.
			columns = [][]string{
				stackSections(workload(), throughput(), cycleTime()),
				stackSections(flow(), flow30(), projection()),
				stackSections(priority(), velocity()),
			}
		} else {
			columns = [][]string{
				stackSections(workload(), flow(), flow30(), cycleTime()),
				stackSections(throughput(), priority(), velocity(), projection()),
			}
		}
		if linesFit(colW, columns...) {
			b.WriteString(zipColumns(colW, gap, columns...))
			return b.String()
		}
	}
	setCols(1)
	first := true
	for _, sec := range []func() string{workload, flow, flow30, throughput, cycleTime, priority, velocity, projection} {
		s := sec()
		if strings.TrimSpace(s) == "" {
			continue
		}
		if !first {
			b.WriteString("\n")
		}
		b.WriteString(s + "\n")
		first = false
	}

	return b.String()
}

// linesFit reports whether every line of every column is at most w cells wide.
func linesFit(w int, columns ...[]string) bool {
	for _, col := range columns {
		for _, line := range col {
			if ansi.StringWidth(line) > w {
				return false
			}
		}
	}
	return true
}

// stackSections concatenates non-empty section blocks into a line slice with a
// blank line between each.
func stackSections(sections ...string) []string {
	var lines []string
	for _, s := range sections {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, strings.Split(s, "\n")...)
	}
	return lines
}

// zipColumns places line slices side by side, each padded (ANSI-aware) to colW
// with a gap between. Every column but the last is truncated to colW so a long
// line can never bleed into its neighbour.
func zipColumns(colW, gap int, columns ...[]string) string {
	widths := make([]int, len(columns))
	for i := range widths {
		widths[i] = colW
	}
	return zipColumnsW(widths, gap, columns...)
}

// zipColumnsW is zipColumns with a width per column, for layouts whose columns
// are sized to what they hold rather than to an equal share.
func zipColumnsW(widths []int, gap int, columns ...[]string) string {
	maxLen := 0
	for _, col := range columns {
		if len(col) > maxLen {
			maxLen = len(col)
		}
	}
	var b strings.Builder
	pad := strings.Repeat(" ", gap)
	for i := 0; i < maxLen; i++ {
		for c, col := range columns {
			line := ""
			if i < len(col) {
				line = col[i]
			}
			if c == len(columns)-1 {
				b.WriteString(strings.TrimRight(line, " "))
				continue
			}
			w := 0
			if c < len(widths) {
				w = widths[c]
			}
			line = ansi.Truncate(line, w, "")
			if lw := ansi.StringWidth(line); lw < w {
				line += strings.Repeat(" ", w-lw)
			}
			b.WriteString(line + pad)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// medianDuration returns the median of ds, sorting in place.
func medianDuration(ds []time.Duration) time.Duration {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	mid := len(ds) / 2
	if len(ds)%2 == 0 {
		return (ds[mid-1] + ds[mid]) / 2
	}
	return ds[mid]
}

// formatDaysCompact is a tight form of formatDays ("~12d") for inline columns.
func formatDaysCompact(d time.Duration) string {
	days := d.Hours() / 24
	switch {
	case days < 1:
		return "<1d"
	case math.Round(days*10) < 100: // by what it shows: 9.96 days is "10d", not "10.0d"
		return fmt.Sprintf("%.1fd", days)
	default:
		return fmt.Sprintf("%.0fd", days)
	}
}

// ── Task lists ────────────────────────────────────────────────────────────────

func (m model) renderTaskList() string {
	active := m.activeTodos()
	if len(active) == 0 {
		if m.searchQuery != "" {
			return normalStyle.Render(tr("  No tasks match the filter."))
		}
		if m.focusFilter {
			return normalStyle.Render(tr("  No tasks due today or overdue. Nice!"))
		}
		// First-run guidance: show the quick-add syntax (English keywords stay
		// literal — they're parsing tokens, not display strings) plus a pointer to
		// the full help. Width-clip the example so it honours the no-wrap contract.
		availW := m.termWidth - 8
		return strings.Join([]string{
			normalStyle.Render(tr("  No tasks yet. Press 'a' to add one.")),
			"",
			dimStyle.Render(truncate(tr("  Try:  ")+tr("Buy milk #shopping due:friday p:high @home"), availW)),
			dimStyle.Render(tr("  Press ? for all keyboard shortcuts.")),
		}, "\n")
	}

	b := getBuilder()
	defer putBuilder(b)

	overdueSet := m.cache.overdueSet

	// Column widths (widest row content + widest tag cell) are derived from the
	// active set and cached by refreshTaskColMetrics, so the frame doesn't
	// rescan every task — see cache.go.
	cols := taskListColsShown(m.termWidth, false, m.cache.activeColContentMax, m.cache.activeColTagsMax, m.cache.activeColHasDue, dueColMax(m.cache.active, m.frameTime), m.cache.activeColProjectMax, m.columns, m.cache.activeColExtraMax)
	total := m.visibleActiveLen()
	// Cursor/total and sort status are shown in the Overview border title.
	renderListHeader(b, m.termWidth, false, cols, "")

	maxVisible := m.taskListRows()
	startIdx := m.listOffset
	if startIdx > total {
		startIdx = 0
	}
	endIdx := startIdx + maxVisible
	if endIdx > total {
		endIdx = total
	}
	// Materialize only the rows we draw, not the whole flattened list.
	window := m.visibleActiveWindow(startIdx, endIdx)

	for i := startIdx; i < endIdx; i++ {
		t := &window[i-startIdx]
		if t.ParentID == "" {
			b.WriteString(m.renderTaskLineWithSet(t, i, m.cursor, true, overdueSet, cols))
			continue
		}
		siblings := m.subtaskIDs(t.ParentID)
		subIdx := 0
		for j, id := range siblings {
			if id == t.ID {
				subIdx = j
				break
			}
		}
		b.WriteString(m.renderSubtaskLine(t, subIdx, len(siblings), cols, i, m.cursor, true))
	}
	free := maxVisible - (endIdx - startIdx)
	free -= m.renderWaitingBlock(b, free)
	m.renderClosedTodayBlock(b, free)
	return b.String()
}

// waitingBlockShown reports whether the Tasks list has the block of tasks
// waiting for their start date under it, given free spare rows. It wants the
// three rows the closed-today block does, and stands aside while a filter is
// on: a search narrows the list, and /waiting puts those tasks in it.
func (m model) waitingBlockShown(free int) bool {
	return free >= 3 && !m.showHistory && m.searchQuery == "" && !m.focusFilter && len(m.cache.waitingList) > 0
}

// renderWaitingBlock draws, under the active tasks, the tasks hidden until
// their start date, soonest first, each with the day it starts; it returns
// the rows it used. It is a read-out like the closed-today block below it:
// the tasks are out of the list on purpose, so the rows carry no cursor; ?
// names the filter that brings them into the list to be worked on. Without
// room for it (a long list, an open detail pane) nothing stands in for it: a
// count of them on the status line, away from the list, read as something
// stuck that could be neither seen nor cleared.
func (m model) renderWaitingBlock(b *strings.Builder, free int) int {
	if !m.waitingBlockShown(free) {
		return 0
	}
	list := m.cache.waitingList
	n := len(list)
	shown := min(n, free-2)
	avail := max(m.termWidth-12, 8)
	b.WriteString("\n")
	label := fmt.Sprintf(tr("  Waiting to start (%d)"), n)
	b.WriteString(dimStyle.Render(label) + "\n")
	for i := 0; i < shown; i++ {
		when := " · " + startsLong(list[i].StartDate)
		title := truncate(list[i].Title, max(avail-runeLen(when), 8))
		b.WriteString(fastDim.render("   ◷ "+title+when) + "\n")
	}
	return 2 + shown
}

// renderClosedTodayBlock fills unused rows at the bottom of the list pane with
// what the user closed today. The pane is a fixed-height box, so on any list
// shorter than the terminal those rows were drawn as blanks — a third of the
// screen on a normal day's list.
//
// It is a read-out, not a list: the rows carry no cursor and no keys, so
// nothing above them changes, and the block only ever occupies space the active
// list is not using. free is how many rows are going spare; the block declines
// to draw at all below the three it takes to be worth reading (a separating
// blank, its label, and one task). The set itself comes from the cache
// (refreshClosedToday) rather than from a scan of cache.done, which carries the
// user's history sort and is not ordered by completion time at all under
// historySortAlpha.
func (m model) renderClosedTodayBlock(b *strings.Builder, free int) {
	if free < 3 || m.showHistory {
		return
	}
	done := m.cache.closedToday
	n := len(done)
	if n == 0 {
		return
	}
	shown := n
	if max := free - 2; shown > max {
		shown = max
	}
	avail := m.termWidth - 12
	if avail < 8 {
		avail = 8
	}
	b.WriteString("\n")
	label := fmt.Sprintf(tr("  Closed today (%d)"), n)
	b.WriteString(dimStyle.Render(label) + "\n")
	for i := 0; i < shown; i++ {
		b.WriteString(dimStyle.Render("   ") +
			fastCheckDone.render("✓") +
			fastDim.render(" "+truncate(done[i].Title, avail)) + "\n")
	}
}

func (m model) renderHistoryList() string {
	completed := m.completedTodos()
	if len(completed) == 0 {
		if m.searchQuery != "" {
			return normalStyle.Render(tr("  No completed tasks match the filter."))
		}
		return normalStyle.Render(tr("  No completed tasks yet."))
	}

	b := getBuilder()
	defer putBuilder(b)

	contentMax := 0
	tagsMax := 0
	hasDue := false
	for i := range completed {
		if w := len([]rune(completed[i].Title)); w > contentMax {
			contentMax = w
		}
		if tw := rowTagsWidth(completed[i].Tags); tw > tagsMax {
			tagsMax = tw
		}
		if !completed[i].DueDate.IsZero() {
			hasDue = true
		}
	}
	// dueMax (0) is ignored for history — it forces its fixed 12-wide date column.
	cols := taskListColsShown(m.termWidth, true, contentMax, tagsMax, hasDue, 0, 0, m.columns, nil)
	// Cursor/total and sort status are shown in the History border title.
	renderListHeader(b, m.termWidth, true, cols, "")

	maxVisible := m.taskListRows()
	startIdx := m.listOffset
	endIdx := startIdx + maxVisible
	if endIdx > len(completed) {
		endIdx = len(completed)
	}
	if startIdx > len(completed) {
		startIdx = 0
	}

	for i := startIdx; i < endIdx; i++ {
		b.WriteString(m.renderHistoryLine(completed[i], i, m.cursor, true, cols))
	}
	return b.String()
}

func (m model) renderHistoryLine(t todo.Todo, index, cursor int, active bool, cols listCols) string {
	titleW := cols.titleW
	selected := index == cursor && active
	dueVal := ""
	if !t.DueDate.IsZero() {
		dueVal = t.DueDate.Format("02-01-06")
	}
	completedVal := ""
	if !t.CompletedAt.IsZero() {
		completedVal = t.CompletedAt.Format("02-01-06")
	}
	titleCol := padRight(truncate(t.Title, titleW-listColGap), titleW)
	// History rows get the same two-tone treatment as the active list: the
	// title at full strength, the dates dim. A completed task is a record, and
	// the record's subject is its title, not the day it closed.
	rowStyle, metaStyle := fastNormal, fastDim
	if selected {
		rowStyle, metaStyle = fastSelectedRow, fastSelectedDim
	}
	var r rowBuf
	r.add(rowStyle, cursorGap+"[")
	r.add(fastCheckDone, "✓")
	r.add(rowStyle, "] ")
	r.add(rowStyle, titleCol)
	if cols.showDue {
		r.add(metaStyle, padRight(dueVal, cols.dueW))
	}
	if cols.showLast {
		r.add(metaStyle, padRight(completedVal, 12))
	}

	contentW := m.termWidth - 8
	tagsStr, tagsDrawnW := "", 0
	if cols.showTags {
		tagsStr, tagsDrawnW = m.renderRowTags(&t, contentW-r.w, selected)
	}
	line := r.String()
	if selected {
		return line + tagsStr + selectedRowTail(fastSelectedRow, r.w+tagsDrawnW, contentW) + "\n"
	}
	return line + tagsStr + "\n"
}

// subtaskIndentW is how much narrower a subtask row's title is than its
// parent's: the indent and tree connector drawn in front of it.
const subtaskIndentW = 4

// subtaskRowLeadW is what a subtask row draws before its title: the indent,
// the tree connector and the checkbox ("   ├ [ ] ").
const subtaskRowLeadW = 9

func (m *model) renderSubtaskLine(sub *todo.Todo, subIndex, subTotal int, cols listCols, flatIndex, cursor int, active bool) string {
	connector := "├"
	if subIndex == subTotal-1 {
		connector = "└"
	}
	// A subtask row draws none of the list's other columns, so its title
	// runs on to the pane's edge rather than stopping at the title column.
	titleW := m.termWidth - 8 - runeLen(cursorGap) - subtaskRowLeadW
	mark := ""
	if sub.IsTimerRunning() {
		mark = "⧗ "
	}
	// The row has no tag column to say it, and dim like its siblings it would
	// not be found among them.
	needsYou := sub.Status == todo.Pending && sub.Mine()
	if needsYou {
		mark += mineMark + " "
	}
	titleW = max(titleW-runeLen(mark), cols.titleW-subtaskIndentW, 10)
	title := mark + truncate(sub.Title, titleW)
	cursorStr := cursorGap
	selected := flatIndex == cursor && active
	check := "[ ]"
	if sub.Status == todo.Done {
		check = "[✓]"
	} else if len(sub.TimeEntries) > 0 {
		check = "[>]"
	}
	body := "   " + connector + " " + check + " " + title

	if selected {
		return fastSelectedRow.render(cursorStr+body) +
			selectedRowTail(fastSelectedRow, len([]rune(cursorStr+body)), m.termWidth-8) + "\n"
	}
	if sub.Status == todo.Done {
		// Keep ✓ in checkDoneStyle so the done marker stays legible
		// against the surrounding dim row.
		return fastDim.render(cursorStr+"   "+connector+" [") +
			fastCheckDone.render("✓") +
			fastDim.render("] "+title) + "\n"
	}
	if needsYou {
		return fastNormal.render(cursorStr+body) + "\n"
	}
	return fastDim.render(cursorStr+body) + "\n"
}

// mineMark is the glyph a task that needs the person carries in lists
// (todo.TagMine).
const mineMark = "★"

// taskRowLabel splits a row's title cell into the three pieces fitTaskRowLabel
// lays out: the prefix (answers "can I pick this up?" at the left edge), the
// title text, and the badges (blocker/blocked arrows, recurrence, subtask
// progress). They are kept apart so a narrow column clips the title, which has
// slack in it, and never the badges, which change the decision.
//
// refreshTaskColMetrics sizes the title column from this same function, so the
// width it reserves and the width the row draws cannot drift. Priority has no
// glyph: it is already the largest term in the Score column.
func (m *model) taskRowLabel(t *todo.Todo) (prefix, text, badges string) {
	return m.taskRowLabelIn(t, nil)
}

// taskRowLabelIn is taskRowLabel in a group pane's dependency view d, where
// the step column takes the arrow's place: the first row of each step
// carries its number, and the step says what the arrow did.
func (m *model) taskRowLabelIn(t *todo.Todo, d *groupDeps) (prefix, text, badges string) {
	var p strings.Builder
	if d != nil {
		num := ""
		if d.first[t.ID] {
			num = strconv.Itoa(d.step[t.ID])
		}
		p.WriteString(padRight(num, d.stepW))
	}
	if t.IsTimerRunning() {
		p.WriteString("⧗ ")
	}
	// Someone (an agent, mostly) is on it: worth a cell before you pick it up.
	if _, ok := claimFor(m.claims, t, m.frameTime); ok {
		p.WriteString(claimMark + " ")
	}
	if t.Mine() {
		p.WriteString(mineMark + " ")
	}
	// One arrow, not two: a task in the middle of a chain is both, and the
	// half that decides whether you can start it is the one worth a cell.
	switch {
	case d != nil:
	case m.cache.blockedSet[t.ID]:
		p.WriteString("↧ ") // waiting on an unfinished dependency — sorts last
	case m.cache.blockerSet[t.ID]:
		p.WriteString("↥ ") // others depend on this — clearing it unblocks them
	}
	prefix = p.String()
	text = t.Title
	var b strings.Builder
	if t.IsRecurring() {
		b.WriteString(" ↻")
	}
	if subDone, subTotal := m.subtaskProgress(t.ID); subTotal > 0 {
		fmt.Fprintf(&b, " (%d/%d)", subDone, subTotal)
	}
	return prefix, text, b.String()
}

// taskRowLabelWidth is the display width taskRowLabel's three pieces draw
// together — what the title column has to hold for the row to render whole.
func taskRowLabelWidth(prefix, text, badges string) int {
	return len([]rune(prefix)) + len([]rune(text)) + len([]rune(badges))
}

// fitTaskRowLabel lays the three pieces into avail cells, clipping the title
// text and keeping the badges. When even prefix+badges overrun the column
// there is nothing left to protect, so the whole label is clipped as one
// string rather than drawn past the column's edge.
func fitTaskRowLabel(prefix, text, badges string, avail int) string {
	if avail <= 0 {
		return ""
	}
	fixed := len([]rune(prefix)) + len([]rune(badges))
	if fixed < avail {
		return prefix + truncate(text, avail-fixed) + badges
	}
	return truncate(prefix+text+badges, avail)
}

// rowBuf accumulates a task-list row as styled runs while tracking the plain
// display width it has emitted. Two things make it worth a type: the width has
// to be counted on the unstyled text (an SGR sequence is a dozen runes, and the
// tags cell and the selected-row tail are both positioned from this count), and
// consecutive runs that share a style are coalesced into one render call, so a
// row still costs a handful of escape sequences rather than one per column.
type rowBuf struct {
	out  strings.Builder
	run  strings.Builder
	cur  fastStyle
	open bool
	w    int
}

// add appends s in style st. Styles are compared by their cached SGR prefix and
// suffix rather than by the struct: fastStyle carries a lipgloss.Style, and it
// is the escape sequences, not the struct identity, that decide whether two
// runs can share one render call.
func (r *rowBuf) add(st fastStyle, s string) {
	if s == "" {
		return
	}
	if r.open && st.prefix == r.cur.prefix && st.suffix == r.cur.suffix {
		r.run.WriteString(s)
	} else {
		r.flush()
		r.cur, r.open = st, true
		r.run.WriteString(s)
	}
	r.w += len([]rune(s))
}

func (r *rowBuf) flush() {
	if !r.open || r.run.Len() == 0 {
		r.run.Reset()
		return
	}
	r.out.WriteString(r.cur.render(r.run.String()))
	r.run.Reset()
}

func (r *rowBuf) String() string {
	r.flush()
	r.open = false
	return r.out.String()
}

// rowPalette is the styles one task row is painted with. status carries
// whatever the row's state is saying — normal, overdue, blocked by something
// overdue, timer running — and meta is the dim tone the secondary columns are
// drawn in. alert is the state's own colour, for the cell the state is about
// (the due date of a late task).
//
// The row under the cursor takes the selection's colour, whatever its state:
// the selection background alone is too faint to find a red row by, so a
// late row that kept its red looked unselected. Its state still shows: a
// late task's due cell keeps its colour (alert), and a running timer its ⧗.
//
// Splitting the row across styles is the whole point: painting every cell
// in the status colour meant the score, the size and the project name shouted
// as loudly as the title, and an overdue row coloured its project name red —
// a cell that has nothing to do with being overdue.
type rowPalette struct {
	status fastStyle
	meta   fastStyle
	alert  fastStyle
}

func taskRowPalette(t *todo.Todo, hasOverdueDep, selected bool) rowPalette {
	alert, selAlert := fastNormal, fastSelectedRow
	switch {
	case t.IsTimerRunning():
		alert, selAlert = fastTimer, fastSelectedTimer
	case t.IsOverdue():
		alert, selAlert = fastOverdue, fastSelectedOverdue
	case hasOverdueDep:
		alert, selAlert = fastDepOverdue, fastSelectedDepOverdue
	}
	if selected {
		return rowPalette{fastSelectedRow, fastSelectedDim, selAlert}
	}
	return rowPalette{alert, fastDim, alert}
}

func (m *model) renderTaskLineWithSet(t *todo.Todo, index, cursor int, active bool, overdueSet map[string]bool, cols listCols) string {
	titleW := cols.titleW
	selected := index == cursor && active
	// The status box holds one fact: where this task stands (statusBox).
	// Blocked is not in it: the sort puts blocked work at the bottom, and the
	// ↧ before the title says why it is there.
	checkbox := m.boardCfg.statusBox(t)
	// The gutter holds the fold sign: + for a task whose subtasks are hidden,
	// - for one showing them. Task rows carry no cursor mark (see cursorMark):
	// the gutter is the one place the sign has room, set apart from the box.
	foldIcon := " "
	if m.subtaskCount(t.ID) > 0 {
		if m.expandedTasks[t.ID] {
			foldIcon = "-"
		} else {
			foldIcon = "+"
		}
	}
	// hasOverdueDep drives the row colour (see taskRowPalette), not a glyph.
	hasOverdueDep := t.HasOverdueDependencyFast(overdueSet)
	pal := taskRowPalette(t, hasOverdueDep, selected)

	dueVal := ""
	if !t.DueDate.IsZero() {
		dueVal = formatDueShort(t.DueDate, m.frameTime)
	}
	// The due cell is the one piece of metadata the status colour is actually
	// about, so it keeps the status tone when the task is late and drops to the
	// dim tone otherwise. That way a red cell in the Due column means the date
	// is the problem, instead of being one more cell in a uniformly red row.
	dueStyle := pal.meta
	if t.IsOverdue() || hasOverdueDep {
		dueStyle = pal.alert
	}

	prefix, text, badges := m.taskRowLabelIn(t, cols.deps)
	// Reserve one trailing space inside the column so a clipped title never
	// butts up against the Score column that follows.
	label := fitTaskRowLabel(prefix, text, badges, titleW-listColGap)

	// In a dependency view the rows tied to the selected one carry a mark in
	// the cell before the box: ↥ on what it waits on, ↧ on what waits on it,
	// the same arrows the Tasks tab puts before a blocker's or a waiter's title.
	depMark, depStyle := " ", pal.status
	if d := cols.deps; d != nil && !selected {
		switch {
		case d.selWaitsOn[t.ID]:
			depMark, depStyle = "↥", fastDepBlocker
		case d.waitsOnSel[t.ID]:
			depMark, depStyle = "↧", fastDepWaiting
		}
	}

	var r rowBuf
	r.add(pal.status, foldIcon)
	r.add(depStyle, depMark)
	r.add(pal.status, checkbox+" ")
	r.add(pal.status, padRight(label, titleW))
	if cols.showLast {
		// Score reads as a percent of the current field (rank/score.go): "82%"
		// says how close to the top this is, where a bare "24.4" only said "a
		// number". Right-aligned in the field so every score ends in the same
		// column and the % signs line up; the field's trailing listColGap is
		// the gap to Due.
		score := m.rank.FormatPercent(m.rankedScore(t))
		if rank.StartsLater(t, m.frameTime) {
			score = startsCell(t.StartDate, m.frameTime)
		}
		r.add(pal.meta, padRight(padLeft(truncate(score, cols.lastW-listColGap), cols.lastW-listColGap), cols.lastW))
	}
	if cols.showDue {
		// Right-aligned for the same reason: "2d" and "20-09-27" share a right
		// edge, so the gap to Size is the same on every row.
		r.add(dueStyle, padRight(padLeft(dueVal, cols.dueW-listColGap), cols.dueW))
	}
	if cols.showSize {
		// One letter at the column's left edge, under its header; the column
		// carries its own trailing gap, the same way every other column does.
		r.add(pal.meta, padRight(strings.ToLower(t.Size.Letter()), cols.sizeW))
	}
	if cols.showProject {
		// Truncate at projectW-listColGap so the column always leaves its full
		// gap before the tags, clipped name or not.
		r.add(pal.meta, padRight(truncate(t.Project, cols.projectW-listColGap), cols.projectW))
	}
	for _, x := range cols.extras {
		if x.show {
			r.add(pal.meta, padRight(truncate(x.col.value(m, t), x.w-listColGap), x.w))
		}
	}

	contentW := m.termWidth - 8
	tagsStr, tagsDrawnW := "", 0
	if cols.showTags {
		tagsStr, tagsDrawnW = m.renderRowTags(t, contentW-r.w, selected)
	}
	line := r.String()
	if selected {
		return line + tagsStr + selectedRowTail(pal.status, r.w+tagsDrawnW, contentW) + "\n"
	}
	return line + tagsStr + "\n"
}

// ── Projects ──────────────────────────────────────────────────────────────────

func (m model) renderProjectListContent(projects []string) string {
	if len(projects) == 0 {
		switch {
		case m.searchQuery != "":
			return normalStyle.Render(tr("  No projects match the filter."))
		case len(m.cache.projectGroups) > 0:
			return m.nothingOpenNote(tr("  Every project is finished."))
		}
		return normalStyle.Render(tr("  No projects yet. Add a project to a task first."))
	}
	return m.renderGroupRows(groupRows{
		nameHdr:    tr("Project"),
		keys:       projects,
		sums:       m.cache.projectGroups,
		labelStyle: normalStyle,
		cursor:     m.projectCursor,
		start:      m.listOffset,
		count:      m.projectListVisibleRows(),
		label: func(key string) string {
			mark := m.rankMarkSuffix("@" + key)
			if _, ok := m.shared.find(key); ok {
				return key + sharedMark + mark
			}
			return key + mark
		},
		editing: func(key, lead, _ string) (string, bool) {
			if m.mode != modeEditProjectInline || key != m.editingProjectName {
				return "", false
			}
			return normalStyle.Render(lead) + m.inlineInputView(), true
		},
	})
}

// renderDrillTaskList renders a drill-in task list as the list panel (a tag's
// or project's list beside or above an opened task),
// windowed to the rows the clamp keeps the cursor in, with the done tasks'
// fold line under the last row when there is room for it. The Project column
// is shown where the rows can differ in it. visible is drillTaskVisibleRows
// read on the full model: m.termWidth is already narrowed to the column's
// share by the caller, and a narrowed copy answers height questions for a
// layout that is not the one on screen.
func (m model) renderDrillTaskList(tasks []todo.Todo, s *groupSummary, showProject bool, visible int) []string {
	fold := m.groupFoldNote(s)
	if len(tasks) == 0 {
		lines := []string{dimStyle.Render(tr("  Nothing open here."))}
		if fold != "" {
			lines = append(lines, fold)
		}
		return lines
	}
	start := min(m.listOffset, len(tasks))
	lines := m.renderGroupTaskRows(tasks, start, visible, m.cursor, showProject)
	if fold != "" && start+visible >= len(tasks) && len(tasks)-start < visible {
		lines = append(lines, fold)
	}
	return lines
}

// ── Settings list ─────────────────────────────────────────────────────────────

// Settings is one pane of grouped rows, laid out in two columns when the
// terminal is wide enough. The groups say which control belongs to what
// ("Listen address" and "Token" are the sync server's own). Titles are held in English and
// passed through tr() at render time — a package var would freeze them before
// applyLang runs.
type settingsGroup struct {
	title string
	rows  []int
	// preview draws the top-N ranking under this group's rows. It is the whole
	// account the bias knobs give of themselves, so it sits with them rather
	// than at the foot of the pane where a knob change would scroll it away.
	preview bool
}

var settingsGroups = []settingsGroup{
	{title: "General", rows: []int{
		settingName,
		settingStartTab,
		settingAutoCloseParent,
		settingAutoCloseSubtasks,
		settingSubtaskTags,
		settingHideWaiting,
		settingShowBoard,
		settingShowGroups,
		settingStages,
	}},
	{title: "Appearance", rows: []int{
		settingTheme,
		settingLanguage,
		settingDetailPos,
	}},
	{title: "Columns", rows: settingColumnRows()},
	{title: "Sequencer", preview: true, rows: []int{
		settingBiasDeadline,
		settingBiasPriority,
		settingBiasMomentum,
		settingAging,
	}},
	{title: "Sync", rows: []int{
		settingSyncServer,
		settingSyncToken,
		settingSyncAuto,
		settingSyncBoard,
		settingSyncNow,
	}},
	{title: "Shared projects", rows: []int{
		settingShareJoin,
	}},
	{title: "Server", rows: []int{
		settingServerOn,
		settingServerListen,
		settingServerToken,
	}},
	{title: "Export", rows: []int{
		settingExportFolder,
		settingImportFile,
	}},
	{title: "Data", rows: []int{
		settingDataFolder,
	}},
	{title: "Keys", rows: settingKeyRows()},
	{title: "About", rows: []int{
		settingVersion,
		settingCheckUpdate,
	}},
}

// settingColumnRows are the Columns page's rows, one per listColumnKeys entry.
func settingColumnRows() []int {
	rows := make([]int, len(listColumnKeys))
	for i := range rows {
		rows[i] = settingColFirst + i
	}
	return rows
}

// listColumnLabels names each column on the Columns page, in English.
var listColumnLabels = map[string]string{
	"score": "Score", "due": "Due", "size": "Size", "project": "Project",
	"tags": "Tags", "waits": "Waits on", "blocks": "Blocks", "start": "Start", "created": "Created",
	"changed": "Changed", "time": "Time", "priority": "Priority", "comment": "Last comment",
	"id": "ID",
}

// settingsSelectable reports whether the cursor may land on a row. Version is
// a fact, not a control: enter on it did nothing, so stopping there was a dead
// step in the middle of the list.
func settingsSelectable(id int) bool { return id != settingVersion }

// settingsRowVisible hides the rows that configure something this machine is
// not doing. The bind address and the server token describe an endpoint that
// only exists while the server runs, so on a client — which is most installs —
// they were two rows of setup for a thing the user had already said no to.
//
// Turning the server on is what brings them back, and that stays reachable
// without them: the Enabled row asks for the token itself (serverStartFlow)
// when there is none, rather than sending the user to a row it just hid.
func (m model) settingsRowVisible(id int) bool {
	switch id {
	case settingServerListen, settingServerToken:
		return m.inprocServer != nil || m.serverExternal
	// Likewise the rows that act on a sync connection wait for one: until the
	// address and token are in, Automatic and Sync now could only answer
	// "set the server first", and the page's intro says so instead.
	case settingSyncAuto, settingSyncBoard, settingSyncNow:
		return m.syncCfg.ready()
	}
	return true
}

// settingsIntro is the line or two under the section bar that says what a page
// is for. Sync and Server read alike and do opposite things — one connects to
// a server, the other makes this machine one — so those two pages open by
// saying which they are. Data says what choosing a folder does before
// anyone does it.
func (m model) settingsIntro(g settingsGroup) []string {
	switch g.title {
	case "Sync":
		intro := []string{tr("Connect this device to the tjek server one of your machines runs, so they share tasks.")}
		if !m.syncCfg.ready() {
			intro = append(intro, tr("Set the server's address and token to start syncing."))
		}
		return intro
	case "Server":
		return []string{tr("Make this machine the server your other devices sync with. One machine is enough.")}
	case "Data":
		return []string{tr("Where tjek keeps your tasks and settings. Choose a folder to move them there.")}
	}
	return nil
}

// settingsEditsText marks the rows whose enter opens a text editor. They render
// with a trailing mark so an editable value can be told apart from a ‹ cycled ›
// one without pressing anything.
func settingsEditsText(id int) bool {
	if _, ok := settingKeyAction(id); ok {
		return true
	}
	switch id {
	case settingStages, settingSyncServer, settingSyncToken, settingServerListen, settingServerToken,
		settingExportFolder, settingImportFile, settingName, settingShareJoin, settingDataFolder:
		return true
	}
	return false
}

// settingsEditMark is the affordance on a row that opens an editor.
const settingsEditMark = " ⏎"

// settingsNavOrder returns the linear up/down traversal order: the groups in
// the order they are drawn, each top→bottom. Rows the cursor cannot land on —
// unselectable or hidden by the current state — are left out here, so every
// caller inherits the skip.
func (m model) settingsNavOrder() []int {
	out := make([]int, 0, numSettingsRows)
	for _, g := range settingsGroups {
		for _, id := range g.rows {
			if settingsSelectable(id) && m.settingsRowVisible(id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// visibleGroupRows is the group's rows minus the ones the current state hides.
// It returns the group's own slice when nothing is hidden, which is the common
// case and the one worth not allocating for.
func (m model) visibleGroupRows(g settingsGroup) []int {
	hidden := false
	for _, id := range g.rows {
		if !m.settingsRowVisible(id) {
			hidden = true
			break
		}
	}
	if !hidden {
		return g.rows
	}
	out := make([]int, 0, len(g.rows))
	for _, id := range g.rows {
		if m.settingsRowVisible(id) {
			out = append(out, id)
		}
	}
	return out
}

// settingsGroupOf is the index in settingsGroups of the group row id is in.
func settingsGroupOf(id int) int {
	for i, g := range settingsGroups {
		if slices.Contains(g.rows, id) {
			return i
		}
	}
	return 0
}

// settingsGroupJump moves the cursor to the first row of the next or previous
// group from the cursor's, skipping a group with no row it can land on, and
// goes round from the last group to the first and back: ←/→, as in the
// detail pane.
func (m *model) settingsGroupJump(dir int) {
	n := len(settingsGroups)
	cur := settingsGroupOf(m.settingsCursor)
	for step := 1; step < n; step++ {
		g := ((cur+dir*step)%n + n) % n
		for _, id := range settingsGroups[g].rows {
			if settingsSelectable(id) && m.settingsRowVisible(id) {
				m.settingsCursor = id
				return
			}
		}
	}
}

// settingsSectionBar names the Settings groups above the pane, the cursor's
// lit, so ←/→ say where they go.
func (m model) settingsSectionBar(width int) string {
	labels := make([]string, len(settingsGroups))
	for i, g := range settingsGroups {
		labels[i] = tr(g.title)
	}
	return sectionBar(labels, settingsGroupOf(m.settingsCursor), true, width)
}

// settingsCursorStep moves the settings cursor by delta within its page,
// going round from the last row to the first and back, as the other lists
// do. ↓ on a page's last row used to carry on into the next group, so
// looping through one page's few rows meant turning pages instead; ←/→
// already turn them.
func (m model) settingsCursorStep(cur, delta int) int {
	var order []int
	for _, id := range settingsGroups[settingsGroupOf(cur)].rows {
		if settingsSelectable(id) && m.settingsRowVisible(id) {
			order = append(order, id)
		}
	}
	if len(order) == 0 {
		return cur
	}
	idx := max(slices.Index(order, cur), 0)
	return order[((idx+delta)%len(order)+len(order))%len(order)]
}

// renderSettingsSection builds the unboxed Settings content and, with it, the
// line the cursor row is drawn on (-1 when the cursor is on nothing visible).
// The pane scrolls by that number, and it comes back from the renderer rather
// than from a parallel line-counting function: headings, group separators and
// the bias preview all sit between the rows, and a second place counting them
// is a second place to get them wrong. w is the content width available (no
// outer borders); the pane builder applies the final per-line width contract.
func (m model) renderSettingsSection(w int) (string, int) {
	if w < 8 {
		w = 8
	}
	labels := map[int]string{
		settingBiasDeadline:      tr("Deadline pressure"),
		settingBiasPriority:      tr("Priority focus"),
		settingBiasMomentum:      tr("Momentum bias"),
		settingAging:             tr("Aging increases score"),
		settingAutoCloseParent:   tr("Auto-close parent"),
		settingAutoCloseSubtasks: tr("Auto-close subtasks"),
		settingShowBoard:         tr("Kanban board"),
		settingShowGroups:        tr("Tags and projects"),
		settingTheme:             tr("Theme"),
		settingLanguage:          tr("Language"),
		settingDetailPos:         tr("Detail pane"),
		settingStartTab:          tr("Start on"),
		settingStages:            tr("Board columns"),
		settingSyncAuto:          tr("Sync automatically"),
		settingSyncBoard:         tr("Sync board columns"),
		settingSyncServer:        tr("Server address"),
		settingSyncToken:         tr("Token"),
		settingSyncNow:           tr("Sync now"),
		settingServerOn:          tr("Run server here"),
		settingServerListen:      tr("Listen address"),
		settingServerToken:       tr("Token"),
		settingVersion:           tr("Version"),
		settingCheckUpdate:       tr("Check for updates"),
		settingExportFolder:      tr("Auto-export folder"),
		settingImportFile:        tr("Import from file"),
		settingDataFolder:        tr("Data folder"),
		settingSubtaskTags:       tr("Subtasks copy tags"),
		settingHideWaiting:       tr("Hide until start date"),
		settingName:              tr("Your name"),
		settingShareJoin:         tr("Join a project"),
	}
	for i, key := range listColumnKeys {
		labels[settingColFirst+i] = tr(listColumnLabels[key])
	}
	for i, action := range keyPageActions {
		labels[settingKeyFirst+i] = tr(keyActionLabels[action])
	}
	agingVal := tr("Off")
	if m.rank.Biases.Aging {
		agingVal = tr("On")
	}
	autoCloseVal := tr("Off")
	if m.autoCloseParent {
		autoCloseVal = tr("On")
	}
	showBoardVal := tr("Off")
	if m.boardCfg.shown {
		showBoardVal = tr("On")
	}
	showGroupsVal := tr("Off")
	if m.boardCfg.groups {
		showGroupsVal = tr("On")
	}
	autoCloseSubsVal := tr("Off")
	if m.autoCloseSubtasks {
		autoCloseSubsVal = tr("On")
	}
	subtaskTagsVal := tr("Off")
	if m.subtaskTags {
		subtaskTagsVal = tr("On")
	}
	hideWaitingVal := tr("Off")
	if m.hideWaiting {
		hideWaitingVal = tr("On")
	}
	syncAutoVal := tr("Off")
	if m.autoSync {
		syncAutoVal = tr("On")
	}
	syncBoardVal := tr("Off")
	if m.boardCfg.sync {
		syncBoardVal = tr("On")
	}
	syncServerVal := tr("not set")
	if m.syncCfg.URL != "" {
		syncServerVal = m.syncCfg.URL
	}
	syncTokenVal := tr("not set")
	if m.syncCfg.Token != "" {
		syncTokenVal = "•••• " + tr("set")
	}
	// Off is the answer for every machine that is not the hub. The token is
	// only needed to turn this on, and toggleServer says so when they try.
	serverState := tr("Off")
	switch {
	case m.inprocServer != nil:
		serverState = tr("On")
	case m.serverExternal:
		serverState = tr("external")
	}
	serverTokenVal := tr("not set")
	if m.syncCfg.ServerToken != "" {
		serverTokenVal = "•••• " + tr("set")
		// Flagged where it can be fixed: the row that edits it. The reason
		// itself lives in `tjek doctor`; here there is only room to say that
		// it is worth replacing and which key does that.
		if weakSyncToken(m.syncCfg.ServerToken) != "" {
			serverTokenVal = "•••• " + tr("weak token; ctrl+g on this row generates a strong one")
		}
	}
	values := map[int]string{
		settingBiasDeadline:      biasPickerValue(m.rank.Biases.Deadline),
		settingBiasPriority:      biasPickerValue(m.rank.Biases.Priority),
		settingBiasMomentum:      biasPickerValue(m.rank.Biases.Momentum),
		settingAging:             "‹ " + agingVal + " ›",
		settingAutoCloseParent:   "‹ " + autoCloseVal + " ›",
		settingAutoCloseSubtasks: "‹ " + autoCloseSubsVal + " ›",
		settingShowBoard:         "‹ " + showBoardVal + " ›",
		settingShowGroups:        "‹ " + showGroupsVal + " ›",
		settingTheme:             "‹ " + m.themeName + " ›",
		settingLanguage:          "‹ " + activeLang.displayName() + " ›",
		settingDetailPos:         "‹ " + trDetailPos(m.detailPos) + " ›",
		settingStartTab:          "‹ " + trStartTab(m.startTab) + " ›",
		settingStages:            m.boardCfg.stagesDisplay(),
		settingSyncAuto:          "‹ " + syncAutoVal + " ›",
		settingSyncBoard:         "‹ " + syncBoardVal + " ›",
		settingSyncServer:        syncServerVal,
		settingSyncToken:         syncTokenVal,
		settingSyncNow:           tr("press enter to sync"),
		settingServerOn:          "‹ " + serverState + " ›",
		settingServerListen:      m.syncCfg.listenAddr(),
		settingServerToken:       serverTokenVal,
		settingVersion:           appVersion,
		settingCheckUpdate:       tr("press enter to check"),
		settingExportFolder:      exportFolderDisplay(m.exportFolder),
		settingImportFile:        tr("choose a file"),
		settingDataFolder:        dataFolderDisplay(),
		settingSubtaskTags:       "‹ " + subtaskTagsVal + " ›",
		settingHideWaiting:       "‹ " + hideWaitingVal + " ›",
		settingName:              authorName(appSettings{Name: m.userName}),
		settingShareJoin:         m.sharedJoinDisplay(),
	}
	for i, key := range listColumnKeys {
		v := tr("Off")
		if m.columns[key] {
			v = tr("On")
		}
		values[settingColFirst+i] = "‹ " + v + " ›"
	}
	for i, action := range keyPageActions {
		values[settingKeyFirst+i] = keyRowValue(action)
	}

	// One label column across every group, so the values line up down the
	// whole pane rather than stepping in and out at each heading.
	labelW := 0
	for _, g := range settingsGroups {
		for _, id := range m.visibleGroupRows(g) {
			if n := len([]rune(labels[id])); n > labelW {
				labelW = n
			}
		}
	}
	labelW += 2

	// renderRow draws a row within maxW cells. The value is clipped before the
	// edit mark is added, so a long value ("Board columns" on a narrow pane)
	// loses its tail and keeps the ⏎ that says enter edits it.
	renderRow := func(id, maxW int) string {
		cursor := cursorGap
		labelStyle := normalStyle
		if id == m.settingsCursor {
			cursor = selectedStyle.Render(cursorMark)
			labelStyle = selectedStyle
		}
		valueW := maxW - len([]rune(cursorGap)) - labelW
		value := values[id]
		if settingsEditsText(id) {
			value = truncate(value, valueW-len([]rune(settingsEditMark))) + settingsEditMark
		} else {
			value = truncate(value, valueW)
		}
		return cursor + labelStyle.Render(padRight(labels[id], labelW)) + helpStyle.Render(value)
	}

	// The pane is a page per group: the cursor's group, under the section bar
	// that names them all. A group has at most a screenful of rows, so a page
	// needs no scrolling on any ordinary terminal, and the bar says exactly
	// what ←/→ will show. The bar lights the group's name, so the page
	// carries no heading of its own.
	g := settingsGroups[settingsGroupOf(m.settingsCursor)]
	var lines []string
	if intro := m.settingsIntro(g); len(intro) > 0 {
		for _, para := range intro {
			for _, line := range wrapText(para, w-4) {
				lines = append(lines, "  "+dimStyle.Render(line))
			}
		}
		lines = append(lines, "")
	}
	selected := -1
	for _, id := range m.visibleGroupRows(g) {
		if id == m.settingsCursor {
			selected = len(lines)
		}
		lines = append(lines, renderRow(id, w))
	}
	// Live preview: the top-N tasks ranked with the current knob values is
	// the whole account the pane gives of a bias change — a prose tagline
	// for the mix said less than the five rows that actually move.
	if g.preview {
		if preview := m.renderSettingsTopPreview(m.rank.Biases, m.rank.Heat, m.frameTime, w); preview != "" {
			lines = append(lines, strings.Split(strings.TrimRight(preview, "\n"), "\n")...)
		}
	}

	if m.updateDL.active {
		lines = append(lines, "", "  "+m.renderUpdateProgress())
	} else if m.updateStatus != "" {
		lines = append(lines, "", "  "+activeCountStyle.Render(m.updateStatus))
	}
	if m.syncStatus != "" {
		// Wrapped, not truncated. This line is where a sync failure explains
		// itself, and the explanation is the tail: cutting it at a fixed 60
		// columns once left a user reading "Last sync failed: server returned
		// 500 Internal Server Error" for a week while the sentence naming the
		// stale server sat just past the cut.
		lines = append(lines, "")
		for _, line := range clampLines(wrapText(m.syncStatus, w-4), syncStatusMaxLines) {
			lines = append(lines, "  "+helpStyle.Render(line))
		}
	}
	return strings.Join(lines, "\n") + "\n", selected
}

// renderSettingsList preserves a plain, unboxed rendering for focused unit
// tests and other callers. View uses buildSettingsContent to put the same
// content in its pane.
func (m model) renderSettingsList() string {
	content, _ := m.renderSettingsSection(m.termWidth - 8)
	return content
}

// fitSettingsPane keeps the selected row visible when a narrow/short terminal
// cannot show the whole pane, then pads the pane to its assigned height.
func fitSettingsPane(content string, height, width, selectedLine int) []string {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	start := 0
	if selectedLine >= height {
		start = selectedLine - height + 1
	}
	if start+height > len(lines) {
		start = len(lines) - height
	}
	if start < 0 {
		start = 0
	}
	end := start + height
	if end > len(lines) {
		end = len(lines)
	}
	lines = append([]string(nil), lines[start:end]...)
	for len(lines) < height {
		lines = append(lines, "")
	}
	truncateLines(lines, width)
	return lines
}

// buildSettingsContent renders the settings rows into the tab's single pane.
func (m model) buildSettingsContent(w, outerH int) string {
	content, selected := m.renderSettingsSection(w - 2)
	// panelContentHeight, not outerH-2: the panel's chrome is two borders and
	// the padding row above the first line. Counting only the borders left the
	// pane one row taller than it drew, so the last row — and, when the cursor
	// was on it, the row the scroll had just been asked to reveal — fell off
	// the bottom.
	// The section bar takes the pane's first row, as in the detail pane, with
	// a blank row between it and the page.
	lines := append([]string{m.settingsSectionBar(w - 2), ""},
		fitSettingsPane(content, max(panelContentHeight(outerH)-detailSectionBarLines-1, 1), w-2, selected)...)
	truncateLines(lines[:1], max(w-2, 0))
	panel := listPanelFocusedStyle.Width(w).Render(strings.Join(lines, "\n"))
	return withBorderTitle(panel, m.listPanelTitle(), w, true)
}

// settingsPreviewN is the number of ranked rows shown in the bias-knob preview.
const settingsPreviewN = 5

// renderSettingsTopPreview returns a small block showing the top N pending
// tasks ranked by the supplied biases/heat (pure — no global mutation). On
// empty task sets it returns an empty string so the caller can skip it.
// maxW is the column width available (content, no outer borders).
func (m model) renderSettingsTopPreview(b rank.Biases, heat rank.Heat, now time.Time, maxW int) string {
	all := m.allTodos()
	rows := rank.TopWith(all, b, heat, now)
	if len(rows) == 0 {
		return ""
	}
	if len(rows) > settingsPreviewN {
		rows = rows[:settingsPreviewN]
	}

	var sb strings.Builder

	hdr := tr("Top 5 with these weights:")
	sb.WriteString("\n  " + dimStyle.Render(hdr) + "\n")

	// Row format: "  NN  SS.S  <title>"
	// "  " (2) + rank (2) + "  " (2) + score (4, e.g. "12.3") + "  " (2) = 12 chars before title.
	const rowPrefixW = 12
	titleMax := maxW - rowPrefixW
	if titleMax < 8 {
		titleMax = 8
	}

	// The preview ranks with knob values that are not live yet, so its
	// percentages are relative to its own field — the live 100% mark belongs
	// to a different set of weights.
	previewMax := 0.0
	for i := range rows {
		if s := rank.ComponentsAt(now, &rows[i], b, heat).Total; s > previewMax {
			previewMax = s
		}
	}
	for i, t := range rows {
		score := rank.ComponentsAt(now, &t, b, heat).Total
		pos := fmt.Sprintf("%2d", i+1)
		scoreStr := fmt.Sprintf("%4s", strconv.Itoa(rank.PercentOfField(score, previewMax))+"%")
		title := truncate(t.Title, titleMax)
		line := fmt.Sprintf("  %s  %s  %s", pos, scoreStr, title)
		sb.WriteString(dimStyle.Render(line) + "\n")
	}
	return sb.String()
}

// biasPickerValue formats a bias for the Settings picker the same way the
// theme/language pickers do: title-cased value between thin chevrons.
func biasPickerValue(b rank.Level) string {
	s := tr(b.String())
	if s == "" {
		return "‹ - ›"
	}
	// CapitalizeTitle rather than slicing the first byte: a translated word can
	// start with a multi-byte rune, and s[:1] would cut it in half.
	return "‹ " + todo.CapitalizeTitle(s) + " ›"
}
