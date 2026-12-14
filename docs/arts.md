# Arts validation

The 188 saved art records occupy `0x1536E8–0x15385F` in format 7 and
`0x153AA8–0x153C1F` in format 10. Each record is two bytes long, indexed
by art ID minus one. The first byte is the learned level (zero means unlearned).
The second byte contains cumulative manual flags: `1`, `3`, `7` permit levels
7, 10, 12 respectively; no flag permits level 4. Unrelated flag bits are preserved.

## Limits and behavior

- Main-story arts with Master books support levels 1–12.
- Early Fiora's four ordinary arts have no Master books and stop at 10.
- Future Connected ordinary arts stop at 10; its characters have no Master books.
- Monado arts stop at 10 and also respect the saved story permission. Editing
  their level does not change that permission. Enchant is not editable in Future Connected.
- Talent arts have fixed levels and are inspectable, not editable.
- Melia's six discharge records derive their levels from the corresponding
  summon arts. Editing a summon synchronizes its discharge level, preserving
  the discharge's flags. Discharge records are not separate editing options.
- Only joined, supported characters and learned, upgradeable arts can have their
  levels edited. Explicit learning also supports missing ordinary level-based arts.
  Operations do not add party members, spend AP, change equipment/palettes or alter
  story progress. Raising an ordinary art grants only
  the manual permission required for its selected level; lowering it retains manuals.
- Existing invalid/high levels are preserved on loading or unrelated edits.
  Explicit maximum operations replace them with the applicable maximum.
- Unconfirmed campaigns do not permit art editing.

## Explicit learning

The extracted `pc_arts.get_type` distinguishes level-based learning (`1`) from
event-based learning (`2`); `get_lv` records the normal acquisition level. The
editor can learn ordinary level-based arts before that level, without raising the
character's level. Talent and Monado arts are excluded from direct learning.
In main-story saves in formats 7 and 10, Mind Blast (118) and Final Cross (143) can also be
learned directly without marking associated events or quests complete. Missing
Monado arts remain protected, as their story/manual permission is separate.
Future Connected and unverified formats do not permit event-art learning.

The GUI provides a Learn Art action for an eligible missing art, a selected-character
Learn & Max Arts action below its art list, and a global Learn & Max All Arts action
below the character list. Batch actions operate independently of search filters.
They learn eligible missing arts, including the two supported main-story event
arts, and maximize already-learned upgradeable arts;
already-learned event arts may be leveled within their existing permissions.

CLI commands are `learn-art <save> <output> <character-id> <art-id>`,
`learn-max-arts <save> <output> <character-id>` and
`learn-max-all-arts <save> <output>`. The existing `max-arts` command still only
maximizes learned arts. Global learning validates all joined characters before
writing, so unsupported guests cannot cause partial batch edits.

The catalog covers both Fiora records, Shulk, Reyn, Dunban, Sharla, Riki, Melia,
Kino and Nene. Temporary guests and Ponspector actions are not editable. UI labels
and states support all nine interface languages. Art names currently use the
verified English table; other game-language text has not yet been supplied.

## Evidence

The field layout is cross-checked against published
[format documentation](https://github.com/hanyu1774/XCDE-Save-File-Editor/blob/master/XCDESave/XCDESaveData.cs)
and independently inspected native code from the user's local executable,
build ID `7E1DF8E08D60544BBDCA1E333C153C97`:

- `0x75E90–0x75F5C`: two-byte record initialization, learned/level accessors,
  manual masks and permission checks.
- `0x1926D0–0x1928CC`: level access/increment and permission tier mapping
  to 4/7/10/12. The debug override at `0x1BCE20` returns false in this build.
- `0x47D6A0–0x47D7C0`: Melia's summon-to-discharge level copies:
  103→97, 104→98, 105→99, 111→100, 112→101, 113→102.
- `0xBA5C0–0xBA738`: level-up art scanner excludes talent arts, checks owner,
  existing learned state, `get_type=1` and `get_lv`, then calls `0xB9880`.
- `0xB9880–0xB9B7C`: ordinary art acquisition sets level 1 through `0x75EA0`.
  The editor uses this saved-state representation, without running notifications
  or the game's optional empty-palette assignment. Existing palettes stay intact.
- The script acquisition wrapper `0x5188C0–0x5188E8` dispatches an art ID to
  `0x5238A0`, which calls the same `0xB9880` acquisition function. Its persistent
  learned state is the level byte. `0x7F330` marks menu NEW notifications; the
  remaining acquisition path optionally fills an empty palette slot. Mind Blast
  additionally supports replacing slot 8 when the script requests it. Neither
  path completes quests or rewrites story progress. Direct learning intentionally
  leaves notification flags and palettes untouched; it does not claim the source
  event was completed. Tests compare the complete save for both event-art IDs,
  including unknown manual bits, rejection before writes, repeated learning and
  campaign/format restrictions. Loading newly learned event arts in-game still
  requires verification.

Catalog IDs, ownership, talent flags and menu order come from the extracted
[pc_arts table](https://xenoblade.github.io/xb1de/bdat/bdat_common/pc_arts.html).
Master-book availability is cross-checked against `memory_type=4` in
[ITM_artslist](https://xenoblade.github.io/xb1de/bdat/bdat_common/ITM_artslist.html).
Only compact factual catalog fields are included; no executable, save file,
upstream source code or art descriptions are distributed.

Core, GUI and CLI tests cover both campaigns, manual thresholds, fixed and
unlearned arts, explicit learning, search-independent batch actions, Monado/event
protection, both Fiora records, Kino/Nene, all six discharge links, field isolation,
idempotence and rejected edits. Real-save checks edit copies in memory
and verify that all bytes outside the art table remain unchanged. They do not
substitute for loading an edited copy in-game.
