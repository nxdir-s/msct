# How msct counts

This is what msct does with what it reads, in plain words: when a number counts, when it
does not, and when the session stands still. It describes the program as built; the code
that does it is in `internal/core/domain`, and the numbers named here are in
`domain.DefaultRules()`.

msct looks at the game window every 1.5 seconds (`MSCT_TICK`). Each look is a picture of the
game's window alone, taken by macOS; nothing is read from the game's memory or its network
traffic, and nothing is sent anywhere.

## The session

- **Start** begins counting, **Pause** stops it, **Reset** throws the numbers away. msct
  does not start by itself when it opens.
- **Pause after no EXP.** When no EXP comes in for the "Pause after no EXP for" seconds of
  Settings (15 by default), the session pauses by itself and takes that time back: the
  clock goes back to the last gain, so standing in town or at a shop does not thin your
  rate. The next EXP gain starts it again. That first gain only restarts the clock; it is
  not counted as earned during the pause.
- Time spent paused never counts. EXP per hour is the EXP gained over the time counted.
- **Last 5 min** is the rate over the last five minutes of counted time, so you can see a
  change of spot or a buff at once.
- A new launch starts from zero. What is kept is the log (below) and your settings.

## EXP

The status bar shows `EXP. 38,849 [61.02%]`. msct finds that line, reads it by drawing the
game's own font over it and keeping the best fit, and checks the result before it counts:

- Every level takes a fixed amount of EXP. The EXP and the percentage on the bar must agree
  with that amount (38,849 is 61.02% of 63,665). A reading where they do not agree is a
  misread digit, and it is ignored instead of being counted as a gain or a loss.
- The amount comes from the game's EXP table once two clean readings point at the same
  level; without the table it is learned from several readings that agree.
- A change counts when the next reading confirms it. A level-up is recognised when the EXP
  falls back and the percentage starts over at the next level. A drop of 1% to 15% of the
  level's EXP (or to zero), seen on two readings in a row, is a death: it is counted, and the
  EXP lost is not taken off your gains, so a death does not drag the rate down. If the EXP
  comes back soon after, the drop was a misread, and the death is taken back.
- **A different character.** The picture of the name row under your class is compared from
  one look to the next (only as pixels: the name is never read, stored or logged). When it
  differs on two looks in a row, the session starts over for the new character.

### When the bar shows only a percentage

Some interface settings show `EXP. [58.47%]` without the number. msct then needs your level:
it reads the "LV." badge on the status bar (two looks in a row must agree). If the badge
cannot be read three times in a row, the card shows a Level field to type it in. The EXP is
then the level's amount times the percentage, an estimate: the card marks every number
worked out this way with `≈`. A level the EXP table does not have cannot be estimated, and
the card says so.

## Mesos

The mesos count is read from the box at the bottom of the inventory, so it is known only
while the inventory is open; until msct has seen it, the card says "Open your inventory".
Once it has, closing the inventory does not stop the rate: it runs on the EXP's clock, from
the first count to the last look that read the box.

- The first count is only a starting point. A change counts at the second look that shows
  it, a big change at the third, and a jump (or a change in the number of digits) only when
  the very same number is read three times in a row (eight for a tenfold change). One look
  that misreads counts for nothing.
- A count is given only when every digit is sure. A covered or unclear box reads nothing,
  which is better than a wrong number.

### Shops, storage and trades

What moves while a **shop, storage or trade window** is open is not earned or lost by
hunting, so it is left out. msct tells those windows apart by their buttons. A jump in the
count that no such window explains is left out too.

A Pause, or a wait because you left the map, is taken as a possible trip to town: what the
count does meanwhile (a sale, a purchase, a trade) cannot be told from earnings, so it is not
counted. An idle pause on the map (no EXP for a while) is not a trip, and nothing is left out.

## Maps

msct reads the map's name from the minimap's box and your class from the status bar, with
Apple Vision on your Mac. They are read only when the picture of that box changes (the map
name) or once a minute (the class), because text recognition is slow.

- **A map change.** Leave a map and the session waits. The next EXP gain carries on: on the
  same map, with the same numbers; on another map, from zero, with fresh numbers for it.
  **No Reset** keeps one set of numbers across maps instead.
- **Minimap out of sight.** If the map's name cannot be seen for 45 seconds, msct cannot tell
  whether you changed maps, so the session pauses until the name is back. With No Reset on
  it carries on.
- **Names are used as they are read.** A name is taken when every version of its picture
  that msct hands to Vision gives the same text. With the game's list of maps a misread name
  could be corrected and the towns known, but msct does not ship that list (see
  `assets/NOTICE.md`), so a name it reads wrong stays wrong until you rename the line in the
  log, and no map is known to be a town.

## The log

The log is a list of lines, one per day, map, level, class and party size. It is kept in
`overlay.db` on your Mac.

- A line grows in **stretches of five minutes**: five minutes of EXP without a break, on one
  map, at one level, as one class, with one party size. Each finished stretch is added to
  the line it belongs to (its time, its EXP, its mesos and potions).
- Mesos earned and stars thrown while the inventory is closed join the stretch where it is
  next read, within one unbroken run. Those between the last look and a break (a map
  change, a party change or an EXP gap) are not logged, nor are those after the last look
  when msct stops. A line's net with priced potions counts their cost over the time its
  mesos cover.
- A stretch that is broken (the map changes, the party size changes, or no EXP comes in for
  the "Pause after" seconds) starts over, and what it had is not written: a line holds only
  steady farming. With No Reset on, a map change does not break it; the line then names
  every map it covered ("Map A/Map B").
- When msct closes, the open stretch is written if it is at least a minute long.
- **Log this run** switched off keeps the current run out of the log; the numbers on the card
  are not affected. It switches itself back on when the session pauses by itself, and at a
  Reset, so the next run is logged.
- Lines of one day, map, level and class that differ only in party size are shown folded
  into one row; open it to see each size.
- You can write a note on a line, copy it as text, rename its map (every line of that map is
  renamed, and the name is remembered when it is read again) or delete it.
- Before the first line of a day, msct copies the database to `backups/` and keeps the last
  seven copies.

## Party

msct counts the members in the party list by the shape of their HP bars. It never reads a
name.

- No party list means solo. A list it cannot count clearly is "unclear": the count of a
  moment ago is kept for four looks (the card shows it with a "?"), and then given up.
- A new size is believed when two looks in a row agree. A change of party size starts a new
  line in the log, as a map change does.
- With the game's "Default Ratio (Filter Applied)" interface filter, a single bar is checked
  again as if filtered, so a filtered list is not taken for "solo".

## Potions

msct reads the items and their counts in your quick slots.

- Every item msct knows is counted: potions, foods, **Pet Food** and **Return Scroll -
  Nearest Town**. Throwing stars on the bar are told apart and **not** counted there: the
  Use tab counts them (below), so they are never counted twice. Skills, and icons msct does
  not know, are never counted.
- An item is **used** when its count drops while the session's clock runs. A count that
  rises (you bought or picked up more) is not use. A drop while a shop, storage or trade
  window is open is not use either.
- A **Return Scroll** is counted on a best-effort basis: using one takes you to town, and the
  map change pauses the session. Its use is counted only if a look at the bar sees the lower
  count before the pause, and the card's net takes uses in only at the next inventory look,
  which may come too late. A priced scroll shows reliably on the log line (Items used and
  Net), not always on the card.
- A slot whose icon is not clearly an item msct knows gives no count, rather than a wrong
  one.
- **Prices are yours.** msct ships no prices: every item costs 0 until you type a price
  under Settings > Prices. An item without a price (or priced 0) never enters the net: it has
  no cost, and with nothing priced the net is the mesos earned. It is still counted and
  listed, and the card's note "No price for: …" names it.
- **Net mesos** are the mesos earned between the first look at the inventory after Start
  and the latest one, less what the priced items used over the same stretch cost. Items
  used before the first look are left out; those drunk while the inventory is closed join at
  the next look, with the mesos earned meanwhile, so the net holds still while the inventory
  is closed. The net shows once the mesos count has started, Potions on or off: with no
  potion priced, or Potions off, it is the mesos earned. Switching Potions off drops the cost
  counted so far from the net; switching it back on brings it back.
- Each log line keeps the potions of its stretches and their cost. Its **Net** is its mesos
  less the potion cost over the time its mesos were counted, or its mesos alone when its
  potions cost nothing or were not counted. A line whose mesos were not read shows "?" when
  its potions cost something, and nothing when they did not.
- Click a log line to see how many of each item it used ("Items used: …"), under its
  buttons, by name. A party row shows every party size together; an opened party size shows
  its own. A line whose items were counted with none seen used says "No items counted"; a
  line whose items were not counted says nothing about them.
- **Copy line** carries the net ("27,913net") after the mesos per hour, whenever the log's
  Net column shows one, and the counts ("Red Potion x300") after the net and before the
  time. Its fields are split by " - ", and "Return Scroll - Nearest Town x1" holds one too:
  the line is for people to read, not for parsing.
  On a party row it copies one size, the smallest unless one is picked, as it always has.
- **Quick slot items** in Settings switches the counting off; what is used meanwhile is not
  counted when it is switched back on.

## Throwing stars

msct reads the throwing stars in your inventory's **Use** tab, while the inventory is open on
that tab and scrolled to the top.

- The grid is found from the inventory's mesos box (never a shop's), and placed on the white
  lines between the slots. Another tab open, the grid scrolled, or no grid where the box puts
  it, and nothing is read.
- Each slot's icon is held against all 11 throwing stars of the game: Subi, Wolbi, Mokbi,
  Kumbi, Tobi, Ilbi and Hwabi Throwing Stars, Steely Throwing Knives, Snowball, Wooden Top
  and Icicle. A slot that is clearly a star is counted; one that is clearly something else is
  left alone; one msct cannot tell (the cursor over it, a window over it, an icon it does not
  know that looks like a star) makes that whole look count for nothing, rather than a wrong
  total. So does a count it cannot read for sure.
- Kumbi, Tobi, Mokbi and Wolbi are known from the owner's own screen. The other seven are
  known only from their item icons, drawn the way the inventory shows them, which is less
  certain: in odd cases (another interface size, the game's filter, a stack of 1,000 or
  more) a slot of those can still make the look unclear, and nothing is counted for it.
- The inventory is read about once a second. A reading is believed when **two looks in a
  row** show the same stacks with the same counts.
- Stars are **used** when a stack's count drops in its slot, between two believed readings,
  while the session's clock runs: the sum of those drops, but never more than the whole
  count dropped, and never more than **6 a second** since the last reading **plus 20** (a
  misread of a hundred is not a hundred stars).
- A stack that moves to another slot, disappears (dropped or sold), or changes kind, and a
  count that rises (a recharge, a purchase or a pickup), is not use. An empty stack stays in
  its slot as 0.
- While the clock is paused, while a shop, storage or trade window is open, and across a
  flip of the switch, nothing is counted: the next believed reading is a new start. Reset
  and a new map start the stars over, as they do the mesos.
- Stars thrown while the inventory is closed are counted at the next reading, in the stretch
  where the inventory is next read, as mesos are.
- Each log line keeps the stars of its stretches. Click it to see "Throwing stars used:
  1,234" under its potions (0 when it counted and none were thrown; nothing when they were
  not counted). A party row shows every party size together.
- **Copy line** carries them as "Stars x1234", after the potions. The headless line does not.
- **Throwing stars** in Settings switches the counting off; it is on by default.

## When msct declines to read

msct would rather show nothing than a wrong number. It says so on the card:

| What you see | Why | What to do |
|---|---|---|
| "Looking for the game" | No window of an application named like MapleStory is open. A window that only has the name in its title (a note, a browser tab) is never taken for the game | Open the game; or Settings > Pick window, if the game's application has another name |
| "Game minimized" | The game's window is minimised | Bring it back up |
| "No permission" | macOS has not allowed msct to see other windows (Screen Recording) | See the README's Permissions section |
| "Can't find the EXP bar at the bottom of the game. Is something covering it?" | The status bar is hidden, covered, or not where msct looks | Uncover the bar; View capture shows what msct sees, and Select area lets you point at it |
| "Can't see the map name. Is the minimap open?" | The minimap or its name box is closed or covered | Open the minimap; after 45 seconds the session pauses |
| The EXP stays the same while you hunt | The readings did not agree with the level (a misread), so they were ignored | Usually a moment of a covered or animated bar; it recovers by itself |
| "Open your inventory" | The mesos count has not been seen yet | Open the inventory once |
| No "Throwing stars used" on a log line | The stars were not counted: the Use tab was not open (or not scrolled to the top) at two looks of the stretch, a slot could not be told, or the switch is off | Open the inventory on Use now and then while you hunt |
| Mesos "left out" | The count changed at a shop, storage or trade, or jumped without a reason | Nothing: that is on purpose |
| Party size with "?" | The party list is covered or unclear; the last size is kept for a moment | Uncover the party list |
| A map name that is wrong | Vision misread it, and msct has no list of maps to correct it | Rename the line in the log; the name is remembered |

## Hotkeys and click-through

- Hotkeys work only while MapleStory or msct is the app in front: msct registers them when
  one of the two comes to the front and lets go of them otherwise, so the same keys type as
  usual in every other app (checked four times a second).
- While you type in one of msct's fields, or choose a new key, the hotkeys are held off.
- A key that another app has already taken is marked "taken"; choose another.
- **Click-through** lets clicks pass through the card to the game. It can be switched on only
  while its hotkey is set and on, because that hotkey is then the only way to switch it off
  (the card shows the key). If hotkeys are switched off or its key is taken away, it is
  switched off too; at the next launch it is off unless its hotkey is there.
