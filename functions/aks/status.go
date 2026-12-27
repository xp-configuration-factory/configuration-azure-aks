package main

// statusOf is the XR's status by field path: what the cluster reports. Other
// configurations read it instead of observing the cluster themselves. A field
// that isn't reported yet is left out.
func statusOf(in *input) map[string]any {
	s := map[string]any{}
	set := func(path, value string, ok bool) {
		if ok {
			s[path] = value
		}
	}
	name, ok := in.observedString(keyCluster, "metadata.name")
	set("status.aks.clusterName", name, ok)
	url, ok := in.oidcIssuerURL()
	set("status.aks.oidcUrl", url, ok)
	principal, ok := in.observedString(keyCluster, "status.atProvider.identity.principalId")
	set("status.aks.identityPrincipalId", principal, ok)
	size, ok := in.observedString(keyCluster, "status.atProvider.defaultNodePool.vmSize")
	set("status.aks.nodes.vmSize", size, ok)
	return s
}
