package enums

// AwsWafScope is where an AWS WAF IP set lives: with the regional resources
// (an Application Load Balancer, an API Gateway, ...) or with CloudFront,
// whose IP sets are always reached in us-east-1.
type AwsWafScope string

const (
	AwsWafScopeRegional   AwsWafScope = "REGIONAL"
	AwsWafScopeCloudFront AwsWafScope = "CLOUDFRONT"
)

// AwsWafScopes returns every AwsWafScope in declaration order.
func AwsWafScopes() []AwsWafScope { return []AwsWafScope{AwsWafScopeRegional, AwsWafScopeCloudFront} }

// ParseAwsWafScope returns the AwsWafScope whose value is s.
func ParseAwsWafScope(s string) (AwsWafScope, bool) { return parse(s, AwsWafScopes()) }
