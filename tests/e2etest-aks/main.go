// Package main generates the E2ETest for an AKS cluster in a Network of its own: apply both, wait for Ready, delete
// everything. The default activation policy is narrowed to the Network's types, so the AKS becomes Ready only if the
// package activates every managed resource type it composes itself. The ProviderConfig authenticates by workload identity
// federation; the output holds no secret.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

const (
	testName = "e2etest-aks-azure"
	// id is the name and the spec.parameters.id of both XRs. The names of the Azure resources derive from it, and the
	// cluster finds its resource group and subnet by it.
	id        = "configuration-azure-aks"
	namespace = "default"
	region    = "westus"
)

func main() {
	out, err := yaml.Marshal(map[string]any{"items": []metav1alpha1.E2ETest{e2eTest()}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func e2eTest() metav1alpha1.E2ETest {
	initResources := []metav1alpha1.E2ETestSpecInitResourcesItem{networkActivationPolicy()}
	manifests := []metav1alpha1.E2ETestSpecManifestsItem{toMap(aks()), toMap(network())}
	extraResources := []metav1alpha1.E2ETestSpecExtraResourcesItem{toMap(providerConfig())}
	return metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(testName)},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone), // stay on Version
				},
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				Version: ptr.To("2.5.0-up.2"),
			},
			DefaultConditions:     &[]string{"Ready"},
			InitResources:         &initResources,
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SkipDelete:            ptr.To(false),
			SetupTimeoutSeconds:   ptr.To(600),
			TimeoutSeconds:        ptr.To(3600),
			CleanupTimeoutSeconds: ptr.To(600),
		},
	}
}

// networkActivationPolicy replaces the control plane's default policy, which activates every type, by one that activates
// only what the Network composes: the release of configuration-azure-network this package depends on ships no policy.
func networkActivationPolicy() map[string]any {
	return map[string]any{
		"apiVersion": "apiextensions.crossplane.io/v1alpha1",
		"kind":       "ManagedResourceActivationPolicy",
		"metadata":   map[string]any{"name": "default"},
		"spec": map[string]any{"activate": []any{
			"resourcegroups.azure.m.upbound.io",
			"subnets.network.azure.m.upbound.io",
			"virtualnetworks.network.azure.m.upbound.io",
		}},
	}
}

func aks() platformazurev1alpha1.AKS {
	return platformazurev1alpha1.AKS{
		APIVersion: ptr.To(platformazurev1alpha1.AKSApiVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.AKSKindAKS),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(id), Namespace: ptr.To(namespace)},
		Spec: &platformazurev1alpha1.AKSSpec{
			Parameters: &platformazurev1alpha1.AKSSpecParameters{
				ID:                 ptr.To(id),
				Region:             ptr.To(region),
				Version:            ptr.To(platformazurev1alpha1.AKSSpecParametersVersion134),
				ManagementPolicies: &[]platformazurev1alpha1.AKSSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To("default"),
				Nodes: &platformazurev1alpha1.AKSSpecParametersNodes{
					Count:        ptr.To(1),
					InstanceType: ptr.To("Standard_B2s"),
				},
			},
		},
	}
}

func network() platformazurev1alpha1.Network {
	return platformazurev1alpha1.Network{
		APIVersion: ptr.To(platformazurev1alpha1.NetworkAPIVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(id), Namespace: ptr.To(namespace)},
		Spec: &platformazurev1alpha1.NetworkSpec{
			Parameters: &platformazurev1alpha1.NetworkSpecParameters{
				ID:                 ptr.To(id),
				Region:             ptr.To(region),
				AddressRange:       ptr.To("10.1.0.0/16"),
				GeneralSubnetRange: ptr.To("10.1.1.0/24"),
				ManagementPolicies: &[]platformazurev1alpha1.NetworkSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}
}

// providerConfig is the one the composed Azure resources refer to, in the namespace of the XRs.
func providerConfig() azurev1beta1.ProviderConfig {
	return azurev1beta1.ProviderConfig{
		APIVersion: ptr.To(azurev1beta1.ProviderConfigAPIVersionazureMUpboundIoV1Beta1),
		Kind:       ptr.To(azurev1beta1.ProviderConfigKindProviderConfig),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("default"), Namespace: ptr.To(namespace)},
		Spec: &azurev1beta1.ProviderConfigSpec{
			Credentials: &azurev1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(azurev1beta1.ProviderConfigSpecCredentialsSourceUpbound),
			},
			ClientID:       ptr.To("bcf40abd-283c-494b-b186-03d6c864be51"),
			TenantID:       ptr.To("b9925bc4-8383-4c37-b9d2-fa456d1bb1c7"),
			SubscriptionID: ptr.To("038f2b7c-3265-43b8-8624-c9ad5da610a8"),
		},
	}
}

func toMap(model any) map[string]any {
	var out map[string]any
	bs, err := json.Marshal(model)
	if err == nil {
		err = json.Unmarshal(bs, &out)
	}
	if err != nil {
		panic(fmt.Sprintf("converting %T: %v", model, err))
	}
	return out
}
