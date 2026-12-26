<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Website and demo

## Goal

A public page at <https://simcaddie.dimitrikoshkin.com> that explains what SimCaddie does, downloads the latest release
for Windows, and shows the idea in one short animation with sound: pick a 7 iron, aim left, hit a bad shot and take a
mulligan.

It is published once v0.1.0 is released, so that the button downloads something on the first day.

## Non-goals

- The Mac app. The page does not mention or link to it. The README and the releases still do.
- Any change to the app itself, its phrases or its settings.
- Anything from Pureplay on the page: no footage, screenshots, logos, or a copy of how its screen looks.
- A narrator, an intro, or a video file.
- Showing the flyover, which takes too long to watch. The page still lists the command.
- A blog, full documentation, analytics, cookies or a contact form. The README stays the manual.
- A JavaScript framework or a site generator. It is plain HTML and CSS with a little script.

## What you say

Nothing new. The page and the demo only use phrases that the app already understands.

## Behavior

### The page

One page in the style of the app's own: dark, lime and Archivo. The font is served from the site. From top to bottom:

1. What it is in one sentence, the download button, "For Windows", and "Not affiliated with Pureplay."
2. The demo.
3. What to say, in three short columns: clubs, aim, and everything else, such as a mulligan or the flyover.
4. Why to trust it: speech is recognized on your computer, audio never leaves it, it only acts after the wake word, and
   the code is open.
5. How to start: download, allow it in Pureplay, choose a microphone. It includes the unknown publisher warning from
   Windows.
6. At the bottom, a "Source code" link to <https://github.com/dkoshkin/simcaddie>, and links to the README, the issues,
   the license and the notices.

It works on a phone, with a keyboard and without JavaScript.

### The download button

There is one: "Download for Windows". It is the same for every visitor, also on a phone or a Mac.

Release files have the version in their name, so a fixed link to a file is not possible. The script asks
`https://api.github.com/repos/dkoshkin/simcaddie/releases/latest` and finds the file whose name ends in
`_windows_amd64.exe`. A new release needs no change to the site.

| Case | What the button does |
| --- | --- |
| Normal | Downloads the file directly, and shows the size |
| No JavaScript, GitHub is down, or its limit of requests is reached | Opens the latest release's page on GitHub |
| The release has no Windows file | Opens the latest release's page on GitHub |

The plain link is in the HTML, and the script only improves it. So the button is never dead or waiting.

### The demo

One drawn scene that plays as a single story, about 11 seconds long and 12 at most. It is a made-up 150 yard par 3, seen
from behind the tee, in the site's own style. A line shows the aim, and a label shows the club.

| About | Player says | What is seen and heard |
| --- | --- | --- |
| 1 to 3 s | "Hey, use seven iron" | The label changes to 7 iron |
| 3.5 to 5 s | "Hey, aim left" | The aim line moves 5 yards left |
| 6 to 8 s | | The hit: the sound of a strike, and the ball curves into a pond right of the green |
| 8 to 11 s | "Hey, take a mulligan", disappointed | The ball is back on the tee, ready to hit again |

- It starts with a moment of quiet, and there is a short pause after each "hey".
- The words appear as they are said, so it also works with the sound off.
- It never plays by itself, and its sound does not load until play is pressed. It can be paused and played again.
- Without JavaScript, the drawing and the text of the four steps are still there. If the sound cannot load, or
  gets stuck for 2 seconds, it plays without it.
- For visitors who asked their system for less motion, it changes from step to step without moving.

## Pureplay

No commands or events are used. The demo is not connected to anything.

## Settings

None.

## How

### Files

| What | Where |
| --- | --- |
| The published files, and nothing else | `site/public/` |
| Tests | `site/site_test.go` |
| Publishing | `.github/workflows/pages.yaml`, `hack/site/` |
| Text of every command, and the tool that makes the voice | `hack/demo/` |
| Voice files before they are joined | `.demo/`, ignored by git |

### Publishing

`pages.yaml` publishes `site/public/` with GitHub's own Pages actions when it changes on `main`, or by hand. It gets
only the `contents: read`, `pages: write`, `id-token: write` and `pull-requests: write` permissions. The last one is for
the comment below.

The user does this once, in this order. GitHub advises setting the domain before the DNS record, so that nobody else can
claim it:

1. Verify `dimitrikoshkin.com` in the GitHub account's Pages settings.
2. In the repo's Settings > Pages, set the source to "GitHub Actions" and the custom domain to
   `simcaddie.dimitrikoshkin.com`. No `CNAME` file is needed when publishing this way.
3. Add a DNS `CNAME` record from `simcaddie` to `dkoshkin.github.io`.
4. Turn on "Enforce HTTPS" when GitHub offers it, which can take a day.
5. Set the address as the repo's website, so it shows on GitHub.

### Previews

A pull request that changes `site/public/` gets a preview at `/preview/pr-<number>/` on the same address, and one
comment with the link. It is updated with each push, and removed when the pull request is closed.

- GitHub Pages has one site for each repo and replaces all of it each time. So every run publishes `main` together with
  the previews of all open pull requests.
- Only `main` may publish. The workflow therefore always runs from `main`, and only copies a pull request's files. It
  never runs anything from them.
- Pull requests from forks get no preview, because it would put a stranger's page on our address.
- Previews are public, but `robots.txt` asks search engines to leave them out.
- The workflow has to be on `main` first, so the pull request that adds it gets no preview.

### The drawing and its sound

- The scene is an SVG in the page. The script moves it by the position of one sound file, so the two cannot drift apart.
- That file has the three commands and the strike, and is at most 500 KB. The strike is made by the tool, so there is no
  recording to license.
- `hack/demo` is a small Go program that uses only the standard library. It sends the text of each command to Gemini
  (`gemini-3.8-flash-tts`) and saves WAV files, and joins them into one. The key comes from `GEMINI_API_KEY` and is never
  logged or saved. Only that text is sent.
- A test runs the published sound through the real speech engine. One that is not understood is made again, or gets another
  voice. So SimCaddie does understand what the visitor hears.

The user provides the Gemini key, and approves the demo before it is committed.

### Rule changes

None. The sound file is synthetic, so "do not commit recordings" stays as it is. In `CLAUDE.md`, the project map gets
the new folders, and the README gets a link to the site.

## Acceptance criteria

- AC1: Given the file names in `.goreleaser.yaml`, then the download button matches the Windows zip and no other
  file. (test: TestDownloadMatchesRelease)
- AC2: Given the page without its script, then the download button links to the latest release on GitHub.
  (test: TestDownloadWorksWithoutScript)
- AC3: Given every example command on the page, when it is looked up in the default phrases, then it is understood
  and does what the page says. (test: TestPageCommandsWork)
- AC4: Given the page, then every local file it uses exists, and it loads nothing from another site except the release
  information. (test: TestPageFiles)
- AC5: Given the page, then it says that it is not affiliated with Pureplay and is for Windows, and does not mention a Mac.
  (test: TestPageIsHonest)
- AC6: Given the list of commands in the demo, when each is looked up, then it does what the demo shows, and the page has
  the same words. (test: TestDemoLines)
- AC7: Given the published sound, when it goes through the speech engine, then the same is true of what is heard, at the
  times on the page. (test: TestDemoVoice)
- AC8: Given Gemini refuses or fails, then the tool says why, leaves no partial file and does not show the key.
  (test: TestVoiceFails)
- AC9: Given the page, then the demo does not play or load its sound by itself, has its text on the page, and
  its sound is at most 500 KB. (test: TestDemo)
- AC10: Given the bottom of the page, then "Source code" links to the GitHub repo. (test: TestSourceCodeLink)

## Browser check

There is no JavaScript test tool in this repo, so these are checked by hand in a browser before the pull request:

- The button with a normal answer, a missing file, GitHub blocked and JavaScript off.
- A phone's width, keyboard only, and the contrast of the text.
- The demo: the drawing matches the words, pausing and playing again, sound off, less motion, and the sound file
  missing.

## Garage check

- Download from the published page on Windows, and start the app.
- Open a pull request that changes the page. It gets a comment, the preview opens, and it is gone after closing.
- Listen to the demo. A test proves that SimCaddie understands the voice, but not that it sounds good.

## Decisions

1. No Pureplay footage. The demo is our own drawing.
2. It is drawn in the page and is not a video file. It is sharp on every screen, small, and easy to change. The cost is
   that it cannot be posted elsewhere as a video.
3. The voice is synthetic and only says the commands. It is too short for a narrator.
4. The hole is a 150 yard par 3, played with a 7 iron.
5. The site is merged after v0.1.0 is released.
6. The page is only about Windows, where everything works, including mulligans and views.
7. File names in releases stay as they are. Names without a version would allow plain links, but the version in the name
   is useful once downloaded.

## Open questions

None.
