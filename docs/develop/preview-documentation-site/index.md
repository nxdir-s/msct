---
title: "Preview the documentation site"
linkTitle: "Preview docs site"
description: "How to preview msct's documentation site on your Mac with Hugo before you push, build it the way GitHub Pages does, deploy it, and move the pinned Relearn theme to a new release."
keywords:
  - msct
  - documentation
  - hugo
  - relearn
  - pages
weight: 1000
---

# Preview the documentation site

Preview the documentation site to see how a page renders there before you push it.
The site is built by Hugo, with the Relearn theme, from the same files under `docs/` that GitHub shows.
A page that reads well on GitHub can still break the site's build, and the preview shows you that first.

## Before you begin

- Set up your Mac as [Set up your development environment](../set-up-development-environment/index.md) describes.
- Install Hugo 0.172.3 or later with `brew install hugo`, or update an older one with `brew upgrade hugo`.
  Both tasks on this page stop with a message to run `brew install hugo` when `hugo` isn't on your `PATH`, and to run `brew upgrade hugo` when it's older than 0.172.3.
- Read the [Documentation style guide](../documentation-style-guide/index.md), which says what a page may hold.

## Preview the site

`task docs` serves the site from `site/` with live reload, so a page you save shows on the site at once.

To preview the site, follow these steps:

1. At the repository root, start the server:

   ```sh
   task docs
   ```

2. Open the URL that it prints, `http://localhost:1313/msct/`, in your browser.
3. Edit a page under `docs/`, and save it.
4. Watch the page reload in the browser with your change.
5. Stop the server with Control-C when you're done.

## Build the site

`task docs:build` builds the site the way it's published, minified, into `site/public/`, which is git-ignored.
It fails on a broken link between the documentation pages.

To build the site, follow these steps:

1. At the repository root, run the build:

   ```sh
   task docs:build
   ```

2. Read its output, and fix every error that it reports.

`docs/plan.md` and `docs/history.md` are left off the site.
A link to one of them, or to a file outside `docs/`, becomes a link to that file on GitHub.
The [Documentation style guide](../documentation-style-guide/index.md) has the rule for such links.

## Turn on GitHub Pages

The owner does this once, on GitHub, before the first deployment.

To turn on GitHub Pages, follow these steps:

1. Open the repository on GitHub, and go to **Settings** > **Pages**.
2. Under **Build and deployment**, set **Source** to **GitHub Actions**.

## Deploy the site

`.github/workflows/docs.yml` builds the site with Hugo 0.172.3 and deploys it to GitHub Pages.
It runs on a push to `main` that changes `docs/`, `site/`, or the workflow itself.
The site is at <https://nxdir-s.github.io/msct/>.

To deploy the site by hand, follow these steps:

1. Open the repository on GitHub, and go to **Actions** > **docs**.
2. Select **Run workflow**.

## Update the Relearn pin

The Relearn theme is a Hugo module, pinned to one release in `site/go.mod` and `site/go.sum`.

To update the Relearn pin, follow these steps:

1. Go to the site's directory:

   ```sh
   cd site
   ```

2. Pin the release you want, with its tag in place of `<tag>`:

   ```sh
   hugo mod get github.com/McShelby/hugo-theme-relearn@<tag>
   ```

3. Tidy the module files with Hugo:

   ```sh
   hugo mod tidy
   ```

4. Go back to the repository root, and build the site with `task docs:build`.

## Verify the change

- `task docs:build` finishes with no error.
- Under `task docs`, the page you changed shows at `http://localhost:1313/msct/` as you meant it to.
- After the workflow has run, the page shows on <https://nxdir-s.github.io/msct/>.

## Common mistakes

- **Running `go mod tidy` in `site/`**: it strips the theme's requirement from `site/go.mod`.
  Use `hugo mod tidy` instead.
- **An older Hugo**: the tasks need 0.172.3 or later, so run `brew upgrade hugo`.
- **A shortcode's opening in a page**: Hugo reads a `{{` followed by `<` or `%` as a shortcode, even in code, and the build fails.
  The [Documentation style guide](../documentation-style-guide/index.md) has the rule.

## Next steps

- [Documentation style guide](../documentation-style-guide/index.md): the rules for writing a page.
- [Task targets](../../reference/task-targets/index.md): every task, including `task docs` and `task docs:build`.
- [Contributor limits](../contributor-limits/index.md): why Hugo and the Relearn theme may be run.

## Source files

- `site/hugo.toml`
- `site/go.mod`: the Relearn pin
- `site/layouts/_markup/render-link.html`: the links between pages, and the links to GitHub
- `site/layouts/partials/heading.html`: no title heading from the theme on a page from `docs/`, which opens with its own
- `.github/workflows/docs.yml`: when the site is built and deployed, and the Hugo version
- `Taskfile.yml`: the `docs` and `docs:build` tasks
