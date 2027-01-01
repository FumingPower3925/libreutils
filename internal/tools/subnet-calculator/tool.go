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
}
