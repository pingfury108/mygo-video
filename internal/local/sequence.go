package local

import (
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mygo-video/internal/media"
)

var (
	chapterName            = regexp.MustCompile(`^(.*?)第\s*([0-9零〇一二两三四五六七八九十百千]+)\s*(集|话|講|讲|品|章|节|回)(上集|中集|下集|上|中|下)?(?:[\s._：:—-]*(.*))$`)
	episodeName            = regexp.MustCompile(`(?i)^(.*?)(?:s([0-9]{1,2})[\s._-]*)?ep?\s*([0-9]{1,3})(上集|中集|下集)?(?:[\s._：:—-]+(.*))?$`)
	numberedName           = regexp.MustCompile(`^([^0-9]*?)[\s._-]*([0-9]{1,3})(上集|中集|下集)?(?:[\s._：:—-]+(.+))?$`)
	seasonDirectory        = regexp.MustCompile(`(?i)^(?:season[\s._-]*|s)([0-9]{1,2})$`)
	chineseSeasonDirectory = regexp.MustCompile(`^第?([0-9零〇一二两三四五六七八九十百]+)季$`)
)

type sequenceCandidate struct {
	index     int
	series    string
	scope     string
	directory string
	season    int
	episode   int
	unit      string
	part      string
	title     string
	explicit  bool
}

func SupplementNames(items []media.Item, paths []string) {
	if len(items) != len(paths) {
		return
	}
	candidates := make([]sequenceCandidate, 0)
	type group struct{ directory, series, unit string }
	numbers := map[group]map[int]bool{}
	for index, item := range items {
		if item.Series != "" || item.Season != 0 || item.Episode != 0 || item.Sequence != nil {
			continue
		}
		candidate, ok := parseSequence(paths[index], item.Folder)
		if !ok {
			continue
		}
		candidate.index = index
		candidates = append(candidates, candidate)
		key := group{candidate.directory, candidate.series, candidate.unit}
		if numbers[key] == nil {
			numbers[key] = map[int]bool{}
		}
		numbers[key][candidate.episode] = true
	}
	for _, candidate := range candidates {
		key := group{candidate.directory, candidate.series, candidate.unit}
		if !candidate.explicit && len(numbers[key]) < 2 {
			continue
		}
		item := &items[candidate.index]
		item.Name, item.Series = candidate.series, candidate.series
		item.Season, item.Episode = candidate.season, candidate.episode
		item.Sequence = &media.Sequence{
			Key:  item.Source + "\x00" + candidate.scope + "\x00" + candidate.series,
			Unit: candidate.unit, Part: candidate.part, Title: candidate.title,
		}
	}
}

func parseSequence(location, root string) (sequenceCandidate, bool) {
	location = strings.ReplaceAll(location, "\\", "/")
	root = strings.ReplaceAll(root, "\\", "/")
	name := strings.TrimSuffix(path.Base(location), path.Ext(location))
	name = strings.TrimSuffix(name, ".kenburns")
	candidate := sequenceCandidate{directory: path.Dir(location), unit: "集"}
	directoryTitle, scope, season := sequenceDirectory(candidate.directory, root)
	candidate.scope, candidate.season = scope, season
	if match := chapterName.FindStringSubmatch(name); match != nil {
		var ok bool
		candidate.episode, ok = chineseNumber(match[2])
		if !ok {
			return candidate, false
		}
		candidate.series, candidate.unit, candidate.part, candidate.title = match[1], match[3], match[4], match[5]
		candidate.explicit = true
	} else if match := episodeName.FindStringSubmatch(name); match != nil {
		candidate.series, candidate.episode, candidate.part, candidate.title = match[1], atoi(match[3]), match[4], match[5]
		if match[2] != "" {
			candidate.season = atoi(match[2])
		}
		candidate.explicit = true
	} else if match := numberedName.FindStringSubmatch(name); match != nil {
		candidate.series, candidate.episode, candidate.part, candidate.title = match[1], atoi(match[2]), match[3], match[4]
	} else {
		return candidate, false
	}
	candidate.series = strings.Trim(candidate.series, " \t._-[]【】")
	if candidate.series == "" {
		candidate.series = directoryTitle
	}
	if candidate.series == "" || genericDirectory(candidate.series) {
		return candidate, false
	}
	if candidate.scope == "" {
		candidate.scope = candidate.directory
	}
	candidate.title = strings.Trim(candidate.title, " \t._-：:—")
	return candidate, true
}

func sequenceDirectory(directory, root string) (string, string, int) {
	root = strings.TrimSuffix(root, "/")
	season := 0
	for directory != "." && directory != "/" && directory != "" {
		name := path.Base(directory)
		if match := seasonDirectory.FindStringSubmatch(name); match != nil {
			if season == 0 {
				season = atoi(match[1])
			}
		} else if match := chineseSeasonDirectory.FindStringSubmatch(name); match != nil {
			if season == 0 {
				season, _ = chineseNumber(match[1])
			}
		} else if !genericDirectory(name) {
			return name, directory, season
		}
		if directory == root {
			break
		}
		parent := path.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return "", "", season
}

func genericDirectory(name string) bool {
	if strings.Trim(junk.ReplaceAllString(name, ""), " ._-") == "" {
		return true
	}
	switch strings.ToLower(name) {
	case "电视剧", "电影", "国产剧", "美剧", "日剧", "韩剧", "动漫", "视频号", "视频", "下载", "4k", "8k", "1080p", "2160p", "720p", "uhd", "hevc", "h265", "btdl", "movies", "shows", "tv", "videos", "downloads", "desktop":
		return true
	}
	return strings.HasPrefix(name, ".")
}

func chineseNumber(text string) (int, bool) {
	if number, err := strconv.Atoi(text); err == nil {
		return number, number >= 0 && number <= 999
	}
	digits := map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	units := map[rune]int{'十': 10, '百': 100, '千': 1000}
	total, digit, previousUnit := 0, 0, 10000
	for _, character := range text {
		if value, ok := digits[character]; ok {
			digit = digit*10 + value
			continue
		}
		unit, ok := units[character]
		if !ok || unit >= previousUnit {
			return 0, false
		}
		if digit == 0 {
			digit = 1
		}
		total += digit * unit
		digit, previousUnit = 0, unit
	}
	return total + digit, text != "" && total+digit <= 999
}

func supplementLocalNames(items []media.Item) {
	paths := make([]string, len(items))
	for index := range items {
		paths[index] = filepath.ToSlash(items[index].Path)
	}
	SupplementNames(items, paths)
}
