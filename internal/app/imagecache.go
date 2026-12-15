package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const imageRetryDelay = 30 * time.Second

func (a *app) beginImageFrame() {
	if a.thumbVisible == nil {
		a.thumbVisible = map[string]bool{}
	}
	if a.posterVisible == nil {
		a.posterVisible = map[string]bool{}
	}
	clear(a.thumbVisible)
	clear(a.posterVisible)
}

func evictBitmaps(bitmaps map[string]*ui.Bitmap, used map[string]time.Time, visible map[string]bool, keep int) {
	for len(bitmaps) > keep {
		oldest := ""
		var at time.Time
		for key := range bitmaps {
			if visible[key] {
				continue
			}
			if oldest == "" || used[key].Before(at) {
				oldest, at = key, used[key]
			}
		}
		if oldest == "" {
			return
		}
		bitmaps[oldest].ReleasePixels()
		delete(bitmaps, oldest)
		delete(used, oldest)
	}
}
