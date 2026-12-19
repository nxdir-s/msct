---
title: "Documentation style guide"
linkTitle: "Style guide"
description: "The rules for writing msct's documentation: topic types, page layout, front matter, GitHub-native markup, voice, formatting, links, and the source files behind each page."
keywords:
  - msct
  - documentation
  - style
weight: 700
---

# Documentation style guide

This guide is for anyone who edits a page under `docs/` or the repository `README.md`.
It covers topic types, layout, front matter, markup, voice, formatting, links, and how a page stays true to the code.

## Topic types

Every page is one of five topic types, and each page holds one topic.
Pick the type before you write, and keep the page to it.

### Concept

A *concept* explains what something is and why it works the way it does.

- The title is a noun or a noun phrase.
- The page has no steps.
- It may keep a small table, or an ordered sequence that's part of the explanation, such as the stages of one look.

### Task

A *task* tells you how to do one thing.

- The title is a verb plus an object, such as "Add a setting".
  Never use a gerund, such as "Adding a setting".
- The intro says why you'd do the task.
- `## Before you begin` is optional.
  It lists what to read or have ready first.
- The steps sit under their own `##` heading, which starts with a verb.
  A task with several parts has one such heading per part.
- Steps open with the stem sentence `To <task>, follow these steps:`, then a numbered list with one action per step.
- After the steps, state the outcome in a sentence, or add `## Verify the change`.
- `## Next steps` follows, with links to what a reader wants next.

A task page has its headings in this order:

```text
# Add a setting              verb plus object; the intro says why
## Before you begin          optional
## Add the setting           the stem sentence and the numbered steps
## Verify the change         or a closing sentence that states the outcome
## Common mistakes           optional
## Next steps
## Source files              under how-msct-works/, develop/, reference/, and troubleshoot/
```

### Reference

A *reference* page lists facts for you to look up.

- The title is a qualifier plus a noun, such as "Log messages" or "Task targets".
- The intro says what the page lists.
- The body is tables or lists.
- The page has no steps.

### Troubleshooting

A *troubleshooting* page pairs each symptom with its cause and its fix.

- Each entry is a `##` heading that names the symptom.
  When the symptom is a message on msct's card, the heading quotes the message.
- Under the heading, explain the cause, then give the fix.
- A troubleshooting page is exempt from the steps rule, so a fix may be written as steps.

### Section landing

A *section landing* is the `_index.md` of a directory.

- It opens with a short intro that says what the section is for.
- A table lists the section's children, with the columns "Page" and "What you get from it".
- The first column links to each child, with the child's title as the link text.

```markdown
| Page | What you get from it |
|---|---|
| [Database](database/index.md) | The schema, the `kv` keys, migrations, backups, and the data folder |
```

### Steps and other ordered lists

*Steps* are an ordered list that follows the stem sentence, and nothing else.
Only tasks and troubleshooting pages have steps.
Any topic type may use other ordered lists, such as a sequence on a concept page.

### Headings from older pages

When you convert one of the older pages, rename its headings:

| Old heading | New heading |
|---|---|
| The `Source:` line under the title | `## Source files`, at the end of the page |
| Read first | `## Before you begin` |
| Checks | `## Verify the change` |
| Mistakes this code base makes easy | `## Common mistakes` |
| See also, on a task | `## Next steps` |
| See also, on any other topic type | `## Related documentation` |

## Layout

The docs are six sections, each a top-level directory under `docs/`.
Their weights put them in the order a reader meets them:

| Directory | Weight | What it holds |
|---|---|---|
| `get-started/` | 100 | First steps for a user |
| `use/` | 200 | Pages for a user of the overlay |
| `how-msct-works/` | 300 | Concepts: how the program is built and why |
| `develop/` | 400 | Tasks and guides for working on the code |
| `reference/` | 500 | Facts to look up |
| `troubleshoot/` | 600 | Symptoms, causes, and fixes |

- A *branch* is a directory with children, and it holds `_index.md`, its section landing.
- A *page* is a leaf directory that holds only `index.md`.
- Directory names are lower case and hyphenated.
  A concept's directory is a noun, and a reference's is a qualifier plus a noun.
  A task's directory is a verb plus an object, without articles.
  The task "Add a setting" lives in `add-setting/`.
- `weight` orders siblings in steps of 100, counted per directory, so the first child in every directory has weight 100.
- List every new page in its parent's `_index.md`.
- `docs/plan.md` and `docs/history.md` are build history.
  They keep their paths and don't follow these rules.
- The repository `README.md` is the project's landing page, with no front matter.
  It may restate the getting-started essentials: the requirements, the build commands, the first steps, and the default hotkeys.
  Each restated fact links to the page that owns it, and that page stays the source of truth.

```text
docs/
├── develop/
│   ├── _index.md
│   └── documentation-style-guide/
│       └── index.md
└── reference/
    ├── _index.md
    └── database/
        └── index.md
```

## Front matter

Every page under `docs/`, section landings included, starts with front matter in exactly this shape:

```yaml
---
title: "Database"
linkTitle: "Database"
description: "The SQLite database msct keeps in its data folder, documenting every table and column, the kv settings keys, schema migrations, backups, and file locations."
keywords:
  - msct
  - sqlite
  - schema
weight: 100
---
```

- The keys are `title`, `linkTitle`, `description`, `keywords`, and `weight`, in that order, and no others.
  There's no `aliases` key.
- `title`, `linkTitle`, and `description` are always in double quotes.
  Escape a `"` inside one as `\"`.
- `title` is under 70 characters and is the same text as the page's single H1.
- `description` is one sentence of at least 150 characters that names msct and says what the page gives the reader.
- `linkTitle` is a short label for the sidebar.
- `keywords` are three to six single terms.
- `weight` orders the page among its siblings, as [Layout](#layout) describes.

> [!NOTE]
> GitHub shows the front matter as a table at the top of the page.
> That's expected, so leave it.

## GitHub-native markup

The pages are read in two places: on GitHub, and on the documentation site, which Hugo builds from the same files.
So they stay GitHub Markdown, and GitHub alerts and Mermaid fences render in both places.
[Preview the documentation site](../preview-documentation-site/index.md) says how to build the site on your Mac.

Write a note, a tip, or a warning as a GitHub alert:

```markdown
> [!NOTE]
> Text.
```

There are five kinds of alert:

- **NOTE**: a useful aside.
- **TIP**: an optional shortcut.
- **IMPORTANT**: something the reader needs in order to succeed.
- **WARNING**: a risk of breaking something or losing data.
- **CAUTION**: an action with negative consequences.

Use alerts sparingly, and only at the top level, never inside a list or a table.

- Don't use template shortcodes.
  GitHub shows them as raw text, and Hugo reads a `{{` followed by `<` or `%` as a shortcode.
  It does so even inside a code span or a fence, and the site's build fails.
  So that pair of characters must never appear in a page, not even in code.
- Draw diagrams in Mermaid, in a `mermaid` fence.
  They stay text, show in a diff, and are drawn where the page is read.
- Put a command and its output in two separate fences.
- Don't add a table of contents to the body.
  GitHub renders one from the headings.
- Give every fence a language tag from the following table.

| Tag | Use it for |
|---|---|
| `sh` | Commands you run |
| `text` | Output, directory trees, and other plain text |
| `go`, `sql`, `json`, `yaml`, `xml` | Source in that language |
| `markdown` | Markdown source, such as an example of a page's own markup |
| `mermaid` | Diagrams |

A command and its output look like this:

```sh
GOOS=darwin go env GOOS
```

```text
darwin
```

## Voice and wording

- Address the reader as "you", and use the imperative for a directive: "Run `task test`", not "The tests should be run".
- Write in the active voice and the present tense.
  Contractions are welcome.
- Keep sentences under 25 words, and paragraphs to three sentences or fewer.
- In new text, put each sentence on its own source line (semantic line breaks), so that a diff shows the sentence that changed.
- Avoid "simple", "easy", and "just".
- Don't use "above" or "below" for a place on the page.
  Name the section, or link to it.
- Use the Oxford comma: "build, vet, and test".
- Don't use Latin abbreviations.
  Write "for example", "that is", or "and so on" in full, and only where they're needed.
- Write "refer to", not "see".
- Use British spelling, such as "colour", "licence", and "behaviour".
  The code and `CLAUDE.md` use it too.
- Write msct in lower case, always.

## Formatting

- Write headings in sentence case.
- A task's title, and each heading that holds its steps, starts with a verb.
- Don't skip a heading level.
- Use code formatting for files, paths, commands, flags, environment variables, identifiers, and keys, such as `MSCT_DATA_DIR`, `-headless`, and `domain.Rules`.
- Write UI controls in bold, and a menu path as **Settings** > **Hotkeys**.
- Quote a message that msct's card shows verbatim, in double quotes.
- Use italics for a term where it's first defined.
- Never use bold for emphasis.
- Write a definition list as `- **Term**: explanation.`
- Keep end punctuation consistent within a list.
- Use tables for reference data, and don't bold a whole cell.

## Links

- Use relative links that always name a file, `…/index.md` or `…/_index.md`, never a directory.
  GitHub doesn't open `_index.md` for a link to a directory.
- Use the target page's title or linkTitle as the link text, in any case.
  A leading "the" is allowed.
- For a link to a heading, use the heading's text as the link text.
- Never use "here", "this page", or "click here" as link text.
- An anchor is the GitHub slug of its heading, so `## Before you begin` becomes `#before-you-begin`.
- Link to a heading on another page only when that heading is meant to stay stable.
  Otherwise, link to the page.
- A link to a file outside `docs/`, or to `docs/plan.md` or `docs/history.md`, stays a relative link in the page.
  On the documentation site, it becomes a link to that file on GitHub, under `https://github.com/nxdir-s/msct/blob/main/`.
  `docs/plan.md` and `docs/history.md` aren't published on the site.

A link from this page to the database reference reads `[Database](../../reference/database/index.md)`.

## Keeping pages true

A page is only useful while it matches the code.
These rules keep it that way.

### Source files

- Every concept, task, reference, and troubleshooting page under `how-msct-works/`, `develop/`, `reference/`, and `troubleshoot/` ends with `## Source files`.
- The section is a bulleted list with one backticked repository path, or glob, per item.
  A short annotation may follow the path, such as a commit id or the symbols the page uses.
- List only the paths that the page's own text names, and never invent a source.
- A change to a listed file is a reason to reread the page.
  The list replaces the old `Source:` line.
- User pages under `get-started/` and `use/` need no Source files section.

```markdown
- `internal/core/entity/settings.go`
- `internal/core/domain/settings.go`: `fields`, `Load`, and `Save`
- `internal/overlay/*.go`: commit d60bae1
```

### The code is the source

Where a page and the code differ, the code holds and the page is fixed.
`docs/plan.md` is history, with first-cut sketches.
Confirm any fact from it in the code before you write it down.

### One fact, one page

Each fact lives on one page, and other pages link to it rather than repeat it.
The following table names the page that owns each shared fact.

| Fact | Owner |
|---|---|
| Pacing of `Screen`'s parts | [Reader part pacing](../../reference/reader-part-pacing/index.md) |
| Flags of `msct` and the tools | [Development tools](../../reference/tools/_index.md) and its pages |
| Environment variables, including the test-only ones | [Configuration](../../reference/configuration/index.md) |
| The headless, summary, and replay lines | [Headless output](../../reference/headless-output/index.md) |
| Schema, `kv` keys, migrations, backups, and the data folder | [Database](../../reference/database/index.md) |
| Commands | [Commands](../../reference/commands/index.md) |
| Log messages | [Log messages](../../reference/log-messages/index.md) |
| Task targets and the done check | [Task targets](../../reference/task-targets/index.md) |
| Accuracy counts | [Reader accuracy](../../reference/reader-accuracy/index.md) |
| How msct counts, for users | [Counting rules](../../use/counting-rules/index.md) |
| What the card's messages mean and what to do | [Troubleshoot common problems](../../troubleshoot/troubleshoot-common-problems/index.md) |
| The code convention rules themselves | [CLAUDE.md](../../../CLAUDE.md) |

## Before you finish a page

Check each item by hand before you finish a page:

- The front matter has the five keys in order, with `title`, `linkTitle`, and `description` in double quotes.
- `title` is the same text as the page's single H1.
- The page follows the rules of its topic type.
- Every fence has a language tag.
- Nowhere, not even in code, does a `{{` stand right before a `<` or a `%`.
- Every link names a file, and its link text is the target's title.
- `## Source files` is present where it's required, and every path in it exists.
- The page is listed in its parent's `_index.md`.
- The page uses none of the words that [Voice and wording](#voice-and-wording) rules out.

## Related documentation

- [CLAUDE.md](../../../CLAUDE.md): the code conventions, the checks, and the limits that every change follows.

## Source files

- `CLAUDE.md`
- `docs/plan.md`
- `site/layouts/_markup/render-link.html`: the links to GitHub on the documentation site
