package todo

import "slices"

// TagMine marks a task only the person can do: a decision, a password,
// something away from the computer. A coding agent hands a task over with it,
// and is never handed one that has it.
//
// It is a tag rather than a field of its own, so it syncs, exports and shows
// in every list, on a device with an older tjek too.
const TagMine = "me"

// Mine reports whether the task is marked as one only the person can do.
func (t *Todo) Mine() bool { return slices.Contains(t.Tags, TagMine) }

// MineSet is what the filter word "mine" shows: the tasks marked TagMine, and
// every task with such a task open among its subtasks, so that a step that
// needs the person is found though the lists fold it away under its parent.
func MineSet(todos []*Todo) map[string]bool {
	set := map[string]bool{}
	var byID map[string]*Todo
	for _, t := range todos {
		if !t.Mine() {
			continue
		}
		set[t.ID] = true
		if t.ParentID == "" || t.Status == Done {
			continue
		}
		if byID == nil {
			byID = make(map[string]*Todo, len(todos))
			for _, x := range todos {
				byID[x.ID] = x
			}
		}
		// A parent already in the set may be there for its own mark, so the
		// walk stops only at one it has been through: bounded, should a merge
		// have left a loop of parents.
		for p, steps := byID[t.ParentID], 0; p != nil && steps < 64; p, steps = byID[p.ParentID], steps+1 {
			set[p.ID] = true
		}
	}
	return set
}
