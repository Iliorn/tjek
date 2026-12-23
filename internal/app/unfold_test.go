package app

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Iliorn/tjek/todo"
	"github.com/charmbracelet/x/ansi"
)

// unfoldTasks is a set of tasks whose titles run from one word to about 130
// characters, each starting with its own name and closing with its own end
// word, all in one project and tag. Dated ones give the project a timeline.
func unfoldTasks(r *rand.Rand, n int, prefix string, dated bool) []todo.Todo {
	words := []string{"a", "to", "the", "plan", "review", "garden", "connection", "rearrangement"}
	var tasks []todo.Todo
	for i := range n {
		title := fmt.Sprintf("%s%02d", prefix, i)
		for want := r.Intn(120); len(title) < want; {
			title += " " + words[r.Intn(len(words))]
		}
		td := todo.New(title + fmt.Sprintf(" end%02d", i))
		td.Project = "big"
		td.AddTag("all")
		if dated && i%2 == 0 {
			td.DueDate = time.Now().AddDate(0, 0, i+1)
		}
		tasks = append(tasks, td)
	}
	return tasks
}

// The task under the cursor shows its whole title in every task list and at
// every width, no line is wider than the window, the frame keeps its height,
// and in a list that is not scrolling the selection steps one line per key.
func TestSelectedTitleIsShownWhole(t *testing.T) {
	enter := func(on tab) func(*testing.T, model) model {
		return func(t *testing.T, m model) model {
			m.switchTab(on)
			return sendKey(t, m, "enter")
		}
	}
	views := []struct {
		name  string
		setup func(*testing.T, model) model
	}{
		{"tasks", func(_ *testing.T, m model) model { return m }},
		{"history", func(t *testing.T, m model) model { return sendKey(t, m, "h") }},
		{"tag", enter(tabTags)},
		{"project", enter(tabProjects)},
	}
	for _, v := range views {
		for _, w := range []int{45, 80, 190} {
			for _, h := range []int{30} {
				for _, n := range []int{6, 24} {
					for _, open := range []bool{false, true} {
						name := fmt.Sprintf("%s w=%d h=%d n=%d open=%v", v.name, w, h, n, open)
						r := rand.New(rand.NewSource(int64(w*h + n)))
						done := unfoldTasks(r, n, "Done", false)
						for i := range done {
							done[i].Status = todo.Done
						}
						m := modelWithTasks(t, append(unfoldTasks(r, n, "Task", v.name == "project"), done...)...)
						m.termWidth, m.termHeight = w, h
						m = v.setup(t, m)
						prevY, prevOffset := -1, 0
						look := func(dir int) {
							f := m
							if open {
								f = sendKey(t, m, "enter")
							}
							out := ansi.Strip(f.View())
							lines := strings.Split(out, "\n")
							cur := f.currentTodo()
							if cur == nil {
								t.Fatalf("%s: no selected task", name)
							}
							first, _, _ := strings.Cut(cur.Title, " ")
							last := cur.Title[strings.LastIndex(cur.Title, " ")+1:]
							y := -1
							for i, line := range lines {
								if ansi.StringWidth(line) > w {
									t.Fatalf("%s: line wider than the window: %q", name, line)
								}
								if y < 0 && strings.Contains(line, "] "+first) {
									y = i
								}
							}
							if len(lines) != h || y < 0 {
								t.Fatalf("%s: %d lines, selected row at %d:\n%s", name, len(lines), y, out)
							}
							// A detail stacked under the list halves the rows, and the
							// title keeps to half of those (titleUnfoldCap).
							if whole := strings.Join(lines[y:min(y+1+titleUnfoldMax, h)], "\n"); !strings.Contains(whole, last) &&
								(!open || f.sideBySide()) {
								t.Fatalf("%s: %q is not whole:\n%s", name, cur.Title, out)
							}
							still := m.listOffset == prevOffset && (m.tab == tabTasks || n == 6)
							if !open && prevY >= 0 && still && y != prevY+dir {
								t.Fatalf("%s: moving %+d took the row from line %d to %d:\n%s", name, dir, prevY, y, out)
							}
							prevY, prevOffset = y, m.listOffset
						}
						look(0)
						for range n - 1 {
							m = sendKey(t, m, "down")
							look(1)
						}
						for range n - 1 {
							m = sendKey(t, m, "up")
							look(-1)
						}
					}
				}
			}
		}
	}
}

func TestUnfoldTitle(t *testing.T) {
	for _, c := range []struct {
		title       string
		first, rest int
		lines       int
		want        string
		wantUnder   []string
	}{
		{"short", 10, 20, 4, "short", nil},
		{"one two three four", 8, 20, 0, "one two…", nil},
		{"one two three four", 8, 20, 4, "one two", []string{"three four"}},
		{"one two three four", 8, 6, 1, "one two", []string{"thre…"}},
	} {
		first, rest := unfoldTitle(c.title, c.first, c.rest, c.lines)
		if first != c.want || strings.Join(rest, "|") != strings.Join(c.wantUnder, "|") {
			t.Errorf("unfoldTitle(%q, %d, %d, %d) = %q, %q; want %q, %q",
				c.title, c.first, c.rest, c.lines, first, rest, c.want, c.wantUnder)
		}
	}
}

// Dropping the highlight to the next row must not move the border between a
// group list and its pane, whatever the length of the titles it passes.
func TestSelectedTitleLeavesTheGroupSplitAlone(t *testing.T) {
	for _, on := range []tab{tabTags, tabProjects} {
		m := modelWithTasks(t, unfoldTasks(rand.New(rand.NewSource(1)), 12, "Task", false)...)
		m.termWidth, m.termHeight = 60, 40
		m.switchTab(on)
		m = sendKey(t, m, "enter")
		split := func() int {
			lines := strings.Split(ansi.Strip(m.View()), "\n")
			for i := 3; i < len(lines); i++ {
				if strings.HasPrefix(strings.TrimSpace(lines[i]), "╭") {
					return i
				}
			}
			return -1
		}
		want := split()
		for range 11 {
			m = sendKey(t, m, "down")
			if got := split(); got != want || got < 0 {
				t.Fatalf("tab %v: the pane starts on line %d, then %d", on, want, got)
			}
		}
	}
}
