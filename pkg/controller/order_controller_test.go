// Copyright BWI GmbH and Artifact Conduit contributors
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	wfv1alpha1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"go.opendefense.cloud/kit/envtest"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	arcv1alpha1 "go.opendefense.cloud/arc/api/arc/v1alpha1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("OrderController", func() {
	var (
		ctx            = envtest.Context()
		ns             = setupTest(ctx)
		at1            = setupClusterArtifactType(ctx)
		at2            = setupClusterArtifactType(ctx)
		at3            = setupClusterArtifactType(ctx)
		createEndpoint = func(name, t string) *arcv1alpha1.Endpoint {
			secret := corev1.Secret{
				Name:      name,
				Namespace: ns.Name,
				StringData: map[string]string{
					"testkey": name,
				},
			}
			Expect(k8sClient.Create(ctx, &secret)).To(Succeed())
			endpoint := arcv1alpha1.Endpoint{
				Name:      name,
				Namespace: ns.Name,
				Spec: arcv1alpha1.EndpointSpec{
					Type:      t,
					RemoteURL: name,
					SecretRef: corev1.LocalObjectReference{
						Name: name,
					},
					Usage: arcv1alpha1.EndpointUsageAll,
				},
			}
			Expect(k8sClient.Create(ctx, &endpoint)).To(Succeed())

			return &endpoint
		}
		createEndpoints = func(names ...string) {
			for _, name := range names {
				_ = createEndpoint(name, name)
			}
		}
	)

	Context("when reconciling Orders", func() {
		It("should create ArtifactWorkflows for an order with multiple artifacts and no defaults", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			// Create test Order with multiple artifacts, no defaults
			order := &arcv1alpha1.Order{
				Name:      "test-order-no-defaults",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-1"}`)},
						},
						{
							Type:   at2.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-2"},
							DstRef: corev1.LocalObjectReference{Name: "dst-2"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-2"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(2))

			// Verify artifact workflows contents
			for _, aw := range awList.Items {
				Expect(aw.Spec.WorkflowTemplateRef.Name).To(Or(Equal(at1.Spec.WorkflowTemplateRef.Name), Equal(at2.Spec.WorkflowTemplateRef.Name)))
				suffix := "1"
				if aw.Spec.WorkflowTemplateRef.Name == at2.Spec.WorkflowTemplateRef.Name {
					suffix = "2"
				}
				Expect(aw.Spec.SrcSecretRef.Name).To(Equal("src-" + suffix))
				Expect(aw.Spec.DstSecretRef.Name).To(Equal("dst-" + suffix))
				Expect(aw.Spec.Parameters).To(ConsistOf([]arcv1alpha1.ArtifactWorkflowParameter{
					{
						Name:  "srcType",
						Value: "src-" + suffix,
					},
					{
						Name:  "srcRemoteURL",
						Value: "src-" + suffix,
					},
					{
						Name:  "dstType",
						Value: "dst-" + suffix,
					},
					{
						Name:  "dstRemoteURL",
						Value: "dst-" + suffix,
					},
					{
						Name:  "srcSecret",
						Value: "true",
					},
					{
						Name:  "dstSecret",
						Value: "true",
					},
					{
						Name:  "specKey",
						Value: "value-" + suffix,
					},
					{
						Name:  "cron",
						Value: "false",
					},
					{ // Added by ArtifactType
						Name:  atValue,
						Value: atValue,
					},
				}))
			}
		})

		It("should create artifact workflows for an order with multiple artifacts using defaults", func() {
			createEndpoints("default-src", "default-dst")
			// Create test Order with defaults
			order := &arcv1alpha1.Order{
				Name:      "test-order-with-defaults",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Defaults: arcv1alpha1.OrderDefaults{
						SrcRef: corev1.LocalObjectReference{Name: "default-src"},
						DstRef: corev1.LocalObjectReference{Name: "default-dst"},
					},
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type: at1.Name,
							Spec: runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
						{
							Type: at2.Name,
							Spec: runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(2))

			// Verify artifact workflow parameters - should use default refs
			for _, aw := range awList.Items {
				Expect(aw.Spec.WorkflowTemplateRef.Name).To(Or(Equal(at1.Spec.WorkflowTemplateRef.Name), Equal(at2.Spec.WorkflowTemplateRef.Name)))
				Expect(aw.Spec.Parameters).To(ContainElements([]arcv1alpha1.ArtifactWorkflowParameter{
					{
						Name:  "srcType",
						Value: "default-src",
					},
					{
						Name:  "srcRemoteURL",
						Value: "default-src",
					},
					{
						Name:  "dstType",
						Value: "default-dst",
					},
					{
						Name:  "dstRemoteURL",
						Value: "default-dst",
					},
					{
						Name:  "specKey",
						Value: "value",
					},
				}))
			}
		})

		It("should create artifact workflows for an order with mixed default usage", func() {
			createEndpoints("default-src", "default-dst", "src-1", "dst-1")
			// Create test Order with some artifacts using defaults, others specifying refs
			order := &arcv1alpha1.Order{
				Name:      "test-order-mixed-defaults",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Defaults: arcv1alpha1.OrderDefaults{
						SrcRef: corev1.LocalObjectReference{Name: "default-src"},
						DstRef: corev1.LocalObjectReference{Name: "default-dst"},
					},
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type: at1.Name,
							// Uses defaults for both refs
							Spec: runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
						{
							Type: at2.Name,
							// Specifies src, uses default dst
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
						{
							Type: at3.Name,
							// Specifies both refs
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(3))

			// Verify artifact workflow contents
			for _, aw := range awList.Items {
				switch aw.Spec.WorkflowTemplateRef.Name {
				case at1.Spec.WorkflowTemplateRef.Name:
					// Should use defaults for both
					Expect(aw.Spec.Parameters).To(ContainElements([]arcv1alpha1.ArtifactWorkflowParameter{
						{
							Name:  "srcType",
							Value: "default-src",
						},
						{
							Name:  "dstType",
							Value: "default-dst",
						},
					}))
				case at2.Spec.WorkflowTemplateRef.Name:
					// Should use custom src, default dst
					Expect(aw.Spec.Parameters).To(ContainElements([]arcv1alpha1.ArtifactWorkflowParameter{
						{
							Name:  "srcType",
							Value: "src-1",
						},
						{
							Name:  "dstType",
							Value: "default-dst",
						},
					}))
				case at3.Spec.WorkflowTemplateRef.Name:
					// Should use custom refs for both
					Expect(aw.Spec.Parameters).To(ContainElements([]arcv1alpha1.ArtifactWorkflowParameter{
						{
							Name:  "srcType",
							Value: "src-1",
						},
						{
							Name:  "dstType",
							Value: "dst-1",
						},
					}))
				}
			}

			// Verify status contains all artifact workflows
			Eventually(func() int {
				if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
					return 0
				}

				return len(order.Status.ArtifactWorkflows)
			}).Should(Equal(3))
		})

		It("should delete artifact workflows when order is deleted", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			order := &arcv1alpha1.Order{
				Name:      "test-order-delete",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
						{Type: at2.Name, SrcRef: corev1.LocalObjectReference{Name: "src-2"}, DstRef: corev1.LocalObjectReference{Name: "dst-2"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(2))
			// Delete order
			Expect(k8sClient.Delete(ctx, order)).To(Succeed())
			// Eventually the succeeded artifact workflow should be gone
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should garbage collect the order once its TTL has elapsed", func() {
			createEndpoints("src-1", "dst-1")
			order := &arcv1alpha1.Order{
				Name:      "test-order-ttl",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					// Derived from the suite constants: the first Eventually below has
					// to observe the artifact workflow before the TTL elapses, and the
					// second one has to observe the deletion within its own timeout.
					TTL: &metav1.Duration{Duration: eventuallyTimeout / 2},
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// The artifact workflow has to exist before the TTL elapses, otherwise
			// its absence below would not prove that it was cleaned up.
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Once the TTL elapses, the order should be garbage collected together
			// with the artifact workflows it created.
			Eventually(func() bool {
				err := k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				return apierrors.IsNotFound(err)
			}).Should(BeTrue())

			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(0))
		})

		DescribeTable("should not garbage collect the order",
			func(name string, ttl time.Duration) {
				createEndpoints("src-1", "dst-1")
				order := &arcv1alpha1.Order{
					Name:      name,
					Namespace: ns.Name,
					Spec: arcv1alpha1.OrderSpec{
						TTL: &metav1.Duration{Duration: ttl},
						Artifacts: []arcv1alpha1.OrderArtifact{
							{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
						},
					},
				}
				Expect(k8sClient.Create(ctx, order)).To(Succeed())

				awList := &arcv1alpha1.ArtifactWorkflowList{}
				Eventually(func() int {
					_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
					return len(awList.Items)
				}).Should(Equal(1))

				Consistently(func() error {
					return k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				}).Should(Succeed())
			},
			// A zero TTL retains the order indefinitely, like a zero TTLAfterFinished.
			Entry("with a zero TTL", "test-order-ttl-zero", time.Duration(0)),
			Entry("before its TTL has elapsed", "test-order-ttl-not-expired", time.Hour),
		)

		It("should delete an artifact workflow once it completes successfully", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			order := &arcv1alpha1.Order{
				Name:      "test-order-cleanup-on-completion",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
						{Type: at2.Name, SrcRef: corev1.LocalObjectReference{Name: "src-2"}, DstRef: corev1.LocalObjectReference{Name: "dst-2"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(2))

			wf := &wfv1alpha1.Workflow{}
			Eventually(func() error {
				return k8sClient.Get(ctx, namespacedName(awList.Items[0].Namespace, awList.Items[0].Name), wf)
			}).Should(Succeed())

			// NOTE: Argo Workflows does not support the status resource atm:
			// https://github.com/argoproj/argo-workflows/issues/11082
			wf.Status.Phase = wfv1alpha1.WorkflowSucceeded
			Expect(k8sClient.Update(ctx, wf)).To(Succeed())

			// Eventually the succeeded artifact workflow should be gone
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Check that the completion time is set in the order status
			Eventually(func() metav1.Time {
				_ = k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				awStatus := order.Status.ArtifactWorkflows[slices.Collect(maps.Keys(order.Status.ArtifactWorkflows))[0]]

				return awStatus.CompletionTime
			}).ShouldNot(BeZero())
		})

		It("should keep artifact workflows when order is completed successfully and TTL is set", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			customAt := createClusterArtifactType(ctx, arcv1alpha1.ArtifactTypeSpec{
				TTLAfterFinished: &metav1.Duration{Duration: 2 * time.Second},
			})

			order := &arcv1alpha1.Order{
				Name:      "test-order-cleanup-on-completion",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: customAt.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Check that TTL is set
			Expect(awList.Items[0].Spec.TTLAfterFinished).To(Equal(customAt.Spec.TTLAfterFinished))

			wf := &wfv1alpha1.Workflow{}
			Eventually(func() error {
				return k8sClient.Get(ctx, namespacedName(awList.Items[0].Namespace, awList.Items[0].Name), wf)
			}).Should(Succeed())

			// NOTE: Argo Workflows does not support the status resource atm:
			// https://github.com/argoproj/argo-workflows/issues/11082
			wf.Status.Phase = wfv1alpha1.WorkflowSucceeded
			Expect(k8sClient.Update(ctx, wf)).To(Succeed())

			// Check that the completion time is set in the order status
			Eventually(func() metav1.Time {
				_ = k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				awStatus := order.Status.ArtifactWorkflows[slices.Collect(maps.Keys(order.Status.ArtifactWorkflows))[0]]

				return awStatus.CompletionTime
			}).ShouldNot(BeZero())

			// Eventually the workflow should be kept due to TTL
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Eventually the succeeded artifact workflow should be gone
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should keep artifact workflows when order is failed and TTL is set", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			customAt := createClusterArtifactType(ctx, arcv1alpha1.ArtifactTypeSpec{
				TTLAfterFailed: &metav1.Duration{Duration: 2 * time.Second},
			})

			order := &arcv1alpha1.Order{
				Name:      "test-order-cleanup-on-completion",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: customAt.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Check that TTL is set
			Expect(awList.Items[0].Spec.TTLAfterFailed).To(Equal(customAt.Spec.TTLAfterFailed))

			wf := &wfv1alpha1.Workflow{}
			Eventually(func() error {
				return k8sClient.Get(ctx, namespacedName(awList.Items[0].Namespace, awList.Items[0].Name), wf)
			}).Should(Succeed())

			// NOTE: Argo Workflows does not support the status resource atm:
			// https://github.com/argoproj/argo-workflows/issues/11082
			wf.Status.Phase = wfv1alpha1.WorkflowError
			Expect(k8sClient.Update(ctx, wf)).To(Succeed())

			// Check that the failure time is set in the order status
			Eventually(func() metav1.Time {
				_ = k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				awStatus := order.Status.ArtifactWorkflows[slices.Collect(maps.Keys(order.Status.ArtifactWorkflows))[0]]

				return awStatus.FailureTime
			}).ShouldNot(BeZero())

			// Eventually the workflow should be kept due to TTL
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))

			// Eventually the succeeded artifact workflow should be gone
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should create a new artifact workflow and update status when an artifact is added", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			order := &arcv1alpha1.Order{
				Name:      "test-order-add-artifact",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))
			// Add a new artifact with retry on conflict
			Eventually(func() error {
				if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
					return err
				}
				order.Spec.Artifacts = append(order.Spec.Artifacts, arcv1alpha1.OrderArtifact{
					Type:   at2.Name,
					SrcRef: corev1.LocalObjectReference{Name: "src-2"},
					DstRef: corev1.LocalObjectReference{Name: "dst-2"},
				})

				return k8sClient.Update(ctx, order)
			}).Should(Succeed())
			// Eventually two artifact workflows should exist
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(2))
			// Status should be updated
			Eventually(func() int {
				_ = k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				return len(order.Status.ArtifactWorkflows)
			}).Should(Equal(2))
		})

		It("should delete an artifact workflow and update status when an artifact is removed", func() {
			createEndpoints("src-1", "dst-1", "src-2", "dst-2")
			order := &arcv1alpha1.Order{
				Name:      "test-order-remove-artifact",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{Type: at1.Name, SrcRef: corev1.LocalObjectReference{Name: "src-1"}, DstRef: corev1.LocalObjectReference{Name: "dst-1"}},
						{Type: at2.Name, SrcRef: corev1.LocalObjectReference{Name: "src-2"}, DstRef: corev1.LocalObjectReference{Name: "dst-2"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(2))
			// Remove one artifact with retry on conflict
			Eventually(func() error {
				if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
					return err
				}
				order.Spec.Artifacts = order.Spec.Artifacts[:1]

				return k8sClient.Update(ctx, order)
			}).Should(Succeed())
			// Eventually only one artifact workflow should exist
			Eventually(func() int {
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				return len(awList.Items)
			}).Should(Equal(1))
			// Status should be updated
			Eventually(func() int {
				_ = k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)
				return len(order.Status.ArtifactWorkflows)
			}).Should(Equal(1))
		})

		It("should work with endpoints without a secret", func() {
			endpoint := arcv1alpha1.Endpoint{
				Name:      "no-secret",
				Namespace: ns.Name,
				Spec: arcv1alpha1.EndpointSpec{
					Type:      "no-secret",
					RemoteURL: "no-secret",
					Usage:     arcv1alpha1.EndpointUsageAll,
				},
			}
			Expect(k8sClient.Create(ctx, &endpoint)).To(Succeed())

			// Create order using the no-secret endpoint as src and dst for artifacts
			order := &arcv1alpha1.Order{
				Name:      "test-order-no-secret",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "no-secret"},
							DstRef: corev1.LocalObjectReference{Name: "no-secret"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(1))
			aw := awList.Items[0]
			Expect(aw.Spec.WorkflowTemplateRef.Name).To(Equal(at1.Spec.WorkflowTemplateRef.Name))
			Expect(aw.Spec.SrcSecretRef.Name).To(Equal(""))
			Expect(aw.Spec.DstSecretRef.Name).To(Equal(""))
			Expect(aw.Spec.Parameters).To(ConsistOf([]arcv1alpha1.ArtifactWorkflowParameter{
				{
					Name:  "srcType",
					Value: "no-secret",
				},
				{
					Name:  "srcRemoteURL",
					Value: "no-secret",
				},
				{
					Name:  "dstType",
					Value: "no-secret",
				},
				{
					Name:  "dstRemoteURL",
					Value: "no-secret",
				},
				{
					Name:  "srcSecret",
					Value: "false",
				},
				{
					Name:  "dstSecret",
					Value: "false",
				},
				{
					Name:  "specKey",
					Value: "value",
				},
				{
					Name:  "cron",
					Value: "false",
				},
				{ // Added by ArtifactType
					Name:  atValue,
					Value: atValue,
				},
			}))
		})

		It("should update the artifact status if the workflow is updated", func() {
			createEndpoints("src-1", "dst-1")
			// Create test Order with a single artifact, no defaults
			order := &arcv1alpha1.Order{
				Name:      "test-order-status-updates",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-1"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(1))

			aw := &awList.Items[0]

			wf := &wfv1alpha1.Workflow{}
			Eventually(func() error {
				return k8sClient.Get(ctx, namespacedName(aw.Namespace, aw.Name), wf)
			}).Should(Succeed())

			// NOTE: Argo Workflows does not support the status resource atm:
			// https://github.com/argoproj/argo-workflows/issues/11082
			wf.Status.Phase = wfv1alpha1.WorkflowRunning
			Expect(k8sClient.Update(ctx, wf)).To(Succeed())

			Eventually(func() arcv1alpha1.WorkflowPhase {
				Expect(k8sClient.Get(ctx, namespacedName(aw.Namespace, aw.Name), aw)).To(Succeed())
				return aw.Status.Phase
			}).To(Equal(arcv1alpha1.WorkflowRunning))

			Eventually(func() arcv1alpha1.WorkflowPhase {
				Expect(k8sClient.Get(ctx, namespacedName(order.Namespace, order.Name), order)).To(Succeed())
				shas := slices.Collect(maps.Keys(order.Status.ArtifactWorkflows))
				Expect(shas).To(HaveLen(1))

				return order.Status.ArtifactWorkflows[shas[0]].Phase
			}).To(Equal(arcv1alpha1.WorkflowRunning))
		})

		It("should validate rules of referenced ArtifactType before creating an artifact workflow", func() {
			srcEp := createEndpoint("src-1", "disallowed-src-type")
			dstEp := createEndpoint("dst-1", "disallowed-dst-type")
			customAt := createClusterArtifactType(ctx, arcv1alpha1.ArtifactTypeSpec{
				Rules: arcv1alpha1.ArtifactTypeRules{
					SrcTypes: []string{"allowed-src-type"},
					DstTypes: []string{"allowed-dst-type"},
				},
			})

			// Create test Order with an artifact referencing an ArtifactType with validation rules
			order := &arcv1alpha1.Order{
				Name:      "test-order-artifacttype-validation",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   customAt.Name,
							SrcRef: corev1.LocalObjectReference{Name: srcEp.Name},                  // src type does not match allowed-src-type
							DstRef: corev1.LocalObjectReference{Name: dstEp.Name},                  // dst type does not match allowed-dst-type
							Spec:   runtime.RawExtension{Raw: []byte(`{"validKey":"validValue"}`)}, // valid spec
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that the order status contains appropriate error messages
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("Failed to compute desired artifact workflow for artifact index 0: artifact validation failed: source endpoint type 'disallowed-src-type' is not allowed by ArtifactType rules"))

			// Verify that no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should fail when source endpoint has incompatible usage (PushOnly)", func() {
			// Create endpoint with PushOnly usage (cannot be used as source)
			secret := corev1.Secret{
				Name:       "push-only-secret",
				Namespace:  ns.Name,
				StringData: map[string]string{"key": "value"},
			}
			Expect(k8sClient.Create(ctx, &secret)).To(Succeed())

			pushOnlyEndpoint := arcv1alpha1.Endpoint{
				Name:      "push-only-endpoint",
				Namespace: ns.Name,
				Spec: arcv1alpha1.EndpointSpec{
					Type:      "oci",
					RemoteURL: "https://push-only.example.com",
					SecretRef: corev1.LocalObjectReference{Name: "push-only-secret"},
					Usage:     arcv1alpha1.EndpointUsagePushOnly,
				},
			}
			Expect(k8sClient.Create(ctx, &pushOnlyEndpoint)).To(Succeed())

			// Create a valid destination endpoint
			createEndpoints("valid-dst")

			// Create order using push-only endpoint as source
			order := &arcv1alpha1.Order{
				Name:      "test-order-push-only-src",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "push-only-endpoint"},
							DstRef: corev1.LocalObjectReference{Name: "valid-dst"},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that order status contains error message about incompatible usage
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("is not compatible with source usage"))

			// Verify no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should fail when destination endpoint has incompatible usage (PullOnly)", func() {
			// Create endpoint with PullOnly usage (cannot be used as destination)
			secret := corev1.Secret{
				Name:       "pull-only-secret",
				Namespace:  ns.Name,
				StringData: map[string]string{"key": "value"},
			}
			Expect(k8sClient.Create(ctx, &secret)).To(Succeed())

			pullOnlyEndpoint := arcv1alpha1.Endpoint{
				Name:      "pull-only-endpoint",
				Namespace: ns.Name,
				Spec: arcv1alpha1.EndpointSpec{
					Type:      "oci",
					RemoteURL: "https://pull-only.example.com",
					SecretRef: corev1.LocalObjectReference{Name: "pull-only-secret"},
					Usage:     arcv1alpha1.EndpointUsagePullOnly,
				},
			}
			Expect(k8sClient.Create(ctx, &pullOnlyEndpoint)).To(Succeed())

			// Create a valid source endpoint
			createEndpoints("valid-src")

			// Create order using pull-only endpoint as destination
			order := &arcv1alpha1.Order{
				Name:      "test-order-pull-only-dst",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "valid-src"},
							DstRef: corev1.LocalObjectReference{Name: "pull-only-endpoint"},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that order status contains error message about incompatible usage
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("is not compatible with destination usage"))

			// Verify no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should fail when artifact type does not exist", func() {
			// A missing ArtifactType/ClusterArtifactType is the one failure in
			// computeDesiredAW with no Event of its own, so ComputationFailed,
			// the reason its only Event carries, is what it counts under. Every
			// other failure there counts under its own reason and is not
			// counted a second time by the caller.
			errLabels := map[string]string{"controller": ControllerOrder, "reason": ReasonComputationFailed}
			before := counterValue("arc_reconcile_errors_total", errLabels)

			createEndpoints("src-nonexistent", "dst-nonexistent")

			// Create order referencing a non-existent artifact type
			order := &arcv1alpha1.Order{
				Name:      "test-order-nonexistent-type",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   "nonexistent-artifact-type",
							SrcRef: corev1.LocalObjectReference{Name: "src-nonexistent"},
							DstRef: corev1.LocalObjectReference{Name: "dst-nonexistent"},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that order status contains error message about missing artifact type
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("failed to fetch ArtifactType or ClusterArtifactType"))

			// Verify the reconcile error was counted under the matching reason
			Eventually(func() float64 {
				return counterValue("arc_reconcile_errors_total", errLabels) - before
			}).Should(BeNumerically(">=", 1.0))

			// Verify no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should fail when source endpoint does not exist", func() {
			errLabels := map[string]string{"controller": ControllerOrder, "reason": ReasonInvalidEndpoint}
			before := counterValue("arc_reconcile_errors_total", errLabels)

			createEndpoints("dst-only")

			// Create order referencing a non-existent source endpoint
			order := &arcv1alpha1.Order{
				Name:      "test-order-nonexistent-src",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "nonexistent-src"},
							DstRef: corev1.LocalObjectReference{Name: "dst-only"},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that order status contains error message about missing endpoint
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("failed to fetch endpoint for source"))

			// Verify the reconcile error was counted under the matching reason
			Eventually(func() float64 {
				return counterValue("arc_reconcile_errors_total", errLabels) - before
			}).Should(BeNumerically(">=", 1.0))

			// Verify no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should fail when destination endpoint does not exist", func() {
			createEndpoints("src-only")

			// Create order referencing a non-existent destination endpoint
			order := &arcv1alpha1.Order{
				Name:      "test-order-nonexistent-dst",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-only"},
							DstRef: corev1.LocalObjectReference{Name: "nonexistent-dst"},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify that order status contains error message about missing endpoint
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
				return order.Status.Message
			}).Should(ContainSubstring("failed to fetch endpoint for destination"))

			// Verify no artifact workflows were created
			Consistently(func() int {
				awList := &arcv1alpha1.ArtifactWorkflowList{}
				_ = k8sClient.List(ctx, awList, client.InNamespace(ns.Name))

				return len(awList.Items)
			}).Should(Equal(0))
		})

		It("should work with namespaced artifact type", func() {
			at := &arcv1alpha1.ArtifactType{
				GenerateName: "at-",
				Namespace:    ns.Name,
				Spec: arcv1alpha1.ArtifactTypeSpec{
					WorkflowTemplateRef: arcv1alpha1.ArtifactTypeTemplateRef{
						Name: atValue,
					},
				},
			}
			Expect(k8sClient.Create(ctx, at)).To(Succeed())

			createEndpoints("src-1", "dst-1")
			// Create test Order with a single artifact, no defaults
			order := &arcv1alpha1.Order{
				Name:      "test-order-no-defaults",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-1"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflows were created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(1))
		})

		DescribeTable("should force once for the force reconcile annotation", func(name string, offset time.Duration) {
			createEndpoints("src-1", "dst-1")
			// Create test Order with a single artifact
			order := &arcv1alpha1.Order{
				Name:      name,
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type:   at1.Name,
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-1"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflow was created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(1))

			// Verify that the artifact workflow is re-created (i.e., a new one with a different UID)
			var originalUID string
			Eventually(func() string {
				Expect(k8sClient.Get(ctx, namespacedName(awList.Items[0].Namespace, awList.Items[0].Name), &awList.Items[0])).To(Succeed())
				originalUID = string(awList.Items[0].UID)

				return originalUID
			}).ShouldNot(BeEmpty())

			// Annotate order to force reconcile
			forceAt := fmt.Sprintf("%v", time.Now().Add(offset).Unix())
			Eventually(func() error {
				if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
					return err
				}
				if order.Annotations == nil {
					order.Annotations = map[string]string{}
				}
				order.Annotations[AnnotationForceAt] = forceAt

				return k8sClient.Update(ctx, order)
			}).Should(Succeed())

			// Verify that a new ArtifactWorkflow has been created
			awUID := func() string {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil || len(awList.Items) != 1 {
					return ""
				}

				return string(awList.Items[0].UID)
			}
			Eventually(awUID).ShouldNot(Or(Equal(originalUID), BeEmpty()))

			// Verify that it settles: the forced ArtifactWorkflow is kept
			forcedUID := awUID()
			Consistently(awUID).Should(Equal(forcedUID))
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(order), order)).To(Succeed())
			Expect(fmt.Sprintf("%v", order.Status.LastForceAt.Unix())).To(Equal(forceAt))
		},
			Entry("dated now", "test-order-force-now", time.Duration(0)),
			Entry("dated in the future", "test-order-force-future", time.Hour),
		)

		It("should work with valid cron expression", Label("cron"), func() {
			createEndpoints("src-1", "dst-1")
			// Create test Order with a single artifact
			order := &arcv1alpha1.Order{
				Name:      "test-order-force-reconcile",
				Namespace: ns.Name,
				Spec: arcv1alpha1.OrderSpec{
					Artifacts: []arcv1alpha1.OrderArtifact{
						{
							Type: at1.Name,
							Cron: &arcv1alpha1.Cron{
								Schedules: []string{
									"5 4 * * *",
								},
							},
							SrcRef: corev1.LocalObjectReference{Name: "src-1"},
							DstRef: corev1.LocalObjectReference{Name: "dst-1"},
							Spec:   runtime.RawExtension{Raw: []byte(`{"key":"value-1"}`)},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, order)).To(Succeed())

			// Verify artifact workflow was created
			awList := &arcv1alpha1.ArtifactWorkflowList{}
			Eventually(func() int {
				err := k8sClient.List(ctx, awList, client.InNamespace(ns.Name))
				if err != nil {
					return 0
				}

				return len(awList.Items)
			}).Should(Equal(1))
		})
	})
})

var _ = Describe("OrderController re-transfer contract", func() {
	var (
		ctx   context.Context
		c     client.Client
		order *arcv1alpha1.Order
		r     *OrderReconciler
	)

	reconcile := func() {
		GinkgoHelper()
		key := client.ObjectKeyFromObject(order)
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(c.Get(ctx, key, order)).To(Succeed())
	}

	BeforeEach(func() {
		ctx = context.Background()
		const namespace = "test"
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(arcv1alpha1.AddToScheme(scheme)).To(Succeed())
		Expect(wfv1alpha1.AddToScheme(scheme)).To(Succeed())

		src, dst := corev1.LocalObjectReference{Name: "src"}, corev1.LocalObjectReference{Name: "dst"}
		order = &arcv1alpha1.Order{
			Name:       "transfer",
			Namespace:  namespace,
			UID:        "order",
			Finalizers: []string{orderFinalizer},
			Spec: arcv1alpha1.OrderSpec{
				Defaults: arcv1alpha1.OrderDefaults{SrcRef: src, DstRef: dst},
				Artifacts: []arcv1alpha1.OrderArtifact{
					{Type: "oci-v1", Spec: runtime.RawExtension{Raw: []byte(`{"image":"first"}`)}},
					{Type: "oci-local", SrcRef: src, DstRef: dst, Cron: &arcv1alpha1.Cron{Schedules: []string{"@weekly"}}},
				},
			},
		}
		endpoint := func(name string) *arcv1alpha1.Endpoint {
			return &arcv1alpha1.Endpoint{
				Name: name, Namespace: namespace,
				Spec: arcv1alpha1.EndpointSpec{
					Type: "oci", Usage: arcv1alpha1.EndpointUsageAll, RemoteURL: "https://" + name + ".example.test",
					SecretRef: corev1.LocalObjectReference{Name: "credentials"},
				},
			}
		}
		typeSpec := arcv1alpha1.ArtifactTypeSpec{
			WorkflowTemplateRef: arcv1alpha1.ArtifactTypeTemplateRef{Name: "workflow", ClusterScope: true},
		}
		c = fake.NewClientBuilder().WithScheme(scheme).
			WithStatusSubresource(&arcv1alpha1.Order{}, &arcv1alpha1.ArtifactWorkflow{}).
			WithObjects(order, endpoint(src.Name), endpoint(dst.Name), endpoint("other"),
				&corev1.Secret{Name: "credentials", Namespace: namespace, Data: map[string][]byte{"password": []byte("original")}},
				&arcv1alpha1.ClusterArtifactType{Name: "oci-v1", Spec: typeSpec},
				&arcv1alpha1.ClusterArtifactType{Name: "oci-v2", Spec: typeSpec},
				&arcv1alpha1.ArtifactType{Name: "oci-local", Namespace: namespace, Spec: typeSpec},
				&wfv1alpha1.ClusterWorkflowTemplate{Name: "workflow"},
			).Build()
		r = &OrderReconciler{Client: c, Scheme: scheme, Recorder: events.NewFakeRecorder(32)}
	})

	workflowNames := func() map[string]string {
		GinkgoHelper()
		var workflows arcv1alpha1.ArtifactWorkflowList
		Expect(c.List(ctx, &workflows, client.InNamespace(order.Namespace))).To(Succeed())
		Expect(workflows.Items).To(HaveLen(2))
		names := make(map[string]string, len(workflows.Items))
		for _, workflow := range workflows.Items {
			names[workflow.Labels[arcv1alpha1.LabelArtifactType]] = workflow.Name
		}

		return names
	}

	DescribeTable("should rerun only artifacts whose effective inputs changed",
		func(change func(*arcv1alpha1.OrderSpec), rerun bool) {
			reconcile()
			before := workflowNames()
			change(&order.Spec)
			Expect(c.Update(ctx, order)).To(Succeed())
			reconcile()

			after := workflowNames()
			if rerun {
				Expect(after).To(HaveKeyWithValue("oci-local", before["oci-local"]))
				Expect(after[order.Spec.Artifacts[0].Type]).NotTo(Or(BeEmpty(), Equal(before["oci-v1"])))
			} else {
				Expect(after).To(Equal(before))
			}
		},
		Entry("type name", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].Type = "oci-v2"
		}, true),
		Entry("workflow parameters", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].Spec.Raw = []byte(`{"image":"updated"}`)
		}, true),
		Entry("artifact source", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].SrcRef.Name = "other"
		}, true),
		Entry("artifact destination", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].DstRef.Name = "other"
		}, true),
		Entry("default source", func(spec *arcv1alpha1.OrderSpec) {
			spec.Defaults.SrcRef.Name = "other"
		}, true),
		Entry("default destination", func(spec *arcv1alpha1.OrderSpec) {
			spec.Defaults.DstRef.Name = "other"
		}, true),
		Entry("artifact cron", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].Cron = &arcv1alpha1.Cron{Schedules: []string{"@daily"}}
		}, true),
		Entry("default cron", func(spec *arcv1alpha1.OrderSpec) {
			spec.Defaults.Cron = &arcv1alpha1.Cron{Schedules: []string{"@daily"}}
		}, true),
		Entry("equivalent overrides", func(spec *arcv1alpha1.OrderSpec) {
			spec.Artifacts[0].SrcRef = spec.Defaults.SrcRef
			spec.Artifacts[0].DstRef = spec.Defaults.DstRef
		}, false),
		Entry("Order TTL", func(spec *arcv1alpha1.OrderSpec) {
			spec.TTL = &metav1.Duration{}
		}, false),
	)

	It("should update status without rerunning reordered artifacts", func() {
		reconcile()
		before := workflowNames()
		artifacts := order.Spec.Artifacts
		artifacts[0], artifacts[1] = artifacts[1], artifacts[0]
		Expect(c.Update(ctx, order)).To(Succeed())
		reconcile()

		Expect(workflowNames()).To(Equal(before))
		Expect(order.Status.ArtifactWorkflows).To(HaveLen(2))
		for hash, status := range order.Status.ArtifactWorkflows {
			Expect(status.ArtifactIndex).To(BeElementOf(0, 1))
			Expect(awName(order, hash)).To(Equal(before[order.Spec.Artifacts[status.ArtifactIndex].Type]))
		}
	})

	It("should ignore 3rd party resource updates until forced", func() {
		reconcile()
		// Complete the one-shot artifact and let ARC clean up its workflow.
		var finished arcv1alpha1.ArtifactWorkflow
		for hash, status := range order.Status.ArtifactWorkflows {
			if status.ArtifactIndex == 0 {
				Expect(c.Get(ctx, namespacedName(order.Namespace, awName(order, hash)), &finished)).To(Succeed())
				break
			}
		}
		finished.Status.Phase = arcv1alpha1.WorkflowSucceeded
		Expect(c.Status().Update(ctx, &finished)).To(Succeed())
		reconcile()
		reconcile()
		Expect(apierrors.IsNotFound(c.Get(ctx, client.ObjectKeyFromObject(&finished), &finished))).To(BeTrue())
		before := order.Status.ArtifactWorkflows

		dst := &arcv1alpha1.Endpoint{}
		Expect(c.Get(ctx, namespacedName(order.Namespace, "dst"), dst)).To(Succeed())
		dst.Spec.RemoteURL = "https://new.example.test"
		dst.Generation++
		Expect(c.Update(ctx, dst)).To(Succeed())

		secret := &corev1.Secret{}
		Expect(c.Get(ctx, namespacedName(order.Namespace, "credentials"), secret)).To(Succeed())
		secret.Data["password"] = []byte("rotated")
		Expect(c.Update(ctx, secret)).To(Succeed())

		clusterType := &arcv1alpha1.ClusterArtifactType{}
		Expect(c.Get(ctx, namespacedName("", "oci-v1"), clusterType)).To(Succeed())
		clusterType.Labels = map[string]string{"owner": "platform"}
		Expect(c.Update(ctx, clusterType)).To(Succeed())

		localType := &arcv1alpha1.ArtifactType{}
		Expect(c.Get(ctx, namespacedName(order.Namespace, "oci-local"), localType)).To(Succeed())
		localType.Labels = map[string]string{"owner": "platform"}
		Expect(c.Update(ctx, localType)).To(Succeed())

		template := &wfv1alpha1.ClusterWorkflowTemplate{}
		Expect(c.Get(ctx, namespacedName("", "workflow"), template)).To(Succeed())
		template.Spec.Entrypoint = "new-entrypoint"
		Expect(c.Update(ctx, template)).To(Succeed())

		order.Labels = map[string]string{"owner": "platform"}
		Expect(c.Update(ctx, order)).To(Succeed())
		reconcile()
		Expect(order.Status.ArtifactWorkflows).To(Equal(before))
		Expect(apierrors.IsNotFound(c.Get(ctx, client.ObjectKeyFromObject(&finished), &finished))).To(BeTrue())

		order.Annotations = map[string]string{AnnotationForceAt: "1700000000"}
		Expect(c.Update(ctx, order)).To(Succeed())
		reconcile()
		reconcile()
		forced := order.Status.ArtifactWorkflows
		Expect(forced).To(HaveLen(2))
		for hash := range forced {
			Expect(before).NotTo(HaveKey(hash))
			var workflow arcv1alpha1.ArtifactWorkflow
			Expect(c.Get(ctx, namespacedName(order.Namespace, awName(order, hash)), &workflow)).To(Succeed())
			Expect(workflow.Spec.Parameters).To(ContainElement(arcv1alpha1.ArtifactWorkflowParameter{
				Name: "dstRemoteURL", Value: dst.Spec.RemoteURL,
			}))
		}
		reconcile()
		Expect(order.Status.ArtifactWorkflows).To(Equal(forced))
	})
})

var _ = Describe("Reconcile error reasons", func() {
	It("should use the same strings as the events", func() {
		Expect(ReasonInvalidEndpoint).To(Equal("InvalidEndpoint"))
		Expect(ReasonInvalidArtifactType).To(Equal("InvalidArtifactType"))
		Expect(ReasonInvalidSecret).To(Equal("InvalidSecret"))
		Expect(ReasonComputationFailed).To(Equal("ComputationFailed"))
		Expect(ReasonHydrationFailed).To(Equal("HydrationFailed"))
		Expect(ReasonCreationFailed).To(Equal("CreationFailed"))
		Expect(ReasonDeletionFailed).To(Equal("DeletionFailed"))
		Expect(ReasonInvalid).To(Equal("Invalid"))
	})
})
