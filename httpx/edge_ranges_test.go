package httpx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// goSource returns the Go file that holds edge's shipped ranges, as the
// generator writes it from the PHP file (edge_ranges_<edge>.go).
func goSource(t *testing.T, edge enums.TrustedEdge, ranges httpx.ProxyRanges) []byte {
	t.Helper()
	names := map[enums.TrustedEdge]string{enums.TrustedEdgeCloudflare: "Cloudflare", enums.TrustedEdgeAWS: "AWS", enums.TrustedEdgeGoogle: "Google", enums.TrustedEdgeAzure: "Azure"}
	var b strings.Builder
	fmt.Fprintf(&b, "// Code generated from src/Core/Http/EdgeRanges/%s.php of Shieldon 3.x; DO NOT EDIT.\n", edge)
	b.WriteString("// Refresh the ranges at run time with WriteEdgeRanges or EdgeRangesToData;\n")
	b.WriteString("// edge_ranges_test.go checks this file is written as goSource writes it.\n\n")
	b.WriteString("package httpx\n\n")
	fmt.Fprintf(&b, "var shipped%s = EdgeRangesData{\n", names[edge])
	fmt.Fprintf(&b, "Updated: %q,\nSource: %q,\nRanges: []string{\n", ranges.Updated, ranges.Source)
	for _, r := range ranges.Ranges {
		fmt.Fprintf(&b, "%q,\n", r)
	}
	b.WriteString("},\n}\n")
	source, err := format.Source([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

// PHP EdgeRangesTest: "names the edges, Google also as gcp": enums
// TestTrustedEdge* tests the names, headers and hops; the labels here.
func TestEdgeRangesNamesTheEdges(t *testing.T) {
	var labels []string
	for _, edge := range enums.TrustedEdges() {
		labels = append(labels, edge.Label())
	}
	if !reflect.DeepEqual(labels, []string{"Cloudflare", "Amazon CloudFront", "Google Cloud Load Balancing", "Azure Front Door"}) {
		t.Fatal(labels)
	}
	if cloudflare, ok := httpx.EdgeSource(enums.TrustedEdgeCloudflare); !ok || cloudflare != "https://api.cloudflare.com/client/v4/ips" {
		t.Fatal(cloudflare)
	}
	if aws, ok := httpx.EdgeSource(enums.TrustedEdgeAWS); !ok || aws != "https://ip-ranges.amazonaws.com/ip-ranges.json" {
		t.Fatal(aws)
	}
	if _, ok := httpx.EdgeSource(enums.TrustedEdgeAzure); ok {
		t.Fatal("azure source")
	}
}

// PHP EdgeRangesTest: "refuses an unknown edge"
func TestEdgeRangesRefusesAnUnknownEdge(t *testing.T) {
	if _, err := enums.TrustedEdgeFromName("akamai"); err == nil || !strings.Contains(err.Error(), `cloudflare, aws, google (or gcp) or azure, "akamai" given`) {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "ships every edge's ranges, written as export() writes them"
func TestEdgeRangesShipsEveryEdgesRanges(t *testing.T) {
	date := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	for _, edge := range enums.TrustedEdges() {
		ranges := httpx.LoadEdgeRanges(edge, "")
		if len(ranges.Ranges) == 0 || ranges.Refreshed || ranges.Problem != "" || !date.MatchString(ranges.Updated) || ranges.Edge != edge {
			t.Errorf("%s: %+v", edge, ranges)
		}
		// Canonical and sorted, as a refresh would write them.
		data, err := httpx.EdgeRangesToData(edge, ranges.Ranges, ranges.Updated, ranges.Source, "")
		if err != nil || !reflect.DeepEqual(data.Ranges, ranges.Ranges) {
			t.Errorf("%s: not canonical: %v", edge, err)
		}
		file, err := os.ReadFile("edge_ranges_" + string(edge) + ".go")
		if err != nil || string(file) != string(goSource(t, edge, ranges)) {
			t.Errorf("%s: edge_ranges_%s.go is not written as goSource writes it (%v)", edge, edge, err)
		}
	}
}

// PHP EdgeRangesTest: "ships the ranges Google documents for its load balancers"
func TestEdgeRangesShipsTheRangesGoogleDocuments(t *testing.T) {
	if got := httpx.LoadEdgeRanges(enums.TrustedEdgeGoogle, "").Ranges; !reflect.DeepEqual(got, []string{"35.191.0.0/16", "130.211.0.0/22", "2600:2d00:1:1::/64"}) {
		t.Fatal(got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func parse(t *testing.T, edge enums.TrustedEdge, body string) []string {
	t.Helper()
	ranges, err := httpx.ParseEdgeRanges(edge, body)
	if err != nil {
		t.Fatal(err)
	}
	return ranges
}

// PHP EdgeRangesTest: "reads Cloudflare's API answer and its plain list"
func TestEdgeRangesReadsCloudflaresAPIAnswerAndItsPlainList(t *testing.T) {
	api := mustJSON(t, map[string]any{"result": map[string]any{"ipv4_cidrs": []string{"173.245.48.0/20", "103.21.244.0/22"}, "ipv6_cidrs": []string{"2400:cb00::/32"}}, "success": true})
	if got := parse(t, enums.TrustedEdgeCloudflare, api); !reflect.DeepEqual(got, []string{"103.21.244.0/22", "173.245.48.0/20", "2400:cb00::/32"}) {
		t.Fatal(got)
	}
	if got := parse(t, enums.TrustedEdgeCloudflare, "173.245.48.0/20\n2400:cb00::/32\n"); !reflect.DeepEqual(got, []string{"173.245.48.0/20", "2400:cb00::/32"}) {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "reads the CloudFront origin-facing ranges of ip-ranges.json"
func TestEdgeRangesReadsTheCloudFrontOriginFacingRanges(t *testing.T) {
	body := mustJSON(t, map[string]any{
		"syncToken": "1", "createDate": "2026-12-11-04-37-05",
		"prefixes": []any{
			map[string]any{"ip_prefix": "13.32.0.0/15", "service": "CLOUDFRONT"},
			map[string]any{"ip_prefix": "15.158.0.0/16", "service": "CLOUDFRONT_ORIGIN_FACING"},
			map[string]any{"ip_prefix": "15.158.0.0/16", "service": "CLOUDFRONT_ORIGIN_FACING"},
			"odd",
		},
		"ipv6_prefixes": []any{map[string]any{"ipv6_prefix": "2600:9000:2000::/38", "service": "CLOUDFRONT_ORIGIN_FACING"}},
	})
	if got := parse(t, enums.TrustedEdgeAWS, body); !reflect.DeepEqual(got, []string{"15.158.0.0/16", "2600:9000:2000::/38"}) {
		t.Fatal(got)
	}
	// Go: a list written as an object is read in key order, as PHP
	// iterates it; the same address under two prefixes sorts by prefix.
	object := `{"prefixes": {"b": {"ip_prefix": "10.0.0.0/8", "service": "CLOUDFRONT_ORIGIN_FACING"}, "a": {"ip_prefix": "10.0.0.0/16", "service": "CLOUDFRONT_ORIGIN_FACING"}, "c": {"ip_prefix": 7, "service": "CLOUDFRONT_ORIGIN_FACING"}}}`
	if got := parse(t, enums.TrustedEdgeAWS, object); !reflect.DeepEqual(got, []string{"10.0.0.0/8", "10.0.0.0/16"}) {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "reads the AzureFrontDoor.Backend tag of the service tags file"
func TestEdgeRangesReadsTheAzureFrontDoorBackendTag(t *testing.T) {
	body := mustJSON(t, map[string]any{"changeNumber": 430, "values": []any{
		map[string]any{"name": "AzureFrontDoor.Frontend", "properties": map[string]any{"addressPrefixes": []string{"4.0.0.0/24"}}},
		map[string]any{"name": "AzureFrontDoor.Backend", "properties": map[string]any{"addressPrefixes": []string{"13.73.248.8/29", "2603:1000:4::600/123"}}},
	}})
	if got := parse(t, enums.TrustedEdgeAzure, body); !reflect.DeepEqual(got, []string{"13.73.248.8/29", "2603:1000:4::600/123"}) {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "refuses a file that is not the provider's, or a range it would never publish"
func TestEdgeRangesRefusesAFileThatIsNotTheProviders(t *testing.T) {
	for name, c := range map[string]struct {
		edge    enums.TrustedEdge
		body    string
		message string
	}{
		"nothing":      {enums.TrustedEdgeAWS, "{}", "No Amazon CloudFront range was found."},
		"no Azure tag": {enums.TrustedEdgeAzure, `{"values":[]}`, "No Azure Front Door range was found."},
		"empty":        {enums.TrustedEdgeCloudflare, "  ", "No Cloudflare range was found."},
		"not a range":  {enums.TrustedEdgeCloudflare, "html", "not a valid IP address or CIDR range"},
		"too wide":     {enums.TrustedEdgeCloudflare, "0.0.0.0/0", `"0.0.0.0/0" is wider than any Cloudflare range.`},
		"too wide v6":  {enums.TrustedEdgeCloudflare, "2000::/3", "wider than any"},
		"Google":       {enums.TrustedEdgeGoogle, "{}", "Google publishes no list"},
		"a JSON value": {enums.TrustedEdgeCloudflare, "7", "not a valid IP address or CIDR range"},
		"a JSON list":  {enums.TrustedEdgeCloudflare, "[]", "not a valid IP address or CIDR range"},
	} {
		if _, err := httpx.ParseEdgeRanges(c.edge, c.body); !errors.Is(err, httpx.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP EdgeRangesTest: "refuses more ranges than any provider has"
func TestEdgeRangesRefusesMoreRangesThanAnyProviderHas(t *testing.T) {
	lines := make([]string, httpx.MaxEdgeRanges+1)
	for i := range lines {
		lines[i] = fmt.Sprintf("10.%d.%d.0/24", i/256, i%256)
	}
	if _, err := httpx.ParseEdgeRanges(enums.TrustedEdgeCloudflare, strings.Join(lines, "\n")); !errors.Is(err, httpx.ErrInvalidArgument) || !strings.Contains(err.Error(), "More than 10000 Cloudflare ranges") {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "writes refreshed ranges that load() prefers"
func TestEdgeRangesWritesRefreshedRangesThatLoadPrefers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ranges")
	file, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"198.41.128.0/17", "173.245.48.0/20"}, "2026-12-12", "https://api.cloudflare.com/client/v4/ips", dir+"/")
	if err != nil {
		t.Fatal(err)
	}
	ranges := httpx.LoadEdgeRanges(enums.TrustedEdgeCloudflare, dir)
	info, _ := os.Stat(file)
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".edge-ranges-*"))
	if file != filepath.Join(dir, "cloudflare.json") || info.Mode().Perm() != 0o640 || !reflect.DeepEqual(ranges.Ranges, []string{"173.245.48.0/20", "198.41.128.0/17"}) ||
		ranges.Updated != "2026-12-12" || !ranges.Refreshed || len(leftovers) != 0 {
		t.Fatalf("%s %+v", file, ranges)
	}
	if httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, dir).Refreshed || httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, "").Refreshed {
		t.Fatal("aws refreshed")
	}
	contents, _ := os.ReadFile(file)
	if string(contents) != httpx.ExportEdgeRanges(ranges.Ranges, "2026-12-12", "https://api.cloudflare.com/client/v4/ips") {
		t.Fatalf("%s", contents)
	}
	if _, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"nope"}, "x", "y", dir); !errors.Is(err, httpx.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "falls back to the shipped ranges, and says why, when a refreshed file is broken"
func TestEdgeRangesFallsBackToTheShippedRangesWhenARefreshedFileIsBroken(t *testing.T) {
	for name, contents := range map[string]string{
		"not a list":    "7",
		"a bad range":   `{"updated": "x", "source": "y", "ranges": ["nope"]}`,
		"no ranges":     `{"updated": "x", "source": "y"}`,
		"not JSON":      `{"updated": `,
		"trailing data": `{"updated": "x", "source": "y", "ranges": ["173.245.48.0/20"]} x`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "aws.json"), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		ranges := httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, dir)
		if ranges.Refreshed || !reflect.DeepEqual(ranges.Ranges, httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, "").Ranges) ||
			!strings.Contains(ranges.Problem, filepath.Join(dir, "aws.json")+" could not be used (") || !strings.Contains(ranges.Problem, "the ranges Shieldon ships are used instead") {
			t.Errorf("%s: %+v", name, ranges.Problem)
		}
	}
}

// Go: a refreshed file that cannot be read is a problem too.
func TestEdgeRangesFallsBackWhenTheRefreshedFileCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads anything")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aws.json"), []byte("{}"), 0o200); err != nil {
		t.Fatal(err)
	}
	if ranges := httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, dir); ranges.Refreshed || !strings.Contains(ranges.Problem, "permission denied") {
		t.Fatal(ranges.Problem)
	}
}

// PHP EdgeRangesTest: "keeps refreshed ranges as an array for a shared store, checked again as they are read"
func TestEdgeRangesKeepsRefreshedRangesAsDataForASharedStore(t *testing.T) {
	data, err := httpx.EdgeRangesToData(enums.TrustedEdgeCloudflare, []string{"198.41.128.0/17", "173.245.48.0/20"}, "2026-12-12", "https://api.cloudflare.com/client/v4/ips", "")
	if err != nil {
		t.Fatal(err)
	}
	want := httpx.EdgeRangesData{Updated: "2026-12-12", Source: "https://api.cloudflare.com/client/v4/ips", Ranges: []string{"173.245.48.0/20", "198.41.128.0/17"}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("%+v", data)
	}
	// As kept, as a pointer, and as decoded from JSON by a store.
	var decoded any
	if err := json.Unmarshal([]byte(mustJSON(t, data)), &decoded); err != nil {
		t.Fatal(err)
	}
	for name, kept := range map[string]any{"value": data, "pointer": &data, "decoded": decoded} {
		ranges, err := httpx.EdgeRangesFromData(enums.TrustedEdgeCloudflare, kept)
		if err != nil || !reflect.DeepEqual(ranges.Ranges, want.Ranges) || !ranges.Refreshed || ranges.Updated != "2026-12-12" {
			t.Errorf("%s: %+v %v", name, ranges, err)
		}
	}
	if httpx.ShippedEdgeRanges(enums.TrustedEdgeAWS, "why").Problem != "why" || !reflect.DeepEqual(httpx.ShippedEdgeRanges(enums.TrustedEdgeAWS, ""), httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, "")) {
		t.Fatal("shipped")
	}
	if _, err := httpx.EdgeRangesToData(enums.TrustedEdgeCloudflare, nil, "x", "y", ""); !errors.Is(err, httpx.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "keeps when an administrator edited the ranges"
func TestEdgeRangesKeepsWhenAnAdministratorEditedTheRanges(t *testing.T) {
	data, _ := httpx.EdgeRangesToData(enums.TrustedEdgeCloudflare, []string{"173.245.48.0/20"}, "2026-12-12", "https://api.cloudflare.com/client/v4/ips", "2026-12-13")
	ranges, err := httpx.EdgeRangesFromData(enums.TrustedEdgeCloudflare, data)
	if err != nil || data.Edited != "2026-12-13" || ranges.Edited != "2026-12-13" {
		t.Fatal(err, ranges)
	}
	odd := map[string]any{"updated": "x", "source": "y", "ranges": []any{"173.245.48.0/20"}, "edited": 7}
	if ranges, err := httpx.EdgeRangesFromData(enums.TrustedEdgeCloudflare, odd); err != nil || ranges.Edited != "" {
		t.Fatal(err, ranges)
	}
	if httpx.ShippedEdgeRanges(enums.TrustedEdgeCloudflare, "").Edited != "" {
		t.Fatal("shipped edited")
	}
}

// PHP EdgeRangesTest: "takes a public range added by hand, in canonical form"
func TestEdgeRangesTakesAPublicRangeAddedByHand(t *testing.T) {
	if got, err := httpx.ManualEdgeRange(enums.TrustedEdgeCloudflare, " 104.16.0.1/13 "); err != nil || got != "104.16.0.0/13" {
		t.Fatal(got, err)
	}
	if got, err := httpx.ManualEdgeRange(enums.TrustedEdgeAWS, "2600:9000::1"); err != nil || got != "2600:9000::1/128" {
		t.Fatal(got, err)
	}
}

// PHP EdgeRangesTest: "refuses a range added by hand that no edge connects from"
func TestEdgeRangesRefusesARangeAddedByHandThatNoEdgeConnectsFrom(t *testing.T) {
	for name, c := range map[string][2]string{
		"every address":          {"0.0.0.0/0", "is wider than any Cloudflare range"},
		"too wide":               {"8.0.0.0/7", "is wider than any Cloudflare range"},
		"private":                {"10.1.0.0/16", `"10.1.0.0/16" is a private or special-purpose range (10.0.0.0/8)`},
		"loopback":               {"::1", "is a private or special-purpose range (::1/128)"},
		"covers a private range": {"172.0.0.0/8", "is a private or special-purpose range (172.16.0.0/12)"},
		"not a range":            {"nope", "is not a valid IP address or CIDR range"},
	} {
		if _, err := httpx.ManualEdgeRange(enums.TrustedEdgeCloudflare, c[0]); !errors.Is(err, httpx.ErrInvalidArgument) || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := httpx.ManualEdgeRange(enums.TrustedEdgeCloudflare, "nope"); !errors.Is(err, ipnet.ErrInvalidRange) {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "refuses an array that does not hold valid ranges"
func TestEdgeRangesRefusesDataThatDoesNotHoldValidRanges(t *testing.T) {
	for name, data := range map[string]any{
		"not an array":  false,
		"a nil pointer": (*httpx.EdgeRangesData)(nil),
		"no date":       map[string]any{"source": "y", "ranges": []any{"173.245.48.0/20"}},
		"no ranges":     map[string]any{"updated": "x", "source": "y", "ranges": []any{}},
	} {
		if _, err := httpx.EdgeRangesFromData(enums.TrustedEdgeCloudflare, data); !errors.Is(err, httpx.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP EdgeRangesTest: "says when the ranges cannot be written"
func TestEdgeRangesSaysWhenTheRangesCannotBeWritten(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(dir, []byte("a file, not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{dir, filepath.Join(dir, "sub")} {
		_, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"173.245.48.0/20"}, "x", "y", target)
		if !errors.Is(err, httpx.ErrWriteFailed) || !strings.Contains(err.Error(), "could not be created") {
			t.Errorf("%s: %v", target, err)
		}
	}
}

// PHP EdgeRangesTest: "says when the file cannot be written"
func TestEdgeRangesSaysWhenTheFileCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "cloudflare.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"173.245.48.0/20"}, "x", "y", dir)
	if !errors.Is(err, httpx.ErrWriteFailed) || !strings.Contains(err.Error(), "cloudflare.json could not be written.") {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		return
	}
	// A directory that is not writable.
	locked := t.TempDir()
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"173.245.48.0/20"}, "x", "y", locked); !errors.Is(err, httpx.ErrWriteFailed) || !strings.Contains(err.Error(), "could not be written") {
		t.Fatal(err)
	}
}

// PHP EdgeRangesTest: "reads the client from each edge's header, only from the edge's own ranges"
func TestEdgeRangesReadsTheClientFromEachEdgesHeader(t *testing.T) {
	cloudflare := must(t)(httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, nil))
	azure := must(t)(httpx.ForEdge(enums.TrustedEdgeAzure, nil, nil))
	frontDoor, _, _ := strings.Cut(httpx.LoadEdgeRanges(enums.TrustedEdgeAzure, "").Ranges[0], "/")
	if got := cloudflare.ClientIPFrom("173.245.48.1", map[string]string{"cf-connecting-ip": "8.8.8.8", "x-forwarded-for": "1.1.1.1"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
	if got := cloudflare.ClientIPFrom("8.8.4.4", map[string]string{"cf-connecting-ip": "1.1.1.1"}); got != "8.8.4.4" {
		t.Fatal(got)
	}
	if got := azure.ClientIPFrom(frontDoor, map[string]string{"x-azure-socketip": "8.8.8.8", "x-azure-clientip": "1.1.1.1"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
}

func must(t *testing.T) func(*httpx.VisitorFactory, error) *httpx.VisitorFactory {
	return func(f *httpx.VisitorFactory, err error) *httpx.VisitorFactory {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
}

// PHP EdgeRangesTest: "walks CloudFront and a load balancer of your own"
func TestEdgeRangesWalksCloudFrontAndALoadBalancerOfYourOwn(t *testing.T) {
	aws := must(t)(httpx.ForEdge(enums.TrustedEdgeAWS, nil, []string{"10.0.0.0/16"}))
	edgeIP, _, _ := strings.Cut(httpx.LoadEdgeRanges(enums.TrustedEdgeAWS, "").Ranges[0], "/")
	if got := aws.ClientIPFrom("10.0.3.7", map[string]string{"x-forwarded-for": "6.6.6.6, 8.8.8.8, " + edgeIP}); got != "8.8.8.8" {
		t.Fatal(got)
	}
	if got := aws.ClientIPFrom(edgeIP, map[string]string{"x-forwarded-for": "6.6.6.6, 8.8.8.8"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "skips the address Google's load balancer appends"
func TestEdgeRangesSkipsTheAddressGooglesLoadBalancerAppends(t *testing.T) {
	ranges := httpx.ProxyRanges{Edge: enums.TrustedEdgeGoogle, Ranges: []string{"35.191.0.0/16"}, Updated: "x", Source: "y"}
	google := must(t)(httpx.ForEdge(enums.TrustedEdgeGoogle, &ranges, nil))
	for remote, c := range map[string][2]string{
		"35.191.1.2": {"6.6.6.6, 8.8.8.8, 34.120.0.9", "8.8.8.8"},
		"9.9.9.9":    {"8.8.8.8, 34.120.0.9", "9.9.9.9"},
	} {
		if got := google.ClientIPFrom(remote, map[string]string{"x-forwarded-for": c[0]}); got != c[1] {
			t.Errorf("%s: %s", remote, got)
		}
	}
	if got := google.ClientIPFrom("35.191.1.2", map[string]string{"x-forwarded-for": "34.120.0.9"}); got != "35.191.1.2" {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "skips the trailing entries only after a proxy that appends them"
func TestEdgeRangesSkipsTheTrailingEntriesOnlyAfterAProxyThatAppendsThem(t *testing.T) {
	f := must(t)(httpx.NewVisitorFactory([]string{"10.0.0.0/8", "35.191.0.0/16"}, httpx.WithTrailingHops(1, "35.191.0.0/16")))
	everyProxy := must(t)(httpx.NewVisitorFactory([]string{"10.0.0.0/8"}, httpx.WithTrailingHops(1)))
	if got := f.ClientIPFrom("10.1.2.3", map[string]string{"x-forwarded-for": "6.6.6.6, 8.8.8.8, 34.1.1.1, 35.191.0.9"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
	if got := f.ClientIPFrom("10.1.2.3", map[string]string{"x-forwarded-for": "8.8.8.8"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
	if got := everyProxy.ClientIPFrom("10.1.2.3", map[string]string{"x-forwarded-for": "8.8.8.8, 10.9.9.9"}); got != "8.8.8.8" {
		t.Fatal(got)
	}
}

// PHP EdgeRangesTest: "refuses trailing hops out of range"
func TestEdgeRangesRefusesTrailingHopsOutOfRange(t *testing.T) {
	for _, hops := range []int{-1, 11} {
		if _, err := httpx.NewVisitorFactory(nil, httpx.WithTrailingHops(hops)); !errors.Is(err, httpx.ErrInvalidArgument) || !strings.Contains(err.Error(), "between 0 and 10") {
			t.Errorf("%d: %v", hops, err)
		}
	}
}

// Go: an edge Shieldon does not know has no shipped ranges.
func TestEdgeRangesShipsNothingForAnUnknownEdge(t *testing.T) {
	if ranges := httpx.ShippedEdgeRanges(enums.TrustedEdge("akamai"), ""); len(ranges.Ranges) != 0 {
		t.Fatal(ranges)
	}
}

// Go only: a factory remembers the edge and the ranges ForEdge set it up
// with, which the admin panel shows as the trusted-proxy preset.
func TestForEdgeRemembersItsEdgeAndRanges(t *testing.T) {
	ranges := httpx.ProxyRanges{Edge: enums.TrustedEdgeGoogle, Ranges: []string{"35.191.0.0/16"}, Updated: "x", Source: "y"}
	google := must(t)(httpx.ForEdge(enums.TrustedEdgeGoogle, &ranges, []string{"10.0.0.0/8"}))
	ranges.Ranges[0] = "changed"
	got, ok := google.EdgeRanges()
	if google.Edge() != enums.TrustedEdgeGoogle || !ok || !reflect.DeepEqual(got.Ranges, []string{"35.191.0.0/16"}) || got.Updated != "x" {
		t.Fatal(google.Edge(), got, ok)
	}
	got.Ranges[0] = "changed"
	if again, _ := google.EdgeRanges(); again.Ranges[0] != "35.191.0.0/16" {
		t.Fatal(again)
	}
	plain := must(t)(httpx.NewVisitorFactory([]string{"10.0.0.0/8"}))
	if _, ok := plain.EdgeRanges(); plain.Edge() != "" || ok {
		t.Fatal(plain.Edge(), ok)
	}
	if _, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"not a range"}); !errors.Is(err, httpx.ErrInvalidArgument) {
		t.Fatal(err)
	}
}
