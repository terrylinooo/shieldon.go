package edge_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
)

// The Signature Version 4 test suite AWS publishes, as kept in
// https://github.com/awslabs/aws-c-auth/tree/main/tests/aws-signing-test-suite/v4
// (get-vanilla, post-vanilla, get-vanilla-query-order-key-case,
// post-header-key-sort, get-vanilla-with-session-token and
// post-x-www-form-urlencoded): the credentials, Region, service and time
// of every case, its request, and the canonical request and signature it
// expects.

const (
	sigv4Key    = "AKIDEXAMPLE"
	sigv4Secret = "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"
)

var sigv4Time = time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)

func sigv4(t *testing.T, token string) *edge.AWSSigV4 {
	t.Helper()
	s, err := edge.NewAWSSigV4(sigv4Key, sigv4Secret, "us-east-1", "service", token)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// PHP AwsSigV4Test: "signs the AWS test suite requests"
func TestSignsTheAWSTestSuiteRequests(t *testing.T) {
	const empty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	for name, c := range map[string]struct {
		method, url                      string
		headers                          map[string]string
		body, token                      string
		canonical, signedHeaders, signed string
	}{
		"get-vanilla": {
			"GET", "https://example.amazonaws.com/", nil, "", "",
			"GET\n/\n\nhost:example.amazonaws.com\nx-amz-date:20150830T123600Z\n\nhost;x-amz-date\n" + empty,
			"host;x-amz-date", "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31",
		},
		"post-vanilla": {
			"POST", "https://example.amazonaws.com/", nil, "", "",
			"POST\n/\n\nhost:example.amazonaws.com\nx-amz-date:20150830T123600Z\n\nhost;x-amz-date\n" + empty,
			"host;x-amz-date", "5da7c1a2acd57cee7505fc6676e4e544621c30862966e37dddb68e92efbe5d6b",
		},
		"get-vanilla-query-order-key-case": {
			"GET", "https://example.amazonaws.com/?Param2=value2&Param1=value1", nil, "", "",
			"GET\n/\nParam1=value1&Param2=value2\nhost:example.amazonaws.com\nx-amz-date:20150830T123600Z\n\nhost;x-amz-date\n" + empty,
			"host;x-amz-date", "b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500",
		},
		"post-header-key-sort": {
			"POST", "https://example.amazonaws.com/", map[string]string{"My-Header1": "value1"}, "", "",
			"POST\n/\n\nhost:example.amazonaws.com\nmy-header1:value1\nx-amz-date:20150830T123600Z\n\nhost;my-header1;x-amz-date\n" + empty,
			"host;my-header1;x-amz-date", "c5410059b04c1ee005303aed430f6e6645f61f4dc9e1461ec8f8916fdf18852c",
		},
		"get-vanilla-with-session-token": {
			"GET", "https://example.amazonaws.com/", nil, "", "6e86291e8372ff2a2260956d9b8aae1d763fbf315fa00fa31553b73ebf194267",
			"GET\n/\n\nhost:example.amazonaws.com\nx-amz-date:20150830T123600Z\nx-amz-security-token:6e86291e8372ff2a2260956d9b8aae1d763fbf315fa00fa31553b73ebf194267\n\nhost;x-amz-date;x-amz-security-token\n" + empty,
			"host;x-amz-date;x-amz-security-token", "07ec1639c89043aa0e3e2de82b96708f198cceab042d4a97044c66dd9f74e7f8",
		},
		// The suite signs the body's hash as a header in this case.
		"post-x-www-form-urlencoded": {
			"POST", "https://example.amazonaws.com/", map[string]string{
				"Content-Type": "application/x-www-form-urlencoded", "Content-Length": "13",
				"X-Amz-Content-Sha256": "9095672bbd1f56dfc5b65f3e153adc8731a4a654192329106275f4c7b24d0b6e",
			}, "Param1=value1", "",
			"POST\n/\n\ncontent-length:13\ncontent-type:application/x-www-form-urlencoded\nhost:example.amazonaws.com\nx-amz-content-sha256:9095672bbd1f56dfc5b65f3e153adc8731a4a654192329106275f4c7b24d0b6e\nx-amz-date:20150830T123600Z\n\ncontent-length;content-type;host;x-amz-content-sha256;x-amz-date\n9095672bbd1f56dfc5b65f3e153adc8731a4a654192329106275f4c7b24d0b6e",
			"content-length;content-type;host;x-amz-content-sha256;x-amz-date", "d3875051da38690788ef43de4db0d8f280229d82040bfac253562e56c3f20e0b",
		},
	} {
		signed := sigv4(t, c.token).Sign(c.method, c.url, c.headers, c.body, sigv4Time)
		unsigned := maps.Clone(signed)
		delete(unsigned, "Authorization")
		canonical, names := edge.AWSCanonicalRequest(c.method, c.url, unsigned, c.body)
		want := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=%s, Signature=%s", c.signedHeaders, c.signed)
		if canonical != c.canonical || names != c.signedHeaders || signed["X-Amz-Date"] != "20150830T123600Z" || signed["Authorization"] != want {
			t.Errorf("%s:\n%s\n%s\n%s", name, canonical, names, signed["Authorization"])
		}
	}
}

// PHP AwsSigV4Test: "signs in UTC whatever the time zone of the clock"
func TestSignsInUTCWhateverTheTimeZoneOfTheClock(t *testing.T) {
	taipei := sigv4Time.In(time.FixedZone("Asia/Taipei", 8*3600))
	if got := sigv4(t, "").Sign("GET", "https://example.amazonaws.com/", nil, "", taipei)["Authorization"]; !strings.HasSuffix(got, "Signature=5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31") {
		t.Error(got)
	}
}

// PHP AwsSigV4Test: "builds the canonical form of paths, queries, ports
// and header values"
func TestBuildsTheCanonicalFormOfPathsQueriesPortsAndHeaderValues(t *testing.T) {
	const empty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	canonical, _ := edge.AWSCanonicalRequest("get", "https://Example.com:8443/a b/%20c?b=2&a=x y&a=1&flag", map[string]string{"X-Spaced": "  one   two  "}, "")
	if want := strings.Join([]string{"GET", "/a%20b/%2520c", "a=1&a=x%20y&b=2&flag=", "host:example.com:8443", "x-spaced:one two", "", "host;x-spaced", empty}, "\n"); canonical != want {
		t.Errorf("canonical =\n%s", canonical)
	}
	bare, _ := edge.AWSCanonicalRequest("GET", "http:///example.com", nil, "")
	if want := strings.Join([]string{"GET", "/", "", "", "", empty}, "\n"); bare != want {
		t.Errorf("bare =\n%s", bare)
	}
	// Go only: the other shapes of URL parse_url() reads (internal/phpurl);
	// each expected prefix is what AwsSigV4::canonicalRequest() gives on PHP.
	for url, want := range map[string]string{
		"https://user:pw@example.com:x/p#frag":  "GET\n/\n\n\n", // the port "x" fails parse_url()
		"https://[2001:db8::1]:443?q=%7e#x":     "GET\n/\nq=~\nhost:[2001:db8::1]:443\n",
		"https://[2001:db8::1]/":                "GET\n/\n\nhost:[2001:db8::1]\n",
		"https://Example.com":                   "GET\n/\n\nhost:example.com\n",
		"https://example.com/?A=%7E%2F%2f":      "GET\n/\nA=~%2F%2F\nhost:example.com\n",
		"no-scheme/path":                        "GET\nno-scheme/path\n\n\n",
		"https://h:0/":                          "GET\n/\n\nhost:h:0\n",
		"://example.com/":                       "GET\n%3A//example.com/\n\n\n",
		"https://example.com/%e4%b8%ad?%zz=%41": "GET\n/%25e4%25b8%25ad\n%25zz=A\nhost:example.com\n",
	} {
		if got, _ := edge.AWSCanonicalRequest("GET", url, nil, ""); !strings.HasPrefix(got, want) {
			t.Errorf("%s:\n%q", url, got)
		}
	}
	// A host given is kept.
	if got, _ := edge.AWSCanonicalRequest("GET", "https://example.com/", map[string]string{"Host": "other.example"}, ""); !strings.Contains(got, "\nhost:other.example\n") {
		t.Error(got)
	}
}

// PHP AwsSigV4Test: "refuses malformed credentials without quoting a
// secret"
func TestRefusesMalformedCredentialsWithoutQuotingASecret(t *testing.T) {
	for name, c := range map[string]struct {
		args [5]string
		key  string
	}{
		"access key":                 {[5]string{"AKID-1", sigv4Secret, "us-east-1", "wafv2", ""}, "aws_access_key_id"},
		"secret with a space":        {[5]string{sigv4Key, "se cret", "us-east-1", "wafv2", ""}, "aws_secret_access_key"},
		"session token with a space": {[5]string{sigv4Key, sigv4Secret, "us-east-1", "wafv2", "se cret"}, "aws_session_token"},
		"session token too long":     {[5]string{sigv4Key, sigv4Secret, "us-east-1", "wafv2", strings.Repeat("a", 4097)}, "aws_session_token"},
		"region":                     {[5]string{sigv4Key, sigv4Secret, "US East", "wafv2", ""}, "aws_region"},
		"service":                    {[5]string{sigv4Key, sigv4Secret, "us-east-1", "WAF v2", ""}, ""},
	} {
		_, err := edge.NewAWSSigV4(c.args[0], c.args[1], c.args[2], c.args[3], c.args[4])
		if settingKey(t, err) != c.key || strings.Contains(err.Error(), "se cret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := sigv4(t, "")
	if s.AccessKeyID() != sigv4Key || s.Region() != "us-east-1" || s.Service() != "service" {
		t.Error(s.AccessKeyID(), s.Region(), s.Service())
	}
}

// PHP AwsSigV4Test: "keeps the secret key and session token out of
// var_dump() and serialize()"
func TestKeepsTheSecretKeyAndSessionTokenOutOfPrinting(t *testing.T) {
	signer := sigv4(t, "session-token-value")
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		for _, shown := range []string{fmt.Sprintf(verb, signer), fmt.Sprintf(verb, *signer)} {
			if strings.Contains(shown, sigv4Secret) || strings.Contains(shown, "session-token-value") {
				t.Errorf("%s: %s", verb, shown)
			}
		}
	}
}
