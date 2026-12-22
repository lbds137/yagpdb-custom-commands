---
id: TASK-6
title: Bare /edit entry opens a menu of staff-editable settings (staff-lens F7)
status: Done
assignee: []
created_date: '2026-11-19T21:55:00Z'
updated_date: '2026-12-22T03:01:00Z'
labels:
  - ux
dependencies: []
priority: medium
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Staff-lens audit leftover: item 16 = F7 (the list is approved, see the notes). Audit: docs/design/staff-lens-audit.md (F1-F25). Items 1-15 shipped 2026-10-05 (deploy pending at the time; panel rows changed: /staff announce/prune/prune_date + delrep user1-5, /edit delete_rule/delete_entry).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Was with Lila (answered below, 2026-12-21): supply the curated list of staff-editable DB entries (staff-lens audit item F7). Work for Lila, not a decision ask - refiled as an action during the prioritization pass, 2026-11-19.

F25 promoted 2026-11-24 to TASK-46 (Lila 11-23 asked for choices menus); this task now holds only F7.

List approved by Lila 2026-12-21 (AskUserQuestion, "Yes, as drafted"). The menu offers five
entries, all in the `Inactivity Prune` section: `Opening Announcement`, `Closing Announcement`,
`Reminder`, `Message Threshold`, `Minute Threshold`. Left out: everything in `Global` (admins
only), roles and channels (/setup), rules (/edit rule), prune dates (/staff inactivity_date),
staff roles and hiatus records, `Last Bump` and `Commands` (written automatically), and the
gematria tables and directory exclusions (not text).

Build: bare `/edit entry` posts an ephemeral select of the five (plain-word labels, section and
name mapped in code), then the form with only the text field, prefilled. Needs one Message
Component handler (a new panel command). The audit's "all sections" advanced select was not part
of what she approved. Check first: `/edit entry` edits only string values, so confirm the live
thresholds are stored as text.

Threshold type (2026-12-21): inactivity.gohtml:95-98 runs all four reReplace calls on every announcement and a non-string threshold errors there (yagtest probe: 'wrong type for value; expected string; got int64'), so any live announcement that posts proves both thresholds are text. The pending live check of /staff inactivity_announce answers it. Design change: the menu value is the entry's own name, no slug map; the menu lists only the entries that hold text.

Shipped 2026-12-21: PR #67, merged as 290795b, deployed to main and rose (all four commands `updated`, tag moved). edit_pick is 116 on main, 41 on rose. The menu shows only where `Commands` has `edit_pick`, so on each server it starts after the first config_sync run following the deploy. lotv has no edit_pick and keeps the blank form; create it there when Lila asks for a lotv deploy. Live checks: section `editmenu` of docs/live-checks.html (step 3, picking the same option twice, decides whether the menu must become five buttons).
<!-- SECTION:NOTES:END -->
