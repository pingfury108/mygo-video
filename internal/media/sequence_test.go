package media

import (
	"encoding/json"
	"sort"
	"testing"
)

func TestSequenceOrderingAndLabels(t *testing.T) {
	items := []Item{
		{ID: "down2", Episode: 2, Sequence: &Sequence{Unit: "讲", Part: "下集"}},
		{ID: "down1", Episode: 1, Sequence: &Sequence{Unit: "讲", Part: "下集"}},
		{ID: "intro", Episode: 0, Sequence: &Sequence{Unit: "讲", Title: "导读"}},
		{ID: "up2", Episode: 2, Sequence: &Sequence{Unit: "讲", Part: "上集"}},
		{ID: "up1", Episode: 1, Sequence: &Sequence{Unit: "讲", Part: "上集"}},
	}
	sort.Slice(items, func(first, second int) bool { return EpisodeLess(items[first], items[second]) })
	for index, want := range []string{"intro", "up1", "down1", "up2", "down2"} {
		if items[index].ID != want {
			t.Fatalf("index %d: %s", index, items[index].ID)
		}
	}
	if items[0].EpisodeLabel() != "第0讲" || items[0].EpisodeDescription() != "导读" || items[1].EpisodeLabel() != "第1讲 · 上集" {
		t.Fatal("sequence label or title missing")
	}
	if items[1].EpisodeDescription() != "第1讲 · 上集" {
		t.Fatal("missing title should retain its unit and part")
	}
	if (Item{Season: 2, Episode: 5}).EpisodeLabel() != "S02E05" || (Item{}).EpisodeLabel() != "" {
		t.Fatal("legacy labels changed")
	}
}

func TestSequenceCacheCompatibility(t *testing.T) {
	var legacy Item
	if err := json.Unmarshal([]byte(`{"id":"old","series":"Show","season":1,"episode":2}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Sequence != nil || legacy.EpisodeLabel() != "S01E02" {
		t.Fatal("legacy cache changed")
	}
	item := Item{ID: "new", Series: "课程", Sequence: &Sequence{Key: "课程目录", Unit: "讲", Part: "上集", Title: "导读"}}
	data, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var restored Item
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Sequence == nil || *restored.Sequence != *item.Sequence || restored.ID != item.ID {
		t.Fatal("sequence cache round trip failed")
	}
}
