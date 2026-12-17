/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	bsutil "sigs.k8s.io/cluster-api/bootstrap/util"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	bootstrapv1 "github.com/k3s-io/cluster-api-k3s/bootstrap/api/v1beta2"
)

func newTestScope(controlPlane bool) *Scope {
	labels := map[string]interface{}{clusterv1beta1.ClusterNameLabel: "cluster"}
	if controlPlane {
		labels[clusterv1beta1.MachineControlPlaneLabel] = ""
	}
	owner := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": clusterv1beta1.GroupVersion.String(),
		"kind":       "Machine",
		"metadata": map[string]interface{}{
			"name":      "machine",
			"namespace": metav1.NamespaceDefault,
			"labels":    labels,
		},
		"spec": map[string]interface{}{
			"clusterName": "cluster",
			"version":     "v1.33.5+k3s1",
		},
	}}

	return &Scope{
		Logger: logr.Discard(),
		Config: &bootstrapv1.KThreesConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "config", Namespace: metav1.NamespaceDefault},
		},
		ConfigOwner: &bsutil.ConfigOwner{Unstructured: owner},
		Cluster: &clusterv1.Cluster{
			ObjectMeta: metav1.ObjectMeta{Name: "cluster", Namespace: metav1.NamespaceDefault},
			Spec: clusterv1.ClusterSpec{
				ControlPlaneEndpoint: clusterv1.APIEndpoint{Host: "10.0.0.1", Port: 6443},
			},
		},
	}
}

func TestJoinSetsCertificatesAvailableV1Beta2Condition(t *testing.T) {
	for _, controlPlane := range []bool{false, true} {
		name := "worker"
		if controlPlane {
			name = "control plane"
		}
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)

			// The token Secret doesn't exist, so generating the bootstrap data fails after the conditions are set.
			r := &KThreesConfigReconciler{Client: fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).Build()}
			scope := newTestScope(controlPlane)

			var err error
			if controlPlane {
				err = r.joinControlplane(context.Background(), scope)
			} else {
				err = r.joinWorker(context.Background(), scope)
			}
			g.Expect(err).To(HaveOccurred())

			// A join doesn't need certificates, so CertificatesAvailable is True and Ready is not left Unknown
			// waiting for a condition that the join path never reports.
			g.Expect(v1beta2conditions.IsTrue(scope.Config, bootstrapv1.KThreesConfigCertificatesAvailableV1Beta2Condition)).To(BeTrue())
			g.Expect(v1beta2conditions.IsFalse(scope.Config, bootstrapv1.KThreesConfigDataSecretAvailableV1Beta2Condition)).To(BeTrue())
		})
	}
}

func TestHandleClusterNotInitializedUpdatesDataSecretAvailableMessage(t *testing.T) {
	g := NewWithT(t)

	r := &KThreesConfigReconciler{}
	scope := newTestScope(false)
	// Set by an earlier reconcile while the Cluster infrastructure was not provisioned yet.
	v1beta2conditions.Set(scope.Config, metav1.Condition{
		Type:    bootstrapv1.KThreesConfigDataSecretAvailableV1Beta2Condition,
		Status:  metav1.ConditionFalse,
		Reason:  bootstrapv1.KThreesConfigDataSecretNotAvailableV1Beta2Reason,
		Message: "Waiting for Cluster status.initialization.infrastructureProvisioned to be true",
	})
	before := v1beta2conditions.Get(scope.Config, bootstrapv1.KThreesConfigDataSecretAvailableV1Beta2Condition).LastTransitionTime

	_, err := r.handleClusterNotInitialized(context.Background(), scope)
	g.Expect(err).ToNot(HaveOccurred())

	c := v1beta2conditions.Get(scope.Config, bootstrapv1.KThreesConfigDataSecretAvailableV1Beta2Condition)
	g.Expect(c).ToNot(BeNil())
	g.Expect(c.Status).To(Equal(metav1.ConditionFalse))
	g.Expect(c.Message).To(Equal("Waiting for Cluster control plane to be initialized"))
	// The status didn't change, so the transition time is kept.
	g.Expect(c.LastTransitionTime).To(Equal(before))
}
