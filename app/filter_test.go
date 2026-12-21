package tinyfeed

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestParseFilterRule(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    filterRule
		wantErr bool
	}{
		{
			name:  "single field",
			input: "title:Go",
			want: filterRule{
				otherConditions: []filterCondition{{field: fieldTitle, value: "go"}},
			},
		},
		{
			name:  "case-insensitive field name",
			input: "TITLE:Release",
			want: filterRule{
				otherConditions: []filterCondition{{field: fieldTitle, value: "release"}},
			},
		},
		{
			name:  "feed only",
			input: "feed:Tech Daily",
			want: filterRule{
				feedConditions: []string{"tech daily"},
			},
		},
		{
			name:  "unscoped plain text",
			input: "LLM",
			want: filterRule{
				otherConditions: []filterCondition{{field: fieldAny, value: "llm"}},
			},
		},
		{
			name:  "unknown prefix before colon matches any field",
			input: "https://example.com/news",
			want: filterRule{
				otherConditions: []filterCondition{{field: fieldAny, value: "https://example.com/news"}},
			},
		},
		{
			name:  "multiple AND conditions",
			input: "feed:Tech,category:AI,link:/technology/,content:model",
			want: filterRule{
				feedConditions: []string{"tech"},
				otherConditions: []filterCondition{
					{field: fieldCategory, value: "ai"},
					{field: fieldLink, value: "/technology/"},
					{field: fieldContent, value: "model"},
				},
			},
		},
		{
			name:  "quoted whole token with commas",
			input: `feed:XXX,"title:edge,case,with,comma"`,
			want: filterRule{
				feedConditions: []string{"xxx"},
				otherConditions: []filterCondition{
					{field: fieldTitle, value: "edge,case,with,comma"},
				},
			},
		},
		{
			name:    "bare quote inside unquoted token",
			input:   `feed:XXX,title:"edge,case,with,comma"`,
			wantErr: true,
		},
		{
			name:  "quoted token with colons",
			input: `feed:XXX,"title:edge:case:with:colon"`,
			want: filterRule{
				feedConditions: []string{"xxx"},
				otherConditions: []filterCondition{
					{field: fieldTitle, value: "edge:case:with:colon"},
				},
			},
		},
		{
			name:  "escaped double quote inside quotes",
			input: `"title:say ""hello"""`,
			want: filterRule{
				otherConditions: []filterCondition{
					{field: fieldTitle, value: `say "hello"`},
				},
			},
		},
		{
			name:    "empty filter",
			input:   "",
			wantErr: true,
		},
		{
			name:    "trailing comma",
			input:   "feed:XXX,",
			wantErr: true,
		},
		{
			name:    "leading comma",
			input:   ",title:YYY",
			wantErr: true,
		},
		{
			name:    "empty condition between commas",
			input:   "feed:XXX,,title:YYY",
			wantErr: true,
		},
		{
			name:    "empty value for known field",
			input:   "title:",
			wantErr: true,
		},
		{
			name:    "empty value for feed field",
			input:   "feed:",
			wantErr: true,
		},
		{
			name:    "unterminated quote",
			input:   `"title:unterminated`,
			wantErr: true,
		},
		{
			name:    "multiple CSV lines",
			input:   "feed:XXX\ntitle:YYY",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseFilterRule(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseFilterRule(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseFilterRule(%q) = %#v, want %#v", tt.input, got, tt.want)
			}
		})
	}
}

func makeTestFeeds() (*gofeed.Feed, *gofeed.Feed) {
	techFeed := &gofeed.Feed{
		Title: "Tech Daily",
		Items: []*gofeed.Item{
			{
				Title:       "New LLM Benchmark",
				Link:        "https://tech.example/technology/llm-bench",
				Categories:  []string{"AI", "Benchmarks"},
				Description: "Comparing recent language models.",
			},
			{
				Title:       "Quantum &amp; Photonics",
				Link:        "https://tech.example/science/quantum",
				Categories:  []string{"Science"},
				Content:     "Breakthrough in optical computing.",
			},
			{
				Title:       "Tech Sports Sponsorship",
				Link:        "https://tech.example/sports/sponsor",
				Categories:  []string{"Sports"},
				Description: "Company sponsors a stadium.",
			},
		},
	}

	newsFeed := &gofeed.Feed{
		Title: "World News",
		Items: []*gofeed.Item{
			{
				Title:       "LLM Regulation Debate",
				Link:        "https://news.example/politics/llm-law",
				Categories:  []string{"Politics"},
				Description: "Lawmakers discuss AI safety.",
			},
			{
				Title:       "Championship Finals",
				Link:        "https://news.example/sports/finals",
				Categories:  []string{"Sports"},
				Description: "Highlights from the finals.",
			},
		},
	}

	return techFeed, newsFeed
}

func itemTitles(items []*gofeed.Item) []string {
	titles := make([]string, len(items))
	for i, item := range items {
		titles[i] = item.Title
	}
	return titles
}

func TestFilterFeedItems(t *testing.T) {
	tests := []struct {
		name     string
		includes []string
		excludes []string
		wantTech []string
		wantNews []string
	}{
		{
			name:     "no filters keeps everything",
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics", "Tech Sports Sponsorship"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "exclude by title",
			excludes: []string{"title:sponsorship"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "exclude any field case-insensitive",
			excludes: []string{"llm"},
			wantTech: []string{"Quantum &amp; Photonics", "Tech Sports Sponsorship"},
			wantNews: []string{"Championship Finals"},
		},
		{
			name:     "exclude by content matches description and content",
			excludes: []string{"content:optical", "content:stadium"},
			wantTech: []string{"New LLM Benchmark"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "exclude scoped to feed and category leaves other feeds untouched",
			excludes: []string{"feed:Tech,category:Sports"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "exclude feed only drops entire feed",
			excludes: []string{"feed:World News"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics", "Tech Sports Sponsorship"},
			wantNews: []string{},
		},
		{
			name:     "multiple global includes combine with OR",
			includes: []string{"llm", "content:optical"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics"},
			wantNews: []string{"LLM Regulation Debate"},
		},
		{
			name:     "html unescaped matching",
			includes: []string{"title:Quantum & Photonics"},
			wantTech: []string{"Quantum &amp; Photonics"},
			wantNews: []string{},
		},
		{
			name:     "scoped include filters only matching feed and leaves other feeds unaffected",
			includes: []string{"feed:Tech,link:/technology/"},
			wantTech: []string{"New LLM Benchmark"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "multiple scoped includes for same feed combine with OR",
			includes: []string{"feed:Tech,link:/technology/", "feed:Tech,link:/science/"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics"},
			wantNews: []string{"LLM Regulation Debate", "Championship Finals"},
		},
		{
			name:     "mixed global include and scoped include combine with OR",
			includes: []string{"llm", "feed:Tech,link:/science/"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics"},
			wantNews: []string{"LLM Regulation Debate"},
		},
		{
			name:     "feed-only include keeps only items from that feed",
			includes: []string{"feed:Tech"},
			wantTech: []string{"New LLM Benchmark", "Quantum &amp; Photonics", "Tech Sports Sponsorship"},
			wantNews: []string{},
		},
		{
			name:     "exclude takes precedence over include",
			includes: []string{"llm", "feed:Tech,link:/sports/"},
			excludes: []string{"category:Politics", "feed:Tech,link:/sports/"},
			wantTech: []string{"New LLM Benchmark"},
			wantNews: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter, err := compileItemFilter(tt.includes, tt.excludes)
			if err != nil {
				t.Fatalf("compileItemFilter() error = %v", err)
			}

			techFeed, newsFeed := makeTestFeeds()
			gotTech := itemTitles(filterFeedItems(techFeed, filter))
			gotNews := itemTitles(filterFeedItems(newsFeed, filter))

			if !reflect.DeepEqual(gotTech, tt.wantTech) {
				t.Errorf("techFeed items = %v, want %v", gotTech, tt.wantTech)
			}
			if !reflect.DeepEqual(gotNews, tt.wantNews) {
				t.Errorf("newsFeed items = %v, want %v", gotNews, tt.wantNews)
			}
		})
	}
}

func TestParseFeedFiltersBeforeApplyingPerFeedLimit(t *testing.T) {
	feedDocument := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Tech Daily</title>
    <link>https://tech.example</link>
    <description>Test feed</description>
    <item><title>Sports 1</title><link>https://tech.example/sports/1</link></item>
    <item><title>Tech 1</title><link>https://tech.example/technology/1</link></item>
    <item><title>Tech 2</title><link>https://tech.example/technology/2</link></item>
  </channel>
</rss>`

	filter, err := compileItemFilter([]string{"feed:Tech,link:/technology/"}, nil)
	if err != nil {
		t.Fatalf("compileItemFilter() error = %v", err)
	}
	parser := gofeed.NewParser()
	parser.Client = &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/rss+xml"}},
			Body:       io.NopCloser(strings.NewReader(feedDocument)),
		}, nil
	})}

	feed := parseFeed(
		"https://tech.example/feed.xml",
		parser,
		filter,
		&Config{LimitPerFeed: 1, Timeout: 5, Quiet: true, OrderBy: DefaultConfig.OrderBy},
	)
	if feed == nil {
		t.Fatal("parseFeed() returned nil")
	}
	if len(feed.Items) != 1 || feed.Items[0].Link != "https://tech.example/technology/1" {
		t.Errorf("parseFeed() items = %#v, want only Tech 1", feed.Items)
	}
}
