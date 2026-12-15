package app

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-video/internal/media"
	"mygo-video/internal/webdav"
)

func sequenceWebDAVApp(t *testing.T) *app {
	t.Helper()
	a := shotApp(t)
	a.source = sourceWebDAV
	var err error
	a.webdav, err = webdav.New(webdav.Config{URL: "http://example.test/"})
	if err != nil {
		t.Fatal(err)
	}
	a.webdavVideos = a.webdavItemsFrom([]webdav.Entry{
		{Path: "视频号/佛教圣者谱系/佛教圣者谱系第02讲下集-两个名字.kenburns.mp4"},
		{Path: "视频号/佛教圣者谱系/佛教圣者谱系第01讲下集-一把尺子.kenburns.mp4"},
		{Path: "视频号/佛教圣者谱系/佛教圣者谱系第00讲-导读.kenburns.mp4"},
		{Path: "视频号/佛教圣者谱系/佛教圣者谱系第02讲上集-两个名字.kenburns.mp4"},
		{Path: "视频号/佛教圣者谱系/佛教圣者谱系第01讲上集-一把尺子.kenburns.mp4"},
		{Path: "另一目录/佛教圣者谱系第01讲-另一个课程.mp4"},
	})
	a.webdavAllItems = a.webdavVideos
	return a
}

func TestSupplementalSeriesPlaybackOrder(t *testing.T) {
	a := sequenceWebDAVApp(t)
	var lead media.Item
	for _, item := range a.webdavVideos {
		if item.Sequence != nil && item.Sequence.Title == "导读" {
			lead = item
		}
	}
	for _, pool := range [][]media.Item{a.seriesOf(lead), a.mobileSeriesOf(lead)} {
		if len(pool) != 5 {
			t.Fatalf("episodes=%d, want 5", len(pool))
		}
		for index, label := range []string{"第0讲", "第1讲 · 上集", "第1讲 · 下集", "第2讲 · 上集", "第2讲 · 下集"} {
			if pool[index].EpisodeLabel() != label {
				t.Fatalf("index %d: %s", index, pool[index].EpisodeLabel())
			}
			if index < len(pool)-1 {
				next, ok := a.neighbor(pool[index], 1)
				if !ok || next.ID != pool[index+1].ID {
					t.Fatalf("incorrect next episode at %s", label)
				}
			}
		}
	}
	if len(a.groupSeries(a.webdavVideos)) != 2 || len(a.groupSupplementalSeries(a.webdavVideos)) != 2 {
		t.Fatal("series from separate directories were merged")
	}
}

func TestWebDAVSupplementPreservesFileIdentityAndLegacyGrouping(t *testing.T) {
	a := sequenceWebDAVApp(t)
	entries := []webdav.Entry{
		{Path: "某剧/Show EP01.mp4"}, {Path: "某剧/Show EP02.mp4"},
		{Path: "易经/易经入门01-事情卡住时.mp4"}, {Path: "易经/易经入门02-六条线.mp4"},
	}
	items := a.webdavItemsFrom(entries)
	for _, item := range items {
		sum := md5.Sum([]byte(item.RemoteID))
		if item.ID != "webdav:"+hex.EncodeToString(sum[:])[:12] {
			t.Fatal("file ID changed")
		}
		if item.Series == "Show" && (item.Sequence != nil || item.Name != "Show") {
			t.Fatal("original result changed")
		}
	}
	grouped := a.groupSupplementalSeries(items)
	if len(grouped) != 3 {
		t.Fatalf("grouped=%d: legacy episodes should remain separate, new series should fold", len(grouped))
	}
}

func TestSupplementalWebDAVSearchKeepsEpisodeTitlesAndFilenames(t *testing.T) {
	a := sequenceWebDAVApp(t)
	for _, query := range []string{"导读", "一把尺子", "第01讲下集", "第1讲 · 下集", "kenburns"} {
		a.query = query
		if len(a.searchResults()) == 0 {
			t.Fatalf("supplemental search lost %s", query)
		}
	}
}

func TestSupplementalSeriesDetailTester(t *testing.T) {
	a := sequenceWebDAVApp(t)
	a.current = a.webdavVideos[0]
	a.route = pageDetail
	tester := ui.NewTester(a.view, 1440, 900)
	tester.Frame()
	for _, label := range []string{"第0讲", "第1讲 · 上集", "第1讲 · 下集", "导读", "一把尺子"} {
		if _, found := tester.Find(label); !found {
			t.Fatalf("detail is missing %s", label)
		}
	}
	a.playing = a.current
	tester = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			for _, item := range a.seriesOf(a.current) {
				a.drawerEpisode(c, item)
			}
		})
	}, 600, 400)
	tester.Frame()
	if _, found := tester.Find("第1讲 · 下集"); !found {
		t.Fatal("player drawer lost the part label")
	}
	if _, found := tester.Find("导读"); !found {
		t.Fatal("player drawer lost the episode title")
	}
	tester = ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			for _, item := range a.mobileSeriesOf(a.current) {
				a.mobileEpisodeChip(c, item, false)
			}
		})
	}, 600, 400)
	tester.Frame()
	if _, found := tester.Find("第1讲 · 下集"); !found {
		t.Fatal("mobile selection lost the part label")
	}
	if _, found := tester.Find("导读"); !found {
		t.Fatal("mobile selection lost the episode title")
	}
}

func TestVideoChannelSeriesHomeAndLibrary(t *testing.T) {
	a := sequenceWebDAVApp(t)
	var entries []webdav.Entry
	for _, series := range []struct {
		directory, prefix string
		count             int
	}{
		{"金刚经", "金刚经", 32}, {"易经", "易经入门", 16}, {"科普", "佛教科普", 11}, {"智慧", "金刚经智慧", 27},
	} {
		for episode := 1; episode <= series.count; episode++ {
			name := fmt.Sprintf("%s%02d-标题.mp4", series.prefix, episode)
			if series.prefix == "金刚经" {
				name = fmt.Sprintf("金刚经第%d品-标题.kenburns.mp4", episode)
			}
			entries = append(entries, webdav.Entry{Path: "视频号/" + series.directory + "/" + name})
		}
	}
	entries = append(entries, webdav.Entry{Path: "视频号/佛教圣者谱系/佛教圣者谱系第00讲-导读.kenburns.mp4"})
	for episode := 1; episode <= 15; episode++ {
		for _, part := range []string{"上集", "下集"} {
			entries = append(entries, webdav.Entry{Path: fmt.Sprintf("视频号/佛教圣者谱系/佛教圣者谱系第%02d讲%s-标题.kenburns.mp4", episode, part)})
		}
	}
	a.webdavVideos = a.webdavItemsFrom(entries)
	a.webdavAllItems = a.webdavVideos
	a.webdavHasLoaded = true
	a.webdavDirs = map[string]webdavDir{"": {At: time.Now().UnixMilli()}}
	if len(a.webdavVideos) != 117 || len(a.groupSupplementalSeries(a.webdavVideos)) != 5 {
		t.Fatal("117 files did not fold into 5 series")
	}
	for _, route := range []page{pageHome, pageLibrary} {
		a.route = route
		tester := ui.NewTester(a.view, 1440, 900)
		tester.Frame()
		for _, title := range []string{"金刚经", "易经入门", "佛教科普", "金刚经智慧", "佛教圣者谱系"} {
			if _, found := tester.Find(title); !found {
				t.Fatalf("page %d missing %s", route, title)
			}
		}
	}
}

func TestActualWebDAVSequenceFixtures(t *testing.T) {
	directory := os.Getenv("WEBDAV_FIXTURES")
	if directory == "" {
		t.Skip("WEBDAV_FIXTURES is not set")
	}
	a := sequenceWebDAVApp(t)
	for _, sample := range []struct {
		file, series, unit string
		count              int
	}{
		{"diamond", "金刚经", "品", 32}, {"yijing", "易经入门", "集", 16},
		{"science", "佛教科普", "集", 11}, {"wisdom", "金刚经智慧", "集", 27},
		{"lineage", "佛教圣者谱系", "讲", 31},
	} {
		t.Run(sample.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(directory, "mygo-dav-channel-"+sample.file+".xml"))
			if err != nil {
				t.Fatal(err)
			}
			var listing struct {
				Responses []struct {
					Href string `xml:"href"`
				} `xml:"response"`
			}
			if err := xml.Unmarshal(data, &listing); err != nil {
				t.Fatal(err)
			}
			var entries []webdav.Entry
			for _, response := range listing.Responses {
				location, err := url.Parse(response.Href)
				if err == nil && filepath.Ext(location.Path) == ".mp4" {
					entries = append(entries, webdav.Entry{Path: location.Path})
				}
			}
			items := a.webdavItemsFrom(entries)
			if len(items) != sample.count {
				t.Fatalf("count=%d", len(items))
			}
			for _, item := range items {
				if item.Sequence == nil || item.Series != sample.series || item.Sequence.Unit != sample.unit {
					t.Fatalf("unrecognized: %+v", item)
				}
			}
			if len(a.groupSeries(items)) != 1 {
				t.Fatal("actual series did not fold to one card")
			}
			t.Log(fmt.Sprintf("%d actual files recognized as %s", len(items), sample.series))
		})
	}
}
