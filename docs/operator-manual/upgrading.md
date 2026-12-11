---
title: Upgrading
weight: 120
---

## Helm

See [Helm installation](./installation/helm.md#upgrading) for more information.

## Version notes

### To v0.4.0

#### Re-transfer contract

`ClusterArtifactType.spec` is now immutable, like `ArtifactType.spec`.
Existing definitions can still be used, and labels and annotations remain
editable. To roll out a spec change:

1. Create a new type with a versioned `metadata.name`, such as `oci-v2`.
   If the workflow logic changes too, publish a versioned Argo template and
   point the new type's `spec.workflowTemplateRef` at it.
2. Update `spec.artifacts[].type` to `oci-v2` in the Orders that should adopt
   it. Those artifacts run again; artifacts whose effective configuration did
   not change keep their recorded executions.
3. Keep the old type and template while any Orders or workflows still use them.

The execution hash also changes in this upgrade. Existing Orders receive new
ArtifactWorkflows on their first successful reconciliation, including artifacts
whose previous workflows completed. Plan for those transfers and possible
replacement of in-flight workflows when upgrading.

#### Nested spec parameters follow the naming rules

Earlier versions did not capitalize the keys of nested objects when flattening an artifact's
`spec` into workflow parameters, so `spec.foo.bar` became `specfooBar` instead of `specFooBar`
as [Workflow parameters](./workflow-parameters.md#naming-rules) documents. This is fixed.
Any reference to the lowercase names must switch to the documented ones.

### To v0.3.0 — every `Endpoint` is probed once

The `EndpointReconciler` used to keep in memory what each probe had run against, and now
records it in `status`. Endpoints carrying a result from an older version have no such record,
so each is probed once on the first reconcile after the upgrade, and that probe re-sends the
Endpoint's credentials to its target. It happens once per `Endpoint`, not per reconcile.

Expect a burst proportional to how many Endpoints the cluster has, and a corresponding burst of
requests at their registries. Nothing has to be done about it; the probes stop as soon as each
record is written. [When ARC probes](../user-guide/core-concepts.md#when-arc-probes) lists what
causes a probe from then on.
