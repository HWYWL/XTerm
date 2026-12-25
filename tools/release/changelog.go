package main

import (
	"fmt"
	"strings"
)

// Section is a version's section of CHANGELOG.md: the lines under its
// "## <version>" heading, up to the next "## " heading.
type Section struct {
	Version Version
	Line    int    // the heading's line number, from 1
	Notes   string // the lines, trimmed: the release notes
}

// The two parts of every release's notes, as "### " headings in a legacy
// section.
var languages = []string{"English", "简体中文"}

// The categories of a section in the titled format: a Chinese title
// "# XTerm <version>：<summary>", its "### 新增", "### 优化" and
// "### 修复" parts, and an English title "# XTerm <version>: <summary>"
// with its "### New", "### Improved" and "### Fixed" parts.
var (
	zhCategories = []string{"新增", "优化", "修复"}
	enCategories = []string{"New", "Improved", "Fixed"}
)

// ReleaseBody is the Markdown of the GitHub release for the section: its
// category headings, "### 新增" and the like, become "## 新增", as the
// release page shows them. A legacy section is returned as it is.
func ReleaseBody(s Section) string {
	lines := strings.Split(s.Notes, "\n")
	for i, line := range lines {
		for _, c := range zhCategories {
			if line == "### "+c {
				lines[i] = "## " + c
			}
		}
		for _, c := range enCategories {
			if line == "### "+c {
				lines[i] = "## " + c
			}
		}
	}
	return strings.Join(lines, "\n")
}

// Title is the GitHub release's title for the section: "v<version>
// <summary>" from its Chinese title "# XTerm <version>：<summary>", or
// "v<version>" for a legacy section.
func Title(s Section) string {
	base := "v" + s.Version.String()
	prefix := "# XTerm " + s.Version.String() + "："
	for _, line := range strings.Split(s.Notes, "\n") {
		if rest, ok := strings.CutPrefix(line, prefix); ok {
			if summary := strings.TrimSpace(rest); summary != "" {
				return base + " " + summary
			}
		}
	}
	return base
}

// ParseChangelog reads a changelog's sections, newest first. Its sections
// are found the way mygo build finds the one it puts in the update
// manifests: a line "## 1.2.0", or "## [1.2.0]" with anything after it, as
// in Keep a Changelog. Lines before the first section, such as the
// "# Changelog" title, are not part of any. It fails when a "## " heading
// is not a MAJOR.MINOR.PATCH version, when the versions are not in
// descending order, and when there is no section at all.
func ParseChangelog(name, text string) ([]Section, error) {
	var sections []Section
	var lines []string
	end := func() {
		if len(sections) > 0 {
			sections[len(sections)-1].Notes = strings.TrimSpace(strings.Join(lines, "\n"))
		}
		lines = nil
	}
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		rest, ok := strings.CutPrefix(line, "## ")
		if !ok {
			lines = append(lines, line)
			continue
		}
		end()
		var heading string
		if fields := strings.Fields(rest); len(fields) > 0 {
			heading = fields[0]
			if r, ok := strings.CutPrefix(heading, "["); ok {
				heading, _, _ = strings.Cut(r, "]")
			}
		}
		v, err := ParseVersion(heading)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %q is not a version: a section's heading is \"## MAJOR.MINOR.PATCH\"", name, i+1, line)
		}
		if n := len(sections); n > 0 && v.Compare(sections[n-1].Version) >= 0 {
			return nil, fmt.Errorf("%s:%d: %s comes after %s: sections go newest first, one per version", name, i+1, v, sections[n-1].Version)
		}
		sections = append(sections, Section{Version: v, Line: i + 1})
	}
	end()
	if len(sections) == 0 {
		return nil, fmt.Errorf("%s has no version section: add one, such as \"## 1.2.0\"", name)
	}
	return sections, nil
}

// Find is the section of version v, if there is one.
func Find(sections []Section, v Version) (Section, bool) {
	for _, s := range sections {
		if s.Version == v {
			return s, true
		}
	}
	return Section{}, false
}

// Check fails unless the section has its notes in both languages: a
// titled section with "# XTerm <version>：<summary>" and its 新增/优化/修复
// categories, then "# XTerm <version>: <summary>" and its New/Improved/Fixed
// categories, each category non-empty, or a legacy section with a
// "### English" and a "### 简体中文" part, each once and not empty.
func Check(name string, s Section) error {
	for _, line := range strings.Split(s.Notes, "\n") {
		if strings.HasPrefix(line, "# ") {
			return checkTitled(name, s)
		}
	}
	parts := map[string]int{} // heading: lines of text under it
	seen := map[string]bool{}
	var part string
	for _, line := range strings.Split(s.Notes, "\n") {
		if h, ok := strings.CutPrefix(line, "### "); ok {
			part = strings.TrimSpace(h)
			if seen[part] {
				return fmt.Errorf("%s: %s has two \"### %s\" parts", name, s.Version, part)
			}
			seen[part] = true
			continue
		}
		if strings.TrimSpace(line) != "" {
			parts[part]++
		}
	}
	for _, lang := range languages {
		switch {
		case !seen[lang]:
			return fmt.Errorf("%s: %s has no \"### %s\" part: every release's notes are in English and Simplified Chinese", name, s.Version, lang)
		case parts[lang] == 0:
			return fmt.Errorf("%s: the \"### %s\" part of %s is empty", name, lang, s.Version)
		}
	}
	return nil
}

// checkTitled checks a section in the titled format: two titles, the
// Chinese one first, and in each language at least one category with its
// items.
func checkTitled(name string, s Section) error {
	v := s.Version.String()
	zhTitle := "# XTerm " + v + "："
	enTitle := "# XTerm " + v + ": "
	type block struct {
		title, part string
		categories  []string
		lang        string
	}
	blocks := []block{
		{zhTitle, "Chinese title", zhCategories, "简体中文"},
		{enTitle, "English title", enCategories, "English"},
	}
	lines := strings.Split(s.Notes, "\n")
	h1 := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			h1++
		}
	}
	if h1 != 2 {
		return fmt.Errorf("%s: %s has %d \"# \" titles, want two: %q then %q", name, v, h1, zhTitle+"<summary>", enTitle+"<summary>")
	}
	counts := map[string]int{}
	seen := map[string]bool{}
	blockIndex, curCat := -1, ""
	var cur block
	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			blockIndex++
			cur = blocks[blockIndex]
			curCat = ""
			if !strings.HasPrefix(line, cur.title) || strings.TrimSpace(strings.TrimPrefix(line, cur.title)) == "" {
				return fmt.Errorf("%s: %s's %s is %q, want %q followed by a summary", name, v, cur.part, line, cur.title)
			}
			continue
		}
		if blockIndex < 0 {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "### "); ok {
			h := strings.TrimSpace(rest)
			known := false
			for _, c := range cur.categories {
				if h == c {
					known = true
					break
				}
			}
			if !known {
				return fmt.Errorf("%s: %s's %s has a \"### %s\" category, want one of %q", name, v, cur.part, h, cur.categories)
			}
			if seen[cur.lang+h] {
				return fmt.Errorf("%s: %s has two \"### %s\" categories", name, v, h)
			}
			seen[cur.lang+h] = true
			curCat = cur.lang + h
			continue
		}
		if curCat != "" && strings.TrimSpace(line) != "" && strings.TrimSpace(line) != "---" {
			counts[curCat]++
		}
	}
	for _, b := range blocks {
		found, total := false, 0
		for _, c := range b.categories {
			key := b.lang + c
			if !seen[key] {
				continue
			}
			found = true
			if counts[key] == 0 {
				return fmt.Errorf("%s: the \"### %s\" category of %s is empty", name, c, v)
			}
			total += counts[key]
		}
		if !found || total == 0 {
			return fmt.Errorf("%s: %s has no %s categories with notes, want one of %q", name, v, b.lang, b.categories)
		}
	}
	return nil
}

// Release is the version to release, or "" for none: the changelog's
// newest section when it is newer than last, the latest release tag (""
// when there is none yet). It fails when that section is older than last,
// or does not pass Check. warning, when not "", says that the version is
// lower than the commits since last call for (see BumpOf); the owner
// chooses the version, so it is only a warning.
func Release(name string, sections []Section, last string, commits []Commit) (version, warning string, err error) {
	newest := sections[0]
	if last != "" {
		lv, err := ParseVersion(last)
		if err != nil {
			return "", "", fmt.Errorf("tag %s: %v", last, err)
		}
		switch c := newest.Version.Compare(lv); {
		case c == 0:
			return "", "", nil
		case c < 0:
			return "", "", fmt.Errorf("%s:%d: the newest section, %s, is older than the last release, %s", name, newest.Line, newest.Version, last)
		}
		if b := BumpOf(commits); b != None {
			if want := lv.Next(b); newest.Version.Compare(want) < 0 {
				warning = fmt.Sprintf("%s is lower than the commits since %s call for: %s (%s)", newest.Version, last, want, b)
			}
		}
	}
	if err := Check(name, newest); err != nil {
		return "", "", err
	}
	return newest.Version.String(), warning, nil
}
