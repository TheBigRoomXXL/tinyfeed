package tinyfeed

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tinyfeed "github.com/TheBigRoomXXL/tinyfeed/app"
)

var SNAPS_DIRECTORY = "snapshots/"
var FEEDS_DIRECTORY = "testsdata/"

var server *httptest.Server

func TestMain(m *testing.M) {
	server = httptest.NewServer(http.FileServer(http.Dir(FEEDS_DIRECTORY)))
	code := m.Run()
	server.Close()
	os.Exit(code)
}

// List of all feeds avaialble during tests
func Feeds() []string {
	entries, err := os.ReadDir(FEEDS_DIRECTORY)
	if err != nil {
		panic(err)
	}
	var feeds []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if ext := filepath.Ext(name); ext != ".xml" && ext != ".json" {
			continue
		}
		feeds = append(feeds, name)
	}
	return feeds
}

// Helper for snapshot based testing.
// Unlike traditional snapshot framework we always update
func Snapshot(t *testing.T, result []byte) {
	t.Helper()

	snap_path := SNAPS_DIRECTORY + t.Name() + ".html"
	defer func() {
		os.MkdirAll(filepath.Dir(snap_path), 0o755)
		os.WriteFile(snap_path, result, 0644)
	}()

	snapshot, err := os.ReadFile(snap_path)
	if err != nil {
		t.Fatal(err)
	}

	if string(snapshot) != string(result) {
		t.Fatalf("result does not match snapshot")
	}
}

func BaseConfig() tinyfeed.Config {
	c := tinyfeed.DefaultConfig
	c.Nonce = "very-stable-nounce"
	c.UpdatedAt = time.Date(2006, 1, 2, 3, 4, 5, 6, time.UTC)
	return c
}

func TestRunSingleFeed(t *testing.T) {
	t.Parallel()

	feeds := Feeds()

	for _, feed := range feeds {
		t.Run(feed, func(t *testing.T) {
			dir := t.TempDir()
			outputPath := filepath.Join(dir, "index.html")

			config := BaseConfig()
			config.Urls = []string{server.URL + "/" + feed}
			config.Output = outputPath

			err := tinyfeed.Run(&config)

			if err != nil {
				t.Fatal(err)
			}

			output, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}

			Snapshot(t, output)
		})
	}
}

func TestRunAllFeeds(t *testing.T) {
	t.Parallel()

	feeds := Feeds()
	feedsUrl := make([]string, len(feeds))
	for i, feed := range feeds {
		feedsUrl[i] = server.URL + "/" + feed
	}

	sorts := []string{"publication-date", "update-date", "feed-name", "author"}
	for _, sort := range sorts {
		t.Run(sort, func(t *testing.T) {
			dir := t.TempDir()
			outputPath := filepath.Join(dir, "index.html")

			config := BaseConfig()
			config.Urls = feedsUrl
			config.Output = outputPath

			err := tinyfeed.Run(&config)

			if err != nil {
				t.Fatal(err)
			}

			output, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}

			Snapshot(t, output)
		})
	}
}

func TestRunWithFilters(t *testing.T) {
	t.Parallel()

	techRSS := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <title>Tech Daily</title>
  <link>https://tech.example</link>
  <description>Tech feed</description>
  <item><title>AI Chips</title><link>https://tech.example/technology/ai-chips</link><pubDate>Fri, 02 Jan 2026 00:00:00 +0000</pubDate></item>
  <item><title>Tech Sports</title><link>https://tech.example/sports/game</link><pubDate>Thu, 01 Jan 2026 00:00:00 +0000</pubDate></item>
</channel></rss>`

	newsRSS := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <title>World News</title>
  <link>https://news.example</link>
  <description>News feed</description>
  <item><title>Daily Headlines</title><link>https://news.example/world/headlines</link><pubDate>Fri, 02 Jan 2026 00:00:00 +0000</pubDate></item>
  <item><title>Sponsored Post</title><link>https://news.example/sponsored/ad</link><pubDate>Thu, 01 Jan 2026 00:00:00 +0000</pubDate></item>
</channel></rss>`

	filterServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tech.xml":
			_, _ = w.Write([]byte(techRSS))
		case "/news.xml":
			_, _ = w.Write([]byte(newsRSS))
		default:
			http.NotFound(w, r)
		}
	}))
	defer filterServer.Close()

	dir := t.TempDir()
	outputPath := filepath.Join(dir, "index.html")

	config := BaseConfig()
	config.Urls = []string{filterServer.URL + "/tech.xml", filterServer.URL + "/news.xml"}
	config.Include = tinyfeed.StringRepeatable{"feed:Tech Daily,link:/technology/"}
	config.Exclude = tinyfeed.StringRepeatable{"title:sponsored"}
	config.Output = outputPath

	if err := tinyfeed.Run(&config); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	body, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	htmlOut := string(body)

	for _, want := range []string{"AI Chips", "Daily Headlines"} {
		if !strings.Contains(htmlOut, want) {
			t.Errorf("output missing expected item %q", want)
		}
	}
	for _, unwanted := range []string{"Tech Sports", "Sponsored Post"} {
		if strings.Contains(htmlOut, unwanted) {
			t.Errorf("output unexpectedly contains filtered item %q", unwanted)
		}
	}
}
