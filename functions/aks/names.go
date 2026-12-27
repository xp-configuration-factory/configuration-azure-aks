package main

import "github.com/crossplane/function-sdk-go/resource"

// The composition resource names. Renaming one deletes the live resource and
// creates another.
const (
	keyCluster                  resource.Name = "kubernetesCluster"
	keyWorkloadIdentitySettings resource.Name = "workloadIdentitySettings"
	keyProviderConfigHelm       resource.Name = "providerConfigHelm"
	keyProviderConfigKubernetes resource.Name = "providerConfigKubernetes"
)

// clusterName is also the cluster's name in Azure: another one is a new, empty
// cluster.
func (p *parameters) clusterName() string { return p.id + "-aks" }

// clusterProviderConfigName names the ProviderConfigs that deploy into the cluster.
// Other compositions refer to them by it.
func (p *parameters) clusterProviderConfigName() string { return p.id }

// kubeconfigSecretName is the Secret the cluster's kubeconfig is written to and
// the ProviderConfigs read it from. It is named after the XR, not after its id.
func (in *input) kubeconfigSecretName() string { return in.name + "-akscluster" }
