package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Iliorn/tjek/todo"
	"github.com/charmbracelet/x/ansi"
)

// The stats page's "Cycle time by size" block: median start→completion time
// bucketed by size.
func TestStatsCycleTime(t *testing.T) {
	now := time.Now()
	// Cycle time is measured start date→completion, so a completed task only
	// contributes when it has a start date (ageStarted >= 0).
	mk := func(id string, sz todo.Size, done bool, ageStarted, ageCompleted int) todo.Todo {
		td := todo.Todo{
			ID:        id,
			Title:     id,
			Size:      sz,
			Priority:  todo.PriorityMedium,
			CreatedAt: now.AddDate(0, 0, -60), // created long ago; must not affect cycle time
		}
		if ageStarted >= 0 {
			td.StartDate = now.AddDate(0, 0, -ageStarted)
		}
		if done {
			td.Status = todo.Done
			td.CompletedAt = now.AddDate(0, 0, -ageCompleted)
		}
		return td
	}

	var todos []todo.Todo
	// Completed small tasks: started 4d/10d ago, completed 2d/6d ago → cycle
	// times 2d and 4d → median 3.0d.
	todos = append(todos, mk("s-done-a", todo.SizeSmall, true, 4, 2))
	todos = append(todos, mk("s-done-b", todo.SizeSmall, true, 10, 6))
	// One completed large task: started 40d ago, done 10d ago → cycle 30d.
	todos = append(todos, mk("l-done", todo.SizeLarge, true, 40, 10))
	// A completed small task with NO start date must be excluded from the median.
	todos = append(todos, mk("s-done-nostart", todo.SizeSmall, true, -1, 1))
	// Pending: 3 small, 1 large. Medium has neither history nor pending.
	for i := 0; i < 3; i++ {
		todos = append(todos, mk(fmt.Sprintf("s-pend-%d", i), todo.SizeSmall, false, 3, 0))
	}
	todos = append(todos, mk("l-pend", todo.SizeLarge, false, 3, 0))

	m := newTagModel(todos...)
	m.tab = tabStats
	m.termWidth = 60 // single column: every section stacks, easy to scan
	m.frameTime = now

	out := ansi.Strip(m.renderStatsList())
	line := func(prefix string) string {
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(strings.TrimSpace(l), prefix) {
				return strings.Join(strings.Fields(l), " ")
			}
		}
		return ""
	}

	// Small median = 3.0d over 2 samples.
	if got := line("Small"); !strings.Contains(got, "3.0d (n=2)") {
		t.Errorf("cycle-time Small row = %q, want it to contain %q", got, "3.0d (n=2)")
	}
	// Medium has no completed samples, so its cycle row reads "none yet".
	if got := line("Medium"); !strings.Contains(got, "none yet") {
		t.Errorf("cycle-time Medium row = %q, want %q (no samples)", got, "none yet")
	}
}

// "Projected backlog clear" goes by what the list shrank in 30 days, so tasks
// closed within minutes do not make a growing list look nearly empty.
func TestStatsBacklogProjection(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	mk := func(n, createdAgo, doneAgo int) []todo.Todo {
		var out []todo.Todo
		for i := range n {
			td := todo.Todo{ID: fmt.Sprintf("%d-%d-%d", createdAgo, doneAgo, i), Title: "x",
				CreatedAt: now.AddDate(0, 0, -createdAgo)}
			if doneAgo >= 0 {
				td.Status, td.CompletedAt = todo.Done, now.AddDate(0, 0, -doneAgo).Add(time.Minute)
				td.StartDate = td.CompletedAt.Add(-time.Minute)
			}
			out = append(out, td)
		}
		return out
	}
	const open = -1
	for name, c := range map[string]struct {
		tasks       [][]todo.Todo
		pace, clear string
	}{
		// 15 closed, 0 added in 30 days: half a task a day, 10 left.
		"shrinking": {[][]todo.Todo{mk(10, 60, open), mk(15, 60, 5)}, "-0.5 tasks/day", "~20d"},
		// 20 closed at once but 26 added: it never empties.
		"growing": {[][]todo.Todo{mk(6, 10, open), mk(20, 10, 10)}, "", "not at this pace"},
		"steady":  {[][]todo.Todo{mk(3, 60, open), mk(4, 9, 9)}, "+0.0 tasks/day", "not at this pace"},
		// Ten days old: 20 added, 10 closed over those ten days, not over 30.
		"young list": {[][]todo.Todo{mk(10, 9, open), mk(10, 9, 5)}, "+1.0 tasks/day", "not at this pace"},
		"too young":  {[][]todo.Todo{mk(3, 2, open), mk(2, 2, 1)}, "", "none yet"},
	} {
		var todos []todo.Todo
		for _, ts := range c.tasks {
			todos = append(todos, ts...)
		}
		m := newTagModel(todos...)
		m.tab, m.termWidth, m.frameTime = tabStats, 60, now
		row := func(label string) string {
			for _, l := range strings.Split(ansi.Strip(m.renderStatsList()), "\n") {
				if strings.HasPrefix(strings.TrimSpace(l), label) {
					return strings.Join(strings.Fields(l), " ")
				}
			}
			return ""
		}
		if got := row("Net pace"); !strings.Contains(got, c.pace) || c.pace == "" && name == "too young" && got != "" {
			t.Errorf("%s: pace row = %q, want %q", name, got, c.pace)
		}
		if got := row("Projected clear"); !strings.HasSuffix(got, c.clear) {
			t.Errorf("%s: projection row = %q, want %q", name, got, c.clear)
		}
	}
}
