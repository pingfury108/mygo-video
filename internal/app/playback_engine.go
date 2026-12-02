package app

import (
	"runtime"
	"time"

	"mygo-video/internal/media"
	"mygo-video/internal/store"
	"mygo-video/internal/streamproxy"
	"mygo-video/internal/subtitle"
)

// playEngine is one of the players a video can be handed to.
type playEngine int

const (
	engineSystem playEngine = iota
	engineGPU
	engineMPV
)

// prepareEngines chooses the players for a video, first to last.
func (a *app) prepareEngines(it media.Item) {
	a.playEngines = a.engineOrder(it)
	a.playEngineAt = 0
}

// engineOrder is the order a video is tried in. The GPU and mpv players are
// wired on Windows alone; elsewhere the system's own player plays.
func (a *app) engineOrder(it media.Item) []playEngine {
	if runtime.GOOS != "windows" {
		return []playEngine{engineSystem}
	}
	if it.Live || it.Source == "iptv" {
		return []playEngine{engineSystem}
	}
	switch a.store.PlaybackEngine() {
	case store.EngineSystem:
		return []playEngine{engineSystem, engineGPU, engineMPV}
	case store.EngineGPU:
		return []playEngine{engineGPU, engineMPV, engineSystem}
	case store.EngineMPV:
		return []playEngine{engineMPV, engineGPU, engineSystem}
	}
	// Auto uses the system player when Media Foundation has an HEVC
	// decoder, Microsoft's extension or a machine-wide MFT; without one
	// the GPU player keeps HEVC away from Media Foundation, which would
	// play the sound and leave the picture black.
	if a.hevcDecoderAvailable() {
		return []playEngine{engineSystem, engineGPU, engineMPV}
	}
	// Local files have always opened with the system player; the streams
	// keep the GPU player first, as they did before this choice existed.
	if it.Source == "" {
		return []playEngine{engineSystem, engineGPU, engineMPV}
	}
	return []playEngine{engineGPU, engineMPV, engineSystem}
}

// hasNextEngine says a player after the one that failed is still untried.
func (a *app) hasNextEngine() bool {
	return a.playEngineAt+1 < len(a.playEngines)
}

// currentEngine is the player the video stands with.
func (a *app) currentEngine() playEngine {
	if a.playEngineAt < 0 || a.playEngineAt >= len(a.playEngines) {
		return engineSystem
	}
	return a.playEngines[a.playEngineAt]
}

// setCurrentEngine marks the player a video is being handed to.
func (a *app) setCurrentEngine(e playEngine) {
	for i, v := range a.playEngines {
		if v == e {
			a.playEngineAt = i
			return
		}
	}
}

// stopMPV ends an mpv window an earlier playback left behind.
func (a *app) stopMPV() {
	if a.mpvProcess == nil {
		return
	}
	_ = a.mpvProcess.Kill()
	a.mpvProcess = nil
	a.mpvPlaying = false
	a.releaseDisplayLock()
}

// nextEngine hands the video to the next player after the one that failed,
// from the place it stood.
func (a *app) nextEngine(start time.Duration) bool {
	it := a.playing
	for a.hasNextEngine() {
		a.playEngineAt++
		switch a.playEngines[a.playEngineAt] {
		case engineGPU:
			if it.Source == "webdav" && a.webdavGPUFailed[it.ID] {
				continue
			}
			a.closePlayer()
			p, ok := a.gpuPlayer(it)
			if !ok {
				continue
			}
			a.webdavHLS = false
			a.webdavBase = 0
			a.subs = nil
			a.subsOn = false
			if it.Source == "webdav" {
				a.retryStream = streamproxy.Stream{
					URL: it.RemoteID, Headers: a.webdavAuth(), Start: start,
				}
			} else {
				a.retryStream = streamproxy.Stream{URL: it.Path}
				a.loadLocalSubs(it)
			}
			a.beginPlayback(it, p, true)
			if start > 0 {
				p.Seek(start)
			}
			a.say("已切换为 MyGo GPU 播放器")
			return true
		case engineMPV:
			if a.playMPV(it, start) {
				a.leavePlayer()
				return true
			}
		case engineSystem:
			// The system player is the one that failed; the next engine
			// takes the video instead.
		}
	}
	return false
}

// loadLocalSubs finds the subtitles of a file on this computer.
func (a *app) loadLocalSubs(it media.Item) {
	a.subs = subtitle.Load(it.Path)
	a.subsOn = len(a.subs) > 0
	if len(a.subs) == 0 && a.ffmpeg != "" {
		a.extractSubs(it)
	}
}
