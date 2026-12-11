---
title: Documentation Changes
weight: 50
---

Docs help our users understand how to use ARC and fix their own problems.

General guidelines:

* Explain when you would want to use a feature.
* Provide working examples.
* Format code using back-ticks to avoid it being reported as a spelling error.
* Prefer 1 sentence per line of markdown
* Follow the recommendations in the official [Kubernetes Documentation Style Guide](https://kubernetes.io/docs/contribute/style/style-guide/).
    * Particularly useful sections include [Content best practices](https://kubernetes.io/docs/contribute/style/style-guide/#content-best-practices) and [Patterns to avoid](https://kubernetes.io/docs/contribute/style/style-guide/#patterns-to-avoid).

## Setup

The documentation is written in Markdown in [`docs/`](https://github.com/opendefensecloud/artifact-conduit/tree/main/docs) and built into a website with [Hugo](https://gohugo.io/) and the [Hextra](https://imfing.github.io/hextra/) theme. The Hugo configuration and the few templates the site adds live in [`site/`](https://github.com/opendefensecloud/artifact-conduit/tree/main/site). Hugo and Go (for Hugo modules) are part of the dev shell.

## Preview

```shell
make docs
```

serves the site with live reload on <http://localhost:1313/>.

```shell
make docs-build
```

builds the published site with all versions into `site/public`, as CI does. It needs an authenticated `gh` to list the releases and the `gh-pages` branch (`git fetch origin gh-pages`) for the versions published before the move to Hugo.

## Writing pages

- Every page starts with front matter that carries its `title` and its `weight`, the position in the sidebar. The title is not repeated as a `#` heading.
- A folder in the sidebar is a directory with an `_index.md`, which holds the folder's title and weight.
- Links to other pages are relative `.md` paths, so they also work on GitHub. A link to a page that does not exist fails `make docs-build` and the CI build; `make docs` only warns.
- Relative links that leave `docs/` point at the file on GitHub, at the version the site is built from.
- Images and other files next to a page are published at the same path and linked relatively.
- Notes and warnings use GitHub alerts. The title is optional; an alert with a title renders only on the site, GitHub shows it as a plain quote:

  ```markdown
  > [!NOTE] Optional title
  > Text of the note.
  ```

- Alternatives, such as the same step with `kubectl` and with the Argo CLI, go into tabs. Choosing a tab picks the tab of the same name on every page:

  ```markdown
  {{</* tabs */>}}
  {{</* tab name="kubectl" */>}}
  ...
  {{</* /tab */>}}
  {{</* /tabs */>}}
  ```

- Mermaid diagrams are fenced code blocks with the `mermaid` language.
- A file is included with a path relative to the page, as a code block with `{{%/* include-file "manifests/arc-endpoint-provider.yaml" "yaml" */%}}`, or as Markdown without its `#` title with `{{%/* include-file "../../../charts/arc/README.md" */%}}`. The part of a file between `<!-- NAME-start -->` and `<!-- NAME-end -->` is included with `{{%/* include-section "../README.md" "NAME" */%}}`, optionally with the number of levels to move its headings down as third argument. A file outside `docs/` needs a mount in `site/hugo.toml`.
- ADRs carry `status` and `date` in their front matter, shown at the top of the page.

## Updating the theme

Renovate leaves `site/go.mod` alone, so the [Hextra](https://github.com/imfing/hextra/releases) version is raised by hand:

```shell
cd site
hugo mod get -u github.com/imfing/hextra
hugo mod tidy
cd ..
```

This updates `go.mod` and `go.sum` and drops the entries of the previous version. `make docs-build` then checks the site with the new version.

## Publishing

The [Docs workflow](https://github.com/opendefensecloud/artifact-conduit/blob/main/.github/workflows/docs.yaml) builds the site on pull requests and publishes it to GitHub Pages on every push to `main` that changes the docs or their build, and on every published release:

- `/` redirects to `/latest/`, the newest release.
- `/develop/` is `main`.
- `/<tag>/` is a published release (no pre-releases), built from its own tree.
- `/<version>/` for versions up to v0.3.2 are the pages published with mkdocs and mike, copied unchanged from the `gh-pages` branch.

`/develop/` and the pages of a release that is not the newest show a banner that links to `/latest/`.

## Tips

Use a service like [Grammarly](https://www.grammarly.com) to check your grammar.

Having your computer read text out loud is a way to catch problems, e.g.:

* Word substitutions (i.e. the wrong word is used, but spelled.
correctly).
* Sentences that do not read correctly will sound wrong.


