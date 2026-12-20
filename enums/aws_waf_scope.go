package enums

// AWSWAFScope is where an AWS WAF IP set lives: with the regional resources
// (an Application Load Balancer, an API Gateway, ...) or with CloudFront,
// whose IP sets are always reached in us-east-1.
type AWSWAFScope string

const (
	AWSWAFScopeRegional   AWSWAFScope = "REGIONAL"
	AWSWAFScopeCloudFront AWSWAFScope = "CLOUDFRONT"
)

// AWSWAFScopes returns every AWSWAFScope in declaration order.
func AWSWAFScopes() []AWSWAFScope { return []AWSWAFScope{AWSWAFScopeRegional, AWSWAFScopeCloudFront} }

// ParseAWSWAFScope returns the AWSWAFScope whose value is s.
func ParseAWSWAFScope(s string) (AWSWAFScope, bool) { return parse(s, AWSWAFScopes()) }
