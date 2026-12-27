package main

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

// requestFor is a request for the AKS payments with this spec, in the namespace
// team-a.
func requestFor(t *testing.T, spec map[string]any) *fnv1.RunFunctionRequest {
	t.Helper()
	return &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: toResource(t, map[string]any{
		"apiVersion": "azure.platform.upbound.io/v1alpha1",
		"kind":       "AKS",
		"metadata":   map[string]any{"name": "payments", "namespace": "team-a"},
		"spec":       spec,
	})}}
}

// withParameters is a spec with the required parameters and these.
func withParameters(parameters map[string]any) map[string]any {
	p := map[string]any{"id": "shop", "region": "westus", "nodes": map[string]any{"count": 2}}
	maps.Copy(p, parameters)
	return map[string]any{"parameters": p}
}

// observeCluster adds the cluster to the observed resources of the request.
func observeCluster(t *testing.T, req *fnv1.RunFunctionRequest, atProvider map[string]any) {
	t.Helper()
	req.Observed.Resources = map[string]*fnv1.Resource{"kubernetesCluster": toResource(t, map[string]any{
		"apiVersion": "containerservice.azure.m.upbound.io/v1beta1",
		"kind":       "KubernetesCluster",
		"metadata":   map[string]any{"name": "observed-aks", "namespace": "team-a"},
		"status":     map[string]any{"atProvider": atProvider},
	})}
}

func toResource(t *testing.T, object map[string]any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// mustRun runs the function and fails the test on a fatal result.
func mustRun(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.State {
	t.Helper()
	rsp := run(t, req)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	return rsp.GetDesired()
}

func objects(desired *fnv1.State) map[string]any {
	out := map[string]any{}
	for name, r := range desired.GetResources() {
		out[name] = r.GetResource().AsMap()
	}
	return out
}

// wantResources are the composed resources of the AKS payments with the id shop. With nil configMapData the ConfigMap
// has no key data.
func wantResources(policies []any, providerConfig, location, version string, nodePool, configMapData map[string]any) map[string]any {
	pool := map[string]any{
		"name":            "default",
		"upgradeSettings": map[string]any{"maxSurge": "10%"},
		"vnetSubnetIdSelector": map[string]any{"matchLabels": map[string]any{
			"azure.platform.upbound.io/network-id":          "shop",
			"azure.platform.upbound.io/subnet-service-type": "general",
		}},
	}
	maps.Copy(pool, nodePool)
	configMap := map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata":   map[string]any{"name": "shop-workloadidentity-settings", "namespace": "default"},
	}
	if configMapData != nil {
		configMap["data"] = configMapData
	}
	providerConfigTo := func(apiVersion string) map[string]any {
		return map[string]any{
			"apiVersion": apiVersion,
			"kind":       "ProviderConfig",
			"metadata":   map[string]any{"name": "shop"},
			"spec": map[string]any{"credentials": map[string]any{
				"source":    "Secret",
				"secretRef": map[string]any{"name": "payments-akscluster", "namespace": "team-a", "key": "kubeconfig"},
			}},
		}
	}
	return map[string]any{
		"kubernetesCluster": map[string]any{
			"apiVersion": "containerservice.azure.m.upbound.io/v1beta1",
			"kind":       "KubernetesCluster",
			"metadata":   map[string]any{"name": "shop-aks"},
			"spec": map[string]any{
				"managementPolicies": policies,
				"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": providerConfig},
				"forProvider": map[string]any{
					"defaultNodePool":         pool,
					"dnsPrefix":               "shop",
					"identity":                map[string]any{"type": "SystemAssigned"},
					"kubernetesVersion":       version,
					"location":                location,
					"oidcIssuerEnabled":       true,
					"workloadIdentityEnabled": true,
					"resourceGroupNameSelector": map[string]any{"matchLabels": map[string]any{
						"azure.platform.upbound.io/network-id": "shop",
					}},
				},
				"writeConnectionSecretToRef": map[string]any{"name": "payments-akscluster"},
			},
		},
		"workloadIdentitySettings": map[string]any{
			"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
			"kind":       "Object",
			"spec": map[string]any{
				"managementPolicies": []any{"Create", "Observe", "Update", "LateInitialize"},
				"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": "shop"},
				"watch":              false,
				"forProvider":        map[string]any{"manifest": configMap},
			},
		},
		"providerConfigHelm":       providerConfigTo("helm.m.crossplane.io/v1beta1"),
		"providerConfigKubernetes": providerConfigTo("kubernetes.m.crossplane.io/v1alpha1"),
	}
}

// Every resource is compared whole: a default that the function doesn't set, or
// an empty value that is dropped, is a change to a live cluster.
func TestComposedResources(t *testing.T) {
	const url = "https://westus.oic.prod-aks.azure.com/shop/"
	all := []any{"*"}
	defaultPool := map[string]any{"nodeCount": 2.0, "vmSize": "Standard_B2s"}

	cases := map[string]struct {
		parameters map[string]any
		observed   map[string]any // the cluster's status.atProvider
		want       map[string]any
	}{
		"Defaults": {
			want: wantResources(all, "default", "westus", "1.34", defaultPool, nil),
		},
		"EveryParameter": {
			parameters: map[string]any{
				"region": "northeurope", "version": "1.33", "managementPolicies": []any{"Observe", "Create"}, "providerConfigName": "other",
				"nodes": map[string]any{"count": 3, "instanceType": "Standard_D4s_v5", "availabilityZones": []any{"2", "3"}},
			},
			want: wantResources([]any{"Observe", "Create"}, "other", "northeurope", "1.33",
				map[string]any{"nodeCount": 3.0, "vmSize": "Standard_D4s_v5", "zones": []any{"2", "3"}}, nil),
		},
		"EmptyValues": {
			parameters: map[string]any{
				"region": "", "managementPolicies": []any{}, "providerConfigName": "",
				"nodes": map[string]any{"count": 0, "instanceType": "", "availabilityZones": []any{}},
			},
			want: wantResources(all, "default", "", "1.34", map[string]any{"nodeCount": 0.0, "vmSize": ""}, nil),
		},
		"IssuerURLReported": {
			observed: map[string]any{"oidcIssuerUrl": url},
			want:     wantResources(all, "default", "westus", "1.34", defaultPool, map[string]any{"oidc_url": url}),
		},
		"IssuerURLNotReported": {
			observed: map[string]any{"fqdn": "shop.hcp.westus.azmk8s.io"},
			want:     wantResources(all, "default", "westus", "1.34", defaultPool, nil),
		},
		"IssuerURLEmpty": {
			observed: map[string]any{"oidcIssuerUrl": ""},
			want:     wantResources(all, "default", "westus", "1.34", defaultPool, nil),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := requestFor(t, withParameters(tc.parameters))
			if tc.observed != nil {
				observeCluster(t, req, tc.observed)
			}
			if diff := cmp.Diff(tc.want, objects(mustRun(t, req))); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
		})
	}
}

// function-auto-ready can't judge a ProviderConfig, but judges the others.
func TestReadiness(t *testing.T) {
	want := map[string]fnv1.Ready{
		"kubernetesCluster":        fnv1.Ready_READY_UNSPECIFIED,
		"workloadIdentitySettings": fnv1.Ready_READY_UNSPECIFIED,
		"providerConfigHelm":       fnv1.Ready_READY_TRUE,
		"providerConfigKubernetes": fnv1.Ready_READY_TRUE,
	}
	got := map[string]fnv1.Ready{}
	for name, r := range mustRun(t, requestFor(t, withParameters(nil))).GetResources() {
		got[name] = r.GetReady()
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("readiness (-want +got):\n%s", diff)
	}
}

func TestStatus(t *testing.T) {
	cases := map[string]struct {
		observed map[string]any // the cluster's status.atProvider
		want     map[string]any
	}{
		"NoCluster":     {nil, nil},
		"NothingYet":    {map[string]any{}, map[string]any{"clusterName": "observed-aks"}},
		"OnlyIssuerURL": {map[string]any{"oidcIssuerUrl": "https://issuer"}, map[string]any{"clusterName": "observed-aks", "oidcUrl": "https://issuer"}},
		"Everything": {
			map[string]any{
				"oidcIssuerUrl":   "https://issuer",
				"identity":        map[string]any{"principalId": "1111", "tenantId": "2222"},
				"defaultNodePool": map[string]any{"vmSize": "Standard_D2s_v5"},
			},
			map[string]any{
				"clusterName": "observed-aks", "oidcUrl": "https://issuer", "identityPrincipalId": "1111",
				"nodes": map[string]any{"vmSize": "Standard_D2s_v5"},
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := requestFor(t, withParameters(nil))
			if tc.observed != nil {
				observeCluster(t, req, tc.observed)
			}
			xr := mustRun(t, req).GetComposite().GetResource().AsMap()
			if _, ok := xr["spec"]; ok {
				t.Error("the desired XR has a spec, but Crossplane takes only the status from it")
			}
			status, _ := xr["status"].(map[string]any)
			got, _ := status["aks"].(map[string]any)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("status.aks (-want +got):\n%s", diff)
			}
		})
	}
}

// The function rejects an XR that lacks a required parameter, and says which.
func TestMissingParameters(t *testing.T) {
	without := func(name string) map[string]any {
		spec := withParameters(nil)
		delete(spec["parameters"].(map[string]any), name)
		return spec
	}
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"NoParameters": {map[string]any{}, "required but not set: spec.parameters.id, spec.parameters.region, spec.parameters.nodes.count"},
		"NoID":         {without("id"), "required but not set: spec.parameters.id"},
		"NoRegion":     {without("region"), "required but not set: spec.parameters.region"},
		"NoNodes":      {without("nodes"), "required but not set: spec.parameters.nodes.count"},
		"NoNodeCount": {
			withParameters(map[string]any{"nodes": map[string]any{"instanceType": "Standard_B2s"}}),
			"required but not set: spec.parameters.nodes.count",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, requestFor(t, tc.spec))
			if diff := cmp.Diff([]string{tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if n := len(rsp.GetDesired().GetResources()); n != 0 {
				t.Errorf("desired resources: want none, got %d", n)
			}
		})
	}
}

// What earlier pipeline steps desire stays.
func TestKeepsTheDesiredStateOfEarlierSteps(t *testing.T) {
	req := requestFor(t, withParameters(nil))
	observeCluster(t, req, map[string]any{})
	req.Desired = &fnv1.State{
		Composite: &fnv1.Resource{Resource: resource.MustStructJSON(`{"status":{"earlier":"step","aks":{"earlier":"key"}}}`)},
		Resources: map[string]*fnv1.Resource{"earlier": {Resource: resource.MustStructJSON(`{"apiVersion":"v1","kind":"ConfigMap"}`)}},
	}
	desired := mustRun(t, req)
	if n := len(desired.GetResources()); desired.GetResources()["earlier"] == nil || n != 5 {
		t.Errorf("desired resources: want the earlier one and 4 more, got %d", n)
	}
	want := map[string]any{"earlier": "step", "aks": map[string]any{"earlier": "key", "clusterName": "observed-aks"}}
	if diff := cmp.Diff(want, desired.GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestTwoComponentsBuildTheSameResource(t *testing.T) {
	in, err := newInput(requestFor(t, withParameters(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compose(in, []component{cluster{}, cluster{}}, nil); err == nil {
		t.Error("want an error, got none")
	}
}
