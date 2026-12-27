package main

import (
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// The API's defaults, for an XR that reaches the function without them.
const (
	defaultManagementPolicy    = "*"
	defaultAzureProviderConfig = "default"
	defaultVersion             = "1.34"
	defaultInstanceType        = "Standard_B2s"
)

// parameters are the XR's spec.parameters, defaulted.
type parameters struct {
	id                  string
	region              string
	version             string
	managementPolicies  []string // of the cluster, never empty
	azureProviderConfig string   // spec.parameters.providerConfigName, never empty
	nodes               nodes
}

type nodes struct {
	count             int
	instanceType      string
	availabilityZones []string
}

func parseParameters(xr *platformazurev1alpha1.AKS) (*parameters, error) {
	var in platformazurev1alpha1.AKSSpecParameters
	if xr.Spec != nil && xr.Spec.Parameters != nil {
		in = *xr.Spec.Parameters
	}
	n := ptr.Deref(in.Nodes, platformazurev1alpha1.AKSSpecParametersNodes{})
	var missing []string
	if in.ID == nil {
		missing = append(missing, "spec.parameters.id")
	}
	if in.Region == nil {
		missing = append(missing, "spec.parameters.region")
	}
	if n.Count == nil {
		missing = append(missing, "spec.parameters.nodes.count")
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("required but not set: %s", strings.Join(missing, ", "))
	}

	p := &parameters{
		id:                  *in.ID,
		region:              *in.Region,
		version:             string(ptr.Deref(in.Version, defaultVersion)),
		azureProviderConfig: ptr.Deref(in.ProviderConfigName, ""),
		nodes: nodes{
			count:             *n.Count,
			instanceType:      ptr.Deref(n.InstanceType, defaultInstanceType),
			availabilityZones: ptr.Deref(n.AvailabilityZones, nil),
		},
	}
	if p.azureProviderConfig == "" {
		p.azureProviderConfig = defaultAzureProviderConfig
	}
	for _, m := range ptr.Deref(in.ManagementPolicies, nil) {
		p.managementPolicies = append(p.managementPolicies, string(m))
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{defaultManagementPolicy}
	}
	return p, nil
}
