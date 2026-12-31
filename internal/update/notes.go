// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package update

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The headings in .github/release.yaml, without the emoji after them.
const (
	breakingHeading = "Breaking Changes"
	featuresHeading = "Exciting New Features"
	fixesHeading    = "Fixes"
)

const maxEntries = 20 // of each kind

var (
	entryType   = regexp.MustCompile(`^(?:(?:feat|fix)(?:\([^)]*\))?!?|[a-z]+(?:\([^)]*\))?!):\s*`)
	entryAuthor = regexp.MustCompile(` by @\S+ in https://\S+$`)
)

// Notes is what changed in a release, as plain text. The lists are never nil, so that the page always gets a list.
type Notes struct {
	Breaking []string `json:"breaking"`
	Features []string `json:"features"`
	Fixes    []string `json:"fixes"`
}

// readNotes finds the changes in the text of a release. It ignores everything that it does not know.
func readNotes(body string) Notes {
	notes := Notes{Breaking: []string{}, Features: []string{}, Fixes: []string{}}
	var list *[]string // that the entries are for, or nil
	for line := range strings.Lines(body) {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if strings.HasPrefix(line, "#") {
			list = notes.below(line)
			continue
		}
		text, isEntry := strings.CutPrefix(line, "* ")
		if !isEntry {
			text, isEntry = strings.CutPrefix(line, "- ")
		}
		if !isEntry || list == nil || len(*list) == maxEntries {
			continue
		}
		if text = tidy(text); text != "" {
			*list = append(*list, text)
		}
	}
	return notes
}

// below gives the list for the entries below a heading, or nil when they are not shown.
func (n *Notes) below(heading string) *[]string {
	title, _ := strings.CutPrefix(heading, "### ")
	switch {
	case strings.HasPrefix(title, breakingHeading):
		return &n.Breaking
	case strings.HasPrefix(title, featuresHeading):
		return &n.Features
	case strings.HasPrefix(title, fixesHeading):
		return &n.Fixes
	}
	return nil
}

// tidy makes "fix(web): show version by @someone in https://..." into "Show version".
func tidy(entry string) string {
	entry = entryAuthor.ReplaceAllString(strings.TrimSpace(entry), "")
	entry = entryType.ReplaceAllString(entry, "")
	first, size := utf8.DecodeRuneInString(entry)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + entry[size:]
}
