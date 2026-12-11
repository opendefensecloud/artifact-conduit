// Copyright BWI GmbH and Artifact Conduit contributors
// SPDX-License-Identifier: Apache-2.0

package arc

import (
	"context"
	"fmt"

	"go.opendefense.cloud/kit/apiserver/resource"
	"go.opendefense.cloud/kit/apiserver/rest"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

var artifactTypeColumnDefinitions = []metav1.TableColumnDefinition{
	{Name: "Name", Type: "string", Description: "Name of the ArtifactType"},
	{Name: "Created At", Type: "date", Description: "CreationTimestamp is a timestamp representing the server time when this object was created"},
	{Name: "Parameter Count", Type: "integer", Description: "Number of parameters defined in the ArtifactType"},
	{Name: "Workflow", Type: "string", Description: "Scope/Name of the Workflow"},
}

var _ resource.Object = &ArtifactType{}
var _ rest.Validater = &ArtifactType{}
var _ rest.ValidateUpdater = &ArtifactType{}
var _ rest.TableConverter = &ArtifactType{}

func (o *ArtifactType) GetObjectMeta() *metav1.ObjectMeta {
	return &o.ObjectMeta
}

func (o *ArtifactType) NamespaceScoped() bool {
	return true
}

func (o *ArtifactType) New() runtime.Object {
	return &ArtifactType{}
}

func (o *ArtifactType) NewList() runtime.Object {
	return &ArtifactTypeList{}
}

func (o *ArtifactType) GetGroupResource() schema.GroupResource {
	return SchemeGroupVersion.WithResource("artifacttypes").GroupResource()
}

func (o *ArtifactType) Validate(ctx context.Context) field.ErrorList {
	return validateArtifactTypeSpec(&o.Spec)
}

func validateArtifactTypeSpec(spec *ArtifactTypeSpec) field.ErrorList {
	allErrs := field.ErrorList{}

	specPath := field.NewPath("spec")
	rulesPath := specPath.Child("rules")
	for i, srcType := range spec.Rules.SrcTypes {
		if srcType == "" {
			allErrs = append(allErrs, field.Required(rulesPath.Child("srcTypes").Index(i), "source type cannot be empty"))
		}
	}
	for i, dstType := range spec.Rules.DstTypes {
		if dstType == "" {
			allErrs = append(allErrs, field.Required(rulesPath.Child("dstTypes").Index(i), "destination type cannot be empty"))
		}
	}

	parametersPath := specPath.Child("parameters")
	paramNames := make(map[string]bool)
	for i, param := range spec.Parameters {
		switch {
		case param.Name == "":
			allErrs = append(allErrs, field.Required(parametersPath.Index(i).Child("name"), "parameter name is required"))
		case paramNames[param.Name]:
			allErrs = append(allErrs, field.Duplicate(parametersPath.Index(i).Child("name"), param.Name))
		default:
			paramNames[param.Name] = true
		}
	}

	if spec.WorkflowTemplateRef.Name == "" {
		allErrs = append(allErrs, field.Required(specPath.Child("workflowTemplateRef", "name"), "workflow template reference name is required"))
	}

	return allErrs
}

func (o *ArtifactType) ValidateUpdate(ctx context.Context, old runtime.Object) field.ErrorList {
	oldArtifactType, ok := old.(*ArtifactType)
	if !ok {
		return field.ErrorList{field.InternalError(field.NewPath(""), fmt.Errorf("old object is not an ArtifactType"))}
	}

	return validateArtifactTypeSpecUpdate(&o.Spec, &oldArtifactType.Spec)
}

func validateArtifactTypeSpecUpdate(spec, oldSpec *ArtifactTypeSpec) field.ErrorList {
	if !equality.Semantic.DeepEqual(spec, oldSpec) {
		return field.ErrorList{field.Forbidden(field.NewPath("spec"), "spec is immutable and cannot be updated")}
	}

	return field.ErrorList{}
}

func (o *ArtifactType) ConvertToTable(ctx context.Context, tableOptions runtime.Object) (*metav1.Table, error) {
	workflow := o.Spec.WorkflowTemplateRef.Name
	if o.Spec.WorkflowTemplateRef.ClusterScope {
		workflow += " (cluster scoped)"
	}
	table := &metav1.Table{
		ColumnDefinitions: artifactTypeColumnDefinitions,
		Rows: []metav1.TableRow{
			{
				Cells: []any{
					o.Name,
					o.CreationTimestamp,
					len(o.Spec.Parameters),
					workflow,
				},
				Object: runtime.RawExtension{Object: o},
			},
		},
	}
	table.ResourceVersion = o.GetResourceVersion()

	return table, nil
}

var _ resource.Object = &ClusterArtifactType{}
var _ rest.Validater = &ClusterArtifactType{}
var _ rest.ValidateUpdater = &ClusterArtifactType{}
var _ rest.TableConverter = &ClusterArtifactType{}

func (o *ClusterArtifactType) GetObjectMeta() *metav1.ObjectMeta {
	return &o.ObjectMeta
}

func (o *ClusterArtifactType) NamespaceScoped() bool {
	return false
}

func (o *ClusterArtifactType) New() runtime.Object {
	return &ClusterArtifactType{}
}

func (o *ClusterArtifactType) NewList() runtime.Object {
	return &ClusterArtifactTypeList{}
}

func (o *ClusterArtifactType) GetGroupResource() schema.GroupResource {
	return SchemeGroupVersion.WithResource("clusterartifacttypes").GroupResource()
}

func (o *ClusterArtifactType) Validate(ctx context.Context) field.ErrorList {
	return validateArtifactTypeSpec(&o.Spec)
}

func (o *ClusterArtifactType) ValidateUpdate(ctx context.Context, old runtime.Object) field.ErrorList {
	oldArtifactType, ok := old.(*ClusterArtifactType)
	if !ok {
		return field.ErrorList{field.InternalError(field.NewPath(""), fmt.Errorf("old object is not a ClusterArtifactType"))}
	}

	return validateArtifactTypeSpecUpdate(&o.Spec, &oldArtifactType.Spec)
}

func (o *ClusterArtifactType) ConvertToTable(ctx context.Context, tableOptions runtime.Object) (*metav1.Table, error) {
	workflow := o.Spec.WorkflowTemplateRef.Name + " (cluster scoped)"
	table := &metav1.Table{
		ColumnDefinitions: artifactTypeColumnDefinitions,
		Rows: []metav1.TableRow{
			{
				Cells: []any{
					o.Name,
					o.CreationTimestamp,
					len(o.Spec.Parameters),
					workflow,
				},
				Object: runtime.RawExtension{Object: o},
			},
		},
	}
	table.ResourceVersion = o.GetResourceVersion()

	return table, nil
}
