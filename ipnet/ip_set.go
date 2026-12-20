package ipnet

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// ErrInvalidListEntry is wrapped by the error IPSetFromValues returns for an
// entry that is not a string.
var ErrInvalidListEntry = errors.New("ipnet: IP list entry is not a string")

type listEntryError struct{ typ string }

func (e *listEntryError) Error() string {
	return fmt.Sprintf("IP lists must contain strings, %s given.", e.typ)
}

func (e *listEntryError) Unwrap() error { return ErrInvalidListEntry }

// IPSet is a list of IP addresses and CIDR ranges, matched quickly. Single
// addresses go into a map (one lookup however long the list); ranges are
// checked one by one, in list order. Its zero value is empty.
type IPSet struct {
	addresses map[netip.Addr]string
	ranges    []IPRange
}

// NewIPSet parses every entry with ParseRange; the first invalid one is the
// error.
func NewIPSet(entries []string) (IPSet, error) {
	set := IPSet{addresses: map[netip.Addr]string{}}
	for _, entry := range entries {
		if err := set.add(entry); err != nil {
			return IPSet{}, err
		}
	}
	return set, nil
}

// IPSetFromValues builds a set from decoded values (a setting, a JSON
// list), as PHP's IpSet::from() takes any iterable. Entries are checked and
// parsed one by one, in list order, so the first bad entry is the error: an
// entry that is not a string is an error wrapping ErrInvalidListEntry, an
// invalid string one wrapping ErrInvalidRange.
//
// Decode JSON with json.Decoder.UseNumber to keep PHP's int/float wording
// for numbers exact; without it an integral float64 is reported as an int.
func IPSetFromValues(values []any) (IPSet, error) {
	set := IPSet{addresses: map[netip.Addr]string{}}
	for _, v := range values {
		s, ok := v.(string)
		if !ok {
			return IPSet{}, &listEntryError{typ: debugType(v)}
		}
		if err := set.add(s); err != nil {
			return IPSet{}, err
		}
	}
	return set, nil
}

func (s *IPSet) add(entry string) error {
	r, err := ParseRange(entry)
	if err != nil {
		return err
	}
	if r.IsSingleAddress() {
		address, _, _ := strings.Cut(trim(entry), "/")
		addr, _ := Pack(address)
		s.addresses[addr] = r.notation
	} else {
		s.ranges = append(s.ranges, r)
	}
	return nil
}

// IsEmpty reports whether the set holds no entry.
func (s IPSet) IsEmpty() bool { return len(s.addresses) == 0 && len(s.ranges) == 0 }

// Match returns the entry that contains ip, as it was written (trimmed),
// and false when none does or ip is not an address.
func (s IPSet) Match(ip string) (string, bool) {
	addr, ok := Pack(ip)
	if !ok {
		return "", false
	}
	if notation, ok := s.addresses[addr]; ok {
		return notation, true
	}
	for _, r := range s.ranges {
		if r.ContainsAddr(addr) {
			return r.notation, true
		}
	}
	return "", false
}

// Contains reports whether an entry contains ip.
func (s IPSet) Contains(ip string) bool {
	_, ok := s.Match(ip)
	return ok
}
