// Package netcalc calculates IPv4 and IPv6 subnets: the network, broadcast
// and mask of a CIDR block, its usable hosts, what kind of address it is,
// the split of a block into equal subnets, and whether an address or block
// lies inside another.
//
// The addresses are parsed and written here rather than with net/netip, so
// that the browser script in internal/tools/subnet-calculator, a hand-written
// twin, can follow the same rules and the tests can hold the two to the same
// answers and the same error messages. Addresses are big integers, so IPv4
// and IPv6 share one code path.
package netcalc

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// MaxSplit is the most subnets Split lists.
const MaxSplit = 4096

var one = big.NewInt(1)

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

func bitsOf(version int) int {
	if version == 4 {
		return 32
	}
	return 128
}

func fullMask(bits int) *big.Int {
	return new(big.Int).Sub(new(big.Int).Lsh(one, uint(bits)), one)
}

// netMask is the mask of a prefix: prefix one bits followed by zeros.
func netMask(bits, prefix int) *big.Int {
	host := fullMask(bits - prefix)
	return host.Xor(host, fullMask(bits))
}

// --- Addresses ------------------------------------------------------------------

// Addr is an IPv4 or IPv6 address.
type Addr struct {
	Version int
	Value   *big.Int
}

func parseV4(text string) (*big.Int, error) {
	parts := strings.Split(text, ".")
	if len(parts) != 4 {
		return nil, fmt.Errorf("%q is not an IPv4 address: it has %d parts separated by dots, and needs 4", text, len(parts))
	}
	value := new(big.Int)
	for _, part := range parts {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool { return r < '0' || r > '9' }) {
			return nil, fmt.Errorf("octet %q is not a number from 0 to 255", part)
		}
		if len(part) > 1 && part[0] == '0' {
			return nil, fmt.Errorf("octet %q has a leading zero, which some tools read as octal: write %s instead", part, stripZeros(part))
		}
		if len(part) > 3 || (len(part) == 3 && part > "255") {
			return nil, fmt.Errorf("octet %s is out of range: use 0 to 255", part)
		}
		n, _ := strconv.Atoi(part)
		value.Lsh(value, 8).Or(value, big.NewInt(int64(n)))
	}
	return value, nil
}

func stripZeros(s string) string {
	if s = strings.TrimLeft(s, "0"); s == "" {
		return "0"
	}
	return s
}

func parseGroup(group string) (int64, error) {
	if group == "" || len(group) > 4 {
		return 0, fmt.Errorf("group %q is not valid: use 1 to 4 hex digits", group)
	}
	var n int64
	for _, c := range group {
		var d int64
		switch {
		case c >= '0' && c <= '9':
			d = int64(c - '0')
		case c >= 'a' && c <= 'f':
			d = int64(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int64(c-'A') + 10
		default:
			return 0, fmt.Errorf("group %q is not valid: use 1 to 4 hex digits", group)
		}
		n = n<<4 | d
	}
	return n, nil
}

// parseGroups reads colon separated groups, the last of which may be an IPv4
// address standing for two groups.
func parseGroups(text string, last bool) ([]int64, error) {
	if text == "" {
		return nil, nil
	}
	var groups []int64
	parts := strings.Split(text, ":")
	for i, part := range parts {
		if last && i == len(parts)-1 && strings.Contains(part, ".") {
			v4, err := parseV4(part)
			if err != nil {
				return nil, err
			}
			n := v4.Int64()
			groups = append(groups, n>>16, n&0xffff)
			continue
		}
		n, err := parseGroup(part)
		if err != nil {
			return nil, err
		}
		groups = append(groups, n)
	}
	return groups, nil
}

func parseV6(text string) (*big.Int, error) {
	if strings.Contains(text, "%") {
		return nil, fmt.Errorf("zone identifiers (%%) are not supported")
	}
	if strings.Count(text, "::") > 1 {
		return nil, fmt.Errorf("an IPv6 address can use the :: shorthand only once")
	}
	var groups []int64
	if head, tail, found := strings.Cut(text, "::"); found {
		first, err := parseGroups(head, false)
		if err != nil {
			return nil, err
		}
		second, err := parseGroups(tail, true)
		if err != nil {
			return nil, err
		}
		if len(first)+len(second) > 7 {
			return nil, fmt.Errorf("the address has too many groups: an IPv6 address has 8, and :: stands for at least one")
		}
		groups = append(groups, first...)
		for range 8 - len(first) - len(second) {
			groups = append(groups, 0)
		}
		groups = append(groups, second...)
	} else {
		var err error
		groups, err = parseGroups(text, true)
		if err != nil {
			return nil, err
		}
		if len(groups) != 8 {
			return nil, fmt.Errorf("an IPv6 address has 8 groups, found %d", len(groups))
		}
	}
	value := new(big.Int)
	for _, g := range groups {
		value.Lsh(value, 16).Or(value, big.NewInt(g))
	}
	return value, nil
}

// ParseAddr reads an IPv4 address in dotted form or an IPv6 address.
func ParseAddr(text string) (Addr, error) {
	text = strings.TrimFunc(text, isSpace)
	if text == "" {
		return Addr{}, fmt.Errorf("enter an IP address or a CIDR block such as 192.168.1.0/24")
	}
	if strings.Contains(text, ":") {
		v, err := parseV6(text)
		return Addr{6, v}, err
	}
	v, err := parseV4(text)
	return Addr{4, v}, err
}

// String writes an IPv4 address in dotted form and an IPv6 address in the
// shortest form of RFC 5952.
func (a Addr) String() string {
	if a.Version == 4 {
		n := a.Value.Uint64()
		return fmt.Sprintf("%d.%d.%d.%d", n>>24&255, n>>16&255, n>>8&255, n&255)
	}
	var groups [8]int
	for i := range groups {
		groups[i] = int(new(big.Int).Rsh(a.Value, uint(112-16*i)).Uint64() & 0xffff)
	}
	bestStart, bestLen := -1, 1
	for i := 0; i < 8; {
		if groups[i] != 0 {
			i++
			continue
		}
		j := i
		for j < 8 && groups[j] == 0 {
			j++
		}
		if j-i > bestLen {
			bestStart, bestLen = i, j-i
		}
		i = j
	}
	var sb strings.Builder
	for i := 0; i < 8; i++ {
		if i == bestStart {
			sb.WriteString("::")
			i += bestLen - 1
			continue
		}
		if i > 0 && i != bestStart+bestLen {
			sb.WriteByte(':')
		}
		sb.WriteString(strconv.FormatInt(int64(groups[i]), 16))
	}
	return sb.String()
}

// --- Blocks ---------------------------------------------------------------------

// Block is an address with a prefix length.
type Block struct {
	Addr
	Prefix int
	// Explicit is set when the text gave a prefix or a mask, and not only an
	// address.
	Explicit bool
}

func (b Block) bits() int { return bitsOf(b.Version) }

func (b Block) network() *big.Int {
	return new(big.Int).And(b.Value, netMask(b.bits(), b.Prefix))
}

// last is the highest address of the block.
func (b Block) last() *big.Int {
	return new(big.Int).Or(b.network(), fullMask(b.bits()-b.Prefix))
}

func (b Block) cidr() string {
	return Addr{b.Version, b.network()}.String() + "/" + strconv.Itoa(b.Prefix)
}

// maskPrefix turns an IPv4 subnet mask into a prefix length.
func maskPrefix(text string) (int, error) {
	value, err := parseV4(text)
	if err != nil {
		return 0, err
	}
	inverted := new(big.Int).Xor(value, fullMask(32))
	if new(big.Int).And(inverted, new(big.Int).Add(inverted, one)).Sign() != 0 {
		// Not a run of ones followed by zeros.
		if wild := new(big.Int).And(value, new(big.Int).Add(value, one)); wild.Sign() == 0 {
			return 0, fmt.Errorf("%s is a wildcard mask, not a subnet mask: write the mask as %s", text, Addr{4, inverted})
		}
		return 0, fmt.Errorf("the mask %s is not contiguous: a subnet mask is a run of 1 bits followed by 0 bits", text)
	}
	return 32 - inverted.BitLen(), nil
}

func parsePrefix(text string, version int) (int, error) {
	if text == "" {
		return 0, fmt.Errorf("the prefix length is missing after the /")
	}
	if strings.ContainsFunc(text, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, fmt.Errorf("the prefix %q is not a number", text)
	}
	n := 1 << 20
	if len(text) <= 6 {
		n, _ = strconv.Atoi(text)
	}
	if limit := bitsOf(version); n > limit {
		return 0, fmt.Errorf("the prefix /%s is out of range: IPv%d prefixes go from /0 to /%d", text, version, limit)
	}
	return n, nil
}

// Parse reads a block: an address with a prefix length (192.168.1.42/24,
// 2001:db8::1/64), with a subnet mask (192.168.1.42 255.255.255.0 or
// 192.168.1.42/255.255.255.0), or an address alone, which is a single host.
func Parse(input string) (Block, error) {
	text := strings.TrimFunc(input, isSpace)
	if text == "" {
		return Block{}, fmt.Errorf("enter an IP address or a CIDR block such as 192.168.1.0/24")
	}
	addrText, rest, explicit := text, "", false
	switch fields := strings.FieldsFunc(text, isSpace); {
	case len(fields) > 1:
		if len(fields) != 2 {
			return Block{}, fmt.Errorf("write the address and the mask separated by one space, such as 192.168.1.0 255.255.255.0")
		}
		addrText, rest, explicit = fields[0], fields[1], true
	case strings.Contains(text, "/"):
		addrText, rest, _ = strings.Cut(text, "/")
		explicit = true
		if strings.Contains(rest, "/") {
			return Block{}, fmt.Errorf("only one / is allowed, between the address and the prefix")
		}
	}
	addr, err := ParseAddr(addrText)
	if err != nil {
		return Block{}, err
	}
	block := Block{Addr: addr, Prefix: bitsOf(addr.Version), Explicit: explicit}
	if !explicit {
		return block, nil
	}
	if strings.Contains(rest, ".") {
		if addr.Version != 4 {
			return Block{}, fmt.Errorf("a subnet mask in dotted form only works with IPv4: write the prefix length, such as /64")
		}
		block.Prefix, err = maskPrefix(rest)
		return block, err
	}
	block.Prefix, err = parsePrefix(rest, addr.Version)
	return block, err
}

// --- Calculation ----------------------------------------------------------------

// Result is everything known about a block.
type Result struct {
	Version int
	Address string
	Prefix  int
	// CIDR is the network address with the prefix length.
	CIDR    string
	Network string
	// Broadcast is empty for IPv6 and for the /31 and /32 blocks of IPv4.
	Broadcast string
	Mask      string
	Wildcard  string
	FirstHost string
	LastHost  string
	// Last is the highest address of the block.
	Last   string
	Total  string
	Usable string
	// Class is the class of an IPv4 address, A to E, and empty for IPv6.
	Class string
	Scope string
	// Binary forms: IPv4 in groups of 8 bits, IPv6 in groups of 16.
	BinaryAddress string
	BinaryMask    string
	BinaryNetwork string
}

func binary(value *big.Int, version int) string {
	bits := bitsOf(version)
	group := 8
	sep := "."
	if version == 6 {
		group, sep = 16, ":"
	}
	text := fmt.Sprintf("%0*s", bits, value.Text(2))
	parts := make([]string, 0, bits/group)
	for i := 0; i < bits; i += group {
		parts = append(parts, text[i:i+group])
	}
	return strings.Join(parts, sep)
}

type scopeRange struct {
	cidr  string
	label string
}

var v4Scopes = []scopeRange{
	{"0.0.0.0/8", "Current network (RFC 1122)"},
	{"10.0.0.0/8", "RFC 1918 Private"},
	{"100.64.0.0/10", "CGNAT Shared Address Space (RFC 6598)"},
	{"127.0.0.0/8", "Loopback"},
	{"169.254.0.0/16", "Link-Local"},
	{"172.16.0.0/12", "RFC 1918 Private"},
	{"192.0.0.0/24", "IETF Protocol Assignments (RFC 6890)"},
	{"192.0.2.0/24", "Documentation (TEST-NET-1, RFC 5737)"},
	{"192.88.99.0/24", "6to4 Relay Anycast (deprecated)"},
	{"192.168.0.0/16", "RFC 1918 Private"},
	{"198.18.0.0/15", "Benchmarking (RFC 2544)"},
	{"198.51.100.0/24", "Documentation (TEST-NET-2, RFC 5737)"},
	{"203.0.113.0/24", "Documentation (TEST-NET-3, RFC 5737)"},
	{"224.0.0.0/4", "Multicast"},
	{"240.0.0.0/4", "Reserved (Class E)"},
	{"255.255.255.255/32", "Limited Broadcast"},
}

var v6Scopes = []scopeRange{
	{"::/128", "Unspecified"},
	{"::1/128", "Loopback"},
	{"::ffff:0:0/96", "IPv4-mapped"},
	{"64:ff9b::/96", "NAT64 (IPv4 and IPv6 translation)"},
	{"100::/64", "Discard-Only (RFC 6666)"},
	{"2001::/32", "Teredo tunneling"},
	{"2001:db8::/32", "Documentation (RFC 3849)"},
	{"2002::/16", "6to4"},
	{"fc00::/7", "Unique Local (RFC 4193, private)"},
	{"fe80::/10", "Link-Local"},
	{"ff00::/8", "Multicast"},
	{"2000::/3", "Global Unicast"},
}

type compiledScope struct {
	block Block
	label string
}

func compile(table []scopeRange) []compiledScope {
	out := make([]compiledScope, len(table))
	for i, s := range table {
		b, err := Parse(s.cidr)
		if err != nil {
			panic("netcalc: bad scope " + s.cidr)
		}
		out[i] = compiledScope{b, s.label}
	}
	return out
}

var (
	v4Compiled = compile(v4Scopes)
	v6Compiled = compile(v6Scopes)
)

// scope names the kind of address; the longest matching range wins.
func scope(a Addr) string {
	table, fallback := v4Compiled, "Global Unicast (public)"
	if a.Version == 6 {
		table, fallback = v6Compiled, "Reserved"
	}
	best, label := -1, fallback
	for _, s := range table {
		if s.block.Prefix > best && s.block.network().Cmp(new(big.Int).And(a.Value, netMask(s.block.bits(), s.block.Prefix))) == 0 {
			best, label = s.block.Prefix, s.label
		}
	}
	return label
}

func class(a Addr) string {
	if a.Version != 4 {
		return ""
	}
	first := new(big.Int).Rsh(a.Value, 24).Int64()
	switch {
	case first < 128:
		return "A"
	case first < 192:
		return "B"
	case first < 224:
		return "C"
	case first < 240:
		return "D"
	}
	return "E"
}

func (b Block) result() Result {
	bits := b.bits()
	host := bits - b.Prefix
	mask := netMask(bits, b.Prefix)
	wild := fullMask(host)
	network := b.network()
	last := b.last()
	total := new(big.Int).Lsh(one, uint(host))
	at := func(v *big.Int) string { return Addr{b.Version, v}.String() }

	r := Result{
		Version: b.Version, Address: b.String(), Prefix: b.Prefix, CIDR: b.cidr(),
		Network: at(network), Mask: at(mask), Wildcard: at(wild), Last: at(last), Total: total.String(),
		Class: class(b.Addr), Scope: scope(b.Addr),
		BinaryAddress: binary(b.Value, b.Version), BinaryMask: binary(mask, b.Version), BinaryNetwork: binary(network, b.Version),
	}
	first, end := new(big.Int).Set(network), new(big.Int).Set(last)
	usable := new(big.Int).Set(total)
	switch {
	case b.Prefix == bits:
		first, end = new(big.Int).Set(b.Value), new(big.Int).Set(b.Value)
	case b.Version == 4 && b.Prefix == 31:
	case b.Version == 4:
		first.Add(first, one)
		end.Sub(end, one)
		usable.Sub(usable, big.NewInt(2))
		r.Broadcast = at(last)
	case b.Prefix == 127:
	default:
		first.Add(first, one)
		usable.Sub(usable, one)
	}
	r.FirstHost, r.LastHost, r.Usable = at(first), at(end), usable.String()
	return r
}

// Calculate describes the block an input names.
func Calculate(input string) (Result, error) {
	b, err := Parse(input)
	if err != nil {
		return Result{}, err
	}
	return b.result(), nil
}

// MaskOf writes the subnet mask of a prefix length, for the given IP version.
func MaskOf(version, prefix int) (string, error) {
	if version != 4 && version != 6 {
		return "", fmt.Errorf("the version must be 4 or 6")
	}
	if prefix < 0 || prefix > bitsOf(version) {
		return "", fmt.Errorf("the prefix /%d is out of range: IPv%d prefixes go from /0 to /%d", prefix, version, bitsOf(version))
	}
	return Addr{version, netMask(bitsOf(version), prefix)}.String(), nil
}

// --- Splitting ------------------------------------------------------------------

// Split is a block cut into equal subnets.
type Split struct {
	// Prefix is the prefix length of every subnet.
	Prefix  int
	Subnets []Result
}

// SplitBlock cuts the block an input names into count equal subnets, which
// must be a power of two.
func SplitBlock(input string, count int) (Split, error) {
	b, err := Parse(input)
	if err != nil {
		return Split{}, err
	}
	if count < 2 {
		return Split{}, fmt.Errorf("split into at least 2 subnets")
	}
	if count&(count-1) != 0 {
		return Split{}, fmt.Errorf("%d is not a power of two: a block can only be split into 2, 4, 8, 16 ... equal subnets", count)
	}
	if count > MaxSplit {
		return Split{}, fmt.Errorf("too many subnets to list: the limit is %d", MaxSplit)
	}
	extra := 0
	for 1<<extra < count {
		extra++
	}
	if b.Prefix+extra > b.bits() {
		return Split{}, fmt.Errorf("a /%d block cannot be split into %d subnets: that would need a /%d, and the longest prefix is /%d", b.Prefix, count, b.Prefix+extra, b.bits())
	}
	out := Split{Prefix: b.Prefix + extra}
	step := new(big.Int).Lsh(one, uint(b.bits()-out.Prefix))
	at := b.network()
	for range count {
		sub := Block{Addr: Addr{b.Version, at}, Prefix: out.Prefix, Explicit: true}
		out.Subnets = append(out.Subnets, sub.result())
		at = new(big.Int).Add(at, step)
	}
	return out, nil
}

// --- Containment ----------------------------------------------------------------

// Relation says how one block or address lies against a block.
type Relation struct {
	// Kind is "inside", "equal", "contains" or "outside".
	Kind string
	// Offset is how far an address inside the block is from its network
	// address, in decimal; empty unless Kind is "inside" and the other is an
	// address.
	Offset  string
	Message string
}

// Compare says whether other, an address or a block, lies inside block.
func Compare(block, other string) (Relation, error) {
	b, err := Parse(block)
	if err != nil {
		return Relation{}, err
	}
	o, err := Parse(other)
	if err != nil {
		return Relation{}, err
	}
	if b.Version != o.Version {
		return Relation{}, fmt.Errorf("%s is IPv%d but the block is IPv%d", o.String(), o.Version, b.Version)
	}
	name := o.String()
	if o.Explicit {
		name = o.cidr()
	}
	blockName := b.cidr()
	inside := func(inner, outer Block) bool {
		return inner.Prefix >= outer.Prefix && new(big.Int).And(inner.Value, netMask(outer.bits(), outer.Prefix)).Cmp(outer.network()) == 0
	}
	switch {
	case o.Prefix == b.Prefix && o.network().Cmp(b.network()) == 0 && o.Explicit:
		return Relation{"equal", "", fmt.Sprintf("%s is the same block as %s", name, blockName)}, nil
	case inside(o, b):
		if !o.Explicit || o.Prefix == o.bits() {
			offset := new(big.Int).Sub(o.Value, b.network()).String()
			return Relation{"inside", offset, fmt.Sprintf("%s is inside %s, %s addresses after the network address", name, blockName, offset)}, nil
		}
		return Relation{"inside", "", fmt.Sprintf("%s is inside %s", name, blockName)}, nil
	case inside(b, o):
		return Relation{"contains", "", fmt.Sprintf("%s is larger than %s and contains it", name, blockName)}, nil
	}
	if !o.Explicit || o.Prefix == o.bits() {
		return Relation{"outside", "", fmt.Sprintf("%s is not inside %s", name, blockName)}, nil
	}
	return Relation{"outside", "", fmt.Sprintf("%s does not overlap %s", name, blockName)}, nil
}
