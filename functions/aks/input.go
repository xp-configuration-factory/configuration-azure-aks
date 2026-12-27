package main

import (
	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	*parameters

	name      string // the XR's
	namespace string // the XR's
	observed  map[resource.Name]resource.ObservedComposed
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	var xr platformazurev1alpha1.AKS
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		return nil, errors.Wrap(err, "cannot convert composite resource")
	}
	p, err := parseParameters(&xr)
	if err != nil {
		return nil, err
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}
	return &input{
		parameters: p,
		name:       oxr.Resource.GetName(),
		namespace:  oxr.Resource.GetNamespace(),
		observed:   observed,
	}, nil
}

// observedString is false when the resource or the field isn't there.
func (in *input) observedString(name resource.Name, path string) (string, bool) {
	o, ok := in.observed[name]
	if !ok {
		return "", false
	}
	s, err := o.Resource.GetString(path)
	return s, err == nil
}

// oidcIssuerURL is what the cluster reports, once it does.
func (in *input) oidcIssuerURL() (string, bool) {
	return in.observedString(keyCluster, "status.atProvider.oidcIssuerUrl")
}
