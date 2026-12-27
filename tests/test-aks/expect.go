package main

import (
	"encoding/json"
	"fmt"
	"maps"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	containerservicev1beta1 "dev.upbound.io/models/io/upbound/m/azure/containerservice/v1beta1"
)

const (
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"
)

// The four composed resources. An expectation holds only what it sets: an empty name or a nil spec is not compared.

func cluster(name string, spec *containerservicev1beta1.KubernetesClusterSpec) map[string]any {
	return toMap(containerservicev1beta1.KubernetesCluster{
		APIVersion: ptr.To(containerservicev1beta1.KubernetesClusterAPIVersioncontainerserviceAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(containerservicev1beta1.KubernetesClusterKindKubernetesCluster),
		Metadata:   composed("kubernetesCluster", name),
		Spec:       spec,
	})
}

func helmProviderConfig(name string, spec *helmv1beta1.ProviderConfigSpec) map[string]any {
	return toMap(helmv1beta1.ProviderConfig{
		APIVersion: ptr.To(helmv1beta1.ProviderConfigAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ProviderConfigKindProviderConfig),
		Metadata:   composed("providerConfigHelm", name),
		Spec:       spec,
	})
}

func kubernetesProviderConfig(name string, spec *kubernetesv1alpha1.ProviderConfigSpec) map[string]any {
	return toMap(kubernetesv1alpha1.ProviderConfig{
		APIVersion: ptr.To(kubernetesv1alpha1.ProviderConfigAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ProviderConfigKindProviderConfig),
		Metadata:   composed("providerConfigKubernetes", name),
		Spec:       spec,
	})
}

func workloadIdentitySettings(name string, spec *kubernetesv1alpha1.ObjectSpec) map[string]any {
	return toMap(kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata:   composed("workloadIdentitySettings", name),
		Spec:       spec,
	})
}

// composed identifies a composed resource. With another composition resource name Crossplane would replace it.
func composed(resourceName, name string) *metav1.ObjectMeta {
	metadata := &metav1.ObjectMeta{Annotations: &map[string]string{"crossplane.io/composition-resource-name": resourceName}}
	if name != "" {
		metadata.Name = ptr.To(name)
	}
	return metadata
}

// providerConfigs are the two ProviderConfigs with this name, which read the cluster's kubeconfig from a Secret.
func providerConfigs(name, secretName, secretNamespace string) []map[string]any {
	return []map[string]any{
		helmProviderConfig(name, &helmv1beta1.ProviderConfigSpec{
			Credentials: &helmv1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(helmv1beta1.ProviderConfigSpecCredentialsSourceSecret),
				SecretRef: &helmv1beta1.ProviderConfigSpecCredentialsSecretRef{
					Key: ptr.To("kubeconfig"), Name: ptr.To(secretName), Namespace: ptr.To(secretNamespace),
				},
			},
		}),
		kubernetesProviderConfig(name, &kubernetesv1alpha1.ProviderConfigSpec{
			Credentials: &kubernetesv1alpha1.ProviderConfigSpecCredentials{
				Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecCredentialsSourceSecret),
				SecretRef: &kubernetesv1alpha1.ProviderConfigSpecCredentialsSecretRef{
					Key: ptr.To("kubeconfig"), Name: ptr.To(secretName), Namespace: ptr.To(secretNamespace),
				},
			},
		}),
	}
}

func azureProviderConfig(name string) *containerservicev1beta1.KubernetesClusterSpecProviderConfigRef {
	return &containerservicev1beta1.KubernetesClusterSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To(name)}
}

func clusterProviderConfig(name string) *kubernetesv1alpha1.ObjectSpecProviderConfigRef {
	return &kubernetesv1alpha1.ObjectSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To(name)}
}

func upgradeSettings() *containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolUpgradeSettings {
	return &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolUpgradeSettings{MaxSurge: ptr.To("10%")}
}

func subnetOf(networkID string) *containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolVnetSubnetIDSelector {
	return &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolVnetSubnetIDSelector{
		MatchLabels: &map[string]string{networkIDLabel: networkID, subnetServiceTypeLabel: "general"},
	}
}

func resourceGroupOf(networkID string) *containerservicev1beta1.KubernetesClusterSpecForProviderResourceGroupNameSelector {
	return &containerservicev1beta1.KubernetesClusterSpecForProviderResourceGroupNameSelector{
		MatchLabels: &map[string]string{networkIDLabel: networkID},
	}
}

// neverDelete are the management policies of the settings: they go with the cluster.
func neverDelete() *[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem {
	return &[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{"Create", "Observe", "Update", "LateInitialize"}
}

// with adds fields to an object. A model can't hold a key in parentheses, which is an expression on the rendered
// object and how a test asserts that a field is absent.
func with(object, fields map[string]any) map[string]any {
	out := maps.Clone(object)
	for key, value := range fields {
		have, isObject := out[key].(map[string]any)
		add, addsObject := value.(map[string]any)
		if isObject && addsObject {
			value = with(have, add)
		}
		out[key] = value
	}
	return out
}

func withoutExternalName(resource map[string]any) map[string]any {
	// Not under annotations: an expression there turns off matching by annotation.
	return with(resource, map[string]any{"metadata": map[string]any{`(annotations."crossplane.io/external-name" == null)`: true}})
}

func withoutZones(kubernetesCluster map[string]any) map[string]any {
	return with(kubernetesCluster, map[string]any{"spec": map[string]any{"forProvider": map[string]any{
		"defaultNodePool": map[string]any{"(zones == null)": true},
	}}})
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
