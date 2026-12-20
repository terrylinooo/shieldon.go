package enums

// AzureWafPolicyType is which Azure WAF policy the edge driver keeps its
// rules in: a Front Door policy or an Application Gateway policy.
type AzureWafPolicyType string

const (
	AzureWafPolicyTypeFrontDoor          AzureWafPolicyType = "front_door"
	AzureWafPolicyTypeApplicationGateway AzureWafPolicyType = "application_gateway"
)

// AzureWafPolicyTypes returns every AzureWafPolicyType in declaration order.
func AzureWafPolicyTypes() []AzureWafPolicyType {
	return []AzureWafPolicyType{AzureWafPolicyTypeFrontDoor, AzureWafPolicyTypeApplicationGateway}
}

// ParseAzureWafPolicyType returns the AzureWafPolicyType whose value is s.
func ParseAzureWafPolicyType(s string) (AzureWafPolicyType, bool) {
	return parse(s, AzureWafPolicyTypes())
}
