// Package e2e tests the built site in a real browser.
//
// The tests drive a headless Chromium through its DevTools protocol, using
// nothing but the standard library, against the files of a finished build
// served the way the hosting serves them (internal/devserver). They are
// behind a build tag, because they need a browser:
//
//	go run ./cmd/build -out dist
//	LU_E2E_DIST="$PWD/dist" go test -count=1 -tags=e2e -v ./e2e
//
// Environment:
//
//   - CHROME_BIN names the browser. Without it, a Chromium or Chrome on the
//     PATH is used.
//   - LU_E2E_DIST names a built site. Without it, the tests build one.
//   - LU_E2E_REQUIRE_BROWSER=1 makes a missing browser a failure. Without
//     it, the tests are skipped when there is no browser.
package e2e
