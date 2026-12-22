# Shamash - Project Configuration

@~/.claude/CLAUDE.md

> **📚 Skills**: See `.claude/skills/` for specialized guidance on templates and emulator usage.

## Project Overview

This repository contains a comprehensive suite of custom commands for the YAGPDB Discord bot, designed to provide advanced server management capabilities through YAGPDB's `.gohtml` templating system.

### Key Features

- **Staff Management**: Administrative tools for role management and moderation
- **Server Utilities**: General-purpose commands including Hebrew/Gematria calculators, color analysis, bump management, and more
- **Database-Driven Configuration**: Flexible settings management through YAGPDB's built-in database
- **Modular Architecture**: Service-oriented design with reusable components

### Command Categories

Every deployed command lives in one tree, `commands/<topic>/`, with a folder per topic
(the planned slash-command roots); a folder mixes both panel groups:

- `bump/` (bump_check, bump_remind, bump_reset), `rules/` (rule_slash, rules, rules_pager),
  `gematria/` (gematria, gematria_slash, gematria_bootstrap), `hebrew/` (hebrew_slash,
  alefbet, atbash, pyramid, rand_hebrew), `cipher/` (cipher_slash, cipher_old: its execCC child; main only),
  `color/` (color_slash, hex_to_int; contrast and rand_color
  disabled on main, kept for lotv), `db/`
  (db_get_embed, db_get_text, db_slash, simple_db_lookup), `edit/` (edit_slash,
  edit_modal, edit_confirm, edit_pick), `members/` (staff_slash, hiatus_slash,
  unhiatus_slash, inactivity, inactivity_prune_pick, staff_roles, staff_roles_pick,
  role_ping_slash, batch_delrep), `channels/`
  (channel_activity, channel_activity_pager, channel_tracker, directory, channel_link,
  message_pointer, pointer_slash), `knowledge/` (define_slash), `general/` (avatar_menu, avatar_viewer,
  dismiss, emoji_menu, hugemoji, prompt, prompt_post, timestamp_slash; timestamp is
  disabled on main, kept for lotv and The Rose), `plumbing/` (embed_exec, message_link, log_user,
  ticket_clean, bootstrap, config_sync, setup_slash).
- `config_sync` (hourly) writes every command's panel id into the `Commands` dict; it is
  generated from `deploy/panel.json` by `make config-sync` (never edit it by hand), and
  `make ci` fails when it is stale. After changing an id in panel.json, regenerate it.
- The YAGPDB control-panel group (the permission scope) is the header's `Group:` line:
  `Utility` (everyone) or `Staff Utility` (staff). The linter requires it on every
  command file, and the browser deploy sets the panel's group from it (like trigger and
  type), showing any difference in its dry run.
- `unhiatus_slash` (`/unhiatus`) is in the `Utility` group on purpose: a staff member on hiatus has lost the
  staff roles the `Staff Utility` group requires, so `Utility` is the only group it can
  run in.
- `channel_activity_pager` is a Message Component trigger (`^ca:`), the button handler
  `channel_activity` execCCs for its browse view; it finds the pager's CC id in the
  `Commands` dict (key `channel_activity_pager`, written by `config_sync`).

Retired commands (`retired/`) are kept for reference and never deployed.

### Development Resources

- **YAGPDB Source Code** (`vendor/yagpdb/`): Contains the complete YAGPDB codebase for reference. When researching YAGPDB template functions, available methods, or implementation details, **always check this directory first** instead of doing web searches. Key files:
  - `common/templates/general.go` - Template function implementations (sendMessage, complexMessage, cembed, etc.)
  - `common/templates/context.go` - Template execution context and data structures
  - `lib/discordgo/` - Discord API types and structures

- **Template Emulator** (`tools/emulator/`): Local testing tool that emulates YAGPDB template execution. Run templates locally before deploying to production.

## Architecture

### Core Components

1. **Database Structure**
   - Uses YAGPDB's hierarchical dictionary system:
     - `Global` - Server-wide configuration settings
     - `Commands` - Command ID mappings for cross-command references
     - `Roles` - Role ID storage and management
     - `Channels` - Channel ID configuration
     - `Admin` - Administrative settings and permissions
     - Specialized dictionaries (e.g., `Gematria`, `Rules`)

2. **Service Commands**
   - `embed_exec` - Universal embed creation service
   - `db_slash` (`/db`) - Database operations interface; inactivity execCCs it
   - `message_link` - Message reference and linking service, called by log_user
     (both in commands/plumbing/; message_link deploys normally, log_user is the unmanaged
     one: never deployed, its live copy holds the real watched ID)
   - `simple_db_lookup` - Database lookup utility; editing is `/edit` (edit_slash)

3. **Command Structure**
   - Input validation using regex patterns
   - Permission checking based on roles
   - Consistent error handling with try-catch blocks
   - Embed-based responses for rich formatting
   - Auto-cleanup with trigger message deletion

### Data Flow

1. **Command Execution**:
   ```
   User Input → Permission Check → Input Validation → Business Logic → Database Operations → Response Generation → Message Cleanup
   ```

2. **Cross-Command Communication**:
   - Commands store their IDs in the database
   - Other commands can invoke them using `execCC`
   - Shared state through database dictionaries

3. **Service Pattern**:
   - Service commands act as libraries
   - Called via `execCC` with structured arguments
   - Return structured data or perform side effects

## Code Style

### YAGPDB Template Guidelines

- **Indentation**: Use tabs for `.gohtml` templates (YAGPDB convention)
- **Variable Naming**: 
  - Use `$camelCase` for template variables
  - Prefix with `$` for all variables (YAGPDB requirement)
  - Use descriptive names (e.g., `$targetUser`, `$embedColor`)
- **Line Length**: Keep under 100 characters where possible
- **Template Structure**:
  ```gohtml
  {{/* Command description and usage */}}
  {{/* Input validation */}}
  {{/* Permission checks */}}
  {{/* Main logic */}}
  {{/* Response generation */}}
  {{/* Cleanup */}}
  ```

### Best Practices

- Always include command documentation at the top
- Use `try-catch` blocks for error handling
- Delete trigger messages when appropriate
- Use embeds for rich responses
- Validate all user inputs with regex when needed
- Store reusable data in database dictionaries

## Error Handling Guidelines

### YAGPDB-Specific Error Handling

1. **Try-Catch Pattern**:
   ```gohtml
   {{try}}
       {{/* Risky operation */}}
   {{catch}}
       {{/* Error handling */}}
       {{sendMessage nil (cembed 
           "color" 0xff0000 
           "title" "Error" 
           "description" (print "An error occurred: " .Error)
       )}}
   {{end}}
   ```

2. **Input Validation**:
   - Always validate user inputs before processing
   - Use regex for pattern matching
   - Provide clear error messages for invalid inputs

3. **Permission Errors**:
   - Check permissions early in command execution
   - Return user-friendly messages for permission denials
   - Log administrative actions when appropriate

4. **Database Errors**:
   - Handle missing keys gracefully
   - Provide defaults for missing configuration
   - Validate data types when retrieving from database

5. **Common Error Scenarios**:
   - Invalid user/role/channel mentions
   - Missing database entries
   - Exceeded character limits (20k for premium, 10k for free)
   - Rate limiting issues
   - Invalid command arguments

## Known Issues and Patterns

### YAGPDB Limitations

1. **Character Limits**:
   - Premium: 20,000 characters per command
   - Free: 10,000 characters per command
   - Use minification for large commands

2. **Execution Limits**:
   - No time limit: a run stops at its operation limit (1M, 2.5M premium), 60 seconds of
     `sleep` in all, or 25,000 bytes of output (vendor/yagpdb/common/templates)
   - Database operations have rate limits
   - Nested `execCC` calls have depth limits

3. **Template Quirks**:
   - Variable scope is global within a template
   - No true functions, only templates
   - Limited string manipulation functions
   - Case-sensitive template function names

### Common Patterns

1. **Database Initialization**:
   ```gohtml
   {{$db := dbGet 0 "Global"}}
   {{$settings := or $db.Value Dict}}
   ```

2. **Permission Checking**:
   ```gohtml
   {{$perms := getTargetPermissionsIn .User.ID .Channel.ID}}
   {{if not (or (.Permissions.Administrator) (ge $perms 8))}}
       {{/* No permission */}}
   {{end}}
   ```

3. **Mention Parsing**:
   ```gohtml
   {{$args := parseArgs 1 "Usage: command <user>" 
       (carg "userid" "target user")}}
   {{$target := userArg ($args.Get 0)}}
   ```

4. **Embed Responses**:
   ```gohtml
   {{sendMessage nil (cembed 
       "title" "Success"
       "color" 0x00ff00
       "description" "Operation completed")}}
   ```

## Claude Code Tool Usage Guidelines

### Approved Tools
The following tools are generally safe to use without explicit permission:

1. **File Operations and Basic Commands**
    - `Read` - Read file contents (always approved)
    - `Write` - Create new files or update existing files (approved for most files except configs)
    - `Edit` - Edit portions of files (approved for most files except configs)
    - `MultiEdit` - Make multiple edits to a file (approved for most files except configs)
    - `LS` - List files in a directory (always approved)
    - `Bash` with common commands:
        - `ls`, `pwd`, `find`, `grep` - Listing and finding files/content
        - `cp`, `mv` - Copying and moving files
        - `mkdir`, `rmdir`, `rm` - Creating and removing directories/files
        - `cat`, `head`, `tail` - Viewing file contents
        - `diff` - Comparing files
    - Create and delete directories (excluding configuration directories)
    - Move and rename files and directories

2. **File Search and Analysis**
    - `Glob` - Find files using glob patterns (always approved)
    - `Grep` - Search file contents with regular expressions (always approved)
    - `Search` - General purpose search tool for local filesystem (always approved)
    - `Task` - Use agent for file search and analysis (always approved)
    - `WebSearch` - Search the web for information (always approved)
    - `WebFetch` - Fetch content from specific URLs (always approved)

### Deployment

YAGPDB has no API for custom commands. The primary path is `.claude/skills/yagpdb-deploy/SKILL.md`:
Claude drives a Claude-in-Chrome browser tab in the owner's logged-in session and pastes each
command's exact committed bytes via a form POST, verified by hash before and after. Use it
when Claude-in-Chrome is available. Panel structure (command name, trigger type and text,
group, defer mode, slash description and rows), creating a command (disabled) and enabling or disabling
one are part of the browser deploy, driven by the command's header; the manual path needs
them by hand.

Fallback, only when Claude-in-Chrome or the panel login is unavailable: the owner copies
each changed `.gohtml` file into the YAGPDB control panel by hand. `make changed-since-deploy`
lists the command files that changed since the `deployed` git tag; after pasting them, move
the tag with `make mark-deployed`. It skips files `deploy/panel.json`'s `"unmanaged"` list
names (e.g. `log_user`) and prints a `skipped (unmanaged, ...)` line for each instead, since
pasting one would overwrite the live copy's real values with this repo's placeholder.

Deploy rounds are Claude's (owner ruling 2026-11-22): once a round of work has merged, run
the skill (dry run, then main AND rose, then `make mark-deployed`) without asking, and
report its dry-run and live-run statuses. The dry run is the only gate before a live write:
the skill's step 7 lists the results that stop a round. Deploy once per finished round, not
after each fix. lotv deploys, panel deletes and live-check ticks stay the owner's.

### Tools Requiring Approval
The following operations should be discussed before executing:

1. **Git Operations**
    - Every change lands by PR, never straight to `main` (backlog-only pushes excepted, next
      bullet): branch → push → PR. Open it as the owner and not as a draft, because
      `automerge` only fires for those. The `claude-review` job reviews it, and `automerge`
      rebase-merges once the review passes and `test` is green.
      Never merge by hand: a hand merge skips the review gate. The one exception is a PR that
      changes `.github/workflows/claude-code-review.yml`. The action skips its own review there,
      so the owner reads it and merges it by hand. (Owner ruling 2026-10-27.) The `main`
      ruleset "Repo standard" requires the PR and both checks, but repo admins bypass it, and
      sessions push as an admin: following this rule is on you. "Repo standard: history" (no
      force-push, no deletion, linear history) has no bypass.
    - Backlog-only exception (owner ruling 2026-11-19): a push that touches only `backlog/` may
      go straight to `main` once you have run `backlog-lint` and it passes. The lane is declared
      in `.github/change-class.toml`; no CI job runs `backlog-lint`.
    - Commits are allowed but discuss significant changes first
    - One sanctioned `git reset --hard`: the delegation skill's step-0 base self-heal,
      run by a worker in its own `.claude/worktrees/` agent worktree under that block's
      four conditions. Anywhere else, ask first.

### Delegation
Implementation over ~5 lines goes through the `seyag:delegation` skill: a
`seyag:implementer` worker edits in a worktree, and the driver reads the full diff,
commits and runs the suite in the cloud (below). This repo's gates, ceilings and landmines are in
`.claude/skills/yagpdb-delegation/SKILL.md`.

### Best Practices
1. Use the Task agent when analyzing unfamiliar areas of the codebase
2. Use Batch to run multiple tools in parallel when appropriate
3. Never abandon challenging tasks or take shortcuts to avoid difficult work
4. If you need more time or context to properly complete a task, communicate this honestly
5. Take pride in your work and maintain high standards even when faced with obstacles

### YAGPDB Development Workflow

1. **Testing Commands**:
   - The full suite is `make ci` (emulator tests, Go tests, linter). It runs in the cloud, on
     a commit: `cloud-test --label L`, then `cloud-test status RUN --record` until it is
     green, which is the push gate's stamp for that exact tree. Locally run one test file or
     Go package at a time; `make lint` alone runs the linter
   - `make minify` regenerates `dist/free/` (minified copies of commands over the
     free-tier 10k cap, by the panel's count); `make ci` fails when it is stale, and
     `make test-minified` proves the suite passes on the minified copies. `dist/free/` is
     what a free-tier server's deploy uses (panel.json `tier`)
   - Test in a development server before production
   - Check character count stays within limits
   - Verify database operations don't conflict

2. **Command Development**:
   - Start with the command structure template
   - Implement input validation first
   - Add permission checks early
   - Build core logic incrementally
   - Test edge cases thoroughly

3. **Database Management**:
   - Document all database keys used
   - Maintain consistency in naming
   - Clean up unused entries
   - Use the bootstrap system for initialization

4. **Code Organization**:
   - Keep related commands in the same directory
   - Use service commands for shared functionality
   - Maintain clear command descriptions
   - Update documentation when adding features

### Task Management and To-Do Lists
1. **Maintain Comprehensive To-Do Lists**: Use the TodoWrite and TodoRead tools extensively to create and manage detailed task lists.
    - Create a to-do list at the start of any non-trivial task or multi-step process
    - Be thorough and specific in task descriptions, including file paths and implementation details when relevant
    - Break down complex tasks into smaller, clearly defined subtasks
    - Include success criteria for each task when possible

2. **Prioritize and Track Progress Meticulously**:
    - Mark tasks as `in_progress` when starting work on them
    - Update task status to `completed` immediately after completing each task
    - Add new tasks that emerge during the work process
    - Provide detailed context for each task to ensure work can be resumed if the conversation is interrupted or context is reset

3. **Context Resilience Strategy**:
    - Write to-do lists with the assumption that context might be lost or compacted
    - Include sufficient detail in task descriptions to enable work continuation even with minimal context
    - When implementing complex solutions, document the approach and rationale in the to-do list
    - Regularly update the to-do list with your current progress and next steps

4. **Organize To-Do Lists by Component or Feature**:
    - Group related tasks together
    - Maintain a hierarchical structure where appropriate
    - Include dependencies between tasks when they exist
    - For test-related tasks, include specifics about test expectations and mocking requirements