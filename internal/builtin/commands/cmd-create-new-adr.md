---
name: cmd-create-new-adr
description: Draft a new ADR for a decision, defining the loom's ADR standard first when it is missing
source: builtin
version: 1.4.0
---
# Draft an ADR for the next decision: $ARGUMENTS

Architecture decision records belong to the whole project, so they live under
`{{loom-absolute-path}}/knowledge/main/context/decisions/`, never inside a
knowledge layer. Whenever this command asks something, use the
`{{ask-tool}}` tool with concrete options; never ask in plain chat.

## Step 1 — Find the loom's ADR standard

Read these files of the loom:
- `{{loom-absolute-path}}/knowledge/main/templates/ADR.md`
- `{{loom-absolute-path}}/knowledge/main/context/decisions/README.md` (if it exists)
- `{{loom-absolute-path}}/knowledge/main/context/conventions.md` (if it exists)

Look for the ADR format (sections and headings), the file name and numbering
rule, how amendments are recorded, and where the index of decisions lives.

## Step 2 — Define the standard when it is missing

Never invent an ADR standard. If those files do not define one (no template, only
placeholder headings, or no numbering/index rule), ask with `{{ask-tool}}`
before drafting anything:
1. Which format: Nygard classic (Context, Decision, Consequences), MADR,
   Y-statement, or another one (ask the user to describe it).
2. Numbering and names: next free `ADR####` with four digits, slug style, and
   whether a change to an existing decision is an amendment (`[V<n>]`) or a new
   ADR.
3. Where the index lives: `{{loom-absolute-path}}/knowledge/main/context/decisions/README.md`
   or another place, or no index.

With the answers, write that standard in generic form (no example decisions from
another project) to `{{loom-absolute-path}}/knowledge/main/templates/ADR.md`
and the numbering/amendment/index rules to
`{{loom-absolute-path}}/knowledge/main/context/decisions/README.md`, creating
them if needed, then continue. Do not overwrite an existing standard without
approval.

## Step 3 — Gather the missing context

If the decision statement does not give enough context, constraints, considered
options or consequences, ask with `{{ask-tool}}` (offer plausible options plus
"other"). Never fill gaps by guessing.

## Step 4 — Draft, approve and write

1. List `{{loom-absolute-path}}/knowledge/main/context/decisions/ADR*.md` and
   pick the next free number following the standard. If the decision corrects
   part of an existing ADR, add an amendment as the standard defines instead of
   a new number.
2. Draft the complete ADR following the loom's standard and show it in chat.
3. Ask for approval with `{{ask-tool}}` (Approve and write / Revise / Cancel)
   before writing anything. Write only after approval.
4. Write the file as
   `{{loom-absolute-path}}/knowledge/main/context/decisions/ADR####-<slug>.md`
   (slug in lower case with hyphens) and update the index defined in Step 1,
   adding the new row or the amendment entry.
5. Report the path written and the index change. Do not run `git commit` or
   `trama loom :push`; the user publishes the loom.
