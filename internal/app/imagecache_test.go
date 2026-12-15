package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-video/internal/media"
	"mygo-video/internal/thumb"
	"mygo-video/internal/webdav"
)

func imageTestData(t *testing.T) []byte {
	t.Helper()
	frame := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for index := 0; index < len(frame.Pix); index += 4 {
		frame.Pix[index], frame.Pix[index+1], frame.Pix[index+2], frame.Pix[index+3] = 58, 92, 120, 255
	}
	var data bytes.Buffer
	if err := png.Encode(&data, frame); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func largeWebDAVApp(t *testing.T, count int) *app {
	t.Helper()
	a := shotApp(t)
	clear(a.thumbs)
	clear(a.thumbUsed)
	a.source = sourceWebDAV
	a.webdavVideos = make([]media.Item, count)
	for index := range a.webdavVideos {
		item := media.Item{
			ID: fmt.Sprintf("webdav:%012d", index), Source: "webdav",
			RemoteID: fmt.Sprintf("http://example.test/%d.mp4", index),
			Name:     fmt.Sprintf("Video %06d", index), Ext: ".mp4",
		}
		a.webdavVideos[index] = item
		a.thumbBusy[item.ID] = true
	}
	a.webdavAllItems = a.webdavVideos
	var err error
	a.webdav, err = webdav.New(webdav.Config{URL: "http://example.test/"})
	if err != nil {
		t.Fatal(err)
	}
	a.webdavHasLoaded = true
	a.webdavDirs = map[string]webdavDir{"": {At: time.Now().UnixMilli()}}
	return a
}

func loadVisibleThumbs(t *testing.T, a *app, data []byte) {
	t.Helper()
	if len(a.thumbVisible) == 0 || len(a.thumbVisible) > 100 {
		t.Fatalf("visible thumbnails = %d, want 1..100", len(a.thumbVisible))
	}
	for _, item := range a.webdavVideos {
		if a.thumbVisible[item.ID] && a.thumbs[item.ID] == nil {
			a.finishThumb(item, data, nil)
		}
	}
}

func setImageTestPage(a *app, page string) {
	a.route = pageHome
	switch page {
	case "library":
		a.route = pageLibrary
	case "all":
		a.webdavAll = true
	case "search":
		a.route = pageSearch
		a.query = "Video"
	}
}

func scrollImageTestPage(t *testing.T, a *app, tester *ui.Tester, page string, toEnd bool) {
	t.Helper()
	index, align := 0, ui.Start
	if toEnd {
		index, align = len(a.webdavVideos)-1, ui.End
	}
	switch page {
	case "home":
		current, delta := len(a.webdavVideos)-1, float32(-1e7)
		if toEnd {
			current, delta = 0, 1e7
		}
		card, found := tester.Find(a.webdavVideos[current].Name)
		if !found {
			t.Fatal("card to scroll from is missing")
		}
		tester.Scroll(card.X+20, card.Y+20, delta, 0)
	case "library":
		a.libraryGrid.ScrollTo(index, align)
	case "all":
		a.webdavAllGrid.ScrollTo(index, align)
	case "search":
		a.searchGrid.ScrollTo(index, align)
	}
	tester.Move(0, 0)
	tester.Frame()
	tester.Frame()
}

func TestLargeWebDAVImagesStayVisible(t *testing.T) {
	data := imageTestData(t)
	for _, count := range []int{1000, 10000, 100000} {
		for _, page := range []string{"home", "library", "all", "search"} {
			t.Run(fmt.Sprintf("%s/%d", page, count), func(t *testing.T) {
				a := largeWebDAVApp(t, count)
				setImageTestPage(a, page)
				tester := ui.NewTester(a.view, 1440, 900)
				tester.Frame()
				if len(tester.Texts()) > 250 {
					t.Fatalf("built %d texts for %d videos; expected only nearby cards", len(tester.Texts()), count)
				}
				loadVisibleThumbs(t, a, data)
				tester.Frame()
				before := append([]byte(nil), tester.Image().Pix...)
				visible := map[string]*ui.Bitmap{}
				for id := range a.thumbVisible {
					visible[id] = a.thumbs[id]
					a.thumbUsed[id] = time.Unix(1, 0)
				}
				for index := 200; index < 600; index++ {
					a.finishThumb(a.webdavVideos[index], data, nil)
				}
				for frame := 0; frame < 5; frame++ {
					tester.Frame()
					if !bytes.Equal(before, tester.Image().Pix) {
						t.Fatalf("visible frame changed after offscreen thumbnails completed, frame %d", frame)
					}
					for id, bitmap := range visible {
						if a.thumbs[id] != bitmap {
							t.Fatalf("visible thumbnail %s was evicted", id)
						}
					}
				}
				if len(a.thumbs) > thumbKeep {
					t.Fatalf("thumbnail cache grew to %d", len(a.thumbs))
				}
				if tester.FramePending() {
					t.Fatal("steady page keeps requesting frames")
				}
				t.Logf("%d videos: %d visible thumbnails, %d built texts, cache %d", count, len(visible), len(tester.Texts()), len(a.thumbs))
			})
		}
	}
}

func TestLargeWebDAVScrollToEndAndBack(t *testing.T) {
	data := imageTestData(t)
	for _, page := range []string{"home", "library", "all", "search"} {
		t.Run(page, func(t *testing.T) {
			a := largeWebDAVApp(t, 10000)
			setImageTestPage(a, page)
			tester := ui.NewTester(a.view, 1440, 900)
			tester.Frame()
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			before := append([]byte(nil), tester.Image().Pix...)
			scrollImageTestPage(t, a, tester, page, true)
			last := a.webdavVideos[9999]
			if !a.thumbVisible[last.ID] {
				t.Fatalf("last thumbnail is not visible after scrolling to the end: visible=%v, texts=%v", a.thumbVisible, tester.Texts())
			}
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			if len(tester.Texts()) > 250 || len(a.thumbs) > thumbKeep {
				t.Fatal("scrolling built or cached the whole library")
			}
			scrollImageTestPage(t, a, tester, page, false)
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			if !bytes.Equal(before, tester.Image().Pix) {
				t.Fatal("scrolling back did not restore the original visible frame")
			}
		})
	}
}

func TestLargeWebDAVResizeAndShrink(t *testing.T) {
	data := imageTestData(t)
	for _, page := range []string{"home", "library", "all", "search"} {
		t.Run(page, func(t *testing.T) {
			a := largeWebDAVApp(t, 10000)
			setImageTestPage(a, page)
			tester := ui.NewTester(a.view, 1440, 900)
			tester.Frame()
			scrollImageTestPage(t, a, tester, page, true)
			for _, size := range [][2]int{{1024, 768}, {1920, 1080}} {
				tester.SetSize(size[0], size[1])
				tester.Frame()
				loadVisibleThumbs(t, a, data)
				tester.Frame()
				if len(a.thumbs) > thumbKeep {
					t.Fatal("resizing exceeded the thumbnail cache limit")
				}
			}
			a.webdavVideos = a.webdavVideos[:50]
			a.webdavAllItems = a.webdavVideos
			tester.Frame()
			tester.Frame()
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			a.webdavVideos = a.webdavVideos[:3]
			a.webdavAllItems = a.webdavVideos
			tester.Frame()
			tester.Frame()
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			for _, item := range a.webdavVideos {
				if !a.thumbVisible[item.ID] || a.thumbs[item.ID] == nil {
					t.Fatalf("%s is missing after the large directory shrank", item.ID)
				}
			}
		})
	}
}

func TestLargeWebDAVRepeatedScrolling(t *testing.T) {
	data := imageTestData(t)
	for _, page := range []string{"home", "library"} {
		t.Run(page, func(t *testing.T) {
			a := largeWebDAVApp(t, 10000)
			setImageTestPage(a, page)
			tester := ui.NewTester(a.view, 1440, 900)
			tester.Frame()
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			before := append([]byte(nil), tester.Image().Pix...)
			visited := map[string]bool{}
			for step := 1; step <= 30; step++ {
				if page == "home" {
					tester.Scroll(400, 230, 40000, 0)
				} else {
					a.libraryGrid.ScrollTo(step*200, ui.Start)
				}
				tester.Move(0, 0)
				tester.Frame()
				tester.Frame()
				loadVisibleThumbs(t, a, data)
				tester.Frame()
				loaded := append([]byte(nil), tester.Image().Pix...)
				for id := range a.thumbVisible {
					visited[id] = true
				}
				for frame := 0; frame < 2; frame++ {
					tester.Frame()
					if !bytes.Equal(loaded, tester.Image().Pix) || len(a.thumbs) > thumbKeep {
						t.Fatalf("unstable frame or unbounded cache at scroll %d", step)
					}
				}
			}
			if len(visited) <= thumbKeep {
				t.Fatalf("only visited %d thumbnails; need more than the cache limit", len(visited))
			}
			if page == "home" {
				tester.Scroll(400, 230, -1e7, 0)
			} else {
				a.libraryGrid.ScrollTo(0, ui.Start)
			}
			tester.Move(0, 0)
			tester.Frame()
			tester.Frame()
			loadVisibleThumbs(t, a, data)
			tester.Frame()
			if !bytes.Equal(before, tester.Image().Pix) {
				t.Fatal("returning to the first page after cache turnover did not restore its images")
			}
			t.Logf("visited %d different thumbnails, cache %d", len(visited), len(a.thumbs))
		})
	}
}

func TestPosterCacheProtectsVisibleImages(t *testing.T) {
	a := largeWebDAVApp(t, 10000)
	a.posters = map[string]*ui.Bitmap{}
	a.posterUsed = map[string]time.Time{}
	a.posterBusy = map[string]bool{}
	for index := range a.webdavVideos {
		item := &a.webdavVideos[index]
		item.Source = ""
		item.Poster = fmt.Sprintf("http://example.test/%d.png", index)
		a.posterBusy[item.Poster] = true
	}
	tester := ui.NewTester(a.view, 1440, 900)
	tester.Frame()
	data := imageTestData(t)
	if len(a.posterVisible) == 0 || len(a.posterVisible) > 100 {
		t.Fatalf("visible posters = %d", len(a.posterVisible))
	}
	for raw := range a.posterVisible {
		a.finishPoster(raw, data, nil)
		a.posterUsed[raw] = time.Unix(1, 0)
	}
	tester.Frame()
	before := append([]byte(nil), tester.Image().Pix...)
	for index := 200; index < 600; index++ {
		a.finishPoster(a.webdavVideos[index].Poster, data, nil)
	}
	tester.Frame()
	if !bytes.Equal(before, tester.Image().Pix) || len(a.posters) > posterKeep {
		t.Fatal("offscreen posters changed the visible frame or exceeded the cache limit")
	}
}

func TestImageFailuresBackOffAndRecover(t *testing.T) {
	a := largeWebDAVApp(t, 1)
	a.ffmpeg = "must-not-run"
	a.posters = map[string]*ui.Bitmap{}
	a.posterUsed = map[string]time.Time{}
	a.posterBusy = map[string]bool{"http://example.test/poster.png": true}
	item := a.webdavVideos[0]
	poster := media.Item{Poster: "http://example.test/poster.png"}
	a.finishThumb(item, nil, errors.New("network unavailable"))
	a.finishPoster(poster.Poster, nil, errors.New("HTTP 404"))
	for frame := 0; frame < 1000; frame++ {
		if a.thumbnail(item) != nil || a.posterBitmap(poster) != nil || a.thumbBusy[item.ID] || a.posterBusy[poster.Poster] {
			t.Fatal("failed image immediately retried")
		}
	}
	data := imageTestData(t)
	a.finishThumb(item, data, nil)
	a.finishPoster(poster.Poster, data, nil)
	if a.thumbnail(item) == nil || a.posterBitmap(poster) == nil || len(a.thumbRetry) != 0 || len(a.posterRetry) != 0 {
		t.Fatal("successful completion did not recover the images and reset backoff")
	}
}

func TestImageLoadConcurrencyIsBounded(t *testing.T) {
	a := largeWebDAVApp(t, 10000)
	clear(a.thumbBusy)
	a.ffmpeg = "must-not-run"
	a.thumbSem = make(chan struct{}, 2)
	a.thumbSem <- struct{}{}
	a.thumbSem <- struct{}{}
	a.posterBusy = map[string]bool{}
	a.posterSem = make(chan struct{}, 4)
	for range 4 {
		a.posterSem <- struct{}{}
	}
	for _, item := range a.webdavVideos {
		a.thumbnail(item)
		a.posterBitmap(media.Item{Poster: item.RemoteID})
	}
	if len(a.thumbBusy) != 0 || len(a.posterBusy) != 0 {
		t.Fatal("saturated workers queued additional image jobs")
	}
}

func TestCorruptThumbnailCanBeRegenerated(t *testing.T) {
	a := largeWebDAVApp(t, 1)
	a.thumbDir = t.TempDir()
	item := a.webdavVideos[0]
	path := thumb.Path(a.thumbDir, thumbKey(item))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("broken jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.finishThumb(item, []byte("broken jpeg"), nil)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("corrupt thumbnail was left on disk")
	}
	if a.thumbs[item.ID] != nil || !time.Now().Before(a.thumbRetry[item.ID]) || a.thumbBusy[item.ID] {
		t.Fatal("corrupt thumbnail did not enter retry backoff")
	}
}

func TestVisibleImagesCanExceedDefaultCacheLimit(t *testing.T) {
	a := largeWebDAVApp(t, thumbKeep+1)
	a.beginImageFrame()
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	for _, item := range a.webdavVideos {
		a.thumbs[item.ID] = bitmap
		a.thumbVisible[item.ID] = true
	}
	a.evictThumbs()
	if len(a.thumbs) != thumbKeep+1 {
		t.Fatal("visible images were evicted to enforce the default cache limit")
	}
	a.beginImageFrame()
	a.evictThumbs()
	if len(a.thumbs) != thumbKeep {
		t.Fatal("images stayed pinned after leaving the view")
	}
}

func TestInvalidPosterRequestCompletesWithError(t *testing.T) {
	if _, err := readPoster("://invalid"); err == nil {
		t.Fatal("invalid poster URL was accepted")
	}
}

func TestPosterHTTPFailuresAndRecovery(t *testing.T) {
	data := imageTestData(t)
	var status atomic.Int32
	status.Store(http.StatusNotFound)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		current := int(status.Load())
		writer.WriteHeader(current)
		if current == http.StatusOK {
			_, _ = writer.Write(data)
		}
	}))
	defer server.Close()
	if _, err := readPoster(server.URL); err == nil {
		t.Fatal("HTTP 404 was accepted as a poster")
	}
	status.Store(http.StatusOK)
	got, err := readPoster(server.URL)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("poster recovery: %v", err)
	}
}
