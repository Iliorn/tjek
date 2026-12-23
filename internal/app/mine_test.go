package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Iliorn/tjek/todo"
	"github.com/charmbracelet/x/ansi"
)

// m on the Tasks tab shows only what needs the person, a step folded away
// under its parent included, and a second m brings the list back.
func TestScriptMineFilter(t *testing.T) {
	mine := todo.New("call the bank")
	mine.AddTag(todo.TagMine)
	parent := todo.New("move the site")
	step := todo.NewSubtask("delete the api key", parent.ID)
	step.AddTag(todo.TagMine)
	other := todo.New("write the parser")
	sibling := todo.NewSubtask("pick a host", parent.ID)
	m := modelWithTasks(t, mine, parent, step, sibling, other)

	titles := func(m model) []string {
		var out []string
		for _, x := range m.activeTodos() {
			out = append(out, x.Title)
		}
		slices.Sort(out)
		return out
	}
	m = script(t, m, "m")
	if got, want := titles(m), []string{"Call the bank", "Move the site"}; !slices.Equal(got, want) {
		t.Fatalf("m lists %v, want %v", got, want)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"[ ] " + mineMark + " Call the bank", "[ ] " + mineMark + " Delete the api key", "[ ] Pick a host"} {
		if !strings.Contains(view, want) {
			t.Errorf("the list lacks %q:\n%s", want, view)
		}
	}
	m = script(t, m, "m")
	if got := titles(m); len(got) != 3 || m.searchQuery != "" {
		t.Errorf("a second m leaves %v listed under filter %q", got, m.searchQuery)
	}

	// It takes the place of another filter, and esc clears it like any other.
	m = script(t, m, "/", "parser", "enter", "m")
	if got := titles(m); len(got) != 2 {
		t.Errorf("m over another filter lists %v", got)
	}
	m = script(t, m, "esc")
	if m.searchQuery != "" || len(titles(m)) != 3 {
		t.Errorf("esc leaves filter %q", m.searchQuery)
	}
}

func TestMineFilterInAnotherLanguage(t *testing.T) {
	mine := todo.New("ring til banken")
	mine.AddTag(todo.TagMine)
	m := modelWithTasks(t, mine, todo.New("skriv parseren"))
	withLang(t, langDE, func() {
		m = script(t, m, "m")
		if got := m.activeTodos(); m.searchQuery != "meine" || len(got) != 1 {
			t.Errorf("filter %q lists %d tasks, want meine and 1", m.searchQuery, len(got))
		}
		if m = script(t, m, "m"); m.searchQuery != "" {
			t.Errorf("a second m leaves %q", m.searchQuery)
		}
	})
}

// An agent asking for its next task is never handed one only the person can
// do, though it can still claim it by name; --where mine lists them.
func TestClaimNextPassesOverWhatNeedsThePerson(t *testing.T) {
	claimFixture(t, "Agent work")
	freshProcess()
	if code, _, errOut := cli(t, false, "add", "Pay the invoice #me p:high due:today"); code != 0 {
		t.Fatalf("add: exit %d, %q", code, errOut)
	}
	freshProcess()
	if code, out, _ := cli(t, false, "claim", "--next", "--as=a"); code != 0 || !strings.Contains(out, "Agent work") {
		t.Fatalf("claim --next: exit %d, %q; want Agent work", code, out)
	}
	freshProcess()
	if code, out, _ := cli(t, false, "claim", "--next", "--as=b"); code != exitClaimed {
		t.Fatalf("claim --next with only the person's task left: exit %d, %q", code, out)
	}
	freshProcess()
	code, out, _ := cli(t, false, "list", "--where", "mine", "--json")
	var rows []todo.Todo
	if err := json.Unmarshal([]byte(out), &rows); err != nil || code != 0 || len(rows) != 1 || rows[0].Title != "Pay the invoice" {
		t.Fatalf("list --where mine: exit %d, %v, %q", code, err, out)
	}
	// A step of the person's inside a task: the app shows the task, while
	// --where leaves it out, or done --where would close it for that step.
	freshProcess()
	if code, _, errOut := cli(t, false, "subtask", "agent work", "Approve the invoice"); code != 0 {
		t.Fatalf("subtask: exit %d, %q", code, errOut)
	}
	freshProcess()
	if code, _, errOut := cli(t, false, "edit", "approve the", "--add-tag=me"); code != 0 {
		t.Fatalf("edit: exit %d, %q", code, errOut)
	}
	freshProcess()
	if _, out, _ := cli(t, false, "list", "--where", "mine"); strings.Contains(out, "Agent work") {
		t.Fatalf("list --where mine shows a task for a step inside it:\n%s", out)
	}
	freshProcess()
	if code, _, errOut := cli(t, false, "claim", "pay the", "--as=b"); code != 0 {
		t.Fatalf("claiming it by name: exit %d, %q", code, errOut)
	}
}
