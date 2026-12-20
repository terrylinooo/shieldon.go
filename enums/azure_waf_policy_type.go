package enums

// AzureWAFPolicyType is which Azure WAF policy the edge driver keeps its
// rules in: a Front Door policy or an Application Gateway policy.
type AzureWAFPolicyType string

const (
	AzureWAFPolicyTypeFrontDoor          AzureWAFPolicyType = "front_door"
	AzureWAFPolicyTypeApplicationGateway AzureWAFPolicyType = "application_gateway"
)

// AzureWAFPolicyTypes returns every AzureWAFPolicyType in declaration order.
func AzureWAFPolicyTypes() []AzureWAFPolicyType {
	return []AzureWAFPolicyType{AzureWAFPolicyTypeFrontDoor, AzureWAFPolicyTypeApplicationGateway}
}

// ParseAzureWAFPolicyType returns the AzureWAFPolicyType whose value is s.
func ParseAzureWAFPolicyType(s string) (AzureWAFPolicyType, bool) {
	return parse(s, AzureWAFPolicyTypes())
}
