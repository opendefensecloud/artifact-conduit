---
title: Releases
weight: 70
---

You can find the most recent version in the [GitHub Releases](https://github.com/opendefensecloud/artifact-conduit/releases).

## Cutting a release

Releases are cut with the [Release workflow](https://github.com/opendefensecloud/artifact-conduit/blob/main/.github/workflows/release.yaml), which calls dev-kit's [shared release workflows](https://github.com/opendefensecloud/dev-kit#release-workflow). They compute the version and notes from [Conventional Commit](https://www.conventionalcommits.org/en/v1.0.0/) messages, tag the commit and create the draft release. There is no release PR and no manual tagging.

1. **Commits land on `main`.** The Release workflow runs on every push as a dry run. Its job summary previews the next version, the notes and the state of the required checks. It creates no tag and no release.
2. **Run the Release workflow manually** on `main`, with `dry_run` unchecked, once the required checks on that commit have passed. The run tags the commit, builds and signs the artefacts from the tag, and creates the **draft** release with notes and artefacts in one step. The job summary links the draft.
3. **Publish the draft** after the run has succeeded, via the GitHub UI or `gh release edit <tag> --draft=false`. Publishing makes the release immutable and triggers the Docker, Helm, and docs workflows. None of them triggers on the tag push, so nothing ships before the draft is published.

A draft is used because releases are immutable: assets must be attached before publishing. For the same reason, a draft must not be published while its run is still going or after it failed: artefacts missing at that moment can no longer be added.

A release candidate is cut by passing its version, for example `v0.5.0-rc1`. It cannot be promoted to its final version yet ([dev-kit#101](https://github.com/opendefensecloud/dev-kit/issues/101)): cut the final version from a later commit and complete the draft's notes by hand.

## Required checks

A commit is only tagged if these checks passed on it:

- `test` (which needs `lint`)
- `test-e2e / test-e2e`

A check that failed, is still running, was skipped or never ran blocks the release; the push preview only reports it. If a check ran several times on the commit, every run has to have passed. That includes the e2e run that `release: published` starts on the released commit, so a failed run there blocks a later release from that commit.

These checks therefore run on every push to `main`, documentation-only commits included: the push triggers of `docker.yaml` and `golang.yaml` have no `paths-ignore`, and the `changes` job skips `lint` and `test` only on pull requests.

## Release notes

Notes are generated from the merge commits on `main` and grouped by conventional type. Every PR must land as a merge commit whose subject is the PR title, and the PR title must be a conventional commit. Squash merges, rebase merges, and direct commits cannot be rendered and make the Release workflow fail unless `force` is used. `force` only lets the run release without them; mention them by hand in the draft before publishing.

`test:`, `style:`, and `build:` merges are omitted. A breaking change is signalled with `!` in the PR title.

## Versioning

Versions are expressed as `x.y.z`, where `x` is the major version, `y` is the minor version, and `z` is the patch version, following Semantic Versioning terminology.

| Commit type | Version bump |
|---|---|
| `fix:`, `perf:` | patch |
| `feat:` | minor |
| `feat!:` (any type with `!`) | minor while the major is `0` |
| `chore:`, `docs:`, `ci:`, … | none on their own |

Breaking changes bump the minor while the major is `0`; from `1.0.0` onward they bump the major. Pass an explicit `version` input to override the computed version. Prereleases (versions containing `-`) are marked as prereleases automatically.

## Tags are final

The `protect-release-tags` ruleset refuses moving and deleting a release tag, and the workflow refuses to tag without it. The tag is created before anything is built, so a run can leave a tag that is never released, for example when the wrong commit was dispatched or the build fails and is not re-run.

Such a tag is burned: it stays, and nothing ships from it. Delete its draft, if there is one, and release again from a later commit. The next version skips the burned number, and the notes still start at the last published release. A burned number passed as `version` is refused.

## One release at a time

A manual run fails while any draft release exists. Publish the draft to ship it, once its run has succeeded, or delete it to abandon it, which burns its tag. Commits that land on `main` after the draft was cut go into the next release.

## Recovering a failed run

If the asset build or the draft job fails, use **Re-run failed jobs**. The tag already exists, so the rebuild uses the same commit, and the draft job creates or updates the same draft.

**Re-run all jobs** cannot recover a release: the version computation then finds its own tag. In that case, and for a run older than 30 days, the tag is burned: delete the draft and release again once a new commit has landed on `main`.

## Verifying release artefacts

Every release artefact (each binary and `checksums.txt`) is keylessly signed with [cosign](https://docs.sigstore.dev/) during the release workflow. For each artefact `<file>`, a matching Sigstore bundle `<file>.sigstore.json` (containing the signature, certificate, and transparency-log proof) is published next to it on the GitHub Release page.

To verify a downloaded binary, install [cosign](https://docs.sigstore.dev/system_config/installation/) and run `cosign verify-blob`, pointing it at the artefact's `.sigstore.json` bundle:

```bash
cosign verify-blob \
  --bundle arc-apiserver-linux-amd64.sigstore.json \
  --certificate-identity-regexp 'https://github.com/opendefensecloud/artifact-conduit/\.github/workflows/release\.yaml@.*' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  arc-apiserver-linux-amd64
```

The same command works for `checksums.txt` and any other artefact — swap the file names accordingly. A successful run prints `Verified OK`.

Release binaries additionally carry a [build-provenance attestation](https://docs.github.com/en/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds), which can be verified with the GitHub CLI:

```bash
gh attestation verify arc-apiserver-linux-amd64 --repo opendefensecloud/artifact-conduit
```
