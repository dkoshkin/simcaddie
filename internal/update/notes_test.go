// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package update

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// notes030 is from the release on GitHub, with a new contributor and a shorter address.
const notes030 = `## 0.3.0 (2026-12-28)

<!-- Release notes generated using configuration in .github/release.yaml at main -->

## What's Changed
### Exciting New Features 🎉
* feat: install updates automatically on Windows by @dkoshkin in https://example.com/pull/46
### Fixes 🔧
* fix: show messages that start with a quote correctly by @dkoshkin in https://example.com/pull/44
* fix: play the confirmation sound only when a command is done by @dkoshkin in https://example.com/pull/47
### Other Changes
* refactor: make the code easier to read and extend by @dkoshkin in https://example.com/pull/43

## New Contributors
* @someone made their first contribution in https://example.com/pull/43

**Full Changelog**: https://example.com/compare/v0.2.1...v0.3.0
`

func TestNotes(t *testing.T) {
	const breaking, features, fixes = "### Breaking Changes 🛠\n", "### Exciting New Features 🎉\n", "### Fixes 🔧\n"
	const by = " by @dkoshkin in https://github.com/dkoshkin/simcaddie/pull/1"
	none := []string{} // and not nil, which would be null for the page
	many := make([]string, maxEntries+5)
	for i := range many {
		many[i] = fmt.Sprintf("Change %d", i)
	}
	for name, x := range map[string]struct {
		body string
		want Notes
	}{
		"0.3.0": {notes030, Notes{none, []string{"Install updates automatically on Windows"}, []string{
			"Show messages that start with a quote correctly",
			"Play the confirmation sound only when a command is done",
		}}},
		"empty":            {"", Notes{none, none, none}},
		"other headings":   {"### News\n* feat: a\n", Notes{none, none, none}},
		"no entries":       {features + fixes, Notes{none, none, none}},
		"empty entries":    {features + "* \n* feat: \n", Notes{none, none, none}},
		"only features":    {features + "* feat: a" + by, Notes{none, []string{"A"}, none}},
		"only fixes":       {fixes + "* fix: a" + by, Notes{none, none, []string{"A"}}},
		"breaking":         {breaking + "* feat!: a\n" + features + "* feat: b", Notes{[]string{"A"}, []string{"B"}, none}},
		"breaking type":    {breaking + "* refactor(web)!: a" + by, Notes{[]string{"A"}, none, none}},
		"scope":            {fixes + "* fix(web): show version" + by, Notes{none, none, []string{"Show version"}}},
		"scope and !":      {fixes + "* fix(web)!: a", Notes{none, none, []string{"A"}}},
		"no type":          {fixes + "* Without a type" + by, Notes{none, none, []string{"Without a type"}}},
		"another colon":    {fixes + "* note: keep this", Notes{none, none, []string{"Note: keep this"}}},
		"no author":        {fixes + "* fix: a by @b", Notes{none, none, []string{"A by @b"}}},
		"dashes":           {fixes + "- fix: a", Notes{none, none, []string{"A"}}},
		"Windows line end": {fixes + "* fix: a" + by + "\r\n* fix: b\r\n", Notes{none, none, []string{"A", "B"}}},
		"not ASCII":        {fixes + "* fix: élan", Notes{none, none, []string{"Élan"}}},
		"HTML":             {fixes + "* fix: <b>a</b> [b](c)", Notes{none, none, []string{"<b>a</b> [b](c)"}}},
		"too many":         {features + "* " + strings.Join(many, "\n* "), Notes{none, many[:maxEntries], none}},
	} {
		if got := readNotes(x.body); !reflect.DeepEqual(got, x.want) {
			t.Errorf("%s: got %q, want %q", name, got, x.want)
		}
	}
}

// TestNoteHeadings checks that GitHub writes the headings that the app looks for.
func TestNoteHeadings(t *testing.T) {
	config, err := os.ReadFile("../../.github/release.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, heading := range []string{breakingHeading, featuresHeading, fixesHeading} {
		if !strings.Contains(string(config), "- title: "+heading) {
			t.Errorf("release.yaml has no %q", heading)
		}
	}
}
