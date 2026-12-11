// Copyright BWI GmbH and Artifact Conduit contributors
// SPDX-License-Identifier: Apache-2.0

package arc_test

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation/field"

	"go.opendefense.cloud/arc/api/arc"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ArtifactType Strategy", func() {
	var (
		ctx context.Context
	)

	BeforeEach(func() {
		ctx = context.Background()
	})

	Describe("Validate", func() {
		Context("when validating parameters", func() {
			It("should accept ArtifactType with no parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
							DstTypes: []string{"s3"},
						},
						Parameters: []arc.ArtifactWorkflowParameter{},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})

			It("should accept ArtifactType with unique parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
							DstTypes: []string{"s3"},
						},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param2", Value: "value2"},
							{Name: "param3", Value: "value3"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})

			It("should reject ArtifactType with empty parameter name", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "", Value: "value1"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeRequired))
				Expect(errs[0].Field).To(Equal("spec.parameters[0].name"))
			})

			It("should reject ArtifactType with two duplicate parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param1", Value: "value2"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeDuplicate))
				Expect(errs[0].Field).To(Equal("spec.parameters[1].name"))
			})

			It("should reject ArtifactType with multiple different duplicate parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param2", Value: "value2"},
							{Name: "param1", Value: "value3"},
							{Name: "param2", Value: "value4"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(HaveLen(2))

				// Check that duplicate occurrences after the first are reported
				errorFields := []string{}
				for _, err := range errs {
					Expect(err.Type).To(Equal(field.ErrorTypeDuplicate))
					errorFields = append(errorFields, err.Field)
				}
				Expect(errorFields).To(ConsistOf(
					"spec.parameters[2].name",
					"spec.parameters[3].name",
				))
			})

			It("should reject ArtifactType with empty and duplicate parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "", Value: "value1"},
							{Name: "param1", Value: "value2"},
							{Name: "param1", Value: "value3"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(HaveLen(2))

				// Check error types: empty name and duplicate
				errorTypes := []field.ErrorType{}
				for _, err := range errs {
					errorTypes = append(errorTypes, err.Type)
				}
				Expect(errorTypes).To(ConsistOf(
					field.ErrorTypeRequired,
					field.ErrorTypeDuplicate,
				))
			})
		})

		Context("when validating spec", func() {
			DescribeTable("should reject invalid spec fields in both artifact type kinds", func(change func(*arc.ArtifactTypeSpec), path string) {
				spec := arc.ArtifactTypeSpec{
					Rules: arc.ArtifactTypeRules{
						SrcTypes: []string{"http"},
						DstTypes: []string{"s3"},
					},
					WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{Name: "test-template"},
				}
				change(&spec)

				for _, errs := range []field.ErrorList{
					(&arc.ArtifactType{Spec: spec}).Validate(ctx),
					(&arc.ClusterArtifactType{Spec: spec}).Validate(ctx),
				} {
					Expect(errs).To(HaveLen(1))
					Expect(errs[0].Type).To(Equal(field.ErrorTypeRequired))
					Expect(errs[0].Field).To(Equal(path))
				}
			},
				Entry("empty source type", func(spec *arc.ArtifactTypeSpec) {
					spec.Rules.SrcTypes = append(spec.Rules.SrcTypes, "")
				}, "spec.rules.srcTypes[1]"),
				Entry("empty destination type", func(spec *arc.ArtifactTypeSpec) {
					spec.Rules.DstTypes = append(spec.Rules.DstTypes, "")
				}, "spec.rules.dstTypes[1]"),
				Entry("empty parameter name", func(spec *arc.ArtifactTypeSpec) {
					spec.Parameters = []arc.ArtifactWorkflowParameter{{Value: "copy"}}
				}, "spec.parameters[0].name"),
				Entry("missing workflow template name", func(spec *arc.ArtifactTypeSpec) {
					spec.WorkflowTemplateRef.Name = ""
				}, "spec.workflowTemplateRef.name"),
			)

			It("should accept ArtifactType with minimal spec", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})

			It("should accept ArtifactType with complete spec", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http", "oci"},
							DstTypes: []string{"s3", "oci"},
						},
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "timeout", Value: "300"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name:         "test-template",
							ClusterScope: true,
						},
					},
				}

				errs := artifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})
		})
	})

	Describe("ValidateUpdate", func() {
		Context("when updating ArtifactType", func() {
			It("should reject update when spec is modified", func() {
				oldArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "old-template",
						},
					},
				}

				newArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"oci"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "new-template",
						},
					},
				}

				errs := newArtifactType.ValidateUpdate(ctx, oldArtifactType)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeForbidden))
				Expect(errs[0].Field).To(Equal("spec"))
			})

			It("should accept update when spec is unchanged", func() {
				oldArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				newArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := newArtifactType.ValidateUpdate(ctx, oldArtifactType)
				Expect(errs).To(BeEmpty())
			})

			It("should reject update when rules are modified", func() {
				oldArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
							DstTypes: []string{"s3"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				newArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{"http"},
							DstTypes: []string{"oci"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := newArtifactType.ValidateUpdate(ctx, oldArtifactType)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeForbidden))
			})

			It("should reject update when parameters are modified", func() {
				oldArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				newArtifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "new-value"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := newArtifactType.ValidateUpdate(ctx, oldArtifactType)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeForbidden))
			})
		})
	})

	Describe("ConvertToTable", func() {
		Context("for single ArtifactType", func() {
			It("should convert ArtifactType to table with correct columns", func() {
				artifactType := &arc.ArtifactType{
					Name:              "test-type",
					Namespace:         "default",
					ResourceVersion:   "12345",
					CreationTimestamp: metav1.Now(),
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param2", Value: "value2"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				table, err := artifactType.ConvertToTable(ctx, nil)
				Expect(err).ToNot(HaveOccurred())
				Expect(table).ToNot(BeNil())

				// Verify column definitions
				Expect(table.ColumnDefinitions).To(HaveLen(4))
				Expect(table.ColumnDefinitions[0].Name).To(Equal("Name"))
				Expect(table.ColumnDefinitions[1].Name).To(Equal("Created At"))

				// Verify rows
				Expect(table.Rows).To(HaveLen(1))
				row := table.Rows[0]
				Expect(row.Cells).To(HaveLen(4))
				Expect(row.Cells[0]).To(Equal("test-type"))
				Expect(row.Cells[1]).To(Equal(artifactType.CreationTimestamp))
				Expect(row.Cells[2]).To(Equal(2))               // Parameter count
				Expect(row.Cells[3]).To(Equal("test-template")) // Workflow name

				// Verify resource version
				Expect(table.ResourceVersion).To(Equal("12345"))
			})

			It("should convert ArtifactType with no parameters", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				table, err := artifactType.ConvertToTable(ctx, nil)
				Expect(err).ToNot(HaveOccurred())
				Expect(table).ToNot(BeNil())
				Expect(table.Rows).To(HaveLen(1))

				row := table.Rows[0]
				Expect(row.Cells[2]).To(Equal(0))               // Parameter count
				Expect(row.Cells[3]).To(Equal("test-template")) // Workflow name
			})

			It("should convert ArtifactType with cluster-scoped workflow template", func() {
				artifactType := &arc.ArtifactType{
					Name:      "test-type",
					Namespace: "default",
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name:         "cluster-template",
							ClusterScope: true,
						},
					},
				}

				table, err := artifactType.ConvertToTable(ctx, nil)
				Expect(err).ToNot(HaveOccurred())
				Expect(table).ToNot(BeNil())
				Expect(table.Rows).To(HaveLen(1))

				row := table.Rows[0]
				Expect(row.Cells[0]).To(Equal("test-type"))
				Expect(row.Cells[2]).To(Equal(1))                                   // Parameter count
				Expect(row.Cells[3]).To(Equal("cluster-template (cluster scoped)")) // Workflow name with cluster scope indicator
			})
		})
	})

	Describe("ClusterArtifactType Strategy", func() {
		Describe("Validate", func() {
			It("should accept ClusterArtifactType with no parameters", func() {
				clusterArtifactType := &arc.ClusterArtifactType{
					Name: "test-type",
					Spec: arc.ArtifactTypeSpec{
						Rules: arc.ArtifactTypeRules{
							SrcTypes: []string{},
							DstTypes: []string{},
						},
						Parameters: []arc.ArtifactWorkflowParameter{},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name:         "test-template",
							ClusterScope: true,
						},
					},
				}

				errs := clusterArtifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})

			It("should accept ClusterArtifactType with valid parameters", func() {
				clusterArtifactType := &arc.ClusterArtifactType{
					Name: "test-type",
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param2", Value: "value2"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := clusterArtifactType.Validate(ctx)
				Expect(errs).To(BeEmpty())
			})

			It("should reject ClusterArtifactType with duplicate parameters", func() {
				clusterArtifactType := &arc.ClusterArtifactType{
					Name: "test-type",
					Spec: arc.ArtifactTypeSpec{
						Parameters: []arc.ArtifactWorkflowParameter{
							{Name: "param1", Value: "value1"},
							{Name: "param1", Value: "value2"},
						},
						WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{
							Name: "test-template",
						},
					},
				}

				errs := clusterArtifactType.Validate(ctx)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeDuplicate))
				Expect(errs[0].Field).To(Equal("spec.parameters[1].name"))
			})
		})

		Describe("ValidateUpdate", func() {
			old := &arc.ClusterArtifactType{
				Name: "test-type",
				Spec: arc.ArtifactTypeSpec{
					Rules: arc.ArtifactTypeRules{
						SrcTypes: []string{"http"},
						DstTypes: []string{"s3"},
					},
					Parameters:          []arc.ArtifactWorkflowParameter{{Name: "mode", Value: "copy"}},
					WorkflowTemplateRef: arc.ArtifactTypeTemplateRef{Name: "test-template", ClusterScope: true},
				},
			}

			DescribeTable("should reject changes to the immutable spec", func(change func(*arc.ArtifactTypeSpec)) {
				updated := old.DeepCopy()
				change(&updated.Spec)

				errs := updated.ValidateUpdate(ctx, old)
				Expect(errs).To(HaveLen(1))
				Expect(errs[0].Type).To(Equal(field.ErrorTypeForbidden))
				Expect(errs[0].Field).To(Equal("spec"))
			},
				Entry("endpoint rules", func(spec *arc.ArtifactTypeSpec) { spec.Rules.SrcTypes[0] = "oci" }),
				Entry("parameters", func(spec *arc.ArtifactTypeSpec) { spec.Parameters[0].Value = "verify" }),
				Entry("template reference", func(spec *arc.ArtifactTypeSpec) { spec.WorkflowTemplateRef.Name = "test-template-v2" }),
				Entry("workflow retention", func(spec *arc.ArtifactTypeSpec) { spec.TTLAfterFinished = &metav1.Duration{} }),
			)

			It("should allow metadata-only updates", func() {
				updated := old.DeepCopy()
				updated.Labels = map[string]string{"owner": "platform"}
				Expect(updated.ValidateUpdate(ctx, old)).To(BeEmpty())
			})
		})
	})
})
