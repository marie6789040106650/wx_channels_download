//go:build darwin

package system

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/text/unicode/norm"
)

const (
	cfStringEncodingUTF8 = uint32(0x08000100)
	cfNumberSInt64Type   = int32(4)
	axValueCGPointType   = int32(1)
	axValueCGSizeType    = int32(2)

	cgEventLeftMouseDown = uint32(1)
	cgEventLeftMouseUp   = uint32(2)
	cgMouseButtonLeft    = uint32(0)
	cgSessionEventTap    = uint32(1)
)

var errWeChatProxyUIChanged = errors.New("verified WeChat accessibility page was not found")

type cgPoint struct {
	X float64
	Y float64
}

type cgSize struct {
	Width  float64
	Height float64
}

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

type darwinWeChatProxyDriver struct{}

type darwinNativeAPI struct {
	copyMemory                        func(unsafe.Pointer, uintptr, uintptr) unsafe.Pointer
	cfRelease                         func(uintptr)
	cfRetain                          func(uintptr) uintptr
	cfEqual                           func(uintptr, uintptr) bool
	cfGetTypeID                       func(uintptr) uintptr
	cfStringCreateWithCString         func(uintptr, string, uint32) uintptr
	cfStringGetTypeID                 func() uintptr
	cfStringGetLength                 func(uintptr) int
	cfStringGetMaximumSizeForEncoding func(int, uint32) int
	cfStringGetCString                func(uintptr, []byte, int, uint32) bool
	cfArrayGetTypeID                  func() uintptr
	cfArrayGetCount                   func(uintptr) int
	cfArrayGetValueAtIndex            func(uintptr, int) uintptr
	cfBooleanGetTypeID                func() uintptr
	cfBooleanGetValue                 func(uintptr) bool
	cfNumberGetTypeID                 func() uintptr
	cfNumberGetValue                  func(uintptr, int32, unsafe.Pointer) bool
	cfDictionaryCreate                func(uintptr, *uintptr, *uintptr, int, uintptr, uintptr) uintptr

	axIsProcessTrusted               func() bool
	axIsProcessTrustedWithOptions    func(uintptr) bool
	axUIElementCreateApplication     func(int32) uintptr
	axUIElementCreateSystemWide      func() uintptr
	axUIElementCopyAttributeValue    func(uintptr, uintptr, *uintptr) int32
	axUIElementSetAttributeValue     func(uintptr, uintptr, uintptr) int32
	axUIElementIsAttributeSettable   func(uintptr, uintptr, *bool) int32
	axUIElementCopyElementAtPosition func(uintptr, float64, float64, *uintptr) int32
	axValueGetType                   func(uintptr) int32
	axValueGetValue                  func(uintptr, int32, unsafe.Pointer) bool

	cgEventCreate             func(uintptr) uintptr
	cgEventGetLocation        func(uintptr) cgPoint
	cgEventCreateMouseEvent   func(uintptr, uint32, cgPoint, uint32) uintptr
	cgEventPost               func(uint32, uintptr)
	cgWarpMouseCursorPosition func(cgPoint) int32
	cgGetActiveDisplayList    func(uint32, []uint32, *uint32) int32
	cgDisplayBounds           func(uint32) cgRect

	axTrustedPromptKey uintptr
	cfBooleanTrue      uintptr
	dictionaryKeyCB    uintptr
	dictionaryValueCB  uintptr

	attributeMu sync.Mutex
	attributes  map[string]uintptr
}

type axNode struct {
	ref        uintptr
	role       string
	semantics  []string
	value      string
	valueKnown bool
	valueEmpty bool
	settable   bool
}

type axWindowSnapshot struct {
	api   *darwinNativeAPI
	app   uintptr
	nodes []axNode
}

var (
	darwinNativeOnce sync.Once
	darwinNative     *darwinNativeAPI
	darwinNativeErr  error
)

func newPlatformWeChatProxyAutomationDriver() weChatProxyAutomationDriver {
	return darwinWeChatProxyDriver{}
}

func (darwinWeChatProxyDriver) Status(prompt bool) WeChatProxyAutomationCapability {
	version := readWeChatInfoPlistValue("CFBundleShortVersionString")
	build := readWeChatInfoPlistValue("CFBundleVersion")
	status := WeChatProxyAutomationCapability{
		WeChatVersion:    version,
		WeChatBuild:      build,
		VersionSupported: version == verifiedWeChatVersion && build == verifiedWeChatBuild,
	}
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return status
	}
	status.Supported = true
	runtime.LockOSThread()
	_, runningIdentityErr := api.runningWeChatPIDs()
	runtime.UnlockOSThread()
	if runningIdentityErr != nil {
		status.VersionSupported = false
	}
	status.AccessibilityTrusted = api.axIsProcessTrusted()
	if prompt && !status.AccessibilityTrusted {
		api.promptForAccessibility()
		status.AccessibilityTrusted = api.axIsProcessTrusted()
	}
	return status
}

func (darwinWeChatProxyDriver) EnsureApplication(ctx context.Context) (int32, error) {
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return 0, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	pids, err := api.runningWeChatPIDs()
	if err != nil {
		return 0, err
	}
	if len(pids) > 1 {
		return 0, errors.New("multiple WeChat processes found")
	}
	// A verified WeChat process can remain alive after its last window is
	// closed. Opening the explicit installation restores that window when
	// needed and otherwise only brings the existing instance to the front.
	if err := openWeChatUnlocked(); err != nil {
		return 0, err
	}
	ticker := time.NewTicker(125 * time.Millisecond)
	defer ticker.Stop()
	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for {
		pids, err = api.runningWeChatPIDs()
		if err != nil {
			return 0, err
		}
		if len(pids) == 1 {
			if !api.activateWeChat(pids[0]) {
				return 0, errors.New("verified WeChat application could not be activated")
			}
			return pids[0], nil
		}
		if len(pids) > 1 {
			return 0, errors.New("multiple WeChat processes found")
		}
		select {
		case <-waitCtx.Done():
			return 0, waitCtx.Err()
		case <-ticker.C:
		}
	}
}

func (darwinWeChatProxyDriver) RestartApplication(ctx context.Context, pid int32) (int32, error) {
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return 0, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !api.sameUniqueWeChatPID(pid) {
		return 0, errors.New("WeChat PID changed before restart")
	}
	app := objc.ID(objc.GetClass("NSRunningApplication")).Send(
		objc.RegisterName("runningApplicationWithProcessIdentifier:"),
		pid,
	)
	if app == 0 || objc.Send[bool](app, objc.RegisterName("isTerminated")) {
		return 0, errors.New("WeChat is not running")
	}
	if !objc.Send[bool](app, objc.RegisterName("terminate")) {
		return 0, errors.New("WeChat rejected the graceful quit request")
	}

	quitCtx, cancelQuit := context.WithTimeout(ctx, 60*time.Second)
	defer cancelQuit()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		pids, runningErr := api.runningWeChatPIDs()
		if runningErr != nil {
			return 0, runningErr
		}
		if len(pids) == 0 {
			break
		}
		select {
		case <-quitCtx.Done():
			return 0, errors.New("WeChat did not exit after a graceful quit request")
		case <-ticker.C:
		}
	}
	if err := openWeChatUnlocked(); err != nil {
		return 0, err
	}

	startCtx, cancelStart := context.WithTimeout(ctx, 8*time.Second)
	defer cancelStart()
	for {
		pids, runningErr := api.runningWeChatPIDs()
		if runningErr != nil {
			return 0, runningErr
		}
		if len(pids) == 1 {
			return pids[0], nil
		}
		if len(pids) > 1 {
			return 0, errors.New("multiple WeChat processes found after restart")
		}
		select {
		case <-startCtx.Done():
			return 0, errors.New("WeChat did not restart")
		case <-ticker.C:
		}
	}
}

func (darwinWeChatProxyDriver) Snapshot(pid int32) (weChatProxySnapshot, error) {
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return weChatProxySnapshot{}, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return api.snapshot(pid)
}

func (darwinWeChatProxyDriver) Click(pid int32, control weChatProxyControl) error {
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return api.click(pid, control)
}

func (darwinWeChatProxyDriver) SetField(pid int32, control weChatProxyControl, value string) (string, error) {
	api, err := loadDarwinNativeAPI()
	if err != nil {
		return "", err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return api.setField(pid, control, value)
}

func loadDarwinNativeAPI() (*darwinNativeAPI, error) {
	darwinNativeOnce.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				darwinNative = nil
				darwinNativeErr = fmt.Errorf("load macOS automation bridge: %v", recovered)
			}
		}()

		coreFoundation, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			darwinNativeErr = err
			return
		}
		applicationServices, err := purego.Dlopen(
			"/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			darwinNativeErr = err
			return
		}
		coreGraphics, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			darwinNativeErr = err
			return
		}
		if _, err := purego.Dlopen(
			"/System/Library/Frameworks/AppKit.framework/AppKit",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		); err != nil {
			darwinNativeErr = err
			return
		}

		api := &darwinNativeAPI{attributes: make(map[string]uintptr)}
		if err := registerDarwinNativeFunctions(api, coreFoundation, applicationServices, coreGraphics); err != nil {
			darwinNativeErr = err
			return
		}

		api.axTrustedPromptKey = api.dereferenceFrameworkConstant(applicationServices, "kAXTrustedCheckOptionPrompt")
		api.cfBooleanTrue = api.dereferenceFrameworkConstant(coreFoundation, "kCFBooleanTrue")
		api.dictionaryKeyCB = frameworkConstantAddress(coreFoundation, "kCFTypeDictionaryKeyCallBacks")
		api.dictionaryValueCB = frameworkConstantAddress(coreFoundation, "kCFTypeDictionaryValueCallBacks")
		if api.axTrustedPromptKey == 0 || api.cfBooleanTrue == 0 ||
			api.dictionaryKeyCB == 0 || api.dictionaryValueCB == 0 {
			darwinNativeErr = errors.New("required macOS framework constants are unavailable")
			return
		}
		darwinNative = api
	})
	return darwinNative, darwinNativeErr
}

func registerDarwinNativeFunctions(
	api *darwinNativeAPI,
	coreFoundation uintptr,
	applicationServices uintptr,
	coreGraphics uintptr,
) error {
	bindings := []struct {
		target any
		handle uintptr
		name   string
	}{
		{&api.copyMemory, purego.RTLD_DEFAULT, "memcpy"},
		{&api.cfRelease, coreFoundation, "CFRelease"},
		{&api.cfRetain, coreFoundation, "CFRetain"},
		{&api.cfEqual, coreFoundation, "CFEqual"},
		{&api.cfGetTypeID, coreFoundation, "CFGetTypeID"},
		{&api.cfStringCreateWithCString, coreFoundation, "CFStringCreateWithCString"},
		{&api.cfStringGetTypeID, coreFoundation, "CFStringGetTypeID"},
		{&api.cfStringGetLength, coreFoundation, "CFStringGetLength"},
		{&api.cfStringGetMaximumSizeForEncoding, coreFoundation, "CFStringGetMaximumSizeForEncoding"},
		{&api.cfStringGetCString, coreFoundation, "CFStringGetCString"},
		{&api.cfArrayGetTypeID, coreFoundation, "CFArrayGetTypeID"},
		{&api.cfArrayGetCount, coreFoundation, "CFArrayGetCount"},
		{&api.cfArrayGetValueAtIndex, coreFoundation, "CFArrayGetValueAtIndex"},
		{&api.cfBooleanGetTypeID, coreFoundation, "CFBooleanGetTypeID"},
		{&api.cfBooleanGetValue, coreFoundation, "CFBooleanGetValue"},
		{&api.cfNumberGetTypeID, coreFoundation, "CFNumberGetTypeID"},
		{&api.cfNumberGetValue, coreFoundation, "CFNumberGetValue"},
		{&api.cfDictionaryCreate, coreFoundation, "CFDictionaryCreate"},
		{&api.axIsProcessTrusted, applicationServices, "AXIsProcessTrusted"},
		{&api.axIsProcessTrustedWithOptions, applicationServices, "AXIsProcessTrustedWithOptions"},
		{&api.axUIElementCreateApplication, applicationServices, "AXUIElementCreateApplication"},
		{&api.axUIElementCreateSystemWide, applicationServices, "AXUIElementCreateSystemWide"},
		{&api.axUIElementCopyAttributeValue, applicationServices, "AXUIElementCopyAttributeValue"},
		{&api.axUIElementSetAttributeValue, applicationServices, "AXUIElementSetAttributeValue"},
		{&api.axUIElementIsAttributeSettable, applicationServices, "AXUIElementIsAttributeSettable"},
		{&api.axUIElementCopyElementAtPosition, applicationServices, "AXUIElementCopyElementAtPosition"},
		{&api.axValueGetType, applicationServices, "AXValueGetType"},
		{&api.axValueGetValue, applicationServices, "AXValueGetValue"},
		{&api.cgEventCreate, coreGraphics, "CGEventCreate"},
		{&api.cgEventGetLocation, coreGraphics, "CGEventGetLocation"},
		{&api.cgEventCreateMouseEvent, coreGraphics, "CGEventCreateMouseEvent"},
		{&api.cgEventPost, coreGraphics, "CGEventPost"},
		{&api.cgWarpMouseCursorPosition, coreGraphics, "CGWarpMouseCursorPosition"},
		{&api.cgGetActiveDisplayList, coreGraphics, "CGGetActiveDisplayList"},
		{&api.cgDisplayBounds, coreGraphics, "CGDisplayBounds"},
	}
	for _, binding := range bindings {
		symbol, err := purego.Dlsym(binding.handle, binding.name)
		if err != nil {
			return fmt.Errorf("resolve macOS function %s: %w", binding.name, err)
		}
		purego.RegisterFunc(binding.target, symbol)
	}
	return nil
}

func frameworkConstantAddress(handle uintptr, name string) uintptr {
	value, err := purego.Dlsym(handle, name)
	if err != nil {
		return 0
	}
	return value
}

func (api *darwinNativeAPI) dereferenceFrameworkConstant(handle uintptr, name string) uintptr {
	address := frameworkConstantAddress(handle, name)
	if address == 0 {
		return 0
	}
	var value uintptr
	api.copyMemory(unsafe.Pointer(&value), address, unsafe.Sizeof(value))
	return value
}

func readWeChatInfoPlistValue(key string) string {
	output, err := exec.Command(
		"plutil",
		"-extract", key,
		"raw",
		"-o", "-",
		weChatApplicationPath+"/Contents/Info.plist",
	).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func (api *darwinNativeAPI) promptForAccessibility() {
	keys := []uintptr{api.axTrustedPromptKey}
	values := []uintptr{api.cfBooleanTrue}
	options := api.cfDictionaryCreate(
		0,
		&keys[0],
		&values[0],
		1,
		api.dictionaryKeyCB,
		api.dictionaryValueCB,
	)
	if options == 0 {
		return
	}
	defer api.cfRelease(options)
	api.axIsProcessTrustedWithOptions(options)
}

func nsString(value string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(
		objc.RegisterName("stringWithUTF8String:"),
		value+"\x00",
	)
}

func (api *darwinNativeAPI) runningWeChatPIDs() ([]int32, error) {
	bundleIDString := objc.ID(objc.GetClass("NSString")).Send(
		objc.RegisterName("stringWithUTF8String:"),
		weChatBundleID+"\x00",
	)
	apps := objc.ID(objc.GetClass("NSRunningApplication")).Send(
		objc.RegisterName("runningApplicationsWithBundleIdentifier:"),
		bundleIDString,
	)
	count := objc.Send[uint64](apps, objc.RegisterName("count"))
	processes := make([]weChatProcessIdentity, 0, count)
	for index := uint64(0); index < count; index++ {
		app := apps.Send(objc.RegisterName("objectAtIndex:"), index)
		if app == 0 || objc.Send[bool](app, objc.RegisterName("isTerminated")) {
			continue
		}
		pid := objc.Send[int32](app, objc.RegisterName("processIdentifier"))
		bundleURL := app.Send(objc.RegisterName("bundleURL"))
		bundle := objc.ID(objc.GetClass("NSBundle")).Send(
			objc.RegisterName("bundleWithURL:"),
			bundleURL,
		)
		if pid <= 0 || bundleURL == 0 || bundle == 0 {
			return nil, errors.New("unable to verify the running WeChat application")
		}
		bundleID, bundleIDKnown := api.stringValue(uintptr(app.Send(objc.RegisterName("bundleIdentifier"))))
		path, pathKnown := api.stringValue(uintptr(bundleURL.Send(objc.RegisterName("path"))))
		version, versionKnown := api.stringValue(uintptr(bundle.Send(
			objc.RegisterName("objectForInfoDictionaryKey:"),
			nsString("CFBundleShortVersionString"),
		)))
		build, buildKnown := api.stringValue(uintptr(bundle.Send(
			objc.RegisterName("objectForInfoDictionaryKey:"),
			nsString("CFBundleVersion"),
		)))
		if !bundleIDKnown || !pathKnown || !versionKnown || !buildKnown {
			return nil, errors.New("unable to verify the running WeChat application")
		}
		processes = append(processes, weChatProcessIdentity{
			PID:      pid,
			BundleID: bundleID,
			Path:     path,
			Version:  version,
			Build:    build,
		})
	}
	return validateWeChatProcessIdentities(processes)
}

func (api *darwinNativeAPI) activateWeChat(pid int32) bool {
	app := objc.ID(objc.GetClass("NSRunningApplication")).Send(
		objc.RegisterName("runningApplicationWithProcessIdentifier:"),
		pid,
	)
	if app == 0 || objc.Send[bool](app, objc.RegisterName("isTerminated")) {
		return false
	}
	return objc.Send[bool](app, objc.RegisterName("activateWithOptions:"), uint64(3))
}

func (api *darwinNativeAPI) snapshot(pid int32) (weChatProxySnapshot, error) {
	if !api.sameUniqueWeChatPID(pid) {
		return weChatProxySnapshot{}, errors.New("WeChat PID changed")
	}
	app := api.axUIElementCreateApplication(pid)
	if app == 0 {
		return weChatProxySnapshot{}, errors.New("create WeChat AX application")
	}
	defer api.cfRelease(app)

	windowsValue, err := api.copyAttribute(app, "AXWindows")
	if err != nil || windowsValue == 0 {
		return weChatProxySnapshot{}, errWeChatProxyUIChanged
	}
	defer api.cfRelease(windowsValue)
	if api.cfGetTypeID(windowsValue) != api.cfArrayGetTypeID() {
		return weChatProxySnapshot{}, errWeChatProxyUIChanged
	}

	var matched []weChatProxySnapshot
	for index := 0; index < api.cfArrayGetCount(windowsValue); index++ {
		window := api.cfArrayGetValueAtIndex(windowsValue, index)
		if window == 0 {
			continue
		}
		view, scanErr := api.scanWindow(app, window)
		if scanErr != nil {
			continue
		}
		snapshot, pageMatched := view.pageSnapshot()
		view.close()
		if pageMatched {
			matched = append(matched, snapshot)
		}
	}
	if len(matched) != 1 {
		return weChatProxySnapshot{}, errWeChatProxyUIChanged
	}
	return matched[0], nil
}

func (api *darwinNativeAPI) sameUniqueWeChatPID(pid int32) bool {
	pids, err := api.runningWeChatPIDs()
	if err != nil {
		return false
	}
	return len(pids) == 1 && pids[0] == pid
}

func (api *darwinNativeAPI) scanWindow(app uintptr, window uintptr) (*axWindowSnapshot, error) {
	const (
		maxNodes = 2000
		maxDepth = 40
	)
	type queuedNode struct {
		ref   uintptr
		depth int
	}
	api.cfRetain(window)
	queued := []queuedNode{{ref: window}}
	view := &axWindowSnapshot{api: api, app: app}
	for len(queued) > 0 && len(view.nodes) < maxNodes {
		current := queued[0]
		queued = queued[1:]
		node := api.inspectNode(current.ref)
		view.nodes = append(view.nodes, node)
		if current.depth >= maxDepth {
			continue
		}
		children, err := api.copyAttribute(current.ref, "AXChildren")
		if err != nil || children == 0 {
			continue
		}
		if api.cfGetTypeID(children) == api.cfArrayGetTypeID() {
			count := api.cfArrayGetCount(children)
			for index := 0; index < count && len(view.nodes)+len(queued) < maxNodes; index++ {
				child := api.cfArrayGetValueAtIndex(children, index)
				if child == 0 {
					continue
				}
				api.cfRetain(child)
				queued = append(queued, queuedNode{ref: child, depth: current.depth + 1})
			}
		}
		api.cfRelease(children)
	}
	if len(queued) > 0 {
		for _, node := range queued {
			api.cfRelease(node.ref)
		}
		view.close()
		return nil, errors.New("WeChat accessibility tree exceeded limits")
	}
	return view, nil
}

func (view *axWindowSnapshot) close() {
	if view == nil || view.api == nil {
		return
	}
	for _, node := range view.nodes {
		if node.ref != 0 {
			view.api.cfRelease(node.ref)
		}
	}
	view.nodes = nil
}

func (api *darwinNativeAPI) inspectNode(ref uintptr) axNode {
	node := axNode{
		ref:  ref,
		role: api.copyStringAttribute(ref, "AXRole"),
	}
	for _, attribute := range []string{"AXTitle", "AXDescription", "AXHelp"} {
		value := normalizeAXText(api.copyStringAttribute(ref, attribute))
		if value != "" && !containsString(node.semantics, value) {
			node.semantics = append(node.semantics, value)
		}
	}
	if node.role == "AXTextField" || node.role == "AXSecureTextField" {
		switch {
		case node.matches("address"), node.matches("port"):
			if value, ok := api.copyStringAttributeKnown(ref, "AXValue"); ok {
				node.value = value
				node.valueKnown = true
			}
		case node.matches("account"), node.matches("password"):
			node.valueEmpty, node.valueKnown = api.stringAttributeEmpty(ref, "AXValue")
		}
		node.settable = api.attributeSettable(ref, "AXValue")
	}
	return node
}

func (view *axWindowSnapshot) pageSnapshot() (weChatProxySnapshot, bool) {
	_, windowSize, windowGeometryKnown := view.windowGeometry()
	loginSignature := map[string]int{
		"enter weixin":           0,
		"switch account":         0,
		"transfer files only":    0,
		"network proxy settings": 0,
	}
	proxySignature := map[string]int{
		"use proxy": 0,
		"save":      0,
		"back":      0,
	}
	for _, node := range view.nodes {
		if node.role == "AXButton" {
			for _, label := range []string{"enter weixin", "switch account", "transfer files only", "network proxy settings", "save", "back"} {
				if node.matches(label) {
					if _, ok := loginSignature[label]; ok {
						loginSignature[label]++
					}
					if _, ok := proxySignature[label]; ok {
						proxySignature[label]++
					}
				}
			}
		}
		if node.role == "AXCheckBox" && node.matches("use proxy") {
			proxySignature["use proxy"]++
		}
	}
	if loginSignature["enter weixin"] == 1 &&
		loginSignature["switch account"] == 1 &&
		loginSignature["transfer files only"] == 1 &&
		loginSignature["network proxy settings"] == 1 {
		return weChatProxySnapshot{
			Page:         weChatProxyPageLogin,
			WindowWidth:  windowSize.Width,
			WindowHeight: windowSize.Height,
		}, true
	}
	if proxySignature["use proxy"] != 1 ||
		proxySignature["save"] != 1 ||
		proxySignature["back"] != 1 {
		if loginSignature["enter weixin"] == 0 &&
			windowGeometryKnown &&
			windowSize.Width >= 500 &&
			windowSize.Height >= 450 {
			return weChatProxySnapshot{
				Page:         weChatProxyPageMain,
				WindowWidth:  windowSize.Width,
				WindowHeight: windowSize.Height,
			}, true
		}
		return weChatProxySnapshot{}, false
	}

	snapshot := weChatProxySnapshot{
		Page:         weChatProxyPageProxy,
		AccountEmpty: true,
		EditableSafe: true,
		WindowWidth:  windowSize.Width,
		WindowHeight: windowSize.Height,
	}
	checkbox := view.uniqueNode("AXCheckBox", "use proxy")
	enabled, known := view.api.copyBoolAttribute(checkbox.ref, "AXValue")
	if !known {
		return weChatProxySnapshot{}, false
	}
	snapshot.Enabled = enabled

	var editableCount int
	var addressCount int
	var portCount int
	var accountCount int
	var passwordCount int
	var textFieldCount int
	var secureTextFieldCount int
	credentialsEmpty := true
	for _, node := range view.nodes {
		if node.role != "AXTextField" && node.role != "AXSecureTextField" {
			continue
		}
		editableCount++
		if node.role == "AXTextField" {
			textFieldCount++
		} else {
			secureTextFieldCount++
		}
		switch {
		case node.role == "AXTextField" && node.matches("address"):
			addressCount++
			snapshot.Address = strings.TrimSpace(node.value)
			snapshot.AddressSettable = node.settable
			snapshot.EditableSafe = snapshot.EditableSafe && node.valueKnown
		case node.role == "AXTextField" && node.matches("port"):
			portCount++
			snapshot.Port = strings.TrimSpace(node.value)
			snapshot.PortSettable = node.settable
			snapshot.EditableSafe = snapshot.EditableSafe && node.valueKnown
		case node.role == "AXTextField" && node.matches("account"):
			accountCount++
			credentialsEmpty = credentialsEmpty && node.valueKnown && node.valueEmpty
		case node.role == "AXTextField" && node.matches("password"):
			passwordCount++
			credentialsEmpty = credentialsEmpty && node.valueKnown && node.valueEmpty
		default:
			snapshot.EditableSafe = false
		}
	}
	snapshot.AccountEmpty = credentialsEmpty
	snapshot.FieldsVisible = addressCount == 1 &&
		portCount == 1 &&
		accountCount == 1 &&
		passwordCount == 1
	if snapshot.FieldsVisible && editableCount != 4 {
		snapshot.EditableSafe = false
	}
	snapshot.Diagnostic = fmt.Sprintf(
		"editable=%d text=%d secure=%d address=%d port=%d account=%d password=%d",
		editableCount,
		textFieldCount,
		secureTextFieldCount,
		addressCount,
		portCount,
		accountCount,
		passwordCount,
	)
	if !snapshot.Enabled && editableCount == 0 {
		snapshot.EditableSafe = true
		snapshot.AccountEmpty = true
	}
	return snapshot, true
}

func (view *axWindowSnapshot) windowGeometry() (cgPoint, cgSize, bool) {
	window := view.uniqueNode("AXWindow", "")
	if window.ref == 0 {
		return cgPoint{}, cgSize{}, false
	}
	return view.api.controlGeometry(window.ref)
}

func (view *axWindowSnapshot) uniqueNode(role string, label string) axNode {
	var matches []axNode
	for _, node := range view.nodes {
		if node.role == role && (label == "" || node.matches(label)) {
			matches = append(matches, node)
		}
	}
	if len(matches) != 1 {
		return axNode{}
	}
	return matches[0]
}

func (node axNode) matches(label string) bool {
	label = normalizeAXText(label)
	for _, value := range node.semantics {
		if value == label {
			return true
		}
	}
	return false
}

func normalizeAXText(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(strings.TrimSpace(value))), " "))
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (api *darwinNativeAPI) click(pid int32, control weChatProxyControl) error {
	if !api.sameUniqueWeChatPID(pid) || !api.activateWeChat(pid) {
		return errors.New("WeChat process is unavailable")
	}
	app := api.axUIElementCreateApplication(pid)
	if app == 0 {
		return errors.New("create WeChat AX application")
	}
	defer api.cfRelease(app)

	view, target, err := api.findUniqueControl(app, control)
	if err != nil {
		return err
	}
	defer view.close()

	enabled, known := api.copyBoolAttribute(target.ref, "AXEnabled")
	if known && !enabled {
		return errors.New("target control is disabled")
	}
	position, size, ok := api.controlGeometry(target.ref)
	if !ok || !validControlGeometry(position, size) {
		return errors.New("target control geometry is invalid")
	}
	positionAgain, sizeAgain, ok := api.controlGeometry(target.ref)
	if !ok || !stableControlGeometry(position, size, positionAgain, sizeAgain) {
		return errors.New("target control geometry changed")
	}
	center := cgPoint{
		X: positionAgain.X + sizeAgain.Width/2,
		Y: positionAgain.Y + sizeAgain.Height/2,
	}
	if !api.pointOnActiveDisplay(center) {
		return errors.New("target control is outside active displays")
	}
	systemWide := api.axUIElementCreateSystemWide()
	if systemWide == 0 {
		return errors.New("create system-wide AX element")
	}
	defer api.cfRelease(systemWide)
	var hit uintptr
	if api.axUIElementCopyElementAtPosition(systemWide, center.X, center.Y, &hit) != 0 || hit == 0 {
		return errors.New("target control hit test failed")
	}
	hitMatched, hitRole := api.hitBelongsToTarget(hit, target.ref, controlLabel(control))
	if !hitMatched {
		hitPosition, hitSize, hitGeometryKnown := api.controlGeometry(hit)
		if hitRole == "AXGroup" &&
			hitGeometryKnown &&
			api.geometryMatchesActiveDisplay(hitPosition, hitSize, center) {
			hitMatched = true
		}
	}
	if !hitMatched {
		api.cfRelease(hit)
		return errors.New("target control hit test was ambiguous")
	}
	api.cfRelease(hit)

	pointerEvent := api.cgEventCreate(0)
	if pointerEvent == 0 {
		return errors.New("read pointer location")
	}
	originalPointer := api.cgEventGetLocation(pointerEvent)
	api.cfRelease(pointerEvent)

	mouseDown := api.cgEventCreateMouseEvent(0, cgEventLeftMouseDown, center, cgMouseButtonLeft)
	mouseUp := api.cgEventCreateMouseEvent(0, cgEventLeftMouseUp, center, cgMouseButtonLeft)
	if mouseDown == 0 || mouseUp == 0 {
		if mouseDown != 0 {
			api.cfRelease(mouseDown)
		}
		if mouseUp != 0 {
			api.cfRelease(mouseUp)
		}
		return errors.New("create mouse click")
	}
	api.cgEventPost(cgSessionEventTap, mouseDown)
	time.Sleep(35 * time.Millisecond)
	api.cgEventPost(cgSessionEventTap, mouseUp)
	api.cfRelease(mouseDown)
	api.cfRelease(mouseUp)

	time.Sleep(35 * time.Millisecond)
	currentEvent := api.cgEventCreate(0)
	if currentEvent != 0 {
		currentPointer := api.cgEventGetLocation(currentEvent)
		api.cfRelease(currentEvent)
		if distance(currentPointer, center) <= 3 {
			api.cgWarpMouseCursorPosition(originalPointer)
		}
	}
	return nil
}

func (api *darwinNativeAPI) hitBelongsToTarget(hit uintptr, target uintptr, label string) (bool, string) {
	current := hit
	currentOwned := false
	hitRole := api.inspectNode(hit).role
	for depth := 0; depth <= 8 && current != 0; depth++ {
		node := api.inspectNode(current)
		if current == target || api.cfEqual(current, target) || node.matches(label) {
			if currentOwned {
				api.cfRelease(current)
			}
			return true, hitRole
		}
		parent, err := api.copyAttribute(current, "AXParent")
		if currentOwned {
			api.cfRelease(current)
		}
		if err != nil {
			return false, hitRole
		}
		current = parent
		currentOwned = true
	}
	if currentOwned && current != 0 {
		api.cfRelease(current)
	}

	// Some WeChat controls expose their enclosing AXGroup as the system-wide
	// hit-test result. Accept only when that exact hit element is a bounded
	// ancestor of the already-identified unique semantic control. A sibling or
	// unrelated overlay still fails this check.
	current = target
	currentOwned = false
	for depth := 0; depth <= 8 && current != 0; depth++ {
		if current == hit || api.cfEqual(current, hit) {
			if currentOwned {
				api.cfRelease(current)
			}
			return true, hitRole
		}
		parent, err := api.copyAttribute(current, "AXParent")
		if currentOwned {
			api.cfRelease(current)
		}
		if err != nil {
			return false, hitRole
		}
		current = parent
		currentOwned = true
	}
	if currentOwned && current != 0 {
		api.cfRelease(current)
	}
	return false, hitRole
}

func (api *darwinNativeAPI) setField(pid int32, control weChatProxyControl, value string) (string, error) {
	if control != weChatProxyControlAddress && control != weChatProxyControlPort {
		return "", errors.New("unsupported proxy field")
	}
	if !api.sameUniqueWeChatPID(pid) {
		return "", errors.New("WeChat PID changed")
	}
	app := api.axUIElementCreateApplication(pid)
	if app == 0 {
		return "", errors.New("create WeChat AX application")
	}
	defer api.cfRelease(app)
	view, target, err := api.findUniqueControl(app, control)
	if err != nil {
		return "", err
	}
	defer view.close()
	if !target.settable {
		return "", errors.New("proxy field is not writable")
	}
	cfValue := api.cfStringCreateWithCString(0, value+"\x00", cfStringEncodingUTF8)
	if cfValue == 0 {
		return "", errors.New("create proxy field value")
	}
	defer api.cfRelease(cfValue)
	if api.axUIElementSetAttributeValue(target.ref, api.attribute("AXValue"), cfValue) != 0 {
		return "", errors.New("set proxy field value")
	}
	confirmed, known := api.copyStringAttributeKnown(target.ref, "AXValue")
	if !known {
		return "", errors.New("read back proxy field value")
	}
	return confirmed, nil
}

func (api *darwinNativeAPI) findUniqueControl(
	app uintptr,
	control weChatProxyControl,
) (*axWindowSnapshot, axNode, error) {
	windowsValue, err := api.copyAttribute(app, "AXWindows")
	if err != nil || windowsValue == 0 {
		return nil, axNode{}, errWeChatProxyUIChanged
	}
	defer api.cfRelease(windowsValue)
	var matchedView *axWindowSnapshot
	var matchedNode axNode
	for index := 0; index < api.cfArrayGetCount(windowsValue); index++ {
		window := api.cfArrayGetValueAtIndex(windowsValue, index)
		if window == 0 {
			continue
		}
		view, scanErr := api.scanWindow(app, window)
		if scanErr != nil {
			continue
		}
		snapshot, pageMatched := view.pageSnapshot()
		if !pageMatched || !controlAllowedOnPage(control, snapshot.Page) {
			view.close()
			continue
		}
		node := view.uniqueNode(controlRole(control), controlLabel(control))
		if node.ref == 0 || matchedView != nil {
			view.close()
			if matchedView != nil {
				matchedView.close()
			}
			return nil, axNode{}, errors.New("proxy control is missing or ambiguous")
		}
		matchedView = view
		matchedNode = node
	}
	if matchedView == nil {
		return nil, axNode{}, errWeChatProxyUIChanged
	}
	return matchedView, matchedNode, nil
}

func controlAllowedOnPage(control weChatProxyControl, page weChatProxyPage) bool {
	if control == weChatProxyControlSettings || control == weChatProxyControlEnter {
		return page == weChatProxyPageLogin
	}
	return page == weChatProxyPageProxy
}

func controlRole(control weChatProxyControl) string {
	switch control {
	case weChatProxyControlEnabled:
		return "AXCheckBox"
	case weChatProxyControlAddress, weChatProxyControlPort:
		return "AXTextField"
	default:
		return "AXButton"
	}
}

func controlLabel(control weChatProxyControl) string {
	switch control {
	case weChatProxyControlSettings:
		return "network proxy settings"
	case weChatProxyControlEnter:
		return "enter weixin"
	case weChatProxyControlEnabled:
		return "use proxy"
	case weChatProxyControlSave:
		return "save"
	case weChatProxyControlAddress:
		return "address"
	case weChatProxyControlPort:
		return "port"
	default:
		return ""
	}
}

func (api *darwinNativeAPI) controlGeometry(ref uintptr) (cgPoint, cgSize, bool) {
	positionValue, err := api.copyAttribute(ref, "AXPosition")
	if err != nil || positionValue == 0 {
		return cgPoint{}, cgSize{}, false
	}
	defer api.cfRelease(positionValue)
	sizeValue, err := api.copyAttribute(ref, "AXSize")
	if err != nil || sizeValue == 0 {
		return cgPoint{}, cgSize{}, false
	}
	defer api.cfRelease(sizeValue)
	if api.axValueGetType(positionValue) != axValueCGPointType ||
		api.axValueGetType(sizeValue) != axValueCGSizeType {
		return cgPoint{}, cgSize{}, false
	}
	var position cgPoint
	var size cgSize
	if !api.axValueGetValue(positionValue, axValueCGPointType, unsafe.Pointer(&position)) ||
		!api.axValueGetValue(sizeValue, axValueCGSizeType, unsafe.Pointer(&size)) {
		return cgPoint{}, cgSize{}, false
	}
	return position, size, true
}

func validControlGeometry(position cgPoint, size cgSize) bool {
	return finite(position.X) && finite(position.Y) &&
		finite(size.Width) && finite(size.Height) &&
		size.Width > 0 && size.Height > 0 &&
		size.Width <= 2000 && size.Height <= 2000
}

func stableControlGeometry(firstPosition cgPoint, firstSize cgSize, secondPosition cgPoint, secondSize cgSize) bool {
	return distance(firstPosition, secondPosition) <= 1 &&
		math.Abs(firstSize.Width-secondSize.Width) <= 1 &&
		math.Abs(firstSize.Height-secondSize.Height) <= 1
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func distance(first cgPoint, second cgPoint) float64 {
	return math.Hypot(first.X-second.X, first.Y-second.Y)
}

func (api *darwinNativeAPI) pointOnActiveDisplay(point cgPoint) bool {
	displays := make([]uint32, 16)
	var count uint32
	if api.cgGetActiveDisplayList(uint32(len(displays)), displays, &count) != 0 {
		return false
	}
	for _, display := range displays[:count] {
		bounds := api.cgDisplayBounds(display)
		if point.X >= bounds.Origin.X &&
			point.Y >= bounds.Origin.Y &&
			point.X <= bounds.Origin.X+bounds.Size.Width &&
			point.Y <= bounds.Origin.Y+bounds.Size.Height {
			return true
		}
	}
	return false
}

func (api *darwinNativeAPI) geometryMatchesActiveDisplay(position cgPoint, size cgSize, point cgPoint) bool {
	displays := make([]uint32, 16)
	var count uint32
	if api.cgGetActiveDisplayList(uint32(len(displays)), displays, &count) != 0 {
		return false
	}
	for _, display := range displays[:count] {
		bounds := api.cgDisplayBounds(display)
		if point.X < bounds.Origin.X ||
			point.Y < bounds.Origin.Y ||
			point.X > bounds.Origin.X+bounds.Size.Width ||
			point.Y > bounds.Origin.Y+bounds.Size.Height {
			continue
		}
		return distance(position, bounds.Origin) <= 1 &&
			math.Abs(size.Width-bounds.Size.Width) <= 1 &&
			math.Abs(size.Height-bounds.Size.Height) <= 1
	}
	return false
}

func (api *darwinNativeAPI) attribute(name string) uintptr {
	api.attributeMu.Lock()
	defer api.attributeMu.Unlock()
	if value := api.attributes[name]; value != 0 {
		return value
	}
	value := api.cfStringCreateWithCString(0, name+"\x00", cfStringEncodingUTF8)
	api.attributes[name] = value
	return value
}

func (api *darwinNativeAPI) copyAttribute(element uintptr, name string) (uintptr, error) {
	var value uintptr
	if api.axUIElementCopyAttributeValue(element, api.attribute(name), &value) != 0 || value == 0 {
		return 0, errors.New("AX attribute unavailable")
	}
	return value, nil
}

func (api *darwinNativeAPI) copyStringAttribute(element uintptr, name string) string {
	value, _ := api.copyStringAttributeKnown(element, name)
	return value
}

func (api *darwinNativeAPI) copyStringAttributeKnown(element uintptr, name string) (string, bool) {
	value, err := api.copyAttribute(element, name)
	if err != nil || value == 0 {
		return "", false
	}
	defer api.cfRelease(value)
	return api.stringValue(value)
}

func (api *darwinNativeAPI) stringValue(value uintptr) (string, bool) {
	if value == 0 {
		return "", false
	}
	if api.cfGetTypeID(value) != api.cfStringGetTypeID() {
		return "", false
	}
	length := api.cfStringGetLength(value)
	maximum := api.cfStringGetMaximumSizeForEncoding(length, cfStringEncodingUTF8) + 1
	if maximum <= 0 || maximum > 1<<20 {
		return "", false
	}
	buffer := make([]byte, maximum)
	if !api.cfStringGetCString(value, buffer, len(buffer), cfStringEncodingUTF8) {
		return "", false
	}
	if index := strings.IndexByte(string(buffer), 0); index >= 0 {
		return string(buffer[:index]), true
	}
	return string(buffer), true
}

func (api *darwinNativeAPI) stringAttributeEmpty(element uintptr, name string) (bool, bool) {
	value, err := api.copyAttribute(element, name)
	if err != nil || value == 0 {
		return false, false
	}
	defer api.cfRelease(value)
	if api.cfGetTypeID(value) != api.cfStringGetTypeID() {
		return false, false
	}
	return api.cfStringGetLength(value) == 0, true
}

func (api *darwinNativeAPI) copyBoolAttribute(element uintptr, name string) (bool, bool) {
	value, err := api.copyAttribute(element, name)
	if err != nil || value == 0 {
		return false, false
	}
	defer api.cfRelease(value)
	switch api.cfGetTypeID(value) {
	case api.cfBooleanGetTypeID():
		return api.cfBooleanGetValue(value), true
	case api.cfNumberGetTypeID():
		var number int64
		if api.cfNumberGetValue(value, cfNumberSInt64Type, unsafe.Pointer(&number)) {
			return number != 0, true
		}
	}
	return false, false
}

func (api *darwinNativeAPI) attributeSettable(element uintptr, name string) bool {
	var settable bool
	return api.axUIElementIsAttributeSettable(element, api.attribute(name), &settable) == 0 && settable
}
