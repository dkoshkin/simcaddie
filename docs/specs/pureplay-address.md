<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Pureplay address

## Goal

Choose on the Settings page which computer Pureplay runs on, so SimCaddie can run on another one, such as a Mac.
Today only the `-pureplay` flag can do this.

## Non-goals

- Finding Pureplay on the network by itself. Its API has no discovery.
- Pressing keys on another computer.
- Opening SimCaddie's own page from another device. It stays on 127.0.0.1.
- IPv6. Pureplay only listens on IPv4.
- An encrypted connection. Pureplay only offers `ws://`.

## What you say

Nothing new. No phrases are added.

## Behavior

"This computer" means a loopback address or one of the computer's own addresses.

### Changing the address

- Settings gets a "Pureplay address" field with a Save button. Empty means this computer.
- It takes an IPv4 address or a computer name, and optionally a port. Without one it is 9770. Spaces around it are
  dropped. Anything else, such as a URL, an IPv6 address or a bad port, is refused with the reason next to the field,
  and nothing changes.
- Saving a different address applies right away, without a restart, even while SimCaddie is waiting to retry or
  Pureplay had refused it. Saving the same address does nothing.
- The old connection is closed first. Commands waiting for it fail as they do when Pureplay disconnects, and the old round
  is forgotten. Nothing that still arrives from the old connection is used, including its token.
- Under the field, the page says: "In Pureplay, open Settings > Accessories and set 'Allow apps from' to 'Your
  network'. The connection is not encrypted, so only use a network you trust."

### Playing

| Case | What happens |
| --- | --- |
| Clubs and aim | The same as on this computer, including while the ball is moving and on another player's turn |
| Read only, or refused | The same as today |
| Not connected | The Status page says "Not connected to 192.168.1.50". For a loopback address it stays "Not connected" |
| Key commands, Pureplay on this computer | The same as today |
| Key commands, Pureplay on another computer | No key is pressed. The command fails with the low tone and says why |

The reason for a key command is "Keys only work when SimCaddie runs on the same computer as Pureplay". The same is
said when a name cannot be looked up.

Looking up a name or the computer's own addresses can be slow, so it happens outside the lock.

### The flag

`-pureplay` still works and wins over the setting for that run, without changing what is saved. The field is then
disabled and says that the address was set when SimCaddie was started.

## Pureplay

No new commands or events. From `protocol.md`:

- "Before you start": the player has to choose "Your network". The port is 9770 by default, and it is IPv4 only.
- "Pair": each game gives its own token. An app without one has to be approved again, and the old entry stays in
  Pureplay until the player removes it.
- "Security and network exposure": the connection is not encrypted, so tokens can be read on the network.

## Settings

| Field | Meaning | Default |
| --- | --- | --- |
| `pureplay` | The address as `host:port` | Missing, which means `127.0.0.1:9770`. `localhost` is saved as `127.0.0.1` |
| `tokens` | Tokens by address, for every address but the default | Missing |

- `token` stays the token for `127.0.0.1:9770`. An existing `config.json` therefore connects as before, without asking
  for approval again, and an older SimCaddie can still read the file.
- Both new fields are left out of the file while unused.
- When Pureplay rejects a token, only the one for that address is deleted.
- Someone who already uses `-pureplay` with another address has to approve SimCaddie once more after upgrading.

## Acceptance criteria

- AC1: Given a `config.json` from version 0.1, when it is loaded and saved, then the address is this computer, the token
  is kept and the file is unchanged. (test: TestOldSettings)
- AC2: Given an address with or without a port, or with spaces around it, when it is saved, then it is stored as
  `host:port`. An empty one means this computer. (tests: TestPureplayAddress,
  TestSavePureplayAddress)
- AC3: Given a URL, an IPv6 address, a bad port or a name with spaces, when it is saved, then the page gets the reason
  and the address and connection stay as they were. (tests: TestPureplayAddress, TestBadPureplayAddress)
- AC4: Given a connection to one game, when another game's address is saved, then SimCaddie disconnects from the first
  and connects to the second without a restart, and a club command reaches only the second.
  (test: TestChangePureplayAddress)
- AC5: Given SimCaddie is waiting to retry or was refused, when a new address is saved, then it connects right away.
  (test: TestChangeAddressWhileWaiting)
- AC6: Given a command that Pureplay has not answered and a club waiting for the next shot, when the address changes,
  then both fail with a visible result. (test: TestChangeAddressAnswersEverything)
- AC7: Given two approved games, when switching from one to the other and back, then neither asks again, also after a
  restart. (test: TestTokenPerAddress)
- AC8: Given two approved games, when one rejects its token, then the other token is kept.
  (test: TestTokenRevokedForOneAddress)
- AC9: Given the address has just changed, when the old connection still reports a token, an event or a disconnect, then
  none of it is used. (test: TestOldConnectionIsIgnored)
- AC10: Given Pureplay is on another computer, when a key command is said, then no key is pressed, and it fails with the
  reason. (test: TestKeysNeedPureplayHere)
- AC11: Given a loopback address or one of this computer's own addresses, when a key command is said, then the key is
  pressed. (test: TestKeysNeedPureplayHere)
- AC12: Given Pureplay on another computer is not reachable, then the status names its address.
  (test: TestStatusNamesTheAddress)
- AC13: Given the `-pureplay` flag, then it is used instead of the saved address, the page shows that the field cannot
  be changed, and the saved address stays. (test: TestPureplayFlagWins)
- AC14: Given a request to the page through a network address, then it is still refused. (test: TestOnlyThisPC)

## Garage check

- Run SimCaddie on a Mac with Pureplay on the sim PC set to "Your network". Save the PC's address, approve SimCaddie,
  then try a club and an aim change.
- Do the same with the PC's name instead of its IP address.
- See whether macOS asks to allow access to the local network, and Windows Firewall asks about Pureplay. If so, add it to
  the README.
- Say "mulligan" on the Mac, and check that it says why it cannot.
- On the sim PC, leave the address empty after upgrading. It connects without asking, and "mulligan" still works.

## Decisions

1. With Pureplay on another computer, key commands fail and say why. Pressing the key here anyway could take a mulligan
   in a different game.
2. There is a token for each address, so switching back does not ask for approval again.
3. Computer names work as well as IP addresses. A name keeps working when the router gives the PC a new IP address.
4. There is one address field, and empty means this computer.
