<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Repeat aim and club steps without the wake word

## Goal

Aim, "more club" and "less club" are often said a few times in a row. After one of them, the player can say the next
one without the wake word, as long as they start it within 5 seconds: "Hey, aim left", "aim a little left", "more club".

Below, these are the "repeat commands", and the 5 seconds are the "repeat window".

## Non-goals

- Shorter wordings, such as "left", "a little left" or "again". The phrases stay as they are.
- Repeating anything else, such as clubs by name, "suggested club", mulligans, views or the player's own commands.
- A setting for the time, or to turn this off.

## What you say

Nothing is added to what the app understands. These work in the repeat window, without "hey":

| Phrase | Result | Near misses that must not trigger it |
| --- | --- | --- |
| "Aim left", "aim left ten feet" and the other aim commands | Moves the aim | "Left", "I always aim left" |
| "Reset aim" | Goes back to Pureplay's aim | "Aim" |
| "More club", "less club" | One club longer or shorter | "Club", "you need more club" |

The grammar already has these phrases without the wake word, for the pause that is allowed after "hey".

A wrong trigger costs no shot, but moves the aim or the club. The Status page shows it, and "reset aim" or the opposite
command takes it back.

## Behavior

### The window

- It opens when a repeat command is said and does not fail at once. It does not wait for Pureplay's answer, so two
  commands can be said quickly after each other.
- Any repeat command opens it for all of them. After "hey, aim left", "more club" works too.
- Each repeat command that does not fail at once starts the 5 seconds again.
- The next command has to start within the 5 seconds, not end within them. The app only gets a sentence once it has
  ended, so it subtracts how long the sentence took.
- A command clicked on the Commands page does not open it.

### What is heard in it, without the wake word

| Heard | What happens |
| --- | --- |
| A repeat command | It runs, as if "hey" was in front of it |
| A repeat command, but not clearly | "That was not clear. Say it again.", low sound. The time left stays |
| Any other command, such as "mulligan" or "seven iron" | Ignored: no entry, sound or log. The time left stays |
| Anything else, such as other talk | The same |

Words that the recognizer could not place, for longer than 0.35 seconds before or after the command, make it other
talk. After "hey", those in front are allowed. Here they are not, because "you need more club" can be heard as
something unknown and then "more club".

With "hey" in front, everything works as it does now. That sentence closes the window, unless it is a repeat command,
which starts it again. Saying only "hey" closes it too, and any command can follow, as now.

### When it closes early

- The shot is hit, a new shot starts, or another player is up.
- Pureplay disconnects.
- A repeat command fails at once, such as "You are on your longest club." or "Pureplay cannot do that right now."
- Listening is paused, by voice, on the page or in the tray.

### Pages

- Status page: the last command and its result stay as they are. While the window is open, a line below them says
  "Keep going without “hey”: “aim left” or “more club”.", with the player's own wake word. It goes away when the window
  closes.
- Commands page: a sentence at the top says how to repeat.
- Website: "more club", "less club" and how to repeat are under "What to say", and the line about ordinary talk names
  the exception.
- README: a sentence below the "What to say" table.
- `CLAUDE.md`: the rule about the wake word also names this window, and that only repeat commands work in it.

## Pureplay

Nothing new. The commands use `aim.nudge`, `aim.reset` and `club.set` as they do now, and `allowedCommands` still decides
whether each one is sent.

## Settings

No new fields. An existing `config.json` works as before. A player's own command that uses one of these phrases, such as
"more club" for a key, still wins. It is then not a repeat command, so it needs the wake word every time.

## Acceptance criteria

- AC1: Given a ready shot and "hey, aim left", when the player says "aim a little left" and then "more club" without the
  wake word, then Pureplay gets all three. (test: TestRepeat)
- AC2: Given "hey, more club", when the player says "less club", "reset aim" or "aim right ten feet", then it is done.
  (test: TestRepeat)
- AC3: Given "hey, aim left", when a sentence starts within 5 seconds and ends after them, then it is done. When it
  starts later, then it is ignored. After a second repeat command, the 5 seconds count from that one.
  (test: TestRepeatTime)
- AC4: Given an open window, when the player says "mulligan", "seven iron", "go to sleep" or something that is no
  command, then nothing is pressed or sent, and the history and log do not change. "Aim left" still works after it.
  (test: TestRepeatIgnoresTheRest)
- AC5: Given an open window, when "more club" comes after 0.4 seconds of something unknown, then it is ignored. With "hey"
  in front it still works as before. (test: TestRepeatIgnoresTalk)
- AC6: Given an open window, when "aim left" is heard with a low confidence, then nothing is sent, and the entry says
  "That was not clear. Say it again." (test: TestRepeatUnclear)
- AC7: Given an open window, when the shot is hit, another player is up, Pureplay disconnects, listening is paused, or
  "hey, seven iron" is said, then "aim left" without the wake word is ignored. (test: TestRepeatCloses)
- AC8: Given the driver, when "hey, more club" fails, then "less club" without the wake word is ignored. The same goes for
  "hey, aim left" while the ball is moving. (test: TestRepeatNotAfterFailure)
- AC9: Given "hey, seven iron", "hey, mulligan" or "aim left" clicked on the page, when the player says "aim left" without
  the wake word, then it is ignored. (test: TestRepeatOnlyAfterRepeatCommands)
- AC10: Given a player's own command "more club" that presses a key, when it is said without the wake word in an open
  window, then the key is not pressed. (test: TestRepeatOwnCommand)
- AC11: The state for the page says that the window is open, and stops saying so when it closes or its time is over.
  (test: TestRepeatStatus)

Also run `TestVoices` on `main` and on the branch, as in `CLAUDE.md`. The grammar does not change, so its existing scores
should not either. It gets a new part, which runs last so that it does not change the noise in the others. It tries the
repeat commands, and chatter such as "you need more club", "I always aim left" and "move right a bit", in an open window
and without the wake word. Any chatter that triggers something is shown to the user before merging.

## Garage check

- "Hey, aim left", then "aim left" twice more without "hey", moves the aim three times.
- The same with "more club", and with switching between aim and club.
- 5 seconds is long enough to see the aim move and decide.
- The line on the Status page can stay up to a second longer than a command still counts, because a sentence is only heard
  after a short silence. Note if that is annoying.
- Simcaddie's own sounds, and the sound of the shot, trigger nothing in the window.
- Note how often talk in the room moves the aim or the club in the window.

## Open questions

None.
