package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
)

// workloadIdentity is the ConfigMap in the new cluster from which workloads
// read the cluster's OIDC issuer URL. It is composed from the start: until the
// cluster's kubeconfig is there, the provider fails and retries.
type workloadIdentity struct{ noValidate }

func (workloadIdentity) Build(in *input) (built, error) {
	configMap := map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]any{
			"name":      in.id + "-workloadidentity-settings",
			"namespace": "default", // of the new cluster
		},
	}
	// Without the URL the key data is left out, not empty: provider-kubernetes
	// can't observe a ConfigMap that it applied with empty data, so it would
	// never write the URL either.
	if url, _ := in.oidcIssuerURL(); url != "" {
		configMap["data"] = map[string]any{"oidc_url": url}
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyWorkloadIdentitySettings: &kubernetesv1alpha1.Object{
			APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
			Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
			Spec: &kubernetesv1alpha1.ObjectSpec{
				// Never Delete: the ConfigMap goes with the cluster.
				ManagementPolicies: &[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{"Create", "Observe", "Update", "LateInitialize"},
				ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
					Kind: ptr.To("ProviderConfig"),
					Name: ptr.To(in.clusterProviderConfigName()),
				},
				ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &configMap},
				Watch:       ptr.To(false),
			},
		},
	})
	return built{resources: resources}, err
}
