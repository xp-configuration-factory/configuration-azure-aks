// Package main generates the composition tests for the AKS composition.
package main

import (
	"fmt"
	"os"
	"slices"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	containerservicev1beta1 "dev.upbound.io/models/io/upbound/m/azure/containerservice/v1beta1"
)

const (
	compositionPath = "apis/aks/composition.yaml"
	xrdPath         = "apis/aks/definition.yaml"

	exampleXR      = "examples/aks/aks.yaml"
	exampleZonesXR = "examples/aks/aks-zones.yaml"
)

func main() {
	tests := slices.Concat(exampleTests(), parameterTests(), readinessTests(), issuerURLTests())
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// exampleTests render the shipped examples.
func exampleTests() []metav1alpha1.CompositionTest {
	// The example with what the XRD adds to it.
	example := aks("configuration-azure-aks", "default", map[string]any{
		"id":                 "configuration-azure-aks",
		"region":             "westus",
		"version":            "1.34",
		"managementPolicies": []any{"*"},
		"providerConfigName": "default",
		"nodes":              oneNode(),
	})

	return []metav1alpha1.CompositionTest{
		exampleTest("test-happy-path", exampleXR, nil, slices.Concat(
			[]map[string]any{
				example,
				cluster("configuration-azure-aks-aks", &containerservicev1beta1.KubernetesClusterSpec{
					ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"*"},
					ProviderConfigRef:  azureProviderConfig("default"),
					ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
						DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
							Name:                 ptr.To("default"),
							NodeCount:            ptr.To[float32](1),
							VMSize:               ptr.To("Standard_B2s"),
							UpgradeSettings:      upgradeSettings(),
							VnetSubnetIDSelector: subnetOf("configuration-azure-aks"),
						},
						DNSPrefix:                 ptr.To("configuration-azure-aks"),
						Identity:                  &containerservicev1beta1.KubernetesClusterSpecForProviderIdentity{Type: ptr.To("SystemAssigned")},
						KubernetesVersion:         ptr.To("1.34"),
						Location:                  ptr.To("westus"),
						OidcIssuerEnabled:         ptr.To(true),
						ResourceGroupNameSelector: resourceGroupOf("configuration-azure-aks"),
						WorkloadIdentityEnabled:   ptr.To(true),
					},
					WriteConnectionSecretToRef: &containerservicev1beta1.KubernetesClusterSpecWriteConnectionSecretToRef{
						Name: ptr.To("configuration-azure-aks-akscluster"),
					},
				}),
			},
			providerConfigs("configuration-azure-aks", "configuration-azure-aks-akscluster", "default"),
			[]map[string]any{
				workloadIdentitySettings("", &kubernetesv1alpha1.ObjectSpec{
					ManagementPolicies: neverDelete(),
					ProviderConfigRef:  clusterProviderConfig("configuration-azure-aks"),
					ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &map[string]any{
						"apiVersion": "v1",
						"kind":       "ConfigMap",
						"metadata":   map[string]any{"name": "configuration-azure-aks-workloadidentity-settings", "namespace": "default"},
					}},
					// The provider's own default, which the function writes out.
					Watch: ptr.To(false),
				}),
			},
		)...),

		exampleTest("test-status-propagation", exampleXR,
			[]map[string]any{
				with(cluster("configuration-azure-aks-aks", &containerservicev1beta1.KubernetesClusterSpec{
					ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"*"},
					ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
						DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
							Name:      ptr.To("default"),
							NodeCount: ptr.To[float32](1),
							VMSize:    ptr.To("Standard_B2s"),
						},
					},
				}), map[string]any{
					"metadata": map[string]any{
						"labels":    map[string]any{"crossplane.io/composite": "configuration-azure-aks"},
						"namespace": "default",
					},
					"status": map[string]any{"atProvider": map[string]any{
						"oidcIssuerUrl": "https://westus.oic.prod-aks.azure.com/example/",
						"identity":      map[string]any{"principalId": "11111111-2222-3333-4444-555555555555", "type": "SystemAssigned"},
						// Not the size in the spec: the status reports what is observed.
						"defaultNodePool": map[string]any{"vmSize": "Standard_D2s_v5"},
					}},
				}),
			},
			with(example, map[string]any{"status": map[string]any{"aks": map[string]any{
				"clusterName":         "configuration-azure-aks-aks",
				"oidcUrl":             "https://westus.oic.prod-aks.azure.com/example/",
				"identityPrincipalId": "11111111-2222-3333-4444-555555555555",
				"nodes":               map[string]any{"vmSize": "Standard_D2s_v5"},
			}}})),

		exampleTest("test-availability-zones", exampleZonesXR, nil,
			cluster("configuration-azure-aks-zones-aks", &containerservicev1beta1.KubernetesClusterSpec{
				ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"*"},
				ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
					DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
						Name:            ptr.To("default"),
						NodeCount:       ptr.To[float32](1),
						VMSize:          ptr.To("Standard_B2s"),
						UpgradeSettings: upgradeSettings(),
						Zones:           &[]string{"1", "2", "3"},
					},
				},
			})),

		// Exactly the four resources, and none takes over an existing one by an external name.
		exampleTest("test-resource-set", exampleXR, nil,
			map[string]any{
				"apiVersion": "azure.platform.upbound.io/v1alpha1",
				"kind":       "AKS",
				"metadata":   map[string]any{"name": "configuration-azure-aks"},
				"spec":       map[string]any{"crossplane": map[string]any{"(length(resourceRefs))": 4}},
			},
			withoutExternalName(cluster("", nil)),
			withoutExternalName(helmProviderConfig("", nil)),
			withoutExternalName(kubernetesProviderConfig("", nil)),
			withoutExternalName(workloadIdentitySettings("", nil))),
	}
}

// parameterTests show where each parameter, the XR's name and its namespace go.
func parameterTests() []metav1alpha1.CompositionTest {
	return []metav1alpha1.CompositionTest{
		// What is named after the id, what after the XR and what is in the XR's namespace: all three differ.
		inlineTest("test-id-and-xr-name-differ",
			aks("cluster-a", "team-a", map[string]any{"id": "network-7", "region": "westus", "nodes": oneNode()}), nil,
			slices.Concat(
				[]map[string]any{cluster("network-7-aks", &containerservicev1beta1.KubernetesClusterSpec{
					ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
						DNSPrefix: ptr.To("network-7"),
						DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
							VnetSubnetIDSelector: subnetOf("network-7"),
						},
						ResourceGroupNameSelector: resourceGroupOf("network-7"),
					},
					WriteConnectionSecretToRef: &containerservicev1beta1.KubernetesClusterSpecWriteConnectionSecretToRef{
						Name: ptr.To("cluster-a-akscluster"),
					},
				})},
				providerConfigs("network-7", "cluster-a-akscluster", "team-a"),
				[]map[string]any{workloadIdentitySettings("", &kubernetesv1alpha1.ObjectSpec{
					ProviderConfigRef: clusterProviderConfig("network-7"),
					ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &map[string]any{
						// A namespace of the new cluster, not of the control plane.
						"metadata": map[string]any{"name": "network-7-workloadidentity-settings", "namespace": "default"},
					}},
				})},
			)...),

		// Every parameter at a value that is neither the default nor an example's.
		inlineTest("test-every-parameter",
			aks("aks-parameters", "default", map[string]any{
				"id":                 "aks-parameters",
				"region":             "northeurope",
				"version":            "1.33",
				"managementPolicies": []any{"Observe"},
				"providerConfigName": "other",
				"nodes":              map[string]any{"count": 3, "instanceType": "Standard_D4s_v5", "availabilityZones": []any{"2"}},
			}), nil,
			cluster("", &containerservicev1beta1.KubernetesClusterSpec{
				ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"Observe"},
				ProviderConfigRef:  azureProviderConfig("other"),
				ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
					Location:          ptr.To("northeurope"),
					KubernetesVersion: ptr.To("1.33"),
					DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
						NodeCount: ptr.To[float32](3),
						VMSize:    ptr.To("Standard_D4s_v5"),
						Zones:     &[]string{"2"},
					},
				},
			}),
			// Its policies and provider config are its own, not the XR's.
			workloadIdentitySettings("", &kubernetesv1alpha1.ObjectSpec{
				ManagementPolicies: neverDelete(),
				ProviderConfigRef:  clusterProviderConfig("aks-parameters"),
			})),

		// Only what the API has no default for.
		inlineTest("test-defaults",
			aks("aks-defaults", "default", map[string]any{"id": "aks-defaults", "region": "westus", "nodes": oneNode()}), nil,
			withoutZones(cluster("", &containerservicev1beta1.KubernetesClusterSpec{
				ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"*"},
				ProviderConfigRef:  azureProviderConfig("default"),
				ForProvider:        &containerservicev1beta1.KubernetesClusterSpecForProvider{KubernetesVersion: ptr.To("1.34")},
			}))),

		// Empty policies and an empty provider config name fall back to the defaults, an empty list of zones is left
		// out, and the other empty values are passed on.
		inlineTest("test-empty-values",
			aks("aks-empty", "default", map[string]any{
				"id":                 "aks-empty",
				"region":             "",
				"managementPolicies": []any{},
				"providerConfigName": "",
				"nodes":              map[string]any{"count": 0, "instanceType": "", "availabilityZones": []any{}},
			}), nil,
			withoutZones(cluster("", &containerservicev1beta1.KubernetesClusterSpec{
				ManagementPolicies: &[]containerservicev1beta1.KubernetesClusterSpecManagementPoliciesItem{"*"},
				ProviderConfigRef:  azureProviderConfig("default"),
				ForProvider: &containerservicev1beta1.KubernetesClusterSpecForProvider{
					Location: ptr.To(""),
					DefaultNodePool: &containerservicev1beta1.KubernetesClusterSpecForProviderDefaultNodePool{
						NodeCount: ptr.To[float32](0),
						VMSize:    ptr.To(""),
					},
				},
			}))),
	}
}

// readinessTests show when the XR is ready.
func readinessTests() []metav1alpha1.CompositionTest {
	xr := aks("aks-readiness", "default", map[string]any{"id": "aks-readiness", "region": "westus", "nodes": oneNode()})
	// An observed resource counts only with a name and in the XR's namespace.
	ready := map[string]any{
		"metadata": map[string]any{"namespace": "default"},
		"status": map[string]any{"conditions": []any{
			map[string]any{"type": "Ready", "status": "True", "reason": "Available", "lastTransitionTime": "2026-01-01T00:00:00Z"},
			map[string]any{"type": "Synced", "status": "True", "reason": "ReconcileSuccess", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		}},
	}

	return []metav1alpha1.CompositionTest{
		// Nothing is observed: the provider configs are ready by themselves, the other two are not.
		inlineTest("test-not-ready", xr, nil,
			with(xr, map[string]any{"status": map[string]any{
				"(conditions[?type == 'Ready'] | [0].status)":  "False",
				"(conditions[?type == 'Ready'] | [0].message)": "Unready resources: kubernetesCluster, workloadIdentitySettings",
				// The name is that of an observed cluster, so there is none yet.
				"(aks.clusterName == null)": true,
			}})),

		inlineTest("test-ready", xr,
			[]map[string]any{
				with(cluster("aks-readiness-aks", nil), ready),
				with(workloadIdentitySettings("aks-readiness-settings", nil), ready),
			},
			with(xr, map[string]any{"status": map[string]any{"(conditions[?type == 'Ready'] | [0].status)": "True"}})),
	}
}

// issuerURLTests are about the ConfigMap from which the workloads in the cluster read the issuer URL.
func issuerURLTests() []metav1alpha1.CompositionTest {
	const issuerURL = "https://westus.oic.prod-aks.azure.com/network-8/"
	xr := aks("cluster-b", "team-b", map[string]any{"id": "network-8", "region": "westus", "nodes": oneNode()})
	observedCluster := func(atProvider map[string]any) []map[string]any {
		return []map[string]any{with(cluster("network-8-aks", nil), map[string]any{
			"metadata": map[string]any{"namespace": "team-b"},
			"status":   map[string]any{"atProvider": atProvider},
		})}
	}
	// The Object is the same with and without the URL; only the ConfigMap's key data differs.
	settings := func(data map[string]any) map[string]any {
		manifest := with(map[string]any{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata":   map[string]any{"name": "network-8-workloadidentity-settings", "namespace": "default"},
		}, data)
		return workloadIdentitySettings("", &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: neverDelete(),
			ProviderConfigRef:  clusterProviderConfig("network-8"),
			ForProvider:        &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &manifest},
		})
	}
	// The provider can't observe a ConfigMap that it applied with empty data. Not "data == null", which a key with the
	// value null would pass as well.
	noData := map[string]any{"(contains(keys(@), 'data'))": false}

	return []metav1alpha1.CompositionTest{
		inlineTest("test-issuer-url-observed", xr, observedCluster(map[string]any{"oidcIssuerUrl": issuerURL}),
			settings(map[string]any{"data": map[string]any{"oidc_url": issuerURL}})),

		// The Object doesn't wait for the cluster.
		inlineTest("test-issuer-url-no-cluster", xr, nil, settings(noData)),

		// The cluster exists, but doesn't report its issuer URL yet.
		inlineTest("test-issuer-url-not-reported", xr, observedCluster(map[string]any{"fqdn": "network-8.hcp.westus.azmk8s.io"}),
			settings(noData)),

		inlineTest("test-issuer-url-empty", xr, observedCluster(map[string]any{"oidcIssuerUrl": ""}), settings(noData)),
	}
}

func exampleTest(name, xrPath string, observed []map[string]any, want ...map[string]any) metav1alpha1.CompositionTest {
	test := compositionTest(name, observed, want)
	test.Spec.XrPath = ptr.To(xrPath)
	return test
}

func inlineTest(name string, xr map[string]any, observed []map[string]any, want ...map[string]any) metav1alpha1.CompositionTest {
	test := compositionTest(name, observed, want)
	test.Spec.Xr = ptr.To(metav1alpha1.CompositionTestSpecXr(xr))
	return test
}

// compositionTest expects at least the fields of want. The caller sets the XR that is rendered.
func compositionTest(name string, observed, want []map[string]any) metav1alpha1.CompositionTest {
	test := metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources: &want,
			CompositionPath: ptr.To(compositionPath),
			XrdPath:         ptr.To(xrdPath),
			TimeoutSeconds:  ptr.To(60),
			Validate:        ptr.To(false),
		},
	}
	if len(observed) > 0 {
		test.Spec.ObservedResources = &observed
	}
	return test
}

func aks(name, namespace string, parameters map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": "azure.platform.upbound.io/v1alpha1",
		"kind":       "AKS",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       map[string]any{"parameters": parameters},
	}
}

func oneNode() map[string]any {
	return map[string]any{"count": 1, "instanceType": "Standard_B2s"}
}
