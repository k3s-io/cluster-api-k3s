//go:build e2e
// +build e2e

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

package e2e

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	bootstrapv1 "github.com/k3s-io/cluster-api-k3s/bootstrap/api/v1beta3"
	controlplanev1 "github.com/k3s-io/cluster-api-k3s/controlplane/api/v1beta3"
)

// WaitForStatusInput is the input for WaitForStatus.
type WaitForStatusInput struct {
	Client       client.Client
	ControlPlane *controlplanev1.KThreesControlPlane
}

// WaitForStatus waits for status of the KThreesControlPlane, and of the KThreesConfigs in its namespace,
// to report a healthy control plane with all replicas ready, available and up-to-date, and generated bootstrap data.
func WaitForStatus(ctx context.Context, input WaitForStatusInput, intervals ...interface{}) {
	Expect(input.Client).ToNot(BeNil(), "Invalid argument. input.Client can't be nil when calling WaitForStatus")
	Expect(input.ControlPlane).ToNot(BeNil(), "Invalid argument. input.ControlPlane can't be nil when calling WaitForStatus")

	By("Waiting for status of the KThreesControlPlane and the KThreesConfigs to report a healthy control plane")
	Eventually(func(g Gomega) {
		kcp := &controlplanev1.KThreesControlPlane{}
		g.Expect(input.Client.Get(ctx, client.ObjectKeyFromObject(input.ControlPlane), kcp)).To(Succeed())

		replicas := ptr.Deref(kcp.Spec.Replicas, 0)
		g.Expect(kcp.Status.ReadyReplicas).To(HaveValue(Equal(replicas)), "KThreesControlPlane %s: status.readyReplicas", kcp.Name)
		g.Expect(kcp.Status.AvailableReplicas).To(HaveValue(Equal(replicas)), "KThreesControlPlane %s: status.availableReplicas", kcp.Name)
		g.Expect(kcp.Status.UpToDateReplicas).To(HaveValue(Equal(replicas)), "KThreesControlPlane %s: status.upToDateReplicas", kcp.Name)

		expectConditions(g, "KThreesControlPlane "+kcp.Name, kcp.GetConditions(), map[string]metav1.ConditionStatus{
			controlplanev1.KThreesControlPlaneAvailableCondition:                     metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneInitializedCondition:                   metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneCertificatesAvailableCondition:         metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneTokenAvailableCondition:                metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneControlPlaneComponentsHealthyCondition: metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneMachinesReadyCondition:                 metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneMachinesUpToDateCondition:              metav1.ConditionTrue,
			controlplanev1.KThreesControlPlaneRollingOutCondition:                    metav1.ConditionFalse,
			controlplanev1.KThreesControlPlaneScalingUpCondition:                     metav1.ConditionFalse,
			controlplanev1.KThreesControlPlaneScalingDownCondition:                   metav1.ConditionFalse,
			controlplanev1.KThreesControlPlaneRemediatingCondition:                   metav1.ConditionFalse,
			controlplanev1.KThreesControlPlaneDeletingCondition:                      metav1.ConditionFalse,
		})

		// EtcdClusterHealthy is only required to be set: when the etcd-proxy pod is not running yet at the first check,
		// the condition can stay False until the next resync, because the KThreesControlPlane is not requeued for it.
		g.Expect(meta.FindStatusCondition(kcp.GetConditions(), controlplanev1.KThreesControlPlaneEtcdClusterHealthyCondition)).ToNot(BeNil(),
			"KThreesControlPlane %s: condition %s is not set", kcp.Name, controlplanev1.KThreesControlPlaneEtcdClusterHealthyCondition)

		configs := &bootstrapv1.KThreesConfigList{}
		g.Expect(input.Client.List(ctx, configs, client.InNamespace(kcp.Namespace))).To(Succeed())
		g.Expect(configs.Items).ToNot(BeEmpty(), "no KThreesConfigs found in namespace %s", kcp.Namespace)
		for i := range configs.Items {
			config := &configs.Items[i]
			expectConditions(g, "KThreesConfig "+config.Name, config.GetConditions(), map[string]metav1.ConditionStatus{
				bootstrapv1.KThreesConfigReadyCondition:                 metav1.ConditionTrue,
				bootstrapv1.KThreesConfigDataSecretAvailableCondition:   metav1.ConditionTrue,
				bootstrapv1.KThreesConfigCertificatesAvailableCondition: metav1.ConditionTrue,
			})
		}
	}, intervals...).Should(Succeed())
}

// expectConditions checks that each condition in want is set with the expected status.
func expectConditions(g Gomega, object string, got []metav1.Condition, want map[string]metav1.ConditionStatus) {
	for conditionType, status := range want {
		c := meta.FindStatusCondition(got, conditionType)
		g.Expect(c).ToNot(BeNil(), "%s: condition %s is not set", object, conditionType)
		g.Expect(c.Status).To(Equal(status), "%s: condition %s is %s (reason %s, message %q), expected %s",
			object, conditionType, c.Status, c.Reason, c.Message, status)
	}
}
