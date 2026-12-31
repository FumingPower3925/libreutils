//go:build e2e

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// waitTimeout is how long a page may take to get into an expected state.
const waitTimeout = 30 * time.Second

// instrumentation runs in every document before any script of the page. It
// reports two things the protocol does not offer directly: violations of the
// content security policy, and the calls the page makes to its WebAssembly
// workers. It changes nothing in how the page behaves.
const instrumentation = `(() => {
  const report = (entry) => { try { window.__luReport(JSON.stringify(entry)); } catch (err) {} };
  document.addEventListener('securitypolicyviolation', (event) => report({
    kind: 'csp',
    text: event.violatedDirective + ' blocked ' + (event.blockedURI || 'inline code') + ' in ' + (event.sourceFile || event.documentURI) + ':' + event.lineNumber,
  }));
  if (typeof Worker === 'function') {
    const post = Worker.prototype.postMessage;
    Worker.prototype.postMessage = function (data) {
      const views = data && Array.isArray(data.args) ? data.args.filter((arg) => ArrayBuffer.isView(arg)) : [];
      const bytes = views.reduce((sum, view) => sum + view.byteLength, 0);
      const strings = data && Array.isArray(data.args) ? data.args.filter((arg) => typeof arg === 'string') : [];
      // A file handed to the worker to be read there: its size, and that the
      // page made no copy of its bytes.
      const streamed = data && data.stream && data.stream.blob ? data.stream.blob.size : 0;
      const result = post.apply(this, arguments);
      if (data && typeof data.action === 'string') {
        // A buffer that was handed over, not copied, is empty on this side.
        report({ kind: 'wasm', module: data.module, action: data.action, bytes, strings, streamed, transferred: bytes > 0 && views.every((view) => view.byteLength === 0) });
      }
      return result;
    };
  }
})();`

// wasmCall is one call a page made to a WebAssembly worker.
type wasmCall struct {
	Module      string `json:"module"`
	Action      string `json:"action"`
	Bytes       int    `json:"bytes"`
	Transferred bool   `json:"transferred"`
	// Strings are the text arguments of the call, such as algorithm names.
	Strings []string `json:"strings"`
	// Streamed is the size of a file the call handed to the worker to read.
	Streamed int `json:"streamed"`
}

// document is one answer to a navigation.
type document struct {
	URL     string
	Status  int
	Headers map[string]string
}

// page is one browser tab in a browser context of its own: its storage,
// caches and service workers are shared with no other test.
type page struct {
	t         *testing.T
	b         *browser
	context   string
	session   string
	downloads string

	mu        sync.Mutex
	problems  []string
	tolerated []string
	calls     []wasmCall
	documents []document
	requests  map[string]string // by request, the address asked for
	choosers  chan int          // the file inputs the page opened a chooser for
	seen      map[string]bool   // downloads already handed to the test
	marks     int               // elements marked by find
}

// newPage opens a tab in a browser context of its own. When the test ends,
// the tab must not have reported any problem: no console error, no uncaught
// exception, no failed request and no violation of the content security
// policy.
func newPage(t *testing.T) *page {
	t.Helper()
	b := needBrowser(t)
	var created struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := b.call("", "Target.createBrowserContext", map[string]any{"disposeOnDetach": true}, &created); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		b.call("", "Target.disposeBrowserContext", map[string]any{"browserContextId": created.BrowserContextID}, nil)
	})
	return openTab(t, b, created.BrowserContextID)
}

// another opens a second tab next to this one: same storage, same caches,
// same service worker.
func (p *page) another() *page {
	p.t.Helper()
	return openTab(p.t, p.b, p.context)
}

func openTab(t *testing.T, b *browser, context string) *page {
	t.Helper()
	p := &page{
		t: t, b: b, context: context, downloads: t.TempDir(),
		requests: map[string]string{}, choosers: make(chan int, 8), seen: map[string]bool{},
	}
	var created struct {
		TargetID  string `json:"targetId"`
		SessionID string `json:"sessionId"`
	}
	p.must(b.call("", "Browser.setDownloadBehavior", map[string]any{
		"behavior": "allowAndName", "browserContextId": p.context, "downloadPath": p.downloads, "eventsEnabled": true,
	}, nil))
	p.must(b.call("", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": p.context}, &created))
	p.must(b.call("", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &created))
	p.session = created.SessionID
	b.route(p.session, p.event)
	// Registered after the context's own cleanup, so it runs before it.
	t.Cleanup(p.close)

	p.cmd("Runtime.addBinding", map[string]any{"name": "__luReport"})
	p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": instrumentation})
	for _, domain := range []string{"Page", "Runtime", "Log", "Network"} {
		p.cmd(domain+".enable", nil)
	}
	p.cmd("Page.setInterceptFileChooserDialog", map[string]any{"enabled": true})
	// Workers are targets of their own; attach to them to hear their errors.
	p.cmd("Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": false, "flatten": true})
	p.viewport(1280, 800, false)
	return p
}

func (p *page) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

// cmd sends a command to the tab.
func (p *page) cmd(method string, params any) {
	p.t.Helper()
	p.must(p.b.call(p.session, method, params, nil))
}

// settle gives the page a moment to report what it has queued: a violation
// of the content security policy, for one, is reported after the code that
// caused it has returned.
func (p *page) settle() {
	p.b.evaluate(p.session, `new Promise((resolve) => setTimeout(resolve, 20))`, nil)
}

// close checks that the tab reported no problem.
func (p *page) close() {
	p.settle()
	p.b.route(p.session, nil)
	for _, problem := range p.takeProblems() {
		p.t.Errorf("the page reported: %s", problem)
	}
}

// tolerate declares a problem the test causes on purpose. A reported problem
// that contains the text is not held against the page.
func (p *page) tolerate(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tolerated = append(p.tolerated, text)
}

// takeProblems returns the problems reported so far and forgets them.
func (p *page) takeProblems() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	problems := p.problems
	p.problems = nil
	return problems
}

func (p *page) problem(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, expected := range p.tolerated {
		if strings.Contains(text, expected) {
			return
		}
	}
	p.problems = append(p.problems, text)
}

// remoteObject is a value of the page as the protocol describes it.
type remoteObject struct {
	Type        string          `json:"type"`
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
}

func (o remoteObject) String() string {
	var text string
	if o.Type == "string" && json.Unmarshal(o.Value, &text) == nil {
		return text
	}
	if o.Description != "" {
		return o.Description
	}
	return string(o.Value)
}

// event records what the tab, or one of its workers, reports. It runs on the
// goroutine that reads from the browser and must not call the browser.
func (p *page) event(msg message) {
	p.record("", msg)
}

func (p *page) record(origin string, msg message) {
	switch msg.Method {
	case "Runtime.consoleAPICalled":
		var event struct {
			Type string         `json:"type"`
			Args []remoteObject `json:"args"`
		}
		if json.Unmarshal(msg.Params, &event) != nil || (event.Type != "error" && event.Type != "assert") {
			return
		}
		parts := make([]string, len(event.Args))
		for i, arg := range event.Args {
			parts[i] = arg.String()
		}
		p.problem("%sconsole error: %s", origin, strings.Join(parts, " "))

	case "Runtime.exceptionThrown":
		var event struct {
			ExceptionDetails struct {
				Text      string       `json:"text"`
				URL       string       `json:"url"`
				Exception remoteObject `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(msg.Params, &event) == nil {
			p.problem("%suncaught exception: %s %s (%s)", origin, event.ExceptionDetails.Text, event.ExceptionDetails.Exception, event.ExceptionDetails.URL)
		}

	case "Log.entryAdded":
		var event struct {
			Entry struct {
				Source string `json:"source"`
				Level  string `json:"level"`
				Text   string `json:"text"`
				URL    string `json:"url"`
			} `json:"entry"`
		}
		if json.Unmarshal(msg.Params, &event) == nil && event.Entry.Level == "error" {
			p.problem("%s%s error: %s (%s)", origin, event.Entry.Source, event.Entry.Text, event.Entry.URL)
		}

	case "Runtime.bindingCalled":
		var event struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(msg.Params, &event) != nil || event.Name != "__luReport" {
			return
		}
		var entry struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
			wasmCall
		}
		if json.Unmarshal([]byte(event.Payload), &entry) != nil {
			return
		}
		switch entry.Kind {
		case "csp":
			p.problem("content security policy violation: %s", entry.Text)
		case "wasm":
			p.mu.Lock()
			p.calls = append(p.calls, entry.wasmCall)
			p.mu.Unlock()
		}

	case "Network.requestWillBeSent":
		var event struct {
			RequestID string `json:"requestId"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(msg.Params, &event) == nil {
			p.mu.Lock()
			p.requests[event.RequestID] = event.Request.URL
			p.mu.Unlock()
		}

	case "Network.responseReceived":
		var event struct {
			Type     string `json:"type"`
			Response struct {
				URL     string            `json:"url"`
				Status  int               `json:"status"`
				Headers map[string]string `json:"headers"`
			} `json:"response"`
		}
		if json.Unmarshal(msg.Params, &event) != nil {
			return
		}
		if event.Type == "Document" {
			headers := map[string]string{}
			for name, value := range event.Response.Headers {
				headers[strings.ToLower(name)] = value
			}
			p.mu.Lock()
			p.documents = append(p.documents, document{URL: event.Response.URL, Status: event.Response.Status, Headers: headers})
			p.mu.Unlock()
		}
		if event.Response.Status >= 400 {
			p.problem("%srequest failed: %d for %s", origin, event.Response.Status, event.Response.URL)
		}

	case "Network.loadingFailed":
		var event struct {
			RequestID string `json:"requestId"`
			ErrorText string `json:"errorText"`
			Canceled  bool   `json:"canceled"`
		}
		if json.Unmarshal(msg.Params, &event) != nil || event.Canceled {
			return
		}
		p.mu.Lock()
		address := p.requests[event.RequestID]
		p.mu.Unlock()
		p.problem("%srequest failed: %s for %s", origin, event.ErrorText, address)

	case "Page.fileChooserOpened":
		var event struct {
			BackendNodeID int `json:"backendNodeId"`
		}
		if json.Unmarshal(msg.Params, &event) == nil {
			select {
			case p.choosers <- event.BackendNodeID:
			default:
			}
		}

	case "Target.attachedToTarget":
		var event struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				Type string `json:"type"`
			} `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &event) != nil || event.SessionID == "" {
			return
		}
		child, kind := event.SessionID, event.TargetInfo.Type
		p.b.route(child, func(msg message) { p.record(kind+": ", msg) })
		// Asking the worker for its messages must not happen on this
		// goroutine. What it logged before is replayed when it answers.
		go func() {
			p.b.call(child, "Runtime.enable", nil, nil)
			p.b.call(child, "Log.enable", nil, nil)
		}()

	case "Target.detachedFromTarget":
		var event struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(msg.Params, &event) == nil && event.SessionID != "" {
			p.b.route(event.SessionID, nil)
		}
	}
}

// wasmCalls returns the calls made to the WebAssembly workers so far and
// forgets them.
func (p *page) wasmCalls() []wasmCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	calls := p.calls
	p.calls = nil
	return calls
}

// lastDocument returns the answer to the most recent navigation.
func (p *page) lastDocument() document {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.documents) == 0 {
		p.t.Fatal("the page has not loaded any document")
	}
	return p.documents[len(p.documents)-1]
}

// viewport sets the size of the tab. mobile makes the browser behave like a
// phone: it honours the viewport meta tag and overlays its scroll bars.
func (p *page) viewport(width, height int, mobile bool) {
	p.t.Helper()
	p.cmd("Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": 1, "mobile": mobile,
	})
}

// script builds the call of a JavaScript function with arguments from Go.
func script(function string, args ...any) string {
	encoded := make([]string, len(args))
	for i, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			panic(err)
		}
		encoded[i] = string(raw)
	}
	return "(" + function + ")(" + strings.Join(encoded, ", ") + ")"
}

// run calls a JavaScript function in the page, waits for the promise it may
// return, and decodes its value into result unless that is nil.
func (p *page) run(result any, function string, args ...any) {
	p.t.Helper()
	if err := p.b.evaluate(p.session, script(function, args...), result); err != nil {
		p.t.Fatalf("%v\nin %s", err, function)
	}
}

// wait polls a JavaScript function until it returns true.
func (p *page) wait(what, function string, args ...any) {
	p.t.Helper()
	p.waitFor(waitTimeout, what, function, args...)
}

func (p *page) waitFor(timeout time.Duration, what, function string, args ...any) {
	p.t.Helper()
	expression := script(function, args...)
	deadline := time.Now().Add(timeout)
	var last error
	for {
		var ok bool
		last = p.b.evaluate(p.session, expression, &ok)
		if last == nil && ok {
			return
		}
		// A page that is between two documents is simply not there yet.
		if last != nil && !errors.Is(last, errNavigating) {
			p.t.Fatalf("waiting for %s: %v", what, last)
		}
		if time.Now().After(deadline) {
			var state string
			p.b.evaluate(p.session, `location.href + ' — ' + document.title + ' — ' + (document.querySelector('.status-area')?.textContent ?? '')`, &state)
			p.t.Fatalf("timed out after %v waiting for %s (%v)\nthe page is at %s", timeout, what, last, state)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// open navigates to an address of the site and waits until the page and its
// script have started.
func (p *page) open(address string) {
	p.t.Helper()
	p.goTo(address)
	p.wait("the page to start", `async () => {
		if (document.readyState !== 'complete' || !window.libreutils) return false;
		await window.libreutils.ready;
		return true;
	}`)
}

// goTo navigates to an address without waiting for anything.
func (p *page) goTo(address string) {
	p.t.Helper()
	var result struct {
		ErrorText string `json:"errorText"`
	}
	p.must(p.b.call(p.session, "Page.navigate", map[string]any{"url": address}, &result))
	if result.ErrorText != "" {
		p.t.Fatalf("opening %s: %s", address, result.ErrorText)
	}
}

// text returns the text of the first element that matches the selector.
func (p *page) text(selector string) string {
	p.t.Helper()
	var text string
	p.run(&text, `(selector) => {
		const node = document.querySelector(selector);
		if (!node) throw new Error('no element matches ' + selector);
		return ('value' in node && typeof node.value === 'string' && node.tagName !== 'BUTTON' ? node.value : node.textContent).trim();
	}`, selector)
	return text
}

// visible reports whether an element is rendered.
func (p *page) visible(selector string) bool {
	p.t.Helper()
	var visible bool
	p.run(&visible, `(selector) => {
		const node = document.querySelector(selector);
		return Boolean(node && node.getClientRects().length > 0);
	}`, selector)
	return visible
}

// click presses the left mouse button on the middle of an element, the way a
// person would: the element must be on screen, enabled, and not covered by
// anything else.
func (p *page) click(selector string) {
	p.t.Helper()
	// A person clicks in the tab they are looking at, and the browser holds
	// back what is sent to a tab behind another for seconds.
	p.cmd("Page.bringToFront", nil)
	var target struct {
		X   float64 `json:"x"`
		Y   float64 `json:"y"`
		Why string  `json:"why"`
	}
	p.run(&target, `(selector) => {
		const node = document.querySelector(selector);
		if (!node) return { why: 'it does not exist' };
		if (node.disabled || node.getAttribute('aria-disabled') === 'true') return { why: 'it is disabled' };
		node.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
		const box = node.getBoundingClientRect();
		if (box.width === 0 || box.height === 0) return { why: 'it is not rendered' };
		const x = box.left + box.width / 2;
		const y = box.top + box.height / 2;
		const hit = document.elementFromPoint(x, y);
		if (!hit || !(hit === node || node.contains(hit) || hit.contains(node) && hit.tagName === 'LABEL')) {
			return { why: 'it is covered by ' + (hit ? hit.outerHTML.slice(0, 120) : 'nothing at all') };
		}
		return { x, y };
	}`, selector)
	if target.Why != "" {
		p.t.Fatalf("cannot click %s: %s", selector, target.Why)
	}
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]any{"type": kind, "x": target.X, "y": target.Y}
		if kind != "mouseMoved" {
			params["button"] = "left"
			params["clickCount"] = 1
		}
		p.cmd("Input.dispatchMouseEvent", params)
	}
}

// fill replaces the content of a text field by typing into it.
func (p *page) fill(selector, text string) {
	p.t.Helper()
	p.click(selector)
	p.run(nil, `(selector) => {
		const node = document.querySelector(selector);
		node.focus();
		node.select();
	}`, selector)
	if text == "" {
		p.cmd("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Delete", "code": "Delete", "windowsVirtualKeyCode": 46})
		p.cmd("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Delete", "code": "Delete", "windowsVirtualKeyCode": 46})
		return
	}
	p.cmd("Input.insertText", map[string]any{"text": text})
}

// set gives a control that cannot be typed into (a select, a slider, a
// number field) a value, and tells the page as the browser would.
func (p *page) set(selector, value string) {
	p.t.Helper()
	p.run(nil, `(selector, value) => {
		const node = document.querySelector(selector);
		if (!node) throw new Error('no element matches ' + selector);
		node.value = value;
		if (node.value !== value) throw new Error(selector + ' does not accept the value ' + value);
		node.dispatchEvent(new Event('input', { bubbles: true }));
		node.dispatchEvent(new Event('change', { bubbles: true }));
	}`, selector, value)
}

// choose clicks an element that opens a file chooser and picks the files.
func (p *page) choose(selector string, files ...string) {
	p.t.Helper()
	for len(p.choosers) > 0 {
		<-p.choosers
	}
	p.click(selector)
	select {
	case node := <-p.choosers:
		absolute := make([]string, len(files))
		for i, file := range files {
			full, err := filepath.Abs(file)
			p.must(err)
			if _, err := os.Stat(full); err != nil {
				p.t.Fatal(err)
			}
			absolute[i] = full
		}
		p.cmd("DOM.setFileInputFiles", map[string]any{"files": absolute, "backendNodeId": node})
	case <-time.After(waitTimeout):
		p.t.Fatalf("clicking %s did not open a file chooser", selector)
	}
}

// download runs an action that makes the page save a file, and returns the
// name the page gave the file and what is in it.
func (p *page) download(action func()) (string, []byte) {
	p.t.Helper()
	action()
	deadline := time.Now().Add(waitTimeout)
	for {
		for guid, name := range p.b.finishedDownloads() {
			if p.seen[guid] {
				continue
			}
			// The browser stores a download under its own name for it, in
			// the directory of the tab that started it.
			data, err := os.ReadFile(filepath.Join(p.downloads, guid))
			if err != nil {
				continue // a download of another tab
			}
			p.seen[guid] = true
			return name, data
		}
		if time.Now().After(deadline) {
			p.t.Fatal("the page did not save a file")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// status returns the message a tool shows, and whether it is shown as an
// error (in the live region that interrupts a screen reader).
func (p *page) status(area string) (text, kind string) {
	p.t.Helper()
	var status struct {
		Text string `json:"text"`
		Kind string `json:"kind"`
	}
	p.run(&status, `(area) => {
		const [polite, alert] = document.querySelector(area).children;
		if (alert.textContent !== '') return { text: alert.textContent, kind: 'error' };
		return { text: polite.textContent, kind: polite.className.replace('status status-', '') };
	}`, area)
	return status.Text, status.Kind
}

// waitStatus waits until a tool shows a final message, that is, one that
// does not end in an ellipsis, and returns it.
func (p *page) waitStatus(area string) (text, kind string) {
	p.t.Helper()
	p.waitFor(2*time.Minute, "the tool to finish", `(area) => {
		const text = document.querySelector(area).textContent;
		return text !== '' && !text.endsWith('…');
	}`, area)
	return p.status(area)
}
