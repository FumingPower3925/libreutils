package httpheaders

// Sample is a realistic set of headers to try the inspector on.
type Sample struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Samples are the presets of the page, in order.
var Samples = []Sample{
	{"hardened", "Hardened Production Site", `HTTP/2 200
content-type: text/html; charset=utf-8
cache-control: public, max-age=3600, must-revalidate
etag: "33a64df551425fcc55e4d42a148795d9f25f89d4"
vary: Accept-Encoding
strict-transport-security: max-age=63072000; includeSubDomains; preload
content-security-policy: default-src 'self'; script-src 'self' 'nonce-r4nd0m'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; upgrade-insecure-requests
x-content-type-options: nosniff
x-frame-options: DENY
referrer-policy: strict-origin-when-cross-origin
permissions-policy: camera=(), microphone=(), geolocation=(), payment=(self)
cross-origin-opener-policy: same-origin
cross-origin-resource-policy: same-origin
set-cookie: session=b7f3a9d2c1e84f60; Path=/; Secure; HttpOnly; SameSite=Strict
server: cloudflare
`},
	{"insecure", "Insecure Default API", `HTTP/1.1 200 OK
Server: Apache/2.4.41 (Ubuntu)
X-Powered-By: Express 4.17.1
Content-Type: application/json
Access-Control-Allow-Origin: *
Access-Control-Allow-Credentials: true
Set-Cookie: sessionid=9f8e7d6c5b4a; Path=/
Cache-Control: no-cache
Content-Length: 1843
`},
	{"cors", "CORS Preflight", `HTTP/2 204
access-control-allow-origin: https://app.example.com
access-control-allow-methods: GET, POST, PUT, DELETE, OPTIONS
access-control-allow-headers: Authorization, Content-Type, X-Requested-With
access-control-allow-credentials: true
access-control-max-age: 86400
vary: Origin, Access-Control-Request-Headers
`},
}
