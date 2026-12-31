//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// callTimeout is how long the browser may take over one command. It is far
// more than any command needs; it exists so that a hung browser fails the
// tests instead of stalling them.
const callTimeout = 2 * time.Minute

// browser is a headless Chromium driven through its DevTools protocol.
//
// The protocol runs over two pipes the browser inherits rather than over a
// network port, so nothing else on the machine can reach it. Messages are
// JSON, each followed by a zero byte.
type browser struct {
	cmd     *exec.Cmd
	pipe    *os.File // commands to the browser
	profile string
	stderr  *tail

	writeMu sync.Mutex

	mu        sync.Mutex
	nextID    int
	pending   map[int]chan message
	routes    map[string]func(message) // by session; "" is the browser itself
	downloads map[string]*download     // by the browser's name for the download
	failure   error
	closed    chan struct{}
}

// message is one protocol message: a command, its answer, or an event.
type message struct {
	ID        int             `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *protocolError  `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type protocolError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// download is a file the browser saved, or is saving.
type download struct {
	name  string // the name the page asked for
	state string // inProgress, completed or canceled
}

// tail keeps the last part of what is written to it.
type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	const keep = 8 << 10
	t.data = append(t.data, p...)
	if len(t.data) > keep {
		t.data = t.data[len(t.data)-keep:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.data)
}

// findBrowser returns the browser to use, or "" if there is none.
func findBrowser() string {
	if named := os.Getenv("CHROME_BIN"); named != "" {
		return named
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"} {
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
	}
	return ""
}

// launch starts the browser.
func launch(binary string) (*browser, error) {
	profile, err := os.MkdirTemp("", "libreutils-e2e-profile-")
	if err != nil {
		return nil, err
	}
	commandsOut, commandsIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	messagesOut, messagesIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	b := &browser{
		pipe: commandsIn, profile: profile, stderr: &tail{},
		pending: map[int]chan message{}, routes: map[string]func(message){}, downloads: map[string]*download{},
		closed: make(chan struct{}),
	}
	b.cmd = exec.Command(binary,
		"--headless=new",
		"--remote-debugging-pipe",
		// The sandbox needs kernel features that containers and CI runners
		// often withhold. The browser only ever opens the site under test,
		// served from this machine, so there is nothing to be protected from.
		"--no-sandbox",
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-extensions",
		"--disable-features=Translate,MediaRouter,OptimizationHints",
		"--metrics-recording-only",
		"--mute-audio",
		"--password-store=basic",
		"--use-mock-keychain",
		"--user-data-dir="+profile,
		"about:blank",
	)
	// The browser reads commands from descriptor 3 and writes to 4.
	b.cmd.ExtraFiles = []*os.File{commandsOut, messagesIn}
	b.cmd.Stderr = b.stderr
	if err := b.cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return nil, fmt.Errorf("starting %s: %w", binary, err)
	}
	commandsOut.Close()
	messagesIn.Close()
	go b.read(messagesOut)
	b.routes[""] = b.browserEvent

	var version struct {
		Product string `json:"product"`
	}
	if err := b.call("", "Browser.getVersion", nil, &version); err != nil {
		b.close()
		return nil, fmt.Errorf("%s does not answer: %w\n%s", binary, err, b.stderr)
	}
	return b, nil
}

// read delivers what the browser sends until it stops.
func (b *browser) read(from *os.File) {
	defer from.Close()
	reader := bufio.NewReaderSize(from, 1<<20)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			b.mu.Lock()
			b.failure = fmt.Errorf("the browser stopped: %w", err)
			b.mu.Unlock()
			close(b.closed)
			return
		}
		var msg message
		if json.Unmarshal(raw[:len(raw)-1], &msg) != nil {
			continue
		}
		b.mu.Lock()
		if msg.ID != 0 {
			waiting := b.pending[msg.ID]
			delete(b.pending, msg.ID)
			b.mu.Unlock()
			if waiting != nil {
				waiting <- msg
			}
			continue
		}
		route := b.routes[msg.SessionID]
		b.mu.Unlock()
		// Routes run here, on the reading goroutine: they must record and
		// return, never call the browser.
		if route != nil {
			route(msg)
		}
	}
}

// call sends one command and waits for its answer. The answer is decoded
// into result unless that is nil.
func (b *browser) call(session, method string, params, result any) error {
	answer := make(chan message, 1)
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.pending[id] = answer
	b.mu.Unlock()

	command := map[string]any{"id": id, "method": method}
	if params != nil {
		command["params"] = params
	}
	if session != "" {
		command["sessionId"] = session
	}
	raw, err := json.Marshal(command)
	if err != nil {
		return err
	}
	b.writeMu.Lock()
	_, err = b.pipe.Write(append(raw, 0))
	b.writeMu.Unlock()
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}

	select {
	case msg := <-answer:
		if msg.Error != nil {
			return fmt.Errorf("%s: %s", method, msg.Error.Message)
		}
		if result != nil && len(msg.Result) > 0 {
			return json.Unmarshal(msg.Result, result)
		}
		return nil
	case <-b.closed:
		b.mu.Lock()
		defer b.mu.Unlock()
		return fmt.Errorf("%s: %w", method, b.failure)
	case <-time.After(callTimeout):
		return fmt.Errorf("%s: no answer within %v", method, callTimeout)
	}
}

// route sends the events of a session to handle.
func (b *browser) route(session string, handle func(message)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if handle == nil {
		delete(b.routes, session)
	} else {
		b.routes[session] = handle
	}
}

// browserEvent records the downloads, which the browser reports as a whole
// and not per page.
func (b *browser) browserEvent(msg message) {
	var event struct {
		GUID              string `json:"guid"`
		SuggestedFilename string `json:"suggestedFilename"`
		State             string `json:"state"`
	}
	if json.Unmarshal(msg.Params, &event) != nil || event.GUID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch msg.Method {
	case "Browser.downloadWillBegin":
		b.downloads[event.GUID] = &download{name: event.SuggestedFilename, state: "inProgress"}
	case "Browser.downloadProgress":
		if known := b.downloads[event.GUID]; known != nil {
			known.state = event.State
		}
	}
}

// finishedDownloads returns the downloads that are complete, by the
// browser's name for them.
func (b *browser) finishedDownloads() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	done := map[string]string{}
	for guid, d := range b.downloads {
		if d.state == "completed" {
			done[guid] = d.name
		}
	}
	return done
}

// close stops the browser and removes its profile.
func (b *browser) close() {
	stopped := make(chan struct{})
	go func() {
		b.call("", "Browser.close", nil, nil)
		close(stopped)
	}()
	exited := make(chan struct{})
	go func() {
		b.cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		b.cmd.Process.Kill()
		<-exited
	}
	b.pipe.Close()
	// The profile can only be removed once the browser has let go of it.
	os.RemoveAll(b.profile)
	select {
	case <-stopped:
	case <-time.After(time.Second):
	}
}

// evaluation is the browser's answer to Runtime.evaluate.
type evaluation struct {
	Result struct {
		Type        string          `json:"type"`
		Value       json.RawMessage `json:"value"`
		Description string          `json:"description"`
	} `json:"result"`
	ExceptionDetails *struct {
		Text      string `json:"text"`
		Exception struct {
			Description string          `json:"description"`
			Value       json.RawMessage `json:"value"`
		} `json:"exception"`
	} `json:"exceptionDetails"`
}

// errNavigating is returned for a script that could not run, or did not
// finish, because the page was on its way to another document.
var errNavigating = errors.New("the page navigated")

// evaluate runs an expression in a session, waits for the promise it may
// return, and decodes its value into result unless that is nil.
func (b *browser) evaluate(session, expression string, result any) error {
	var reply evaluation
	err := b.call(session, "Runtime.evaluate", map[string]any{
		"expression": expression, "awaitPromise": true, "returnByValue": true, "userGesture": true,
		// Without this the protocol exempts the expression from the page's
		// content security policy, and eval would work where it must not.
		"allowUnsafeEvalBlockedByCSP": false,
	}, &reply)
	if err != nil {
		for _, gone := range []string{"context was destroyed", "Cannot find context", "Inspected target navigated", "Promise was collected"} {
			if strings.Contains(err.Error(), gone) {
				return fmt.Errorf("%w: %v", errNavigating, err)
			}
		}
		return err
	}
	if reply.ExceptionDetails != nil {
		what := reply.ExceptionDetails.Exception.Description
		if what == "" {
			what = reply.ExceptionDetails.Text + " " + string(reply.ExceptionDetails.Exception.Value)
		}
		return fmt.Errorf("the script failed: %s", what)
	}
	if result != nil && len(reply.Result.Value) > 0 {
		return json.Unmarshal(reply.Result.Value, result)
	}
	return nil
}
