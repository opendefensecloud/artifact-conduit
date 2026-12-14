---
title: Verifying Artifacts
weight: 130
---

> [!NOTE]
> Examples taking from PR. Therefore identity will alternate for releases.

## Container images

### Checking signatures

```bash
cosign verify --certificate-identity="https://github.com/opendefensecloud/artifact-conduit/.github/workflows/docker.yaml@refs/tags/v0.1.4" --certificate-oidc-issuer="https://token.actions.githubusercontent.com" ghcr.io/opendefensecloud/arc-controller-manager:v0.1.4
```

### Checking attestations

```bash
# CycloneDX BOM/SBOM
cosign verify-attestation \
  --certificate-identity https://github.com/opendefensecloud/artifact-conduit/.github/workflows/docker.yaml@refs/tags/v0.1.4 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --new-bundle-format \
  --type=https://cyclonedx.org/bom \
  ghcr.io/opendefensecloud/arc-controller-manager:v0.1.4 | jq -r '.payload | @base64d | fromjson'
# SLSA provenance
cosign verify-attestation \
  --certificate-identity https://github.com/opendefensecloud/artifact-conduit/.github/workflows/docker.yaml@refs/tags/v0.1.4 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --new-bundle-format \
  --type=https://slsa.dev/provenance/v1 \
  ghcr.io/opendefensecloud/arc-controller-manager:v0.1.4 | jq -r '.payload | @base64d | fromjson'
```

## Helm charts

> [!NOTE]
> The signatures are expected to work with flux as illustrated [here](https://fluxcd.io/blog/2022/11/verify-the-integrity-of-the-helm-charts-stored-as-oci-artifacts-before-reconciling-them-with-flux/).

```bash
cosign verify --certificate-identity="https://github.com/opendefensecloud/artifact-conduit/.github/workflows/helm-publish.yaml@refs/tags/v0.1.4" --certificate-oidc-issuer="https://token.actions.githubusercontent.com" ghcr.io/opendefensecloud/charts/arc:0.1.4
```
