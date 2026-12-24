---
id: TASK-3
title: Cipher hide/reveal steganography + LFSR key layer
status: Deferred
assignee: []
created_date: '2026-11-19T21:55:00Z'
labels:
  - cipher
dependencies:
  - TASK-1
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred — on her word, after the zero-width live check.** Text steganography: hide/reveal with an optional key; the LFSR (PhotoMagic text-password variant) is the optional-password key layer only, not a standalone method. Design + rulings (AUQ 2026-10-07) in FUTURE_IMPROVEMENTS.md "Cipher and steganography commands". Cipher v1 shipped ad04189, deployed 2026-10-11 on Gay Night House (cipher_slash 114, cipher_old 115). Whether Discord keeps every zero-width code point is the live check that decides the alphabet (U+200B/200C/200D/2060 first candidates). The check is step `cipher-7` on the live-checks page (added 2026-12-23); its two paste boxes save the raw text under notes `cipher-zw-message` and `cipher-zw-slash`.
<!-- SECTION:DESCRIPTION:END -->
