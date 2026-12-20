package enums

// AzureMatchVariable is which client address a Front Door WAF rule compares:
// SocketAddr, the address that connected to Front Door, or RemoteAddr, the
// original client address taken from X-Forwarded-For, which the client can
// write. It must agree with the header Shieldon reads the client IP from.
// Application Gateway rules have RemoteAddr only, the address of the
// connection.
type AzureMatchVariable string

const (
	AzureMatchVariableSocketAddr AzureMatchVariable = "SocketAddr"
	AzureMatchVariableRemoteAddr AzureMatchVariable = "RemoteAddr"
)

// AzureMatchVariables returns every AzureMatchVariable in declaration order.
func AzureMatchVariables() []AzureMatchVariable {
	return []AzureMatchVariable{AzureMatchVariableSocketAddr, AzureMatchVariableRemoteAddr}
}

// ParseAzureMatchVariable returns the AzureMatchVariable whose value is s.
func ParseAzureMatchVariable(s string) (AzureMatchVariable, bool) {
	return parse(s, AzureMatchVariables())
}
