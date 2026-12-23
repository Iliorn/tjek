package todo

import (
	"maps"
	"slices"
	"testing"
)

func TestMineSet(t *testing.T) {
	mk := func(id, parent string, status Status, tags ...string) *Todo {
		return &Todo{ID: id, ParentID: parent, Status: status, Tags: tags}
	}
	set := MineSet([]*Todo{
		mk("marked", "", Pending, "work", TagMine),
		mk("other", "", Pending, "mean", "work"),
		mk("parent", "", Pending),
		mk("middle", "parent", Pending),
		mk("step", "middle", Pending, TagMine),
		mk("sibling", "parent", Pending),
		mk("settled", "", Pending), // its marked step is done, so nothing waits
		mk("done step", "settled", Done, TagMine),
		mk("loop a", "loop b", Pending, TagMine),
		mk("loop b", "loop a", Pending),
	})
	got := slices.Sorted(maps.Keys(set))
	want := []string{"done step", "loop a", "loop b", "marked", "middle", "parent", "step"}
	if !slices.Equal(got, want) {
		t.Errorf("MineSet = %v, want %v", got, want)
	}
}
