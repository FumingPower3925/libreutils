package netcalc

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
	"strings"
	"testing"
)

func calc(t *testing.T, input string) Result {
	t.Helper()
	r, err := Calculate(input)
	if err != nil {
		t.Fatalf("Calculate(%q): %v", input, err)
	}
	return r
}

func TestIPv4(t *testing.T) {
	r := calc(t, "192.168.1.42/24")
	for name, pair := range map[string][2]string{
		"address": {r.Address, "192.168.1.42"}, "cidr": {r.CIDR, "192.168.1.0/24"}, "network": {r.Network, "192.168.1.0"}, "broadcast": {r.Broadcast, "192.168.1.255"},
		"mask": {r.Mask, "255.255.255.0"}, "wildcard": {r.Wildcard, "0.0.0.255"}, "first": {r.FirstHost, "192.168.1.1"}, "last": {r.LastHost, "192.168.1.254"},
		"total": {r.Total, "256"}, "usable": {r.Usable, "254"}, "class": {r.Class, "C"}, "scope": {r.Scope, "RFC 1918 Private"},
		"binary address": {r.BinaryAddress, "11000000.10101000.00000001.00101010"}, "binary mask": {r.BinaryMask, "11111111.11111111.11111111.00000000"},
		"binary network": {r.BinaryNetwork, "11000000.10101000.00000001.00000000"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", name, pair[0], pair[1])
		}
	}

	r = calc(t, "10.0.0.0/8")
	if r.Network != "10.0.0.0" || r.Broadcast != "10.255.255.255" || r.Mask != "255.0.0.0" || r.Usable != "16777214" || r.Total != "16777216" || r.Class != "A" || r.Scope != "RFC 1918 Private" {
		t.Errorf("10.0.0.0/8 is %+v", r)
	}
	r = calc(t, "172.16.5.4/12")
	if r.Network != "172.16.0.0" || r.Last != "172.31.255.255" || r.Scope != "RFC 1918 Private" || r.Class != "B" {
		t.Errorf("172.16.5.4/12 is %+v", r)
	}
	r = calc(t, "0.0.0.0/0")
	if r.Mask != "0.0.0.0" || r.Wildcard != "255.255.255.255" || r.Total != "4294967296" || r.Usable != "4294967294" || r.FirstHost != "0.0.0.1" || r.LastHost != "255.255.255.254" {
		t.Errorf("0.0.0.0/0 is %+v", r)
	}
	r = calc(t, "192.168.1.5/31")
	if r.Broadcast != "" || r.FirstHost != "192.168.1.4" || r.LastHost != "192.168.1.5" || r.Usable != "2" || r.Total != "2" {
		t.Errorf("a /31 is %+v", r)
	}
	r = calc(t, "8.8.8.8")
	if r.Prefix != 32 || r.Broadcast != "" || r.FirstHost != "8.8.8.8" || r.LastHost != "8.8.8.8" || r.Usable != "1" || r.Scope != "Global Unicast (public)" {
		t.Errorf("a single host is %+v", r)
	}
	r = calc(t, "192.168.1.42 255.255.255.0")
	if r.Prefix != 24 || r.Network != "192.168.1.0" {
		t.Errorf("address and mask gave %+v", r)
	}
	r = calc(t, "192.168.1.42/255.255.255.192")
	if r.Prefix != 26 || r.Network != "192.168.1.0" || r.Broadcast != "192.168.1.63" {
		t.Errorf("address/mask gave %+v", r)
	}
	for input, scope := range map[string]string{
		"127.0.0.1": "Loopback", "169.254.3.4": "Link-Local", "100.64.0.1/10": "CGNAT Shared Address Space (RFC 6598)", "100.128.0.1": "Global Unicast (public)",
		"192.0.2.10": "Documentation (TEST-NET-1, RFC 5737)", "198.51.100.1": "Documentation (TEST-NET-2, RFC 5737)", "203.0.113.9": "Documentation (TEST-NET-3, RFC 5737)",
		"224.0.0.1": "Multicast", "240.0.0.1": "Reserved (Class E)", "255.255.255.255": "Limited Broadcast", "172.32.0.1": "Global Unicast (public)", "172.31.255.255": "RFC 1918 Private",
		"198.19.255.255": "Benchmarking (RFC 2544)", "192.168.255.255": "RFC 1918 Private", "1.1.1.1": "Global Unicast (public)",
	} {
		if got := calc(t, input).Scope; got != scope {
			t.Errorf("%s is %q, want %q", input, got, scope)
		}
	}
	for input, class := range map[string]string{"1.2.3.4": "A", "127.0.0.1": "A", "128.0.0.1": "B", "191.255.0.0": "B", "192.0.0.1": "C", "223.1.1.1": "C", "224.0.0.1": "D", "239.255.255.255": "D", "240.0.0.0": "E"} {
		if got := calc(t, input).Class; got != class {
			t.Errorf("%s is class %q, want %q", input, got, class)
		}
	}
}

func TestIPv6(t *testing.T) {
	r := calc(t, "2001:db8::1/64")
	for name, pair := range map[string][2]string{
		"address": {r.Address, "2001:db8::1"}, "cidr": {r.CIDR, "2001:db8::/64"}, "network": {r.Network, "2001:db8::"}, "mask": {r.Mask, "ffff:ffff:ffff:ffff::"},
		"wildcard": {r.Wildcard, "::ffff:ffff:ffff:ffff"}, "first": {r.FirstHost, "2001:db8::1"}, "last": {r.LastHost, "2001:db8::ffff:ffff:ffff:ffff"},
		"last address": {r.Last, "2001:db8::ffff:ffff:ffff:ffff"}, "total": {r.Total, "18446744073709551616"}, "usable": {r.Usable, "18446744073709551615"}, "class": {r.Class, ""},
		"scope": {r.Scope, "Documentation (RFC 3849)"}, "broadcast": {r.Broadcast, ""},
		"binary address": {r.BinaryAddress, "0010000000000001:0000110110111000:0000000000000000:0000000000000000:0000000000000000:0000000000000000:0000000000000000:0000000000000001"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", name, pair[0], pair[1])
		}
	}
	for input, want := range map[string]string{
		"::1": "Loopback", "::": "Unspecified", "fe80::1/10": "Link-Local", "fd12:3456::1": "Unique Local (RFC 4193, private)", "ff02::1": "Multicast",
		"2606:4700::1111": "Global Unicast", "2002:c000:204::1": "6to4", "64:ff9b::1.2.3.4": "NAT64 (IPv4 and IPv6 translation)", "::ffff:1.2.3.4": "IPv4-mapped",
		"2001:0::1": "Teredo tunneling", "4000::1": "Reserved", "100::1": "Discard-Only (RFC 6666)",
	} {
		if got := calc(t, input).Scope; got != want {
			t.Errorf("%s is %q, want %q", input, got, want)
		}
	}
	r = calc(t, "2001:db8::/127")
	if r.FirstHost != "2001:db8::" || r.LastHost != "2001:db8::1" || r.Usable != "2" {
		t.Errorf("a /127 is %+v", r)
	}
	r = calc(t, "2001:db8::5/128")
	if r.FirstHost != "2001:db8::5" || r.LastHost != "2001:db8::5" || r.Usable != "1" || r.Total != "1" {
		t.Errorf("a /128 is %+v", r)
	}
	r = calc(t, "::/0")
	if r.Total != "340282366920938463463374607431768211456" || r.Mask != "::" || r.Last != "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff" {
		t.Errorf("::/0 is %+v", r)
	}
	r = calc(t, "2001:db8::/32")
	if r.Mask != "ffff:ffff::" || r.Last != "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff" {
		t.Errorf("a /32 is %+v", r)
	}
}

func TestParseAndFormatAddresses(t *testing.T) {
	for input, want := range map[string]string{
		"2001:0db8:0000:0000:0000:0000:0000:0001": "2001:db8::1",
		"2001:db8:0:0:1:0:0:1":                    "2001:db8::1:0:0:1",
		"2001:db8::0:1":                           "2001:db8::1",
		"1:0:0:2:0:0:0:3":                         "1:0:0:2::3",
		"1:0:0:0:2:0:0:3":                         "1::2:0:0:3",
		"0:0:0:0:0:0:0:0":                         "::",
		"::FFFF:10.0.0.1":                         "::ffff:a00:1",
		"1:2:3:4:5:6:7::":                         "1:2:3:4:5:6:7:0",
		"::2:3:4:5:6:7:8":                         "0:2:3:4:5:6:7:8",
		"1::":                                     "1::",
		"1:2:3:4:5:6:1.2.3.4":                     "1:2:3:4:5:6:102:304",
		"  10.1.2.3 ":                             "10.1.2.3",
	} {
		a, err := ParseAddr(input)
		if err != nil || a.String() != want {
			t.Errorf("ParseAddr(%q) = %q, %v; want %q", input, a.String(), err, want)
		}
	}
}

// netip is the reference for what an address is.
func TestAgainstNetIP(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 3000 {
		var text string
		switch rng.IntN(3) {
		case 0:
			text = fmt.Sprintf("%d.%d.%d.%d", rng.IntN(256), rng.IntN(256), rng.IntN(256), rng.IntN(256))
		case 1:
			groups := make([]string, 8)
			for i := range groups {
				groups[i] = fmt.Sprintf("%x", []int{0, 0, 1, rng.IntN(65536)}[rng.IntN(4)])
			}
			text = strings.Join(groups, ":")
		default:
			var a [16]byte
			for i := range a {
				if rng.IntN(3) == 0 {
					a[i] = byte(rng.UintN(256))
				}
			}
			text = netip.AddrFrom16(a).String()
			if strings.Contains(text, ".") {
				continue // IPv4-mapped addresses are written differently
			}
		}
		want, err := netip.ParseAddr(text)
		if err != nil {
			t.Fatalf("netip rejects %q: %v", text, err)
		}
		got, err := ParseAddr(text)
		if err != nil || got.String() != want.String() {
			t.Fatalf("ParseAddr(%q) = %q, %v; netip says %q", text, got.String(), err, want)
		}
		prefix := rng.IntN(bitsOf(got.Version) + 1)
		r := calc(t, fmt.Sprintf("%s/%d", text, prefix))
		net, _ := want.Prefix(prefix)
		if r.Network != net.Addr().String() {
			t.Fatalf("%s/%d has the network %s, netip says %s", text, prefix, r.Network, net.Addr())
		}
	}
	// What netip accepts and this package must refuse, and the other way round.
	for _, text := range []string{"1.2.3", "1.2.3.4.5", "256.1.1.1", "01.2.3.4", "1.2.3.-4", "1..2.3", ".1.2.3", "1.2.3.", "::g", "1::2::3", ":1:2:3:4:5:6:7", "1:2:3:4:5:6:7:8:9", "12345::", "fe80::1%eth0", "1:2:3:4:5:6:7", ":::", "1:2:3:4:5:6:7::8"} {
		_, ours := ParseAddr(text)
		_, theirs := netip.ParseAddr(text)
		if ours == nil {
			t.Errorf("ParseAddr(%q) accepted it", text)
		}
		if theirs == nil && !strings.Contains(text, "%") {
			t.Errorf("netip accepts %q: the test case is wrong", text)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", "enter an IP address or a CIDR block such as 192.168.1.0/24"},
		{"   ", "enter an IP address or a CIDR block such as 192.168.1.0/24"},
		{"hello", `"hello" is not an IPv4 address: it has 1 parts separated by dots, and needs 4`},
		{"1.2.3/24", `"1.2.3" is not an IPv4 address: it has 3 parts separated by dots, and needs 4`},
		{"1.2.3.4.5", `"1.2.3.4.5" is not an IPv4 address: it has 5 parts separated by dots, and needs 4`},
		{"300.1.1.1", "octet 300 is out of range: use 0 to 255"},
		{"1.2.3.256/24", "octet 256 is out of range: use 0 to 255"},
		{"1.2.3.99999", "octet 99999 is out of range: use 0 to 255"},
		{"1.2.3.x", `octet "x" is not a number from 0 to 255`},
		{"1..3.4", `octet "" is not a number from 0 to 255`},
		{"1.2.3.-4", `octet "-4" is not a number from 0 to 255`},
		{"192.168.01.1", `octet "01" has a leading zero, which some tools read as octal: write 1 instead`},
		{"192.168.00.1", `octet "00" has a leading zero, which some tools read as octal: write 0 instead`},
		{"192.168.1.1/33", "the prefix /33 is out of range: IPv4 prefixes go from /0 to /32"},
		{"192.168.1.1/99999999999", "the prefix /99999999999 is out of range: IPv4 prefixes go from /0 to /32"},
		{"2001:db8::1/129", "the prefix /129 is out of range: IPv6 prefixes go from /0 to /128"},
		{"10.0.0.1/", "the prefix length is missing after the /"},
		{"10.0.0.1/abc", `the prefix "abc" is not a number`},
		{"10.0.0.1/-1", `the prefix "-1" is not a number`},
		{"10.0.0.1/24/8", "only one / is allowed, between the address and the prefix"},
		{"10.0.0.1 255.0.255.0", "the mask 255.0.255.0 is not contiguous: a subnet mask is a run of 1 bits followed by 0 bits"},
		{"10.0.0.1/0.0.0.255", "0.0.0.255 is a wildcard mask, not a subnet mask: write the mask as 255.255.255.0"},
		{"10.0.0.1 255.255.255", `"255.255.255" is not an IPv4 address: it has 3 parts separated by dots, and needs 4`},
		{"10.0.0.1 24 8", "write the address and the mask separated by one space, such as 192.168.1.0 255.255.255.0"},
		{"2001:db8::1/255.255.0.0", "a subnet mask in dotted form only works with IPv4: write the prefix length, such as /64"},
		{"1:2:3:4:5:6:7", "an IPv6 address has 8 groups, found 7"},
		{"1:2:3:4:5:6:7:8:9", "an IPv6 address has 8 groups, found 9"},
		{"1::2::3", "an IPv6 address can use the :: shorthand only once"},
		{"12345::1", `group "12345" is not valid: use 1 to 4 hex digits`},
		{"2001:db8::g", `group "g" is not valid: use 1 to 4 hex digits`},
		{"1:2:3:4:5:6:7::8", "the address has too many groups: an IPv6 address has 8, and :: stands for at least one"},
		{"fe80::1%eth0", "zone identifiers (%) are not supported"},
		{":1:2:3:4:5:6:7", `group "" is not valid: use 1 to 4 hex digits`},
		{"::1.2.3", `"1.2.3" is not an IPv4 address: it has 3 parts separated by dots, and needs 4`},
	} {
		if _, err := Calculate(tc.input); err == nil || err.Error() != tc.want {
			t.Errorf("Calculate(%q) error = %v, want %q", tc.input, err, tc.want)
		}
	}
}

func TestSplit(t *testing.T) {
	s, err := SplitBlock("192.168.1.0/24", 4)
	if err != nil || s.Prefix != 26 || len(s.Subnets) != 4 {
		t.Fatalf("split = %+v, %v", s, err)
	}
	for i, want := range []string{"192.168.1.0/26", "192.168.1.64/26", "192.168.1.128/26", "192.168.1.192/26"} {
		if s.Subnets[i].CIDR != want {
			t.Errorf("subnet %d = %s, want %s", i, s.Subnets[i].CIDR, want)
		}
	}
	if s.Subnets[1].FirstHost != "192.168.1.65" || s.Subnets[1].LastHost != "192.168.1.126" || s.Subnets[1].Broadcast != "192.168.1.127" || s.Subnets[1].Usable != "62" {
		t.Errorf("the second subnet is %+v", s.Subnets[1])
	}
	// The address of the input does not matter, only its network.
	s, _ = SplitBlock("10.1.2.3/23", 2)
	if s.Subnets[0].CIDR != "10.1.2.0/24" || s.Subnets[1].CIDR != "10.1.3.0/24" {
		t.Errorf("a split from a host address gave %v, %v", s.Subnets[0].CIDR, s.Subnets[1].CIDR)
	}
	s, _ = SplitBlock("2001:db8::/32", 4)
	if s.Prefix != 34 || s.Subnets[3].CIDR != "2001:db8:c000::/34" {
		t.Errorf("an IPv6 split gave %+v", s)
	}
	s, err = SplitBlock("192.168.0.0/24", 256)
	if err != nil || s.Prefix != 32 || s.Subnets[255].CIDR != "192.168.0.255/32" {
		t.Errorf("a split into hosts gave %+v, %v", s, err)
	}
	s, err = SplitBlock("10.0.0.0/8", MaxSplit)
	if err != nil || len(s.Subnets) != MaxSplit || s.Prefix != 20 {
		t.Errorf("the largest split gave %d subnets, %v", len(s.Subnets), err)
	}
	for _, tc := range []struct {
		input string
		count int
		want  string
	}{
		{"192.168.1.0/24", 3, "3 is not a power of two: a block can only be split into 2, 4, 8, 16 ... equal subnets"},
		{"192.168.1.0/24", 1, "split into at least 2 subnets"},
		{"192.168.1.0/24", 0, "split into at least 2 subnets"},
		{"192.168.1.0/24", -4, "split into at least 2 subnets"},
		{"192.168.1.0/24", 512, "a /24 block cannot be split into 512 subnets: that would need a /33, and the longest prefix is /32"},
		{"192.168.1.0/30", 8, "a /30 block cannot be split into 8 subnets: that would need a /33, and the longest prefix is /32"},
		{"10.0.0.0/8", 8192, "too many subnets to list: the limit is 4096"},
		{"2001:db8::/127", 4, "a /127 block cannot be split into 4 subnets: that would need a /129, and the longest prefix is /128"},
		{"300.0.0.0/8", 2, "octet 300 is out of range: use 0 to 255"},
		{"10.0.0.0/33", 2, "the prefix /33 is out of range: IPv4 prefixes go from /0 to /32"},
	} {
		if _, err := SplitBlock(tc.input, tc.count); err == nil || err.Error() != tc.want {
			t.Errorf("SplitBlock(%q, %d) error = %v, want %q", tc.input, tc.count, err, tc.want)
		}
	}
}

func TestCompare(t *testing.T) {
	for _, tc := range []struct {
		block, other, kind, offset, message string
	}{
		{"192.168.1.0/24", "192.168.1.77", "inside", "77", "192.168.1.77 is inside 192.168.1.0/24, 77 addresses after the network address"},
		{"192.168.1.42/24", "192.168.1.0", "inside", "0", "192.168.1.0 is inside 192.168.1.0/24, 0 addresses after the network address"},
		{"192.168.1.0/24", "192.168.2.5", "outside", "", "192.168.2.5 is not inside 192.168.1.0/24"},
		{"192.168.1.0/24", "192.168.1.0/24", "equal", "", "192.168.1.0/24 is the same block as 192.168.1.0/24"},
		{"192.168.1.0/24", "192.168.1.99/24", "equal", "", "192.168.1.0/24 is the same block as 192.168.1.0/24"},
		{"10.0.0.0/8", "10.1.0.0/16", "inside", "", "10.1.0.0/16 is inside 10.0.0.0/8"},
		{"10.1.0.0/16", "10.0.0.0/8", "contains", "", "10.0.0.0/8 is larger than 10.1.0.0/16 and contains it"},
		{"10.0.0.0/8", "11.0.0.0/8", "outside", "", "11.0.0.0/8 does not overlap 10.0.0.0/8"},
		{"10.0.0.0/8", "10.9.9.9/32", "inside", "592137", "10.9.9.9/32 is inside 10.0.0.0/8, 592137 addresses after the network address"},
		{"2001:db8::/32", "2001:db8:1::5", "inside", "1208925819614629174706181", "2001:db8:1::5 is inside 2001:db8::/32, 1208925819614629174706181 addresses after the network address"},
		{"2001:db8::/32", "2001:db9::", "outside", "", "2001:db9:: is not inside 2001:db8::/32"},
		{"0.0.0.0/0", "8.8.8.8", "inside", "134744072", "8.8.8.8 is inside 0.0.0.0/0, 134744072 addresses after the network address"},
	} {
		got, err := Compare(tc.block, tc.other)
		if err != nil || got.Kind != tc.kind || got.Offset != tc.offset || got.Message != tc.message {
			t.Errorf("Compare(%q, %q) = %+v, %v; want %s %q %q", tc.block, tc.other, got, err, tc.kind, tc.offset, tc.message)
		}
	}
	for _, tc := range []struct{ block, other, want string }{
		{"192.168.1.0/24", "2001:db8::1", "2001:db8::1 is IPv6 but the block is IPv4"},
		{"2001:db8::/32", "10.0.0.1", "10.0.0.1 is IPv4 but the block is IPv6"},
		{"192.168.1.0/24", "", "enter an IP address or a CIDR block such as 192.168.1.0/24"},
		{"192.168.1.0/24", "999.1.1.1", "octet 999 is out of range: use 0 to 255"},
		{"", "10.0.0.1", "enter an IP address or a CIDR block such as 192.168.1.0/24"},
	} {
		if _, err := Compare(tc.block, tc.other); err == nil || err.Error() != tc.want {
			t.Errorf("Compare(%q, %q) error = %v, want %q", tc.block, tc.other, err, tc.want)
		}
	}
}

func TestMaskOf(t *testing.T) {
	for _, tc := range []struct {
		version, prefix int
		want            string
	}{{4, 0, "0.0.0.0"}, {4, 24, "255.255.255.0"}, {4, 19, "255.255.224.0"}, {4, 32, "255.255.255.255"}, {6, 64, "ffff:ffff:ffff:ffff::"}, {6, 0, "::"}, {6, 1, "8000::"}} {
		if got, err := MaskOf(tc.version, tc.prefix); err != nil || got != tc.want {
			t.Errorf("MaskOf(%d, %d) = %q, %v; want %q", tc.version, tc.prefix, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ version, prefix int }{{4, 33}, {4, -1}, {6, 129}, {5, 1}} {
		if _, err := MaskOf(tc.version, tc.prefix); err == nil {
			t.Errorf("MaskOf(%d, %d) accepted", tc.version, tc.prefix)
		}
	}
}

// Every mask of IPv4 is read back as its prefix.
func TestMasksRoundTrip(t *testing.T) {
	for prefix := range 33 {
		mask, _ := MaskOf(4, prefix)
		b, err := Parse("10.1.2.3 " + mask)
		if err != nil || b.Prefix != prefix {
			t.Errorf("mask %s read as /%d, %v; want /%d", mask, b.Prefix, err, prefix)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "192.168.1.42/24", "2001:db8::1/64", "10.0.0.1 255.255.0.0", "::ffff:1.2.3.4/96", "1.2.3.4/", "::/0", "1:2:3:4:5:6:7:8/128"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		r, err := Calculate(input)
		if err != nil {
			return
		}
		again, err := Calculate(r.CIDR)
		if err != nil || again.CIDR != r.CIDR || again.Total != r.Total {
			t.Fatalf("%q gave %s, which reads as %+v (%v)", input, r.CIDR, again, err)
		}
		if r.Prefix <= 24 && r.Version == 4 || r.Prefix <= 100 && r.Version == 6 {
			if s, err := SplitBlock(input, 2); err != nil || len(s.Subnets) != 2 {
				t.Fatalf("%q did not split in two: %v", input, err)
			}
		}
	})
}
