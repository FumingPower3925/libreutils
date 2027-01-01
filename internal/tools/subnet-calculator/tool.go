// Package subnetcalculator is the IP and Subnet CIDR Calculator tool: its
// catalog entry, its page and its script.
package subnetcalculator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Blocks are calculated by a browser script on
// BigInt; pkg/tools/netcalc is the Go reference the script is held to by the
// tests.
var Tool = registry.Tool{
	Slug:        "subnet-calculator",
	Name:        "IP and Subnet CIDR Calculator",
	Description: "Work out the network, broadcast, mask and usable hosts of any IPv4 or IPv6 CIDR block, split it into equal subnets and test containment, in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"ip", "ipv4", "ipv6", "cidr", "subnet", "subnetting", "netmask", "mask", "wildcard", "network", "broadcast", "host", "hosts", "prefix", "vlsm", "split", "rfc1918", "private", "cgnat", "binary", "address", "ipcalc", "contains"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "calculate",
			Title:       "Calculate Subnet",
			Description: "Calculate network, broadcast, mask, host range, and address class for an IPv4 or IPv6 CIDR.",
			InputSchema: `{"type":"object","properties":{"cidr":{"type":"string","description":"IPv4 or IPv6 CIDR block (e.g. 192.168.1.0/24 or 2001:db8::/32)."}},"required":["cidr"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "split",
			Title:       "Split Subnet",
			Description: "Split a CIDR block into equal smaller subnets.",
			InputSchema: `{"type":"object","properties":{"cidr":{"type":"string","description":"Parent CIDR block."},"count":{"type":"integer","description":"Number of subnets (power of 2, up to 4096)."}},"required":["cidr","count"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "compare",
			Title:       "Compare CIDR Blocks",
			Description: "Check whether an IP address or CIDR block lies within or overlaps another block.",
			InputSchema: `{"type":"object","properties":{"block":{"type":"string","description":"Reference CIDR block."},"other":{"type":"string","description":"IP address or second CIDR block to test."}},"required":["block","other"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
