---
name: yagpdb-emulator
description: Running the YAGPDB template emulator (yagtest) - commands, test YAML shapes, assertions, snapshots, gotchas
---

# YAGPDB Template Emulator

## Quick Commands

Run from the repo root. Needs Go (mise pins 1.27 on the dev machine).

```bash
make test              # template tests in tools/emulator/testdata/, with db_schema.yaml
make test-go           # go vet + Go unit tests
make ci                # everything CI runs (.github/workflows/test.yml): test-go, test,
                       # test-templates, lint, test-deploy, minify-check, test-minified, gofmt
make watch             # rerun template tests on changes
make update-snapshots  # accept an intended change in snapshot output (also prunes)
make prune-snapshots   # only remove the entries of renamed/deleted tests (make ci and CI
                       # fail while any are left; a plain make test warns)

./bin/yagtest run -args "get,Global" -verbose retired/db.gohtml
./bin/yagtest run -message "#ff8800" commands/color/hex_to_int.gohtml # whole message (Regex triggers need it)
./bin/yagtest run -no-premium -strict retired/db.gohtml   # free-server limits, fail on breach
./bin/yagtest check commands/*/*.gohtml                   # parse + static warnings
./bin/yagtest test tools/emulator/testdata/db_tests.yaml tools/emulator/testdata/pings_tests.yaml  # several suites
make test-templates                # smoke-run every command with no args on a bootstrapped DB (in make ci)
make analyze                       # yagtest check on every command: names each function the emulator doesn't model (exit 1 on one, or on a parse error or unreadable file; a static warning alone passes; not in make ci)
```

Flags go before the file. `run` and `test` take `-strict` and `-schema <file>`.

## Test Case Format

```yaml
- name: "Test description"            # unique within the file (snapshots are keyed by name)
  template: "../../../commands/general/example.gohtml"   # or template_source: |
  strict: true                        # optional: fail on YAGPDB limits
  snapshot: true                      # optional: compare with __snapshots__/<file>.snap.yaml
  context:
    args: ["arg1", "arg two"]         # after the trigger in the header: the message is `-example arg1 "arg two"`
    premium: false                    # optional, default true
    clock: 2026-01-02T03:04:05Z       # stops the clock there (currentTime, timestamps, db
                                      # entry times), for a snapshot of time-dependent output
    seed: 1                           # seeds randInt, shuffle, adjective, noun, verb
    user: { id: 1, roles: [111] }
    guild: { roles: [{ id: 111, name: "Staff", color: 3447003, position: 2 }] }  # if set, unknown roles are nil/errors
    # guild.bot_mention_everyone: false -> only roles with mentionable: true ping, never @everyone/@here
    # guild.roles entries also take managed: true (a bot's or integration's role: .Managed)
    # guild.channels: [{ id: 9, name: "staff-log" }]: if set, channel arguments accept only these
    # (and the test's channel), by ID or name; else any ID, with a [channel] warning.
    # A channel also takes type (0 text, 2 voice, 4 category, 5 announcement, 15 forum),
    # parent_id, position, topic, nsfw, bot_cannot_send (a send there fails as Discord's
    # 403 Missing Permissions would, nothing recorded); .Guild.Channels is sorted by position;
    # owner_id, bitrate, a forum's available_tags: [{ id, name, emoji_id, emoji_name }] and a
    # post's applied_tags: [<tag id>]
    # A thread is an entry of type 10 (news), 11 (public) or 12 (private) with a parent_id; it
    # is in .Guild.Threads, not .Guild.Channels, and getThread returns it. Its state:
    # thread: { archived, auto_archive_minutes (60|1440|4320|10080, the default),
    # archive_timestamp, locked, invitable } -> .ThreadMetadata. YAGPDB's state drops an
    # archived thread, so only getThread finds it, and only by an int ID (not "30" or a name).
    # thread: { human_spoke: false } = the bot created it earlier and no human has spoken in
    # it, so no message there pings (default true; see response_pings)
    # guild.owner_id: .Guild.OwnerID (default: the triggering user, who then has every
    # permission: set another owner to test getTargetPermissionsIn); guild.prefix (default "-")
    # guild.icon: .Guild.Icon, the icon hash as Discord's guild "icon" field (default "": no icon)
    # guild.roles[].permissions: the role's bit mask (the guild's ID is @everyone's role);
    # a channel's permission_overwrites: [{ id, type: role|member, allow, deny }] (a thread
    # uses its parent's); both feed getTargetPermissionsIn, (target)hasPermissions and
    # (target)hasAnyPermissions, as YAGPDB computes them
    pins_full: [9, 1200000000000000000]   # channels (a created thread by its deterministic
                                      # ID, 1200000000000000000 up) whose pin list is full:
                                      # a pinMessage there fails as Discord's 30003
    members: [1, 2]                   # if set, anyone else has left (getMember/userArg nil)
    member_roles: { 2: [111] }        # other members' roles (takeRoleID only takes a role they have)
    member_nicks: { 1: "Nick" }       # nicknames (.Member and getMember), the triggering user's too
    avatars: { 1: "a_0123" }          # avatar hashes for AvatarURL (a_ = animated, a .gif), the
                                      # triggering user's too; a user not listed has the default one
    member_joined_ago: { 2: 12h }     # join time before the run (default 30 days; JoinedAt.Parse)
    messages: [{ id: 7, channel_id: 9, author_id: 2, content: "hi" }]  # getMessage finds these, sent messages and the trigger (not a reaction/interval run's)
                                      # (give channel_id: without it the message is in channel 0)
                                      # embeds: [{ title: "T", fields: [{ name: n, value: v }] }]
                                      # (cembed's keys; templates read .Title, .Author.Name)
    message_content: "text"           # or the whole message, trigger included (Regex triggers need it);
                                      # with exec_data/reaction it is only .Message (no arguments)
    reaction: { emoji: "🎮", message_id: 5, added: true }   # reaction-triggered run; its .Message is
                                      # the messages entry with that id in the run's channel
    interaction: { type: component, custom_id: "pg:stale:2", message_id: 7 }  # a button click on
                                      # messages entry 7 (in the run's channel) for a `Message
                                      # Component` trigger; component: string_menu (or user_menu,
                                      # role_menu, mentionable_menu, channel_menu) with values: ["3"]
                                      # for a menu. See Button and menu clicks
    # interaction: { type: slash, subcommand: get, options: { key: "Global", who: 5 } }  # a slash
                                      # command (`Slash Command` trigger); options typed by the
                                      # header's Slash option lines. See Slash commands
    # interaction: { type: user_menu, target: 5 } / { type: message_menu, message_id: 7 }  # a
                                      # context menu entry used on user 5 / messages entry 7
                                      # (`User Context Menu` / `Message Context Menu` trigger)
    # interaction: { type: modal, custom_id: "edit:rule:3", message_id: 7,
    #                fields: { rule_text: "new text", reason: "typo" } }  # a modal submitted
                                      # (`Modal Submission` trigger), fields in the modal's
                                      # order; message_id optional; form: label for a
                                      # modal of clabels. See Modals
    # an interval/cron header: no .Message, .User or .Member; a None command keeps a message
    # a header line  Case sensitive: `true`  makes the trigger case-sensitive (default: not);
    # Show errors: `false` and Redirect errors: `<channel ID>` set how a failed run's error
    # is posted (default: a sent message in its own channel; with Show errors false, the
    # partial output as the response). Header keys are case-insensitive; a bad value fails
    # the test
  setup_db:
    - { user_id: 0, key: "Global", value: { Delete Trigger Delay: 5 } }
    # an entry takes created_at: 2025-12-01T00:00:00Z (YAML like clock:) for its CreatedAt; absent, the run's clock
  setup_templates: ["../../../commands/gematria/gematria_bootstrap.gohtml"]  # run first, same DB
  command_map: { 1: "../../../commands/plumbing/embed_exec.gohtml" }  # execCC targets; a target's
                                      # output is a sent message in its channel, as in YAGPDB
                                      # (a failed one: YAGPDB's error message, unless its
                                      # header turns Show errors off). Map the real command
                                      # where you can; a missing file is an error, an
                                      # unmapped execCC warns [execcc], a failed child fails
  command_status: { 1: disabled }     # test or suite level (the test's entries win): execCC and
                                      # scheduleUniqueCC of this id fail as YAGPDB's do:
                                      # missing = "Couldn't find custom command", disabled =
                                      # "custom command is disabled", group_disabled = "custom
                                      # command group is disabled"; wins over command_map, and
                                      # an execCC child sees it. An unknown word fails the load
                                      # the test (unless warning_contains expects it). IDs are ints: store
                                      # them as config_sync does (strings) and toInt them
  expected:
    output_contains: "..."            # also output_equals ("" = no output), output_matches, error_contains
                                      # (with error_contains, the other checks still run)
    warning_contains: "..."
    no_trigger: true                  # asserts message_content does NOT match the header trigger: the
                                      # test passes without running the template, or fails (naming the
                                      # trigger) if it does match. Rejected (a load-time error) combined
                                      # with any other expected: field or with assertions:, since the
                                      # template never runs
  assertions:
    db_checks: [{ user_id: 0, key: "K", value_equals: 1 }]   # or value_contains, not_exists
    sent_messages: [{ channel_id: 9, embed_title: "Title" }]  # or embed_contains: "`441`";
                                      # both match any of the message's embeds, not just the first
                                      # channel_id unset or 0 = any channel; dm: true = a DM's
                                      # message (sendDM), with channel_id ignored
                                      # nth: 2 = the second message there (default: the first)
                                      # sent_after_seconds: 10 = exactly this many whole seconds
                                      # of sleep had elapsed in the run when it was sent
                                      # absent = unchecked; [] = assert the run sent no messages
                                      # at all (like execs/deletions/scheduled_runs/reactions)
                                      # components_contains: "templates-pg:2" = substring of any
                                      # of the message's action rows as JSON (see Buttons and menus)
                                      # ephemeral: true = an interaction response only the clicker sees
    edited_messages: [{ channel_id: 9, content_equals: "x" }] # edits (as edited); "" = empty
                                      # content; same absent/[] rule as sent_messages: absent =
                                      # unchecked, [] = assert the run edited no messages at all
    role_changes: [{ user_id: 1, role_id: 111, action: "add" }]  # delay: 90s for a scheduled one
    no_role_changes: true             # give/take of a role they have/lack, or a non-member, change nothing
    response_pings: { everyone: true, users: [1], roles: [111] }  # exactly who the output notifies
    # (sent/edited message checks take pings: too). Typed <@&id>/@everyone ping only through
    # mentionRole*/mentionEveryone, a complexMessage's allowed_mentions, or the NoEscape functions.
    # A complexMessage "reply" pings the replied-to author when replied_user is on (NoEscape
    # turns it on); the trigger's .Message.ID is 234567890; replying to a message that isn't
    # the trigger, a sent one or in messages: warns [message]. In a thread the run created (or
    # one with human_spoke: false) nothing pings: Discord notifies no one in a bot-created
    # thread until a human has spoken there; a dropped ping warns [message]. response_pings
    # is the FIRST response's; a followup's own pings are in its sent_messages entry
    reactions: [{ action: add, emoji: "👋", message_id: 7 }, { action: remove_all }]
    # exactly the reaction changes, in order: action = add|remove|remove_emoji|remove_all;
    # response: true = on the response (addResponseReactions); reacting to a message that isn't
    # declared, sent or the run's own is Discord's 10008 (an error with -strict or inside {{try}}, else a warning)
    pins: [{ action: pin, channel_id: 9, message_id: 7 }]
    # exactly the pinMessage/unpinMessage calls Discord accepted, in order ([] for none);
    # action = pin|unpin, unset fields match anything. A refused call (not recorded) is
    # Discord's 10008 for a message that isn't known to exist (a forum post's starter
    # message, whose ID is the thread's own, counts) or, for a pin in a channel of
    # context.pins_full, 30003 Maximum number of pins reached; refusals follow the
    # usual rule (a warning, or an error inside {{try}}/-strict). pinMessage and
    # unpinMessage share YAGPDB's message_pins counter (2 per run)
    channel_edits: [{ channel_id: 9, field: name, value: "new-name" }]
    # exactly the editChannelName/editChannelTopic calls Discord accepted, in order ([] for
    # none); field = name|topic, unset keys match anything. A second edit of the same field of
    # the same channel is "function is on cooldown" (10 minutes in YAGPDB, so always within a
    # run, execCC children included). An empty value changes nothing (a [response] warning)
    files: [{ channel_id: 9, filename: "log.txt", content_contains: "id,name" }]
    # exactly the files the run uploaded (complexMessage "file"), in order, an execCC child's
    # included ([] for none); unset fields match anything (channel_id: 0 is unset, so any
    # channel; dm: true = a DM's file). content_equals is the whole content
    # ("" = an empty file; a |- block has no trailing newline). YAGPDB forces .txt filenames
    execs: [{ line: 'kick 5 "spam"', admin: true }]
    # exactly the exec/execAdmin calls, in order ([] for none), with the command line as
    # YAGPDB builds it (strings quoted, switches and numbers not); recorded, not run: the
    # call returns the context's exec_responses entry for the line, or "" with a warning
    # if it isn't declared there. context: { exec_responses: { 'kick 5 "spam"': "Kicked" } }
    # declares what a line returns ("" is allowed, and silences the warning);
    # context: { exec_errors: { 'kick 5 "spam"': "Missing Permissions" } } makes the line fail
    # with "exec/execadmin, run: Missing Permissions" ({{try}} catches it); a line can't be in
    # both exec_responses and exec_errors (a loader error)
    deletions: [{ of: trigger, delay: 5s }, { of: message, channel_id: 9, message_id: 7 }]
    # exactly the deletions asked for, in order ([] for none): of = trigger|message|response;
    # unset fields match anything, delay: 0s = at once. Snapshots record deletions too
    scheduled_runs: [{ cc_id: 5, channel_id: 9, delay: 90s, key: "k", exec_data_contains: '"n":1', interaction: responded }]
    # exactly the runs execCC with a delay / scheduleUniqueCC left, in the order scheduled
    # (a replaced one moves last; [] for none). They aren't run: test that command separately
    # (its exec_data there is a plain map; the real run gets an *sdict). interaction: = the
    # state of the scheduling run's interaction when it scheduled (YAGPDB stores the caller's
    # CurrentFrame with the run): none | pending (not responded to) | responded (a followup
    # later) | deferred (a Defer mode, and nothing printed yet: the later run's output edits
    # that response); unset = any. The delayed half: see Delayed runs of a slash command
    interaction_responses: [{ kind: update, embed_contains: "Page 2" }, { kind: followup, ephemeral: true }]
    # exactly the run's answers to its interaction, in order ([] for none): kind =
    # message|followup|deferred_edit|update|edit|followup_edit|delete|followup_delete|modal, ephemeral, and
    # content_equals (exact; a message only, a modal has no content)/content_contains/
    # embed_title/embed_contains/components_contains as sent_messages has
    # them (see Button and menu clicks); an edit is matched on the message as the edit
    # leaves it; a modal's title, custom_id (exact, no templates- prefix) and fields: [ids in order]
```

## Project Structure

```
tools/emulator/
├── cmd/yagtest/          # CLI: main.go (run/test/check), watch.go
├── internal/
│   ├── yagtemplate/      # YAGPDB's text/template fork, copied (try/catch, while, return,
│   │                     # execTemplate, built-ins, op limit); one EMULATOR PATCH (OnMaxOps)
│   ├── yagstd/           # `package templates` (YAGPDB's name, so %T prints *templates.SDict),
│   │                     # imported as yagstd: standard functions, sdict/dict/cslice, regex, sort, copied
│   ├── discordgo/        # discordgo's User, Member, Role, Emoji, MessageReaction, Message, MessageEmbed, components, Timestamp, copied
│   │                     # (testdata/golden.json: the real library's %T, msgpack and JSON)
│   ├── dstate/           # dstate's MemberState (.TargetMember) and DgoMember, copied
│   ├── runtime/          # engine.go (Discord/database mocks, Execute), context.go, limits.go
│   │                     # (YAGPDB call counters), components.go, interactions.go (clicks,
│   │                     # sendResponse/updateMessage), modals.go (cmodal, sendModal, the
│   │                     # Modal trigger), slash.go, trigger.go (header), loopcheck.go, hints.go
│   ├── funcs/            # database functions, parseArgs, conversion helpers for the mocks
│   ├── loader/           # YAML tests, runner, snapshots
│   ├── schema/           # db_schema.yaml checks
│   ├── customcommands/   # YAGPDB's dbSet serializer and dbGet decoder, copied
│   ├── state/            # mock database (msgpack bytes + value_num, Postgres LIKE)
│   └── types/            # context structs; aliases of yagstd's, discordgo's and dstate's types
└── testdata/             # *.yaml suites, templates/ for execCC mocks, __snapshots__/
```

## Adding Missing Functions

Copy YAGPDB's code rather than rewriting it (fetch its source with `vendor/update-yagpdb.sh`):

1. A pure function (no Discord or bot state) from `common/templates/general.go` or
   `context_funcs.go`: copy it into `internal/yagstd/` and list it in `StandardFuncs()`
   (`funcmap.go`) or `Context.Funcs()` (`contextfuncs.go`).
2. A function that needs Discord: add a mock on the Engine in `internal/runtime/engine.go`,
   registered in `BuildFuncMap`, that follows YAGPDB's argument handling and return types
   (nil pointers for missing things, errors where YAGPDB errors).
3. If YAGPDB limits it (`IncreaseCheckCallCounter` in its source), add it to
   `limitedFuncs` in `limits.go`.
4. After updating vendor/yagpdb, rerun `scripts/gen-yagpdb-funcs.sh` (function list for
   hints), and see `internal/yagtemplate/README.md` to update the engine copy.

## Fidelity Notes

- Templates run on YAGPDB's own engine and standard functions (copied, not reimplemented),
  so try/catch, while, return, eq/index/len, and/or (which evaluate every argument), the
  1M/2.5M operation limit and the 10-regex cache limit behave as in production.
- The database keeps the msgpack bytes and decodes them with YAGPDB's code: dbGet returns sdicts,
  dicts and cslices as pointers (*SDict ...); changing one doesn't persist without dbSet.
  A stored number reads back as a float64 (value_num), so `eq (dbGet 0 "n").Value 5` is an
  error; compare with `5.0` or use `toInt`.
  A stored Discord object (a member, an embed) reads back as a map of its fields. A value over
  100000 bytes fails to store ("short write"), or, when only spaces overflow, is stored cut off:
  dbGet of it errors, the pattern functions skip it, and a snapshot says `<can't be read back: ...>`.
- getMessage/getMember/getRole return nil pointers for missing things (field access then
  errors); dbGet and userArg return untyped nil (field access reads as no value).
- Discord functions are mocks. Output is not whitespace-trimmed like YAGPDB's response;
  assertions trim it.

## Buttons and menus

`cbutton`/`cmenu` and complexMessage's `buttons` (up to 40), `menus` (up to 5) and
`components` (built ones, flat or as rows) are YAGPDB's own code
(`internal/runtime/components.go`, vendor common/templates/components.go): buttons pack 5
to a row up to 5 rows, a string menu takes a row of its own, every custom ID gets the
`templates-` prefix (numbered `templates-0`, `templates-1`... when empty; over 90 chars
after the prefix is `custom id too long`), and a link button loses its ID. Two components
on one custom ID build fine in YAGPDB (it never checks) but Discord refuses the message, so
every send, edit, `sendResponse` and `updateMessage` refuses it too: a `[limit]` warning
naming the ID (nothing sent), or with `strict`/inside `{{try}}` the error `HTTP 400 Bad
Request, {"message": "Invalid Form Body", "code": 50035}`. Sent and edited
messages carry them: assert with `components_contains: "templates-pg:2"` (a substring of
any action row as JSON: custom_id, label, placeholder...), read them back with
`(getMessage nil $id).Components` (rows of `.Components`, each with `.CustomID`, `.Label`,
`.URL`, `.Options`), and snapshots list them under `components:` in Discord's shape. A
`complexMessageEdit` without a components key keeps a message's rows; `"components"
cslice` clears them.

## Button and menu clicks

A click runs a command whose header says `Trigger type: \`Message Component\`` (or
`Component`), with `Trigger:` a regex matched against the custom ID after YAGPDB's
`templates-` prefix is stripped (`(?m)`, `(?i)` unless `Case sensitive: \`true\``;
vendor customcommands/handle_component.go). To test one, declare the clicked message
under `messages:` in the run's channel and click it:

```yaml
- name: "Next page"
  template: "../../../commands/channels/pager.gohtml"
  context:
    messages: [{ id: 7, channel_id: 9, author_id: 1234567890, embeds: [{ title: "Page 1" }] }]
    channel: { id: 9 }
    interaction: { type: component, custom_id: "pg:stale:2", message_id: 7 }
  assertions:
    edited_messages: [{ channel_id: 9, embed_contains: "Page 2", components_contains: "pg:stale:3" }]
    interaction_responses: [{ kind: update, embed_contains: "Page 2" }]
```

The run sees the handler's keys: `.Interaction` (`.ID`, `.Token`, `.RespondedTo`,
`.Deferred`, `.Message`, `.Member`), `.InteractionData` (`.CustomID` with the prefix,
`.ComponentType`, `.Values`), `.CustomID` (stripped), `.Cmd`/`.CmdArgs`/`.StrippedID`/
`.StrippedMsg` from the regex match (the ID after the match, split on spaces), `.IsButton`
or `.IsMenu` + `.MenuType` (`string`/`user`/`role`/`mentionable`/`channel`) + `.Values`
(`component: string_menu`, `values: [...]`), and `.Message` = the clicked message with
the clicker as `.Author`/`.Member`, like `.Interaction.Message`, the same message
(getMessage of it still shows the bot). `.User`/
`.Member` are the clicker. A non-matching custom ID is a `no_trigger` case, like a
message. `interaction:` can't combine with args, message_content or reaction, nor with
exec_data except as the delayed shape of a slash command (Delayed runs of a slash command).

An interaction takes ONE response (vendor context_interactions.go): `updateMessage`
(edits the clicked message in place: content, embeds AND components are replaced, so a
plain string clears the buttons), `sendResponse nil msg` (a new message; `complexMessage
"ephemeral" true` makes it private), or the template's printed output (private with
`ephemeralResponse`). A second `updateMessage`/response is YAGPDB's `cannot respond to an
interaction > 1 time; consider using a followup`; a `sendResponse` after the response
is a followup instead (`sendResponseRetID` returns its ID). Without an interaction:
`updateMessage` errors `no interaction data in context; consider editMessage or
editResponse`, `sendResponse` `invalid interaction token`, `ephemeralResponse` is a
no-op. A header `Defer mode: \`Message Response\`` / `\`Ephemeral Message Response\`` /
`\`Update Message Response\`` (the panel's labels; default `None`) answers the click
before the run, and the printed output then edits that deferred response
(`deferred_edit`: a new message, ephemeral for the ephemeral mode, or the clicked
message's content under Update, keeping its embeds and buttons); `updateMessage` after a
deferral is Discord's 40060 (a warning, or an error with `-strict`/inside `{{try}}`).
Warnings tell you when a run never answers ("The application did not respond") or a
deferred run prints nothing. `interaction: { type: slash, expired: true }` makes the
3-second window already gone: the first response is Discord's 10062 (a warning, or an
error with `-strict`/inside `{{try}}`). An execCC child inherits `.Interaction` (not the other
keys): its `sendResponse` takes the response and the caller's output becomes a
followup, always, where YAGPDB's concurrent child would race (docs/FUTURE_IMPROVEMENTS.md).
Responses land in `sent_messages` (`ephemeral: true` to assert it) or, for an update,
`edited_messages`; snapshots list `interaction_responses:` and mark ephemeral messages.
Reading a response: `getResponse nil 0` returns the run's original response's message as
the emulator recorded it (with its edits applied) and a nonzero ID that followup's message;
`getResponse nil ID` with the original's own ID reads the original. A read records nothing
and changes nothing. The token must be the run's own: a foreign token warns and returns
nil. A read of a message the run never sent, or one a delete removed, is a refusal (an
error with `-strict`, else a warning and nil). Foreign tokens: docs/design/emulator-interactions.md
(e). Modals: see Modals.

## editResponse

`editResponse nil 0 msg` (vendor context_interactions.go:172-222) replaces the run's
ORIGINAL response in place: the message of its `sendResponse`, of its deferral, or (in the
delayed shape, a run that starts `responded_to: true`) of the ack an earlier run sent. A
nonzero message ID edits that followup (`sendResponseRetID` returns the ID). Nothing in
the template layer defers, so this is how a command replaces an ack ("⏳ On it.") with
its result instead of stacking a followup beside it. Record and assert it as kind `edit`
(or `followup_edit`), in order with the rest:

```yaml
  assertions:
    interaction_responses:
      - { kind: message, ephemeral: true, content_contains: "Working" }
      - { kind: edit, ephemeral: true, content_contains: "Posted the Opening Announcement." }
```

The check matches the message as the edit leaves it: an empty content and nil embeds or
components keep what the message had (the wire leaves them out), so a content-only edit
of an ack with an embed changes the text alone. The edit keeps the original's visibility
and also lands in `edited_messages`; the record of what was sent stays as sent. The
original's own ID (the value `sendResponseRetID` returned for it) names the original:
`editResponse nil ID msg` with that ID is an edit of the original, not a followup. Limits:
a run that never responded has no original to edit (Discord's 10008: a warning, or an
error with `-strict`/inside `{{try}}`), and in the delayed shape the ack isn't this
run's, so its visibility is unknown there (`ephemeral:` unset matches; `true` fails) —
assert visibility in the router's own run instead.

## Deleting an ack

`deleteInteractionResponse nil 0 0` (vendor context_interactions.go:148-170, timing from
context.go:1011-1037) removes the run's ORIGINAL response, the ack `/staff` leaves ("⏳ On
it."); `nil 0` is the same with YAGPDB's default 10-second delay, and a nonzero message ID
removes that followup, unless it is the original's own ID (the value `sendResponseRetID`
returned for it), which removes the original. Record and assert it as kind `delete` (or `followup_delete`) with
`delay: 0s`; the delay is checked only when the check sets it, and only on a delete. Put
the delete in the same run that sends the followup, on the line after it: an execCC child
runs concurrently in production, so a delete in the parent after the call races in a way
the emulator doesn't show. Limits: a delay of 0 leaves the message gone for the rest of
the run (an `editResponse` of it is refused), a delayed one doesn't; a target that doesn't
exist (never responded, a failed deferral, already deleted, an unknown followup ID) is a
warning even with `-strict`, since YAGPDB drops Discord's error; a token of another
interaction warns and deletes nothing; a missing token is `invalid interaction token`.

## Slash commands

A slash command's header says `Trigger type: \`Slash Command\``, `Trigger:` its name
(lowercase, as the panel requires) and one line per panel row: `Slash subcommand:
\`get read a key\`` (name, description), `Slash option: \`[sub.]name type[!]
description\`` with the panel's type keys (string, string_menu, integer, integer_menu,
number, number_menu, boolean, user, channel, role, mentionable), `!` = required and
`sub.` = the subcommand it belongs to (a command with subcommands has no top-level
options), and `Slash choices: \`[sub.]name choice one | choice two | choice three\`` for
a `*_menu` option (whole numbers for `integer_menu`, numbers for `number_menu`, and a
deployable `*_menu` option requires a `Slash choices:` line;
a choice cannot contain `|` or a backtick; 25 choices max, 100 characters each, no repeats).
The header is validated as the panel validates the form (vendor
customcommands/customcommands.go:610-760, its error texts): lowercase names of 1-32
letters/numbers/dashes/underscores, descriptions of 1-100 characters, no duplicates,
at most 25 options, and no `Update Message Response` defer mode. To test one:

```yaml
- name: "Get a key"
  template: "../../../retired/db.gohtml"
  context:
    guild: { roles: [{ id: 111, name: "Staff" }], channels: [{ id: 9, name: "log" }] }
    interaction: { type: slash, subcommand: get, options: { key: "Global", who: 5, where: 9, rank: 111 } }
  assertions:
    interaction_responses: [{ kind: message, ephemeral: true, embed_title: "Global" }]
```

Each option is typed by its header line: a string, a whole number (integer), a number,
true/false (boolean), or an ID for user (any user; `.Options.who` is the user as
getMember gives it, `*User` with `.ID`, `.Username`), channel (the run's channel or a
`guild.channels` entry, `*Channel`) and role (a `guild.roles` entry, `*Role`);
mentionable is a role when the ID is one, else a user. A missing required option, a
value of the wrong shape, an unknown option or a bad subcommand is an error before the
run (Discord never sends those). The run sees the handler's keys (vendor
customcommands/handle_slashcommand.go:109-238): `.IsSlashCommand`, `.CommandName`/
`.Cmd` (the name), `.SubCommand` (`""` without one), `.Options` (an sdict by option
name; an absent optional isn't in it), `.Args` (the name first) and `.CmdArgs` (the
values in header order, absent optionals skipped; YAML option names match in any case,
as the handler lowercases them), `.Interaction` (no `.Message`; `.DataCommand` is the
command data), `.InteractionData` (the same: `.Name`, `.CommandType` 1, `.Options`), `.Message` = a blank
message (ID 0) with the invoker as `.Author`/`.Member`, and `.User`/`.Member` = the
invoker. The printed output, `sendResponse`, `ephemeralResponse` and `Defer mode:`
work as for a click; `updateMessage` is refused (no message to update). An execCC child
inherits `.Interaction` and the blank `.Message`.

## Delayed runs of a slash command

A slash run that answered its interaction can schedule a delayed run of itself (execCC
with a delay, or scheduleUniqueCC): YAGPDB stores the caller's CurrentFrame with it
(customcommands/tmplextensions.go:256-282, :344) and the delayed run restores it
(handle_timed.go:102-117): `.Interaction` is set with the RespondedTo it had at schedule
time, `.ExecData` is the data, and NONE of the handler's keys (`.IsSlashCommand`,
`.SubCommand`, `.Options`, `.InteractionData`). Test the scheduling run with
`scheduled_runs: [{ interaction: responded }]` (respond BEFORE scheduling, or the stored
frame is `pending`), and the delayed half with the one interaction + exec_data shape:

```yaml
  context:
    exec_data: { Description: "word", AuthorID: 1, ChannelID: 9 }
    interaction: { type: slash, delayed: true, responded_to: true }   # responded_to default false
  assertions:
    interaction_responses: [{ kind: followup, embed_title: "Pyramid Gematria" }]
```

`delayed` takes `type: slash` only, no subcommand or options, and needs exec_data; any
other interaction + exec_data combination is a load error. The run's response is a followup
when `responded_to`, else the interaction's first response (tokenArg,
context_interactions.go:414-450). The trigger check is bypassed as for any exec_data run.

A scheduler with a Defer mode stores its interaction still deferred (`scheduled_runs`:
`interaction: deferred`), since its own output goes out after the run ends. Test the
delayed half with `interaction: { type: slash, delayed: true, deferred: ephemeral }`
(`message` or `ephemeral`, the scheduler's mode; it implies `responded_to`): the printed
output is a `deferred_edit` that REPLACES what the scheduler printed (context.go:605-607,
684-693), while `sendResponse` stays a followup. The delayed command's own `Defer mode:`
header doesn't apply.

## Context menus

A context menu entry's header says `Trigger type: \`User Context Menu\`` or `\`Message
Context Menu\`` and `Trigger:` the entry's name (spaces and capitals allowed, 1-32
characters; matched trimmed, any case; no `Update Message Response` defer mode). Test a
user entry with `interaction: { type: user_menu, target: 5 }` and a message entry with
`interaction: { type: message_menu, message_id: 7 }` (a `messages:` entry in the run's
channel). The run sees (vendor customcommands/handle_contextmenu.go:121-159)
`.IsContextMenuCommand`, `.CommandName`/`.Cmd`, `.CommandType` (`user`/`message`),
`.Author` (the invoker's user), `.TargetUser` (the target user / the message's author)
and `.TargetMember` (their member, or nil if they aren't in `members:`), and for the
message entry `.Message` = the message used on. There is NO `.User` or `.Member` (the
handler passes no member), and for the user entry no `.Message`; `sendDM` sends nothing
and warns (YAGPDB returns `""` without a member, so an entry can't DM its target). An
execCC child gets the bot's blank message (user entry) or the message used on.

## Modals

A modal is two runs, so test it as two tests. First the run that opens it (a click or a
slash command): `sendModal` answers the interaction with the modal, recorded as
`{ kind: modal, title, custom_id, fields: [ids in order] }` (IDs without `templates-`).
`field_values` and `placeholders` check a text input's prefilled value and placeholder by ID
(`""` asserts there is none; an ID the modal doesn't have fails):

```yaml
- name: "Edit opens the modal"
  template: "../../../retired/rule_edit.gohtml"
  context:
    messages: [{ id: 7, channel_id: 9, author_id: 1234567890, content: "Rule 3" }]
    channel: { id: 9 }
    interaction: { type: component, custom_id: "edit:3", message_id: 7 }
  assertions:
    interaction_responses: [{ kind: modal, title: "Edit rule 3", custom_id: "edit:rule:3", fields: ["rule_text"], field_values: { rule_text: "be kind" } }]
- name: "The submission saves it"
  template: "../../../commands/rules/rule_save.gohtml"   # illustrative: a Modal Submission command
  context:
    messages: [{ id: 7, channel_id: 9, author_id: 1234567890, content: "Rule 3" }]
    channel: { id: 9 }
    interaction: { type: modal, custom_id: "edit:rule:3", message_id: 7, fields: { rule_text: "new" } }
  assertions:
    interaction_responses: [{ kind: update, content_contains: "new" }]
```

Build the modal with `cmodal` (keys `title`, `custom_id` (default `templates--0`),
`fields`: an sdict or a slice of sdicts, each a text input, short unless `"style" 2`; a
blank field ID is numbered by the fields before it; a slice keeps only its FIRST 5,
silently) or `components` (a slice of `clabel`s; its error is discarded, so a bad entry
silently ends the list), or with `modalBuilder "id" "title" (clabel ...)` (at most 5
labels; `.Set`/`.AddComponents`). `ctextInput "custom_id" "x" "label" ...` is a text
input and `clabel "label" "L" "component" (ctextInput ...)` wraps it; a bare
`ctextInput` isn't top-level (`invalid top level component passed to modal builder`). A
label around a button or a string is YAGPDB's `unsupported component in label`; only a
component YAGPDB does allow in a label, a modal select menu (`cmenu`), is the emulator's
not-modelled error. A text input or label sent in a message (a cmodal's `.Data`) is
refused as Discord refuses it (a warning; an error with `-strict`). Errors are
YAGPDB's (vendor common/templates/context_interactions.go): `no interaction data in
context` without an interaction, `cannot send multiple modals to the same interaction`,
the one-response error after `sendResponse`/`updateMessage`, `invalid modal passed to
sendModal`. Discord refuses a modal after a deferral (`Defer mode:`, 40060) and in answer
to a modal submission (a warning; an error with `-strict`).

The submission runs a command whose header says `Trigger type: \`Modal Submission\`` (or
`Modal`), matched like a click. `fields:` is a mapping in the modal's order (the order
`.Values` has), each ID non-empty and distinct. Discord sends a `fields` modal back as
action rows (the default) and a modal of labels (`modalBuilder`, cmodal `components`) as
labels: give `form: label` for that one, so `.InteractionData.Components` has its shape
(`.Values`/`.ModalValues` are the same either way). The run sees (vendor customcommands/handle_component.go:337-437)
`.IsModal`, `.CustomID` (stripped), `.Cmd`/`.CmdArgs`/`.StrippedID`, `.Values` (the texts
in field order), `.ModalValues` (by field ID: `.type` 4, `.value`, `.custom_id`),
`.InteractionData` (`.CustomID` with the prefix, `.Components`), and `.Message` = the
`message_id` message (whose button opened the modal; `.Interaction.Message` is the same
object) or, without one, a blank message (ID 0; `.Interaction.Message` is nil), either
way with the submitter as `.Author`/`.Member`. The printed output, `sendResponse`,
`ephemeralResponse` and `updateMessage` (of the source message; refused without one)
work as for a click. `Defer mode: \`Update Message Response\`` on a modal no message
opened fails on Discord's side: the output and any followup are not delivered (warnings).

## When to Use This Skill

- Running local template tests
- Debugging emulator issues
- Adding new function implementations
- Creating test cases for templates
