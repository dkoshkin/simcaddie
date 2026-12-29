<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# More club and less club

## Goal

The player changes the club by one step without naming it. "More club" selects the next longer club in their bag, such as
from the 7 iron to the 6 iron. "Less club" selects the next shorter one.

It uses the Accessory API and presses no keys, so it also works on a Mac and with Pureplay on another computer.

## Non-goals

- More than one step at a time, such as "two more clubs". Say the command again instead.
- Other wordings, such as "one more club" or "longer club".
- Stepping to or from the putter. "Putter" selects it, and "suggested club" or a club's name leaves it.
- Choosing a step by carry, wind or slope.
- Asking for a step before the shot is ready.

## What you say

| Phrase | Result | Near misses that must not trigger it |
| --- | --- | --- |
| "Hey, more club" | The next longer club | "Club", "more", "you need more club" |
| "Hey, less club" | The next shorter club | "Club", "less", "you need less club" |

"Club up" and "club down" were the first choice, but the speech engine hears "club up" as "flyover". With four synthetic
voices in an echo, and 20 patterns of noise each, "club up" was right 7 times out of 80 and did something else 33 times.
"More club" was right 47 times and did something else once. "Less club" was right 55 times, and was only missed otherwise.

Without the wake word or its follow-up window, both are ignored. The words in front of clubs, such as "use" and "give
me the", are not added to the grammar for these. The speech model knows "more", "less" and "club".

"You need more club" and "you need less club" are added to the talk that the recognizer knows. Without them, it can hear
"hey, you need more club into this wind" as "hey, more club".

Other talk that starts with "hey" can still change the club in an echo, such as "hey, maybe take less club". In a small
test with ten such sentences it did 10 times out of 80. Clubs by name have the same limit: six sentences about a "seven
iron" selected it 11 times out of 48.

If a player already has their own command with one of these phrases, theirs still wins, as with every built-in phrase.

A wrong trigger costs no shot, but the player may hit with the wrong club. The Status page shows the new club, and
the opposite command takes it back.

## Behavior

### Which club

- The step starts from the club Pureplay is on, in the bag of the player who is up on this PC.
- If a club command is still being carried out for this shot, the step starts from the club it asked for. Saying "more
  club" twice quickly is then two steps, and "seven iron", "more club" ends on the 6 iron.
- The bag is read in the order Pureplay sends it, taken to be longest to shortest. The putter is left out, wherever it
  is. Two clubs of the same type, such as a GW and a 52°, are two steps.
- The new club is worked out once, when the command is heard. A retry, or a new event from Pureplay, asks for that
  same club and never steps again.
- From then on it is like a club asked for by name: it is kept until the shot is hit, it does not carry past that
  shot, and a club picked by hand in Pureplay wins.

### Cases

| Case | What happens | Sound |
| --- | --- | --- |
| Normal | "Pureplay is on your 6 Iron.", and the entry is labeled "6 Iron" | High, once Pureplay is on it |
| "More club" on the longest club | "You are on your longest club." Nothing is sent | Low |
| "Less club" on the shortest club before the putter | "You are on your shortest club." Nothing is sent | Low |
| On the putter | "More club and less club do not work from the putter." Nothing is sent | Low |
| The current club is missing or not in the bag | "Pureplay did not say which club you are on." Nothing is sent | Low |
| Ball moving, between shots, another player's turn | "Pureplay cannot do that right now." Nothing is sent | Low |
| Disconnected or read only | The same message as other clubs | Low |
| Pureplay refuses the club | Retried as other clubs are, then "Pureplay did not accept this club." | Low |
| The shot is hit before Pureplay changed the club | "The shot was hit first." | Low |
| Disconnected before Pureplay changed the club | The same message as other clubs. Nothing stays waiting | Low |

Clubs asked for by name still wait for the next shot while the ball is moving. A step does not, because the club it
would start from is not known until Pureplay sets up that shot.

A step that fails before anything is sent changes nothing else. For example, if "seven iron" is waiting for the next
shot, a "more club" that is refused leaves it waiting.

### Pages

- Commands page: "More club" ("One club longer") and "Less club" ("One club shorter") are in the list of club
  commands. Clicking one runs it, as with the others.
- Status page: nothing new. The command and its result are in the history.
- README: a row for each in the "What to say" table.

## Pureplay

`club.set` with the `clubId` of the club next to the current one. See "Sending commands" and "The bag" in
[protocol.md](https://github.com/PureplayGolf/Pureplay-Accessory/blob/main/docs/protocol.md), and "Readiness" for
`allowedCommands`. The app already uses it, and already gets the events this needs, so `gameEvents` does not change.

The API also has `club.next` and `club.prev`, which "step through the player's bag". They are not used, because:

- The protocol does not say which of them is the longer club, whether they wrap around at the ends, or whether they
  include the putter.
- They are relative, so sending one again after a lost answer could step twice. `club.set` gives the same club however
  often it is sent.
- With `club.set`, the retries and the rule that a club picked by hand wins work as they do now.

The protocol only says that the bag is "in the order Pureplay shows it". See [Open questions](#open-questions).

## Settings

No new fields. An existing `config.json` works as before, including one with its own "more club" command.

## Acceptance criteria

The tests use the one fake bag, `helpers.Bag`, in this order: Driver, 4 Wood, 4 Hybrid, 5 Hybrid, 6 Iron, 7 Iron,
8 Iron, 9 Iron, PW, GW, 52°, 56°, Putter.

- AC1: Given a ready shot on the 7 iron, when the player says "more club", then Pureplay is on the 6 iron, and the
  entry is done and labeled "6 Iron". With "less club" it is the 8 iron.
  "Less club" on the GW gives the 52°, though both have the same type. (test: TestClubStep)
- AC2: Given the driver, when the player says "more club", then it fails with "You are on your longest club." and
  nothing is sent. The same goes for "less club" on the 56°, with "You are on your shortest club.", and for both
  commands on the putter. (test: TestClubStepEnds)
- AC3: Given that bag with the putter moved to the middle, when stepping through it both ways, then every other club
  is visited once, in order, also the GW and 52° that have the same type, and the putter never. (test: TestStep)
- AC4: Given a current club that is missing or not in the bag, when the player says "more club", then it fails with
  "Pureplay did not say which club you are on." and nothing is sent. (test: TestClubStepUnknownClub)
- AC5: Given the ball is moving, or another player is up, when the player says "more club", then it fails with
  "Pureplay cannot do that right now.", and nothing is sent then or on the next shot. (test: TestClubStepNotReady)
- AC6: Given "seven iron" is waiting for the next shot, when "more club" is refused, then the next shot still gets the
  7 iron. (test: TestClubStepKeepsWaitingClub)
- AC7: Given "more club" went from the 7 to the 6 iron, when readiness is sent again, then it stays on the 6 iron.
  When Pureplay moves back to the 7 iron by itself before the shot, then the 6 iron is asked for again, and not the 5
  hybrid. (test: TestClubStepOnlyOnce)
- AC8: Given "more club" worked, when the player picks the 9 iron by hand, then it stays on the 9 iron. When the shot
  is hit, then the next one keeps the club Pureplay suggests. (test: TestClubStepYields)
- AC9: Given the 8 iron and a "more club" that Pureplay has not answered yet, when the player says "more club" again,
  then it asks for the 6 iron, and the first entry says "Replaced by your next command." (test: TestClubStepTwice)
- AC10: Given Pureplay is disconnected or read only, when the player says "more club", then it fails with the same
  message as "seven iron". When Pureplay disconnects before answering, then the entry fails too. (tests: TestReadOnly,
  TestClubStepDisconnected)
- AC11: "More club" and "less club" are found after the wake word. "Club", "more", "less" and "more club seven iron"
  are not commands, and "you should take more club there" and "you need more club" are talk. (tests: TestFind,
  TestIsTalk)
- AC12: Given a player's own command "more club" that presses a key, then it still presses that key. (test:
  TestOwnMoreClubWins)
- AC13: The speech model knows every word. (test: TestModelKnowsEveryWord)

Also compare `TestVoices` on `main` and on the branch, as in `CLAUDE.md`. It has no pass or fail of its own. Its chatter
gets these, and none of them may trigger anything: "hey you should take more club there", "hey you need more club into
this wind", "hey i had way less club than that" and "that was not enough you need more club".

## Garage check

- In a round, "more club" gives the longer club and "less club" the shorter one, from a wood, a hybrid, an iron and a
  wedge.
- The messages at the driver, the shortest wedge and the putter are right.
- Saying "more club" twice, about a second apart, is two steps.
- With the real mic and room, "more club" and "less club" are recognized, and not mixed up with other commands.
- Talk about needing more or less club, without "hey", does not change the club. After "hey", note how often it does.

## Open questions

1. Is the bag that Pureplay sends always longest to shortest, also after you add or move a club in Pureplay? The
   protocol does not promise it. To check, start a round and look at "Your clubs" on the Commands page, which keeps
   Pureplay's order. If it is not longest to shortest, "more club" could give a shorter club, and this spec needs
   another way to sort the bag.
