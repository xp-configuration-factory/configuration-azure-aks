package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	containerservicev1beta1 "dev.upbound.io/models/io/upbound/m/azure/containerservice/v1beta1"
)

// The labels by which the cluster finds the resource group and the subnet of
// the Network with the same id.
const (
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"
)

// cluster is the AKS cluster with its node pool.
type cluster struct{ noValidate }

func (cluster) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{keyCluster: kubernetesCluster(in)})
	return built{resources: resources}, err
}

func kubernetesCluster(in *input) *containerservicev1beta1.KubernetesCluster {
	policies := make([]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem, len(in.managementPolicies))
	for i, m := range in.managementPolicies {
		policies[i] = containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem(m)
	}
	return &containerservicev1beta1.KubernetesCluster{
		APIVersion: ptr.To(containerservicev1beta1.KubernetesClusterAPIVersioncontainerserviceAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(containerservicev1beta1.KubernetesClusterKindKubernetesCluster),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(in.clusterName())},
		Spec: &containerservicev1beta1.KubernetesClusterSpec{
			ManagementPolicies: &policies,
			ProviderConfigRef: &containerservicev1beta1.KubernetesClusterSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(in.azureProviderConfig),
			},
			ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
				DefaultNodePool:         defaultNodePool(in),
				DNSPrefix:               ptr.To(in.id),
				Identity:                &containerservicev1beta1.KubernetesClusterSpecForProviderIdentity{Type: ptr.To("SystemAssigned")},
				KubernetesVersion:       ptr.To(in.version),
				Location:                ptr.To(in.region),
				OidcIssuerEnabled:       ptr.To(true),
				WorkloadIdentityEnabled: ptr.To(true),
				ResourceGroupNameSelector: &containerservicev1beta1.KubernetesClusterSpecForProviderResourceGroupNameSelector{
					MatchLabels: &map[string]string{networkIDLabel: in.id},
				},
			},
			WriteConnectionSecretToRef: &containerservicev1beta1.KubernetesClusterSpecWriteConnectionSecretToRef{
				Name: ptr.To(in.kubeconfigSecretName()),
			},
		},
	}
}

func defaultNodePool(in *input) *containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool {
	pool := &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
		Name:      ptr.To("default"),
		NodeCount: ptr.To(float32(in.nodes.count)),
		VMSize:    ptr.To(in.nodes.instanceType),
		// AKS sets maxSurge "10%" on a node pool created without upgrade
		// settings. provider-azure-containerservice < v3.0.0 never
		// late-initializes it into defaultNodePool, so it plans to remove it
		// on every reconcile and PUTs the default node pool in a loop
		// (crossplane-contrib/provider-upjet-azure#1330, fixed in v3.0.0).
		// Declaring AKS's own default stops the loop without changing the
		// cluster.
		UpgradeSettings: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolUpgradeSettings{
			MaxSurge: ptr.To("10%"),
		},
		VnetSubnetIDSelector: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePoolVnetSubnetIDSelector{
			MatchLabels: &map[string]string{
				networkIDLabel:         in.id,
				subnetServiceTypeLabel: "general",
			},
		},
	}
	if len(in.nodes.availabilityZones) > 0 {
		pool.Zones = &in.nodes.availabilityZones
	}
	return pool
}
