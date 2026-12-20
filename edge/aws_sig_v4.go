package edge

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// AWSSigV4Algorithm is the signing algorithm of Signature Version 4.
const AWSSigV4Algorithm = "AWS4-HMAC-SHA256"

// AWSSigV4 signs a request with AWS Signature Version 4 in the
// Authorization header, as the AWS documentation describes it
// (https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_sigv-create-signed-request.html),
// checked against the AWS test suite (aws_sig_v4_test.go) (PHP AwsSigV4).
//
// Every header given is signed, with the host and X-Amz-Date (and
// X-Amz-Security-Token for temporary credentials). The body's SHA-256 is
// part of the canonical request but not sent as a header, as the services
// other than S3 expect. The secret key and the session token are kept in
// secrets.
type AWSSigV4 struct {
	accessKeyID     string
	secretAccessKey vault.Secret
	region          string
	service         string
	sessionToken    vault.Secret
}

var (
	awsAccessKeyID = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)
	awsSecretKey   = regexp.MustCompile(`^[\x21-\x7E]{1,256}$`)
	awsRegion      = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$`)
	awsService     = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
)

// NewAWSSigV4 returns the signer for the credentials ("AKIA..." or, for
// temporary credentials, "ASIA..." with a sessionToken; "" for none), the
// region and the service. It returns an *InvalidSettingError when a
// credential, the region or the service is malformed; the message never
// quotes a secret.
func NewAWSSigV4(accessKeyID, secretAccessKey, region, service, sessionToken string) (*AWSSigV4, error) {
	if !awsAccessKeyID.MatchString(accessKeyID) {
		return nil, invalidSetting("aws_access_key_id", "The AWS access key id must be 1 to 128 letters and digits.")
	}
	if !awsSecretKey.MatchString(secretAccessKey) {
		return nil, invalidSetting("aws_secret_access_key", "The AWS secret access key must be printable ASCII without spaces.")
	}
	if sessionToken != "" && (len(sessionToken) > 4096 || !printableASCII.MatchString(sessionToken)) {
		return nil, invalidSetting("aws_session_token", "The AWS session token must be printable ASCII without spaces.")
	}
	if !awsRegion.MatchString(region) {
		return nil, invalidSetting("aws_region", `The AWS region must look like "us-east-1".`)
	}
	if !awsService.MatchString(service) {
		return nil, invalidSetting("", "The AWS service name must be lower-case letters, digits and hyphens.")
	}
	s := &AWSSigV4{accessKeyID: accessKeyID, secretAccessKey: vault.New(secretAccessKey), region: region, service: service}
	if sessionToken != "" {
		s.sessionToken = vault.New(sessionToken)
	}
	return s, nil
}

// AccessKeyID returns the access key id.
func (s *AWSSigV4) AccessKeyID() string { return s.accessKeyID }

// Region returns the region.
func (s *AWSSigV4) Region() string { return s.region }

// Service returns the service.
func (s *AWSSigV4) Service() string { return s.service }

// Sign returns the headers to send: headers (every one signed; the host
// is taken from rawURL) with X-Amz-Date, X-Amz-Security-Token for
// temporary credentials, and Authorization, signed at now (in UTC).
func (s *AWSSigV4) Sign(method, rawURL string, headers map[string]string, body string, now time.Time) map[string]string {
	now = now.UTC()
	date := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	signed := make(map[string]string, len(headers)+3)
	for name, value := range headers {
		signed[name] = value
	}
	signed["X-Amz-Date"] = date
	if !s.sessionToken.IsZero() {
		signed["X-Amz-Security-Token"] = s.sessionToken.Reveal()
	}

	canonical, names := AWSCanonicalRequest(method, rawURL, signed, body)
	scope := day + "/" + s.region + "/" + s.service + "/aws4_request"
	toSign := AWSSigV4Algorithm + "\n" + date + "\n" + scope + "\n" + sha256Hex(canonical)

	key := hmacSHA256([]byte("AWS4"+s.secretAccessKey.Reveal()), day)
	key = hmacSHA256(key, s.region)
	key = hmacSHA256(key, s.service)
	key = hmacSHA256(key, "aws4_request")

	signed["Authorization"] = fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		AWSSigV4Algorithm, s.accessKeyID, scope, names, hex.EncodeToString(hmacSHA256(key, toSign)))
	return signed
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

var spaceRun = regexp.MustCompile(` +`)

// AWSCanonicalRequest returns the canonical request and the signed header
// names of a request. The host is added from rawURL when headers have
// none.
func AWSCanonicalRequest(method, rawURL string, headers map[string]string, body string) (string, string) {
	parts := parseURL(rawURL)
	path := parts.path
	if path == "" {
		path = "/"
	}

	// In byte order of the names given, so that names that differ only in
	// case come out the same on every run: the last one wins.
	given := make([]string, 0, len(headers))
	for name := range headers {
		given = append(given, name)
	}
	sort.Strings(given)
	canonicalHeaders := map[string]string{}
	for _, name := range given {
		canonicalHeaders[phpstr.Lower(name)] = phpstr.Trim(spaceRun.ReplaceAllString(headers[name], " "))
	}
	if _, ok := canonicalHeaders["host"]; !ok && parts.ok {
		host := phpstr.Lower(parts.host)
		if parts.port != "" {
			host += ":" + parts.port
		}
		canonicalHeaders["host"] = host
	}

	names := make([]string, 0, len(canonicalHeaders))
	for name := range canonicalHeaders {
		names = append(names, name)
	}
	sort.Strings(names)
	var lines strings.Builder
	for _, name := range names {
		lines.WriteString(name + ":" + canonicalHeaders[name] + "\n")
	}
	signed := strings.Join(names, ";")

	canonical := strings.Join([]string{
		phpstr.Upper(method),
		canonicalPath(path),
		canonicalQuery(parts.query),
		lines.String(),
		signed,
		sha256Hex(body),
	}, "\n")
	return canonical, signed
}

// canonicalPath URI-encodes each segment of the path once more, as every
// service but S3 expects.
func canonicalPath(path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = rawURLEncode(segment)
	}
	return strings.Join(segments, "/")
}

// canonicalQuery encodes the parameters by RFC 3986 and sorts them by
// name, then value.
func canonicalQuery(query string) string {
	if query == "" {
		return ""
	}
	var pairs [][2]string
	for _, pair := range strings.Split(query, "&") {
		name, value, _ := strings.Cut(pair, "=")
		pairs = append(pairs, [2]string{rawURLEncode(rawURLDecode(name)), rawURLEncode(rawURLDecode(value))})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
	out := make([]string, len(pairs))
	for i, pair := range pairs {
		out[i] = pair[0] + "=" + pair[1]
	}
	return strings.Join(out, "&")
}

// urlParts are the parts of a URL PHP's parse_url() gives; ok is false
// when it gives none (an absolute URL without a host).
type urlParts struct {
	ok          bool
	host, port  string
	path, query string
}

// parseURL splits rawURL as PHP's parse_url() does for the URLs the
// drivers sign: "scheme://[userinfo@]host[:port]/path?query#fragment",
// the path and query as written, not decoded.
func parseURL(rawURL string) urlParts {
	scheme, rest, found := strings.Cut(rawURL, "://")
	if !found || scheme == "" {
		return urlParts{}
	}
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest = rest[:i]
	}
	end := strings.IndexAny(rest, "/?")
	if end < 0 {
		end = len(rest)
	}
	authority := rest[:end]
	rest = rest[end:]
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		authority = authority[at+1:]
	}
	if authority == "" {
		return urlParts{}
	}
	parts := urlParts{ok: true, host: authority}
	if colon := strings.LastIndexByte(authority, ':'); colon >= 0 && !strings.Contains(authority[colon:], "]") {
		parts.host = authority[:colon]
		if port, err := strconv.Atoi(authority[colon+1:]); err == nil {
			parts.port = strconv.Itoa(port)
		}
	}
	parts.path, parts.query, _ = strings.Cut(rest, "?")
	return parts
}
