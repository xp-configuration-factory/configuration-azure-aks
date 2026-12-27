import models.io.crossplane.helmm.v1beta1 as helmmv1beta1
import models.io.crossplane.kubernetesm.v1alpha1 as kubernetesmv1alpha1
import models.io.upbound.azurem.containerservice.v1beta1 as containerservicev1beta1
import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import models.io.upbound.platform.azure.v1alpha1 as upazurev1alpha1

_baseSpec = {
    compositionPath: "apis/aks/composition.yaml"
    xrdPath: "apis/aks/definition.yaml"
    timeoutSeconds: 60
    validate: False
}

_aks = lambda name: str, namespace: str, parameters: {str:any} -> {str:any} {
    {
        apiVersion = "azure.platform.upbound.io/v1alpha1"
        kind = "AKS"
        metadata = {name = name, namespace = namespace}
        spec.parameters = parameters
    }
}

# The expectations below are plain dicts, not models: a key in parentheses is an expression on the
# rendered object, which a model can't hold. It is how a test asserts that a field is absent.
_composed = lambda apiVersion: str, kind: str, resourceName: str -> {str:any} {
    {
        apiVersion = apiVersion
        kind = kind
        metadata.annotations = {"crossplane.io/composition-resource-name" = resourceName}
    }
}
_cluster = _composed("containerservice.azure.m.upbound.io/v1beta1", "KubernetesCluster", "kubernetesCluster")
_helmProviderConfig = _composed("helm.m.crossplane.io/v1beta1", "ProviderConfig", "providerConfigHelm")
_kubernetesProviderConfig = _composed("kubernetes.m.crossplane.io/v1alpha1", "ProviderConfig", "providerConfigKubernetes")
_workloadIdentitySettings = _composed("kubernetes.m.crossplane.io/v1alpha1", "Object", "workloadIdentitySettings")

_noExternalName = {
    metadata: {"(annotations.\"crossplane.io/external-name\" == null)" = True}
}

# In the identity test the id, the XR's name and its namespace all differ.
_identityProviderConfig = {
    metadata.name = "network-7"
    spec.credentials = {
        source = "Secret"
        secretRef = {
            key = "kubeconfig"
            name = "cluster-a-akscluster"
            namespace = "team-a"
        }
    }
}

_readinessXR = _aks("aks-readiness", "default", {
    id = "aks-readiness"
    region = "westus"
    nodes = {count = 1, instanceType = "Standard_B2s"}
})

# An observed resource counts only with a name and in the XR's namespace.
_observedReady = lambda name: str -> {str:any} {
    {
        # ":" merges into the annotations of the resource it is applied to; "=" would drop them.
        metadata: {name = name, namespace = "default"}
        status.conditions = [
            {type = "Ready", status = "True", reason = "Available", lastTransitionTime = "2026-01-01T00:00:00Z"}
            {type = "Synced", status = "True", reason = "ReconcileSuccess", lastTransitionTime = "2026-01-01T00:00:00Z"}
        ]
    }
}

# The workloads in the cluster read the issuer URL from this ConfigMap.
_settingsXR = _aks("cluster-b", "team-b", {
    id = "network-8"
    region = "westus"
    nodes = {count = 1, instanceType = "Standard_B2s"}
})

_settingsCluster = _cluster | {
    metadata: {name = "network-8-aks", namespace = "team-b"}
}

# The Object is the same with and without the URL; only the ConfigMap's data differs.
_settingsObject = lambda manifest: {str:any} -> {str:any} {
    _workloadIdentitySettings | {
        spec = {
            managementPolicies = ["Create", "Observe", "Update", "LateInitialize"]
            providerConfigRef = {kind = "ProviderConfig", name = "network-8"}
            forProvider.manifest = {
                apiVersion = "v1"
                kind = "ConfigMap"
                metadata = {name = "network-8-workloadidentity-settings", namespace = "default"}
            } | manifest
        }
    }
}

# Not "== null", which a key with the value null would pass as well.
_noIssuerUrl = {"(contains(keys(data || `{}`), 'oidc_url'))" = False}

_items = [
    metav1alpha1.CompositionTest{
        metadata.name: "test-happy-path"
        spec= {
            assertResources: [
                upazurev1alpha1.AKS{
                    metadata = {
                        name = "configuration-azure-aks"
                        namespace = "default"
                    }
                    spec = {
                        parameters = {
                            id = "configuration-azure-aks"
                            nodes = {
                                count = 1
                                instanceType = "Standard_B2s"
                            }
                            region = "westus"
                            version = "1.34"
                            managementPolicies = ["*"]
                        }
                    }
                }
                containerservicev1beta1.KubernetesCluster{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "kubernetesCluster"
                        }
                        name = "configuration-azure-aks-aks"
                    }
                    spec = {
                        managementPolicies = ["*"]
                        providerConfigRef = {
                            kind = "ProviderConfig"
                            name = "default"
                        }
                        forProvider = {
                            defaultNodePool = {
                                name = "default"
                                nodeCount = 1
                                vmSize = "Standard_B2s"
                                upgradeSettings = {
                                    maxSurge = "10%"
                                }
                                vnetSubnetIdSelector = {
                                    matchLabels = {
                                        "azure.platform.upbound.io/network-id" = "configuration-azure-aks"
                                        "azure.platform.upbound.io/subnet-service-type" = "general"
                                    }
                                }
                            }
                            dnsPrefix = "configuration-azure-aks"
                            identity = {
                                $type = "SystemAssigned"
                            }
                            kubernetesVersion = "1.34"
                            location = "westus"
                            oidcIssuerEnabled = True
                            resourceGroupNameSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-aks"
                                }
                            }
                            workloadIdentityEnabled = True
                        }
                        writeConnectionSecretToRef = {
                            name: "configuration-azure-aks-akscluster"
                        }
                    }
                }
                helmmv1beta1.ProviderConfig{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "providerConfigHelm"
                        }
                        name = "configuration-azure-aks"
                    }
                    spec = {
                        credentials = {
                            secretRef = {
                                key = "kubeconfig"
                                name = "configuration-azure-aks-akscluster"
                                namespace = "default"
                            }
                            source = "Secret"
                        }
                    }
                }
                kubernetesmv1alpha1.ProviderConfig{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "providerConfigKubernetes"
                        }
                        name = "configuration-azure-aks"
                    }
                    spec = {
                        credentials = {
                            secretRef = {
                                key = "kubeconfig"
                                name = "configuration-azure-aks-akscluster"
                                namespace = "default"
                            }
                            source = "Secret"
                        }
                    }
                }
                kubernetesmv1alpha1.Object{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "workloadIdentitySettings"
                        }
                    }
                    spec = {
                        managementPolicies = ["Create", "Observe", "Update", "LateInitialize"]
                        forProvider = {
                            manifest = {
                                apiVersion = "v1"
                                kind = "ConfigMap"
                                metadata = {
                                    name = "configuration-azure-aks-workloadidentity-settings"
                                    namespace = "default"
                                }
                            }
                        }
                        providerConfigRef = {
                            kind = "ProviderConfig"
                            name = "configuration-azure-aks"
                        }
                        # The provider's own default, which the function writes out.
                        watch = False
                    }
                }
            ]
            compositionPath: "apis/aks/composition.yaml"
            xrPath: "examples/aks/aks.yaml"
            xrdPath: "apis/aks/definition.yaml"
            timeoutSeconds: 60
            validate: False
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-status-propagation"
        spec = {
            observedResources: [
                containerservicev1beta1.KubernetesCluster{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "kubernetesCluster"
                        }
                        labels = {
                            "crossplane.io/composite" = "configuration-azure-aks"
                        }
                        name = "configuration-azure-aks-aks"
                        namespace = "default"
                    }
                    spec = {
                        forProvider = {
                            defaultNodePool = {
                                name = "default"
                                nodeCount = 1
                                vmSize = "Standard_B2s"
                            }
                        }
                    }
                    status = {
                        atProvider = {
                            oidcIssuerUrl = "https://westus.oic.prod-aks.azure.com/example/"
                            identity = {
                                principalId = "11111111-2222-3333-4444-555555555555"
                                $type = "SystemAssigned"
                            }
                            # Not the size in the spec: the status reports what is observed.
                            defaultNodePool = {
                                vmSize = "Standard_D2s_v5"
                            }
                        }
                    }
                }
            ]
            assertResources: [
                upazurev1alpha1.AKS{
                    metadata = {
                        name = "configuration-azure-aks"
                        namespace = "default"
                    }
                    spec = {
                        parameters = {
                            id = "configuration-azure-aks"
                            nodes = {
                                count = 1
                                instanceType = "Standard_B2s"
                            }
                            region = "westus"
                            version = "1.34"
                            managementPolicies = ["*"]
                        }
                    }
                    status = {
                        aks = {
                            clusterName = "configuration-azure-aks-aks"
                            oidcUrl = "https://westus.oic.prod-aks.azure.com/example/"
                            identityPrincipalId = "11111111-2222-3333-4444-555555555555"
                            nodes = {
                                vmSize = "Standard_D2s_v5"
                            }
                        }
                    }
                }
            ]
            compositionPath: "apis/aks/composition.yaml"
            xrPath: "examples/aks/aks.yaml"
            xrdPath: "apis/aks/definition.yaml"
            timeoutSeconds: 60
            validate: False
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-availability-zones"
        spec = {
            assertResources: [
                containerservicev1beta1.KubernetesCluster{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "kubernetesCluster"
                        }
                        name = "configuration-azure-aks-zones-aks"
                    }
                    spec = {
                        forProvider = {
                            defaultNodePool = {
                                name = "default"
                                nodeCount = 1
                                vmSize = "Standard_B2s"
                                upgradeSettings = {
                                    maxSurge = "10%"
                                }
                                zones = ["1", "2", "3"]
                            }
                        }
                    }
                }
            ]
            compositionPath: "apis/aks/composition.yaml"
            xrPath: "examples/aks/aks-zones.yaml"
            xrdPath: "apis/aks/definition.yaml"
            timeoutSeconds: 60
            validate: False
        }
    }
    # Exactly the four resources, and none takes over an existing one by an external name.
    metav1alpha1.CompositionTest{
        metadata.name: "test-resource-set"
        spec = {
            **_baseSpec
            xrPath: "examples/aks/aks.yaml"
            assertResources: [
                {
                    apiVersion = "azure.platform.upbound.io/v1alpha1"
                    kind = "AKS"
                    metadata.name = "configuration-azure-aks"
                    spec.crossplane = {"(length(resourceRefs))" = 4}
                }
                _cluster | _noExternalName
                _helmProviderConfig | _noExternalName
                _kubernetesProviderConfig | _noExternalName
                _workloadIdentitySettings | _noExternalName
            ]
        }
    }
    # What is named after the id, what after the XR and what is in the XR's namespace.
    metav1alpha1.CompositionTest{
        metadata.name: "test-id-and-xr-name-differ"
        spec = {
            **_baseSpec
            xr: _aks("cluster-a", "team-a", {
                id = "network-7"
                region = "westus"
                nodes = {count = 1, instanceType = "Standard_B2s"}
            })
            assertResources: [
                _cluster | {
                    metadata.name = "network-7-aks"
                    spec = {
                        forProvider = {
                            dnsPrefix = "network-7"
                            defaultNodePool.vnetSubnetIdSelector.matchLabels = {
                                "azure.platform.upbound.io/network-id" = "network-7"
                                "azure.platform.upbound.io/subnet-service-type" = "general"
                            }
                            resourceGroupNameSelector.matchLabels = {
                                "azure.platform.upbound.io/network-id" = "network-7"
                            }
                        }
                        writeConnectionSecretToRef.name = "cluster-a-akscluster"
                    }
                }
                _helmProviderConfig | _identityProviderConfig
                _kubernetesProviderConfig | _identityProviderConfig
                _workloadIdentitySettings | {
                    spec = {
                        providerConfigRef = {kind = "ProviderConfig", name = "network-7"}
                        # A namespace of the new cluster, not of the control plane.
                        forProvider.manifest.metadata = {
                            name = "network-7-workloadidentity-settings"
                            namespace = "default"
                        }
                    }
                }
            ]
        }
    }
    # Every parameter at a value that is neither the default nor an example's.
    metav1alpha1.CompositionTest{
        metadata.name: "test-every-parameter"
        spec = {
            **_baseSpec
            xr: _aks("aks-parameters", "default", {
                id = "aks-parameters"
                region = "northeurope"
                version = "1.33"
                managementPolicies = ["Observe"]
                providerConfigName = "other"
                nodes = {
                    count = 3
                    instanceType = "Standard_D4s_v5"
                    availabilityZones = ["2"]
                }
            })
            assertResources: [
                _cluster | {
                    spec = {
                        managementPolicies = ["Observe"]
                        providerConfigRef = {kind = "ProviderConfig", name = "other"}
                        forProvider = {
                            location = "northeurope"
                            kubernetesVersion = "1.33"
                            defaultNodePool = {
                                nodeCount = 3
                                vmSize = "Standard_D4s_v5"
                                zones = ["2"]
                            }
                        }
                    }
                }
                # Its policies and provider config are its own, not the XR's.
                _workloadIdentitySettings | {
                    spec = {
                        managementPolicies = ["Create", "Observe", "Update", "LateInitialize"]
                        providerConfigRef = {kind = "ProviderConfig", name = "aks-parameters"}
                    }
                }
            ]
        }
    }
    # Only what the API has no default for.
    metav1alpha1.CompositionTest{
        metadata.name: "test-defaults"
        spec = {
            **_baseSpec
            xr: _aks("aks-defaults", "default", {
                id = "aks-defaults"
                region = "westus"
                nodes = {count = 1, instanceType = "Standard_B2s"}
            })
            assertResources: [
                _cluster | {
                    spec = {
                        managementPolicies = ["*"]
                        providerConfigRef = {kind = "ProviderConfig", name = "default"}
                        forProvider = {
                            kubernetesVersion = "1.34"
                            defaultNodePool = {"(zones == null)" = True}
                        }
                    }
                }
            ]
        }
    }
    # Empty policies and an empty provider config name fall back to the defaults, an empty list of
    # zones is left out, and the other empty values are passed on.
    metav1alpha1.CompositionTest{
        metadata.name: "test-empty-values"
        spec = {
            **_baseSpec
            xr: _aks("aks-empty", "default", {
                id = "aks-empty"
                region = ""
                managementPolicies = []
                providerConfigName = ""
                nodes = {count = 0, instanceType = "", availabilityZones = []}
            })
            assertResources: [
                _cluster | {
                    spec = {
                        managementPolicies = ["*"]
                        providerConfigRef = {kind = "ProviderConfig", name = "default"}
                        forProvider = {
                            location = ""
                            defaultNodePool = {
                                nodeCount = 0
                                vmSize = ""
                                "(zones == null)" = True
                            }
                        }
                    }
                }
            ]
        }
    }
    # Nothing is observed: the provider configs are ready by themselves, the other two are not.
    metav1alpha1.CompositionTest{
        metadata.name: "test-not-ready"
        spec = {
            **_baseSpec
            xr: _readinessXR
            assertResources: [
                _readinessXR | {
                    status = {
                        "(conditions[?type == 'Ready'] | [0].status)" = "False"
                        "(conditions[?type == 'Ready'] | [0].message)" = "Unready resources: kubernetesCluster, workloadIdentitySettings"
                        # The name is that of an observed cluster, so there is none yet.
                        "(aks.clusterName == null)" = True
                    }
                }
            ]
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-ready"
        spec = {
            **_baseSpec
            xr: _readinessXR
            observedResources: [
                _cluster | _observedReady("aks-readiness-aks")
                _workloadIdentitySettings | _observedReady("aks-readiness-settings")
            ]
            assertResources: [
                _readinessXR | {
                    status = {"(conditions[?type == 'Ready'] | [0].status)" = "True"}
                }
            ]
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-issuer-url-observed"
        spec = {
            **_baseSpec
            xr: _settingsXR
            observedResources: [
                _settingsCluster | {
                    status.atProvider.oidcIssuerUrl = "https://westus.oic.prod-aks.azure.com/network-8/"
                }
            ]
            assertResources: [
                _settingsObject({
                    data = {oidc_url = "https://westus.oic.prod-aks.azure.com/network-8/"}
                })
            ]
        }
    }
    # The Object doesn't wait for the cluster.
    metav1alpha1.CompositionTest{
        metadata.name: "test-issuer-url-no-cluster"
        spec = {
            **_baseSpec
            xr: _settingsXR
            assertResources: [_settingsObject(_noIssuerUrl)]
        }
    }
    # The cluster exists, but doesn't report its issuer URL yet.
    metav1alpha1.CompositionTest{
        metadata.name: "test-issuer-url-not-reported"
        spec = {
            **_baseSpec
            xr: _settingsXR
            observedResources: [
                _settingsCluster | {status.atProvider.fqdn = "network-8.hcp.westus.azmk8s.io"}
            ]
            assertResources: [_settingsObject(_noIssuerUrl)]
        }
    }
]
items= _items
