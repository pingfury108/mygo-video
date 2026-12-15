package local

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"mygo-video/internal/media"
)

func namedItems(paths []string) []media.Item {
	items := make([]media.Item, len(paths))
	for index, location := range paths {
		title, season, episode := ParseName(filepath.Base(location))
		series := ""
		if season != 0 || episode != 0 {
			series = title
		}
		items[index] = media.Item{ID: location, Path: location, Name: title, Series: series, Season: season, Episode: episode}
	}
	return items
}

func TestSupplementPreservesOriginalResults(t *testing.T) {
	paths := []string{
		"Other/Season 03/Fog Harbour S02E05.mkv",
		"Other/Fog.Harbour.S02E05.1080p.WEB-DL.x264.mkv",
		"Other/Show 1x05.mp4", "Other/雾港 第05集.mp4", "Other/雾港.第5集.mp4",
		"Other/Show E05.mp4", "Other/Show EP05.mp4",
		"何以笙箫默/何以笙箫默 全36集 My Sunshine 2015 EP01 4K WEB-DL H265 AAC-.mp4",
	}
	items := namedItems(paths)
	before := append([]media.Item(nil), items...)
	SupplementNames(items, paths)
	if !reflect.DeepEqual(items, before) {
		t.Fatalf("original results changed: %+v", items)
	}
}

func TestSupplementExplicitNames(t *testing.T) {
	cases := []struct {
		location, series, unit, part, title string
		season, episode                     int
	}{
		{"btdl/视频号/金刚经/金刚经第1品-法会因由.kenburns.mp4", "金刚经", "品", "", "法会因由", 0, 1},
		{"btdl/视频号/金刚经/金刚经第32品-应化非真.kenburns.mp4", "金刚经", "品", "", "应化非真", 0, 32},
		{"btdl/视频号/佛教圣者谱系/佛教圣者谱系第00讲-导读.kenburns.mp4", "佛教圣者谱系", "讲", "", "导读", 0, 0},
		{"btdl/视频号/佛教圣者谱系/佛教圣者谱系第03讲上集-三个名字，一尊佛.kenburns.mp4", "佛教圣者谱系", "讲", "上集", "三个名字，一尊佛", 0, 3},
		{"btdl/视频号/佛教圣者谱系/佛教圣者谱系第03讲下集-三个名字，一尊佛.kenburns.mp4", "佛教圣者谱系", "讲", "下集", "三个名字，一尊佛", 0, 3},
		{"电视剧/某剧/第二季/EP03.mp4", "某剧", "集", "", "", 2, 3},
		{"电视剧/某剧/Season 02/第03集.mp4", "某剧", "集", "", "", 2, 3},
		{"电视剧/某剧/4K/S02E03.mkv", "某剧", "集", "", "", 2, 3},
		{"电视剧/某剧/1080p.H265/S02E03.mkv", "某剧", "集", "", "", 2, 3},
		{"电视剧/某剧/S01/S02E03.mkv", "某剧", "集", "", "", 2, 3},
		{"某剧/某剧EP01.mp4", "某剧", "集", "", "", 0, 1},
		{"课程/第十二讲-观察.mp4", "课程", "讲", "", "观察", 0, 12},
		{"课程/第零讲-导读.mp4", "课程", "讲", "", "导读", 0, 0},
	}
	for _, sample := range cases {
		t.Run(sample.location, func(t *testing.T) {
			paths := []string{sample.location}
			items := namedItems(paths)
			SupplementNames(items, paths)
			item := items[0]
			if item.Sequence == nil {
				t.Fatalf("not recognized: %+v", item)
			}
			if item.Series != sample.series || item.Name != sample.series || item.Season != sample.season || item.Episode != sample.episode || item.Sequence.Unit != sample.unit || item.Sequence.Part != sample.part || item.Sequence.Title != sample.title {
				t.Fatalf("got %+v sequence=%+v", item, item.Sequence)
			}
		})
	}
}

func TestSupplementNumberedGroups(t *testing.T) {
	paths := []string{
		"视频号/易经/易经入门01-事情卡住时.mp4", "视频号/易经/易经入门02-六条线.mp4",
		"视频号/科普/佛教科普01-果位四档.mp4", "视频号/科普/佛教科普02-护法与圣众.mp4",
		"视频号/科普/物理入门01-运动.mp4", "视频号/科普/物理入门02-力.mp4",
		"视频号/智慧/金刚经智慧01-帮人后为什么委屈.mp4", "视频号/智慧/金刚经智慧02-不执着结果怎么认真做事.mp4",
		"某剧/Season 01/01.mp4", "某剧/Season 01/02.mp4",
		"某剧/Season 02/01.mp4", "某剧/Season 02/02.mp4",
		"Show/Show - 01 [1080p][HEVC].mkv", "Show/Show - 02 [1080p][HEVC].mkv",
	}
	items := namedItems(paths)
	SupplementNames(items, paths)
	for _, item := range items {
		if item.Sequence == nil {
			t.Fatalf("unrecognized %s", item.Path)
		}
	}
	if items[2].Series != "佛教科普" || items[4].Series != "物理入门" || items[2].SeriesIdentity() == items[4].SeriesIdentity() {
		t.Fatal("mixed series were merged")
	}
	if items[8].SeriesIdentity() != items[10].SeriesIdentity() || items[8].Season != 1 || items[10].Season != 2 {
		t.Fatal("season folders did not share a series")
	}
	if items[12].Series != "Show" {
		t.Fatalf("unexpected series %s", items[12].Series)
	}
}

func TestSupplementLeavesAmbiguousFilesAlone(t *testing.T) {
	paths := []string{
		"下载/01.mp4", "下载/02.mp4", "视频号/EP01.mp4", "视频号/第01集.mp4",
		"电影/Heat.1995.1080p.BluRay.mkv", "电影/1917.mp4", "某剧/2025-09-18 09-20-31.mkv",
		"某剧/8月12日.mp4", "某剧/1080p.mp4", "某剧/Show01-单个编号.mp4",
		"某剧/Other01-重复副本.mp4", "某剧/Other01-重复副本 (1).mp4",
		"某剧/第10000讲-超出编号.mp4", "某剧/clip.mp4", "某剧/01.mp4",
	}
	items := namedItems(paths)
	before := append([]media.Item(nil), items...)
	SupplementNames(items, paths)
	if !reflect.DeepEqual(items, before) {
		t.Fatalf("ambiguous files changed: %+v", items)
	}
}

func TestSupplementScopesAndIdempotence(t *testing.T) {
	paths := []string{"版本A/某剧/EP01.mp4", "版本B/某剧/EP01.mp4", "某剧/第二季/EP01.mp4", "某剧/第一季/EP01.mp4"}
	items := namedItems(paths)
	SupplementNames(items, paths)
	if items[0].SeriesIdentity() == items[1].SeriesIdentity() {
		t.Fatal("separate directory scopes were merged")
	}
	if items[2].SeriesIdentity() != items[3].SeriesIdentity() {
		t.Fatal("seasons belong to different series")
	}
	before := append([]media.Item(nil), items...)
	SupplementNames(items, paths)
	if !reflect.DeepEqual(items, before) {
		t.Fatal("supplementation is not idempotent")
	}
}

func TestSequenceDirectoryDoesNotEscapeLocalRoot(t *testing.T) {
	if title, _, _ := sequenceDirectory("/家/某剧/下载", "/家/某剧/下载"); title != "" {
		t.Fatalf("escaped scan root: %s", title)
	}
	candidate, ok := parseSequence(`D:\电视剧\某剧\第二季\EP03.mp4`, `D:\电视剧`)
	if !ok || candidate.series != "某剧" || candidate.season != 2 || candidate.episode != 3 {
		t.Fatalf("Windows path: %+v", candidate)
	}
}

func TestLocalScanSupplementsWithoutChangingIDs(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"易经入门01-事情卡住时.mp4", "易经入门02-六条线.mp4"} {
		if err := os.WriteFile(filepath.Join(root, name), make([]byte, 2048), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	library := New([]string{root})
	if count := library.Scan(); count != 2 {
		t.Fatalf("scan count %d", count)
	}
	for _, item := range library.Items() {
		info, err := os.Stat(item.Path)
		if err != nil {
			t.Fatal(err)
		}
		before := itemFor(item.Path, root, item.Ext, info)
		if item.ID != before.ID || item.Path != before.Path || item.Folder != before.Folder || item.Size != before.Size || item.Series != "易经入门" || item.Sequence == nil {
			t.Fatalf("bad scanned item: %+v", item)
		}
	}
}

func TestSupplementLargeLibrary(t *testing.T) {
	paths := make([]string, 100000)
	for index := range paths {
		paths[index] = fmt.Sprintf("课程/%04d/课程%04d第%d讲-标题.mp4", index/100, index/100, index%100)
	}
	items := namedItems(paths)
	started := time.Now()
	SupplementNames(items, paths)
	groups := map[string]bool{}
	for _, item := range items {
		if item.Sequence == nil {
			t.Fatalf("missing sequence %s", item.Path)
		}
		groups[item.SeriesIdentity()] = true
	}
	if len(groups) != 1000 {
		t.Fatalf("groups %d, want 1000", len(groups))
	}
	t.Logf("supplemented 100000 files in %s", time.Since(started))
}
