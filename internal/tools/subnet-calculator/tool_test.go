package subnetcalculator

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/netcalc"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, want := range []string{"sn-input", "sn-verdict", "sn-prefix", "sn-mask", "sn-results", "sn-binary", "sn-split-count", "sn-split-body", "sn-contains", "sn-contains-result", "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "parseInt(", "parseFloat("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, s := range samples {
		if !strings.Contains(html, `data-sample="`+s.key+`"`) || !bytes.Contains(Tool.Script, []byte(s.key+": '"+s.label+"'")) {
			t.Errorf("the sample %q is not on the page and in the script with the same text", s.key)
		}
		if _, err := netcalc.Calculate(s.label); err != nil {
			t.Errorf("the sample %q: %v", s.key, err)
		}
	}
}

type result[T any] struct {
	Value T      `json:"value"`
	Error string `json:"error"`
}

type jsAddr struct {
	Version int    `json:"version"`
	Text    string `json:"text"`
}

type jsResult struct {
	Version       int    `json:"version"`
	Address       string `json:"address"`
	Prefix        int    `json:"prefix"`
	CIDR          string `json:"cidr"`
	Network       string `json:"network"`
	Broadcast     string `json:"broadcast"`
	Mask          string `json:"mask"`
	Wildcard      string `json:"wildcard"`
	FirstHost     string `json:"firstHost"`
	LastHost      string `json:"lastHost"`
	Last          string `json:"last"`
	Total         string `json:"total"`
	Usable        string `json:"usable"`
	Class         string `json:"class"`
	Scope         string `json:"scope"`
	BinaryAddress string `json:"binaryAddress"`
	BinaryMask    string `json:"binaryMask"`
	BinaryNetwork string `json:"binaryNetwork"`
}

func fromEngine(r netcalc.Result) jsResult {
	return jsResult{r.Version, r.Address, r.Prefix, r.CIDR, r.Network, r.Broadcast, r.Mask, r.Wildcard, r.FirstHost, r.LastHost, r.Last, r.Total, r.Usable, r.Class, r.Scope,
		r.BinaryAddress, r.BinaryMask, r.BinaryNetwork}
}

type jsSplit struct {
	Prefix  int        `json:"prefix"`
	Subnets []jsResult `json:"subnets"`
}

type jsRelation struct {
	Kind    string `json:"kind"`
	Offset  string `json:"offset"`
	Message string `json:"message"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestScriptMatchesEngine(t *testing.T) {
	type splitCase struct {
		Input string `json:"input"`
		Count int    `json:"count"`
	}
	type compareCase struct {
		Block string `json:"block"`
		Other string `json:"other"`
	}
	type maskCase struct {
		Version int `json:"version"`
		Prefix  int `json:"prefix"`
	}
	var request struct {
		Addrs    []string      `json:"addrs"`
		Calcs    []string      `json:"calcs"`
		Splits   []splitCase   `json:"splits"`
		Compares []compareCase `json:"compares"`
		Masks    []maskCase    `json:"masks"`
	}
	request.Addrs = []string{"", "  ", "0.0.0.0", "255.255.255.255", "10.1.2.3", " 10.1.2.3 ", "1.2.3", "1.2.3.4.5", "300.1.1.1", "01.2.3.4", "1.2.3.x", "1..3.4", "::", "::1", "2001:db8::1",
		"2001:0db8:0000:0000:0000:0000:0000:0001", "2001:db8:0:0:1:0:0:1", "1:0:0:2:0:0:0:3", "1:0:0:0:2:0:0:3", "::FFFF:10.0.0.1", "1:2:3:4:5:6:1.2.3.4", "1:2:3:4:5:6:7::", "::2:3:4:5:6:7:8",
		"1::2::3", "12345::", "fe80::1%eth0", ":1:2:3:4:5:6:7", "1:2:3:4:5:6:7", "1:2:3:4:5:6:7:8:9", "1:2:3:4:5:6:7::8", ":::", "::g", "FE80::ABCD", "0:0:0:0:0:0:0:0", "1::", "64:ff9b::1.2.3.4"}
	request.Calcs = append([]string{}, request.Addrs...)
	request.Calcs = append(request.Calcs,
		"192.168.1.42/24", "10.0.0.0/8", "172.16.5.4/12", "0.0.0.0/0", "192.168.1.5/31", "192.168.1.5/32", "8.8.8.8", "100.64.0.1/10", "192.168.1.42 255.255.255.0", "192.168.1.42/255.255.255.192",
		"127.0.0.1/8", "169.254.3.4/16", "192.0.2.10/24", "198.51.100.1/24", "203.0.113.9/24", "224.0.0.1/4", "240.0.0.1/4", "255.255.255.255/32", "172.32.0.1/16", "172.31.255.255/12", "198.19.255.255/15",
		"128.0.0.1/16", "192.0.0.1/24", "1.1.1.1/1", "2001:db8::1/64", "2001:db8::/127", "2001:db8::5/128", "::/0", "2001:db8::/32", "fe80::1/10", "fd12:3456::1/48", "ff02::1/8", "2606:4700::1111/64",
		"2002:c000:204::1/16", "::ffff:1.2.3.4/96", "2001::1/32", "4000::1/3", "100::1/64", "::1/128", "1:2:3:4:5:6:7:8/65", "2001:db8::1/0",
		"10.0.0.1/", "10.0.0.1/abc", "10.0.0.1/-1", "10.0.0.1/24/8", "10.0.0.1/33", "10.0.0.1/99999999999", "2001:db8::1/129", "10.0.0.1 255.0.255.0", "10.0.0.1/0.0.0.255", "10.0.0.1 255.255.255",
		"10.0.0.1 24 8", "2001:db8::1/255.255.0.0", "192.168.1.1/033", "192.168.1.1/ 24", "192.168.1.1 /24", "10.0.0.1 0.0.0.0", "10.0.0.1 255.255.255.255", "10.0.0.1 128.0.0.0", "10.0.0.1 255.255.255.254")
	for _, input := range []string{"192.168.1.0/24", "10.1.2.3/23", "2001:db8::/32", "192.168.0.0/24", "10.0.0.0/8", "192.168.1.0/30", "2001:db8::/127", "0.0.0.0/0", "bad", "10.0.0.0/33", "192.168.1.5"} {
		for _, count := range []int{-4, 0, 1, 2, 3, 4, 8, 16, 256, 512, 4096, 8192} {
			request.Splits = append(request.Splits, splitCase{input, count})
		}
	}
	blocks := []string{"192.168.1.0/24", "192.168.1.42/24", "10.0.0.0/8", "10.1.0.0/16", "2001:db8::/32", "0.0.0.0/0", "192.168.1.5", "::/0", "", "bad"}
	others := []string{"192.168.1.77", "192.168.1.0", "192.168.2.5", "192.168.1.0/24", "192.168.1.99/24", "10.1.0.0/16", "10.0.0.0/8", "11.0.0.0/8", "10.9.9.9/32", "2001:db8:1::5", "2001:db9::",
		"2001:db8::/48", "8.8.8.8", "::1", "", "999.1.1.1", "192.168.1.128/25", "192.168.0.0/16", "192.168.1.5/32"}
	for _, block := range blocks {
		for _, other := range others {
			request.Compares = append(request.Compares, compareCase{block, other})
		}
	}
	for version := 3; version <= 7; version++ {
		for _, prefix := range []int{-1, 0, 1, 8, 19, 24, 32, 33, 64, 127, 128, 129} {
			request.Masks = append(request.Masks, maskCase{version, prefix})
		}
	}

	var got struct {
		Addrs    []result[jsAddr]     `json:"addrs"`
		Calcs    []result[jsResult]   `json:"calcs"`
		Splits   []result[jsSplit]    `json:"splits"`
		Compares []result[jsRelation] `json:"compares"`
		Masks    []result[string]     `json:"masks"`
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	for i, text := range request.Addrs {
		a, err := netcalc.ParseAddr(text)
		want := result[jsAddr]{Error: errText(err)}
		if err == nil {
			want.Value = jsAddr{a.Version, a.String()}
		}
		if got.Addrs[i] != want {
			t.Errorf("ParseAddr(%q): script says %+v, engine says %+v", text, got.Addrs[i], want)
		}
	}
	for i, text := range request.Calcs {
		r, err := netcalc.Calculate(text)
		want := result[jsResult]{Error: errText(err)}
		if err == nil {
			want.Value = fromEngine(r)
		}
		if got.Calcs[i] != want {
			t.Errorf("Calculate(%q): script says %+v, engine says %+v", text, got.Calcs[i], want)
		}
	}
	for i, c := range request.Splits {
		s, err := netcalc.SplitBlock(c.Input, c.Count)
		want := result[jsSplit]{Error: errText(err)}
		if err == nil {
			want.Value.Prefix = s.Prefix
			for _, sub := range s.Subnets {
				want.Value.Subnets = append(want.Value.Subnets, fromEngine(sub))
			}
		}
		if !reflect.DeepEqual(got.Splits[i], want) {
			t.Errorf("SplitBlock(%q, %d): script and engine differ (%d and %d subnets, %q and %q)", c.Input, c.Count,
				len(got.Splits[i].Value.Subnets), len(want.Value.Subnets), got.Splits[i].Error, want.Error)
		}
	}
	for i, c := range request.Compares {
		r, err := netcalc.Compare(c.Block, c.Other)
		want := result[jsRelation]{Error: errText(err)}
		if err == nil {
			want.Value = jsRelation{r.Kind, r.Offset, r.Message}
		}
		if got.Compares[i] != want {
			t.Errorf("Compare(%q, %q): script says %+v, engine says %+v", c.Block, c.Other, got.Compares[i], want)
		}
	}
	for i, c := range request.Masks {
		m, err := netcalc.MaskOf(c.Version, c.Prefix)
		if want := (result[string]{m, errText(err)}); got.Masks[i] != want {
			t.Errorf("MaskOf(%d, %d): script says %+v, engine says %+v", c.Version, c.Prefix, got.Masks[i], want)
		}
	}
}
