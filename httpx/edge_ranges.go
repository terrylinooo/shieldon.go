package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/atomicfile"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// The published address ranges of the edge networks, which ForEdge trusts
// as proxies (PHP Http\EdgeRanges).
//
// Shieldon ships them as data (edge_ranges_<edge>.go) and never fetches
// them on a request. They change from time to time, so a site refreshes
// them into a directory of its own (LoadEdgeRanges prefers a file there),
// or into a store every server shares (EdgeRangesToData and
// EdgeRangesFromData), from:
//
//   - Cloudflare: https://api.cloudflare.com/client/v4/ips;
//   - AWS: the CLOUDFRONT_ORIGIN_FACING ranges of
//     https://ip-ranges.amazonaws.com/ip-ranges.json;
//   - Azure: the AzureFrontDoor.Backend service tag of the weekly "Azure IP
//     Ranges and Service Tags" file, downloaded by hand (AzureDownload);
//   - Google publishes no feed: its load balancers connect from the ranges
//     its documentation names (130.211.0.0/22, 35.191.0.0/16 and
//     2600:2d00:1:1::/64), shipped as they are.

const (
	// AzureDownload is the page the Azure file is downloaded from.
	AzureDownload = "https://www.microsoft.com/download/details.aspx?id=56519"
	// MaxEdgeRanges is the most ranges one edge may have: far above any
	// provider's list, so a wrong file is refused rather than trusted.
	MaxEdgeRanges = 10_000
)

// EdgeSource returns where the published ranges of edge are fetched from,
// for the edges that publish them at a fixed address (Cloudflare and AWS).
func EdgeSource(edge enums.TrustedEdge) (string, bool) {
	switch edge {
	case enums.TrustedEdgeCloudflare:
		return "https://api.cloudflare.com/client/v4/ips", true
	case enums.TrustedEdgeAWS:
		return "https://ip-ranges.amazonaws.com/ip-ranges.json", true
	}
	return "", false
}

// EdgeRangesData is a list of ranges as it is kept: the shipped data, a
// refreshed file (as JSON) and a shared store's entry (PHP toArray()).
type EdgeRangesData struct {
	Updated string   `json:"updated"`
	Source  string   `json:"source"`
	Ranges  []string `json:"ranges"`
	Edited  string   `json:"edited,omitempty"`
}

// LoadEdgeRanges returns the ranges for edge: those refreshed into
// directory when it has a readable file for it (EdgeRangesFile), the
// shipped ones otherwise, with the problem when a file there could not be
// used. An empty directory means the shipped ones.
func LoadEdgeRanges(edge enums.TrustedEdge, directory string) ProxyRanges {
	problem := ""
	if directory != "" {
		file := EdgeRangesFile(edge, directory)
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			ranges, err := readEdgeRanges(edge, file)
			if err == nil {
				return ranges
			}
			problem = fmt.Sprintf("%s could not be used (%s); the ranges Shieldon ships are used instead", file, err.Error())
		}
	}
	return ShippedEdgeRanges(edge, problem)
}

func readEdgeRanges(edge enums.TrustedEdge, file string) (ProxyRanges, error) {
	body, err := os.ReadFile(file)
	if err != nil {
		return ProxyRanges{}, err
	}
	data, err := decodeJSON(body)
	if err != nil {
		return ProxyRanges{}, err
	}
	return EdgeRangesFromData(edge, data)
}

// ShippedEdgeRanges returns the ranges Shieldon ships for edge, with
// problem saying why a refreshed copy was not used, if there is one.
func ShippedEdgeRanges(edge enums.TrustedEdge, problem string) ProxyRanges {
	data := shippedData(edge)
	return ProxyRanges{
		Edge:    edge,
		Ranges:  slices.Clone(data.Ranges),
		Updated: data.Updated,
		Source:  data.Source,
		Problem: problem,
	}
}

func shippedData(edge enums.TrustedEdge) EdgeRangesData {
	switch edge {
	case enums.TrustedEdgeCloudflare:
		return shippedCloudflare
	case enums.TrustedEdgeAWS:
		return shippedAWS
	case enums.TrustedEdgeGoogle:
		return shippedGoogle
	case enums.TrustedEdgeAzure:
		return shippedAzure
	}
	return EdgeRangesData{}
}

// EdgeRangesFromData returns refreshed ranges kept as EdgeRangesToData gave
// them, checked again as they are read. data is an EdgeRangesData (or a
// pointer to one), or the same decoded from JSON into a map[string]any. It
// returns an error wrapping ErrInvalidArgument when data is not such a
// list, or holds an invalid range.
func EdgeRangesFromData(edge enums.TrustedEdge, data any) (ProxyRanges, error) {
	var d EdgeRangesData
	switch v := data.(type) {
	case EdgeRangesData:
		d = v
	case *EdgeRangesData:
		if v == nil {
			return ProxyRanges{}, invalid("not a list of ranges written by Shieldon")
		}
		d = *v
	case map[string]any:
		updated, ok1 := v["updated"].(string)
		source, ok2 := v["source"].(string)
		if !ok1 || !ok2 {
			return ProxyRanges{}, invalid("not a list of ranges written by Shieldon")
		}
		edited, _ := v["edited"].(string)
		d = EdgeRangesData{Updated: updated, Source: source, Ranges: stringList(v["ranges"]), Edited: edited}
	default:
		return ProxyRanges{}, invalid("not a list of ranges written by Shieldon")
	}
	ranges, err := canonicalRanges(edge, d.Ranges)
	if err != nil {
		return ProxyRanges{}, err
	}
	return ProxyRanges{Edge: edge, Ranges: ranges, Updated: d.Updated, Source: d.Source, Refreshed: true, Edited: d.Edited}, nil
}

// EdgeRangesToData returns ranges for EdgeRangesFromData, canonical and
// sorted; edited is when an administrator last changed them by hand, or ""
// if never. It returns an error wrapping ErrInvalidArgument when there is no
// range, too many, or an invalid one.
func EdgeRangesToData(edge enums.TrustedEdge, ranges []string, updated, source, edited string) (EdgeRangesData, error) {
	canonical, err := canonicalRanges(edge, ranges)
	if err != nil {
		return EdgeRangesData{}, err
	}
	return EdgeRangesData{Updated: updated, Source: source, Ranges: canonical, Edited: edited}, nil
}

// ManualEdgeRange returns a range an administrator adds to edge's list by
// hand, in canonical form. Besides the width a provider's list is held to,
// a private, loopback, documentation or other special-purpose range
// (ipnet.ReservedRanges) is refused, since no edge network connects from
// one. It returns an error wrapping ErrInvalidArgument otherwise.
func ManualEdgeRange(edge enums.TrustedEdge, notation string) (string, error) {
	canonical, err := canonicalRanges(edge, []string{notation})
	if err != nil {
		return "", err
	}
	cidr := canonical[0]
	parsed, _ := ipnet.ParseRange(cidr)
	for _, reserved := range ipnet.ReservedRanges() {
		r, _ := ipnet.ParseRange(reserved)
		if parsed.Overlaps(r) {
			return "", invalid(`"%s" is a private or special-purpose range (%s), not an address %s connects from; list a load balancer of your own in shieldon.trusted_proxies.proxies instead.`, phpstr.Trim(notation), reserved, edge.Label())
		}
	}
	return cidr, nil
}

// ParseEdgeRanges returns the canonical, sorted ranges in a file the
// provider publishes: Cloudflare's API answer (or its plain list, one range
// a line), AWS's ip-ranges.json, Azure's service tags file. It returns an
// error wrapping ErrInvalidArgument when the file is not what edge
// publishes, holds no range or an invalid one, or Google is asked for.
func ParseEdgeRanges(edge enums.TrustedEdge, body string) ([]string, error) {
	decoded, _ := decodeJSON([]byte(body))
	var ranges []string
	switch edge {
	case enums.TrustedEdgeCloudflare:
		if isEmptyArray(decoded) {
			ranges = strings.FieldsFunc(phpstr.Trim(body), isPCRESpace)
		} else {
			result := field(decoded, "result")
			ranges = append(stringList(field(result, "ipv4_cidrs")), stringList(field(result, "ipv6_cidrs"))...)
		}
	case enums.TrustedEdgeAWS:
		ranges = awsRanges(decoded)
	case enums.TrustedEdgeAzure:
		ranges = azureRanges(decoded)
	case enums.TrustedEdgeGoogle:
		return nil, invalid("Google publishes no list of its load balancers' ranges; the ones in its documentation are shipped.")
	}
	return canonicalRanges(edge, ranges)
}

// WriteEdgeRanges writes ranges as edge's file in directory
// (EdgeRangesFile), atomically (a temporary file renamed over the old
// one), readable by the owner and the group only, and returns the file's
// path. It returns an error wrapping ErrInvalidArgument when a range is
// invalid, and one wrapping ErrWriteFailed when the file cannot be
// written.
func WriteEdgeRanges(edge enums.TrustedEdge, ranges []string, updated, source, directory string) (string, error) {
	canonical, err := canonicalRanges(edge, ranges)
	if err != nil {
		return "", err
	}
	contents := ExportEdgeRanges(canonical, updated, source)
	file := EdgeRangesFile(edge, directory)
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		if err == nil || os.MkdirAll(directory, 0o755) != nil {
			return "", &sentenceError{msg: fmt.Sprintf("The directory %s could not be created.", directory), kind: ErrWriteFailed}
		}
	}
	if info, err := os.Stat(file); err == nil && info.IsDir() {
		return "", &sentenceError{msg: fmt.Sprintf("%s could not be written.", file), kind: ErrWriteFailed}
	}
	if err := atomicfile.Write(directory, ".edge-ranges-*", file, []byte(contents), 0o640); err != nil {
		return "", &sentenceError{msg: fmt.Sprintf("%s could not be written.", file), kind: ErrWriteFailed, cause: err}
	}
	return file, nil
}

// ExportEdgeRanges returns the file that holds ranges (canonical and
// sorted, as ParseEdgeRanges gives them), as WriteEdgeRanges writes it:
// EdgeRangesData as indented JSON.
func ExportEdgeRanges(ranges []string, updated, source string) string {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "    ")
	_ = encoder.Encode(EdgeRangesData{Updated: updated, Source: source, Ranges: ranges})
	return b.String()
}

// EdgeRangesFile returns the path of edge's file in directory:
// "<directory>/<edge>.json".
func EdgeRangesFile(edge enums.TrustedEdge, directory string) string {
	return strings.TrimRight(directory, `/\`) + string(os.PathSeparator) + string(edge) + ".json"
}

func awsRanges(decoded any) []string {
	var ranges []string
	for _, list := range [][2]string{{"prefixes", "ip_prefix"}, {"ipv6_prefixes", "ipv6_prefix"}} {
		for _, prefix := range values(field(decoded, list[0])) {
			if service, _ := field(prefix, "service").(string); service == "CLOUDFRONT_ORIGIN_FACING" {
				if r, ok := field(prefix, list[1]).(string); ok {
					ranges = append(ranges, r)
				}
			}
		}
	}
	return ranges
}

func azureRanges(decoded any) []string {
	for _, tag := range values(field(decoded, "values")) {
		if name, _ := field(tag, "name").(string); name == "AzureFrontDoor.Backend" {
			return stringList(field(field(tag, "properties"), "addressPrefixes"))
		}
	}
	return nil
}

// decodeJSON decodes one JSON document as PHP's json_decode() would accept
// it: numbers kept as json.Number, nothing but white space after it.
func decodeJSON(body []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var data any
	if err := decoder.Decode(&data); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("syntax error after the JSON value")
	}
	return data, nil
}

// field reads key of a decoded JSON object, or nil.
func field(v any, key string) any {
	if m, ok := v.(map[string]any); ok {
		return m[key]
	}
	return nil
}

// values returns the values of a decoded JSON array, or of an object in
// key order, as PHP iterates an array; nil for anything else.
func values(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case map[string]any:
		keys := make([]string, 0, len(t))
		for key := range t {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		list := make([]any, 0, len(keys))
		for _, key := range keys {
			list = append(list, t[key])
		}
		return list
	}
	return nil
}

// stringList returns the strings among the values (PHP array_filter with
// is_string).
func stringList(v any) []string {
	var list []string
	for _, value := range values(v) {
		if s, ok := value.(string); ok {
			list = append(list, s)
		}
	}
	return list
}

// isEmptyArray reports what PHP's `$json === []` does after decoding:
// nothing decoded, or an empty array or object.
func isEmptyArray(v any) bool {
	switch t := v.(type) {
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return true
}

// isPCRESpace is PCRE's \s without the u flag.
func isPCRESpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// canonicalRanges returns ranges in canonical CIDR form, without repeats,
// sorted by address version, address and prefix.
func canonicalRanges(edge enums.TrustedEdge, ranges []string) ([]string, error) {
	if len(ranges) == 0 {
		return nil, invalid("No %s range was found.", edge.Label())
	}
	if len(ranges) > MaxEdgeRanges {
		return nil, invalid("More than %d %s ranges were given.", MaxEdgeRanges, edge.Label())
	}
	type entry struct {
		cidr   string
		v4     bool
		addr   netip.Addr
		prefix int
	}
	seen := map[string]bool{}
	var entries []entry
	for _, r := range ranges {
		parsed, err := ipnet.ParseRange(phpstr.Trim(r))
		if err != nil {
			return nil, invalidFrom(err)
		}
		// A provider's range is never this wide; trusting one would let a
		// large part of the internet name its own address.
		minimum := 16
		if parsed.IsIPv4() {
			minimum = 8
		}
		if parsed.Prefix() < minimum {
			return nil, invalid(`"%s" is wider than any %s range.`, r, edge.Label())
		}
		cidr := parsed.CIDR()
		if seen[cidr] {
			continue
		}
		seen[cidr] = true
		address, _, _ := strings.Cut(cidr, "/")
		addr, _ := netip.ParseAddr(address)
		entries = append(entries, entry{cidr: cidr, v4: parsed.IsIPv4(), addr: addr, prefix: parsed.Prefix()})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.v4 != b.v4 {
			return a.v4
		}
		if c := a.addr.Compare(b.addr); c != 0 {
			return c < 0
		}
		return a.prefix < b.prefix
	})
	list := make([]string, len(entries))
	for i, e := range entries {
		list[i] = e.cidr
	}
	return list, nil
}
