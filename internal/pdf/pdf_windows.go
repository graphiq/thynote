package pdf

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// Supported: every Windows copy of thynote has WebView2, as it draws the app.
func Supported() bool { return true }

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

const messageOnlyWindow = ^uintptr(2) // HWND_MESSAGE (-3): a parent that's never shown

// Pictures and fonts arrive after the text; printing before would leave them out.
const whenReady = `Promise.all([...document.images].map((i) => i.decode().catch(() => {}))).then(() => document.fonts.ready).then(() => 1)`

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	getMessage       = user32.NewProc("GetMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
)

// Worker reads a page from stdin and writes its PDF to stdout, keeping the
// engine's working files in profile. It must run on the main thread, and
// returns the exit code.
func Worker(profile string) int {
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Should thynote close meanwhile, don't stay behind.
	time.AfterFunc(timeout+5*time.Second, func() { fail(errors.New("timed out")) })
	html, err := io.ReadAll(os.Stdin)
	if err != nil {
		fail(err)
	}

	view := edge.NewChromium()
	view.SetErrorCallback(fail)
	view.DataPath = profile
	// The page brings everything it needs: no request leaves the computer.
	view.WebResourceRequestedCallback = func(_ *edge.ICoreWebView2WebResourceRequest, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
		res, err := view.Environment().CreateWebResourceResponse(nil, 403, "Forbidden", "")
		if err != nil {
			fail(err)
		}
		defer res.Release()
		if err := args.PutResponse(res); err != nil {
			fail(err)
		}
	}
	var pdf []byte
	started := false
	view.NavigationCompletedCallback = func(page *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if started {
			return
		}
		started = true
		// Each step starts when the one before has answered.
		ask := func(method string, params, result any, then func()) {
			p, err := json.Marshal(params)
			if err != nil {
				fail(err)
			}
			err = callDevTools(page, method, string(p), func(code uintptr, answer string) {
				if int32(code) < 0 {
					fail(fmt.Errorf("%s failed (%08x)", method, uint32(code)))
				}
				if err := json.Unmarshal([]byte(answer), result); err != nil {
					fail(fmt.Errorf("%s: %w", method, err))
				}
				then()
			})
			if err != nil {
				fail(err)
			}
		}
		type params map[string]any
		var tree struct {
			FrameTree struct{ Frame struct{ ID string } }
		}
		var printed struct{ Data []byte }
		ask("Page.getFrameTree", params{}, &tree, func() {
			ask("Page.setDocumentContent", params{"frameId": tree.FrameTree.Frame.ID, "html": string(html)}, &struct{}{}, func() {
				ask("Runtime.evaluate", params{"expression": whenReady, "awaitPromise": true}, &struct{}{}, func() {
					ask("Page.printToPDF", params{
						"printBackground": true, "preferCSSPageSize": true,
						"generateDocumentOutline": true, "generateTaggedPDF": true,
					}, &printed, func() {
						if pdf = printed.Data; len(pdf) == 0 {
							fail(errors.New("the engine returned no PDF"))
						}
					})
				})
			})
		})
	}
	view.Embed(messageOnlyWindow)
	view.AddWebResourceRequestedFilter("*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
	view.Navigate("about:blank")

	var msg [64]byte // a MSG, with room to spare
	for pdf == nil {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	if _, err := os.Stdout.Write(pdf); err != nil {
		fail(err)
	}
	view.ShuttingDown()
	return 0
}

// The edge package doesn't offer CallDevToolsProtocolMethod, and the one in
// its webview2 sibling can't be used (its callback takes a Go string, which
// no C caller can pass). So: the COM call itself. Interfaces are only ever
// extended at the end, so a method's slot never changes.
const slotCallDevTools = 36

type devToolsReply struct {
	vtbl *[4]uintptr
	done func(code uintptr, result string)
}

var (
	devToolsVtbl = [4]uintptr{
		windows.NewCallback(func(this *devToolsReply, _ uintptr, out *uintptr) uintptr { // QueryInterface
			*out = uintptr(unsafe.Pointer(this))
			return 0
		}),
		windows.NewCallback(func(uintptr) uintptr { return 1 }), // AddRef
		windows.NewCallback(func(uintptr) uintptr { return 1 }), // Release
		windows.NewCallback(func(this *devToolsReply, code uintptr, result *uint16) uintptr { // Invoke
			this.done(code, windows.UTF16PtrToString(result))
			return 0
		}),
	}
	waiting []*devToolsReply // keeps them from being collected while only COM knows them
)

func callDevTools(page *edge.ICoreWebView2, method, params string, done func(uintptr, string)) error {
	m, err := windows.UTF16PtrFromString(method)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	reply := &devToolsReply{vtbl: &devToolsVtbl, done: done}
	waiting = append(waiting, reply)
	vtbl := *(**[slotCallDevTools + 1]uintptr)(unsafe.Pointer(page))
	hr, _, _ := syscall.SyscallN(vtbl[slotCallDevTools], uintptr(unsafe.Pointer(page)),
		uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(reply)))
	if int32(hr) < 0 {
		return fmt.Errorf("%s: %w", method, syscall.Errno(hr))
	}
	return nil
}
