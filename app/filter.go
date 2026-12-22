package tinyfeed

import (
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"

	"github.com/mmcdole/gofeed"
)

type filterField string

const (
	fieldAny      filterField = ""
	fieldFeed     filterField = "feed"
	fieldLink     filterField = "link"
	fieldTitle    filterField = "title"
	fieldCategory filterField = "category"
	fieldContent  filterField = "content"
)

type filterCondition struct {
	field filterField
	value string
}

type filterRule struct {
	feedConditions  []string
	otherConditions []filterCondition
}

type itemFilter struct {
	globalInclude []filterRule
	scopedInclude []filterRule
	exclude       []filterRule
}

type normalizedItem struct {
	feedTitle   string
	link        string
	title       string
	categories  []string
	description string
	content     string
}

func compileItemFilter(includes, excludes []string) (*itemFilter, error) {
	filter := &itemFilter{}
	for _, raw := range includes {
		rule, err := parseFilterRule(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid --include filter %q: %w", raw, err)
		}
		if len(rule.feedConditions) > 0 && len(rule.otherConditions) > 0 {
			filter.scopedInclude = append(filter.scopedInclude, rule)
		} else {
			filter.globalInclude = append(filter.globalInclude, rule)
		}
	}
	for _, raw := range excludes {
		rule, err := parseFilterRule(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid --exclude filter %q: %w", raw, err)
		}
		filter.exclude = append(filter.exclude, rule)
	}
	return filter, nil
}

func parseFilterRule(raw string) (filterRule, error) {
	if raw == "" {
		return filterRule{}, fmt.Errorf("filter cannot be empty")
	}
	tokens, err := splitFilterTokens(raw)
	if err != nil {
		return filterRule{}, err
	}

	var rule filterRule
	for _, token := range tokens {
		cond, err := parseFilterCondition(token)
		if err != nil {
			return filterRule{}, err
		}
		if cond.field == fieldFeed {
			rule.feedConditions = append(rule.feedConditions, cond.value)
		} else {
			rule.otherConditions = append(rule.otherConditions, cond)
		}
	}
	return rule, nil
}

func splitFilterTokens(raw string) ([]string, error) {
	reader := csv.NewReader(strings.NewReader(raw))
	tokens, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if _, err := reader.Read(); err != io.EOF {
		return nil, fmt.Errorf("filter must be a single CSV line")
	}
	for _, token := range tokens {
		if token == "" {
			return nil, fmt.Errorf("empty condition in filter")
		}
	}
	return tokens, nil
}

func parseFilterCondition(token string) (filterCondition, error) {
	if prefix, value, ok := strings.Cut(token, ":"); ok {
		if field, known := parseFilterField(prefix); known {
			if value == "" {
				return filterCondition{}, fmt.Errorf("empty value for field %q", field)
			}
			return filterCondition{field: field, value: strings.ToLower(value)}, nil
		}
	}
	return filterCondition{field: fieldAny, value: strings.ToLower(token)}, nil
}

func parseFilterField(name string) (filterField, bool) {
	switch field := filterField(strings.ToLower(name)); field {
	case fieldFeed, fieldLink, fieldTitle, fieldCategory, fieldContent:
		return field, true
	default:
		return fieldAny, false
	}
}

func filterFeedItems(feed *gofeed.Feed, filter *itemFilter) []*gofeed.Item {
	if filter == nil || (len(filter.globalInclude) == 0 && len(filter.scopedInclude) == 0 && len(filter.exclude) == 0) {
		return feed.Items
	}

	feedTitle := strings.ToLower(html.UnescapeString(feed.Title))

	applicableInclude := append([]filterRule(nil), filter.globalInclude...)
	for _, rule := range filter.scopedInclude {
		if matchesFeedConditions(feedTitle, rule.feedConditions) {
			applicableInclude = append(applicableInclude, rule)
		}
	}

	var applicableExclude []filterRule
	for _, rule := range filter.exclude {
		if matchesFeedConditions(feedTitle, rule.feedConditions) {
			applicableExclude = append(applicableExclude, rule)
		}
	}

	if len(applicableInclude) == 0 && len(applicableExclude) == 0 {
		return feed.Items
	}

	filtered := make([]*gofeed.Item, 0, len(feed.Items))
	for _, item := range feed.Items {
		norm := normalizeItem(feedTitle, item)
		excluded := slices.ContainsFunc(applicableExclude, func(rule filterRule) bool {
			return matchesOtherConditions(norm, rule.otherConditions)
		})
		if excluded {
			continue
		}
		if len(applicableInclude) > 0 {
			included := slices.ContainsFunc(applicableInclude, func(rule filterRule) bool {
				return matchesFeedConditions(norm.feedTitle, rule.feedConditions) &&
					matchesOtherConditions(norm, rule.otherConditions)
			})
			if !included {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func normalizeItem(feedTitle string, item *gofeed.Item) normalizedItem {
	categories := make([]string, len(item.Categories))
	for i, c := range item.Categories {
		categories[i] = strings.ToLower(html.UnescapeString(c))
	}
	return normalizedItem{
		feedTitle:   feedTitle,
		link:        strings.ToLower(html.UnescapeString(item.Link)),
		title:       strings.ToLower(html.UnescapeString(item.Title)),
		categories:  categories,
		description: strings.ToLower(html.UnescapeString(item.Description)),
		content:     strings.ToLower(html.UnescapeString(item.Content)),
	}
}

func matchesFeedConditions(feedTitle string, conditions []string) bool {
	for _, value := range conditions {
		if !strings.Contains(feedTitle, value) {
			return false
		}
	}
	return true
}

func matchesOtherConditions(item normalizedItem, conditions []filterCondition) bool {
	for _, cond := range conditions {
		if !matchesCondition(item, cond) {
			return false
		}
	}
	return true
}

func matchesCondition(item normalizedItem, cond filterCondition) bool {
	inCategories := func(value string) bool {
		return slices.ContainsFunc(item.categories, func(c string) bool {
			return strings.Contains(c, value)
		})
	}
	switch cond.field {
	case fieldLink:
		return strings.Contains(item.link, cond.value)
	case fieldTitle:
		return strings.Contains(item.title, cond.value)
	case fieldCategory:
		return inCategories(cond.value)
	case fieldContent:
		return strings.Contains(item.description, cond.value) || strings.Contains(item.content, cond.value)
	default: // fieldAny
		return strings.Contains(item.feedTitle, cond.value) ||
			strings.Contains(item.link, cond.value) ||
			strings.Contains(item.title, cond.value) ||
			inCategories(cond.value) ||
			strings.Contains(item.description, cond.value) ||
			strings.Contains(item.content, cond.value)
	}
}
