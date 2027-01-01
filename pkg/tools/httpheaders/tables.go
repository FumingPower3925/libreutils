package httpheaders

// Each table is a list of a key and its explanation. They are lists and not
// maps so that the script can hold the same tables, in the same order, and a
// test can compare the two.

// headerTable explains a header by what it is for. The key is the name in
// lower case; the text is the whole summary.
var headerTable = [][2]string{
	{":authority", "An HTTP/2 pseudo-header: the host and port the request is for."},
	{":method", "An HTTP/2 pseudo-header: the request method."},
	{":path", "An HTTP/2 pseudo-header: the path and query of the request."},
	{":scheme", "An HTTP/2 pseudo-header: http or https."},
	{":status", "An HTTP/2 pseudo-header: the status code of the response."},
	{"accept", "The media types the client can handle, in order of preference."},
	{"accept-encoding", "The compression formats the client can decode, such as gzip or br."},
	{"accept-language", "The languages the user prefers, in order of preference."},
	{"accept-ranges", "Says whether the server can send part of a file. bytes means it can."},
	{"access-control-allow-credentials", "Lets a page on another origin send cookies and credentials with a request and read the response."},
	{"access-control-allow-headers", "The request headers a page on another origin may send. Answers a CORS preflight."},
	{"access-control-allow-methods", "The HTTP methods a page on another origin may use. Answers a CORS preflight."},
	{"access-control-allow-origin", "The origin that may read this response from a page of its own. Part of CORS."},
	{"access-control-expose-headers", "The response headers a page on another origin may read, besides the basic ones."},
	{"access-control-max-age", "How long the answer to a CORS preflight may be cached."},
	{"access-control-request-headers", "Sent with a CORS preflight: the headers the real request wants to send."},
	{"access-control-request-method", "Sent with a CORS preflight: the method the real request wants to use."},
	{"age", "How many seconds the response has been in a shared cache."},
	{"allow", "The methods the resource supports."},
	{"authorization", "Credentials that authenticate the client, such as a bearer token. Treat it as a secret."},
	{"cache-control", "Tells browsers and caches whether and for how long they may store the response."},
	{"clear-site-data", "Asks the browser to clear stored data for the site, such as cookies and caches."},
	{"connection", "Controls whether the network connection stays open after this request."},
	{"content-disposition", "Says whether the content is shown in the page or saved as a file, and under what name."},
	{"content-encoding", "The compression applied to the body, such as gzip or br."},
	{"content-language", "The language of the content."},
	{"content-length", "The size of the body in bytes."},
	{"content-location", "An address where the content can be found."},
	{"content-range", "Which part of a whole file this response holds."},
	{"content-security-policy", "Limits where the page may load scripts, styles, images, frames and other resources from, so that injected content cannot run."},
	{"content-security-policy-report-only", "Tests a Content-Security-Policy: violations are reported, and nothing is blocked."},
	{"content-type", "The media type of the body, and often its character set."},
	{"cookie", "The cookies the browser sends back to the server. Treat them as secrets."},
	{"cross-origin-embedder-policy", "Decides whether the page may load cross-origin resources that did not opt in. Needed for cross-origin isolation."},
	{"cross-origin-opener-policy", "Separates the page's window from windows of other origins that open it or that it opens."},
	{"cross-origin-resource-policy", "Decides which origins may load this resource, which blocks some cross-site leaks."},
	{"date", "When the response was generated."},
	{"dnt", "The Do Not Track preference. Browsers have dropped it."},
	{"etag", "A version tag of the content, so that a client can ask for it only if it changed."},
	{"expect-ct", "Certificate Transparency reporting. Browsers have dropped it."},
	{"expires", "The time after which the response is stale. Cache-Control max-age takes precedence."},
	{"feature-policy", "The older name of Permissions-Policy. Browsers have replaced it."},
	{"host", "The host name and port the client is asking for."},
	{"if-modified-since", "Asks for the content only if it changed after a date."},
	{"if-none-match", "Asks for the content only if its ETag is not one of these."},
	{"keep-alive", "Hints for how long an idle connection stays open."},
	{"last-modified", "When the content last changed."},
	{"link", "Links to related resources, such as stylesheets to preload or the next page."},
	{"location", "Where to go next, for a redirect or a newly created resource."},
	{"origin", "The origin the request comes from. Browsers send it for cross-origin requests and for POST."},
	{"permissions-policy", "Turns browser features such as the camera, microphone and location on or off for the page and its frames."},
	{"pragma", "An old cache header. Pragma: no-cache means the same as Cache-Control: no-cache."},
	{"public-key-pins", "Pinned certificate keys. Browsers have removed it, and it is dangerous."},
	{"range", "Asks for part of a file."},
	{"referer", "The address of the page that led to the request. The spelling is a historic mistake."},
	{"referrer-policy", "Decides how much of the page address is sent in the Referer header when leaving the page."},
	{"retry-after", "How long to wait before trying again, for a 429 or 503 response or a redirect."},
	{"sec-fetch-dest", "Sent by browsers: what the response will be used for, such as a document or an image."},
	{"sec-fetch-mode", "Sent by browsers: the kind of request, such as cors or navigate."},
	{"sec-fetch-site", "Sent by browsers: how the request relates to the page that made it (same-origin, same-site or cross-site)."},
	{"sec-fetch-user", "Sent by browsers: the request was started by a user action."},
	{"server", "The software that answered. Showing its version helps attackers pick exploits."},
	{"set-cookie", "Asks the browser to store a cookie and send it back on later requests."},
	{"strict-transport-security", "Tells the browser to use HTTPS only for this site for a period, which blocks downgrade attacks."},
	{"te", "The transfer encodings the client accepts."},
	{"timing-allow-origin", "The origins that may read detailed timing of this resource."},
	{"trailer", "Names the headers that follow the body."},
	{"transfer-encoding", "How the body is framed for transfer, such as chunked."},
	{"upgrade", "Asks to switch protocol, for example to a web socket."},
	{"upgrade-insecure-requests", "The client prefers secure versions of resources and asks the server to upgrade."},
	{"user-agent", "Names the client software making the request."},
	{"vary", "The request headers the response depends on, so that caches keep a copy for each of their values."},
	{"via", "The proxies the message passed through."},
	{"www-authenticate", "Says how to authenticate when a request was refused with 401."},
	{"x-content-type-options", "Stops the browser from guessing a file's type from its content, which blocks type confusion."},
	{"x-forwarded-for", "The addresses a request passed through, added by proxies. It can be forged by the client."},
	{"x-forwarded-host", "The host the client first asked for, added by proxies."},
	{"x-forwarded-proto", "The protocol the client first used, added by proxies."},
	{"x-frame-options", "Decides whether other sites may show this page in a frame, which blocks clickjacking."},
	{"x-powered-by", "Names the framework behind the site. It helps attackers and nobody else."},
	{"x-request-id", "An identifier of the request, for tracing it through logs."},
	{"x-xss-protection", "Controlled a filter of old browsers that has been removed. The modern value is 0."},
}

// cspTable explains the directives of a Content-Security-Policy.
var cspTable = [][2]string{
	{"default-src", "The fallback for every fetch directive that is not listed."},
	{"script-src", "Where scripts may come from."},
	{"script-src-elem", "Where script elements may load from."},
	{"script-src-attr", "Where inline event handlers may come from."},
	{"style-src", "Where stylesheets may come from."},
	{"style-src-elem", "Where style and link elements may load from."},
	{"style-src-attr", "Where inline style attributes may come from."},
	{"img-src", "Where images may come from."},
	{"font-src", "Where fonts may come from."},
	{"connect-src", "Which addresses scripts may reach with fetch, XHR, web socket and EventSource."},
	{"media-src", "Where audio and video may come from."},
	{"object-src", "Where plugins such as object and embed may come from."},
	{"frame-src", "Which addresses may be shown in frames inside the page."},
	{"child-src", "Where frames and workers may come from."},
	{"worker-src", "Where workers may come from."},
	{"manifest-src", "Where the web app manifest may come from."},
	{"prefetch-src", "Where prefetched resources may come from."},
	{"base-uri", "Which addresses a base element may set."},
	{"form-action", "Where forms may submit to."},
	{"frame-ancestors", "Which sites may show this page in a frame, the modern form of X-Frame-Options."},
	{"sandbox", "Applies the restrictions of an iframe sandbox to the page."},
	{"report-uri", "Where to send violation reports. Deprecated for report-to."},
	{"report-to", "The reporting group to send violation reports to."},
	{"upgrade-insecure-requests", "Turns http:// addresses of the page's resources into https://."},
	{"block-all-mixed-content", "Blocks http:// resources on an https:// page. Obsolete."},
	{"require-trusted-types-for", "Requires Trusted Types for the listed sinks, which blocks DOM XSS."},
	{"trusted-types", "Names the Trusted Types policies that may be created."},
	{"navigate-to", "Where the page may navigate to. Not supported by browsers."},
}

// cspSourceTable explains the keywords that can stand in a source list.
var cspSourceTable = [][2]string{
	{"'self'", "the same origin"},
	{"'none'", "nothing"},
	{"'unsafe-inline'", "inline code"},
	{"'unsafe-eval'", "the eval function and similar calls"},
	{"'unsafe-hashes'", "inline handlers that match a hash"},
	{"'strict-dynamic'", "scripts loaded by a trusted script"},
	{"'wasm-unsafe-eval'", "WebAssembly compilation"},
	{"'report-sample'", "a sample of the violating code in reports"},
	{"*", "any origin"},
	{"data:", "data: URLs"},
	{"blob:", "blob: URLs"},
	{"https:", "any HTTPS address"},
	{"http:", "any HTTP address"},
	{"wss:", "any secure web socket"},
	{"ws:", "any web socket"},
	{"filesystem:", "filesystem: URLs"},
}

// cacheTable explains the directives of Cache-Control.
var cacheTable = [][2]string{
	{"max-age", "The response is fresh for this long."},
	{"s-maxage", "Like max-age, for shared caches such as CDNs."},
	{"no-cache", "The response may be stored but must be checked with the server before each reuse."},
	{"no-store", "The response must not be stored anywhere."},
	{"public", "Any cache may store the response, even one that is normally private."},
	{"private", "Only the user's own browser may store the response, not shared caches."},
	{"must-revalidate", "Once stale, the response must be checked with the server before reuse."},
	{"proxy-revalidate", "Like must-revalidate, for shared caches."},
	{"immutable", "The content never changes while it is fresh, so no revalidation is needed."},
	{"stale-while-revalidate", "A stale response may be used for this long while it is refreshed in the background."},
	{"stale-if-error", "A stale response may be used for this long if the server fails."},
	{"no-transform", "Caches must not change the content, for example by recompressing images."},
	{"only-if-cached", "The client wants a stored response only and no request to the server."},
	{"max-stale", "The client accepts a response that has been stale for up to this long."},
	{"min-fresh", "The client wants a response that stays fresh for at least this long."},
	{"must-understand", "A cache must understand the status code to store the response."},
}

// referrerTable explains the values of Referrer-Policy.
var referrerTable = [][2]string{
	{"no-referrer", "Never sends the Referer header."},
	{"no-referrer-when-downgrade", "Sends the full address, except from HTTPS to HTTP. It leaks full paths to other sites."},
	{"origin", "Sends only the origin, such as https://example.com/."},
	{"origin-when-cross-origin", "Sends the full address within the site and only the origin elsewhere."},
	{"same-origin", "Sends the full address within the site and nothing elsewhere."},
	{"strict-origin", "Sends only the origin, and nothing when going from HTTPS to HTTP."},
	{"strict-origin-when-cross-origin", "Sends the full address within the site, only the origin to other sites, and nothing on a downgrade."},
	{"unsafe-url", "Always sends the full address, even to insecure sites. It leaks paths and queries."},
}

// featureTable names what the features of Permissions-Policy control.
var featureTable = [][2]string{
	{"accelerometer", "motion sensors"},
	{"autoplay", "automatic playback of media"},
	{"camera", "the camera"},
	{"clipboard-read", "reading the clipboard"},
	{"clipboard-write", "writing to the clipboard"},
	{"display-capture", "screen capture"},
	{"fullscreen", "full screen mode"},
	{"geolocation", "the user's location"},
	{"gyroscope", "the gyroscope"},
	{"interest-cohort", "interest-based advertising cohorts"},
	{"magnetometer", "the magnetometer"},
	{"microphone", "the microphone"},
	{"payment", "the Payment Request API"},
	{"picture-in-picture", "picture-in-picture windows"},
	{"publickey-credentials-get", "passkeys and WebAuthn"},
	{"usb", "USB devices"},
	{"web-share", "the share dialog"},
	{"xr-spatial-tracking", "virtual and augmented reality"},
}

// varyTable says why a response may vary on a request header.
var varyTable = [][2]string{
	{"accept", "the media types the client accepts"},
	{"accept-encoding", "the compression the client supports"},
	{"accept-language", "the language the user prefers"},
	{"authorization", "who is asking"},
	{"cookie", "the cookies sent, which makes the response hard to share between users"},
	{"origin", "the page origin, which is needed when Access-Control-Allow-Origin changes with it"},
	{"user-agent", "the browser, which splits a cache into many copies"},
}

// isolationTable explains the values of the Cross-Origin headers.
var isolationTable = [][2]string{
	{"same-origin", "Only the same origin."},
	{"same-origin-allow-popups", "The same origin, and popups that the page opened keep their link to it."},
	{"same-site", "Only pages of the same site."},
	{"cross-origin", "Any origin."},
	{"unsafe-none", "No restriction. This is the default."},
	{"require-corp", "Every cross-origin resource must opt in with a Cross-Origin-Resource-Policy or CORS."},
	{"credentialless", "Cross-origin resources are loaded without credentials instead of needing to opt in."},
}

func lookup(table [][2]string, key string) (string, bool) {
	for _, row := range table {
		if row[0] == key {
			return row[1], true
		}
	}
	return "", false
}
