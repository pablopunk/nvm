package extview

import (
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CameraMemory remembers the camera a camera view last chose, by the view's storage key, so reopening the view
// starts with the same camera.
type CameraMemory interface {
	Saved(key string) (string, bool)
	Remember(key, deviceID string)
	Forget(key string)
}

// NewMemoryCameras returns a CameraMemory that lives as long as the value does.
func NewMemoryCameras() CameraMemory {
	return &memoryCameras{saved: map[string]string{}}
}

type memoryCameras struct {
	mu    sync.Mutex
	saved map[string]string
}

func (m *memoryCameras) Saved(key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.saved[key]
	return id, ok
}

func (m *memoryCameras) Remember(key, deviceID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saved[key] = deviceID
}

func (m *memoryCameras) Forget(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.saved, key)
}

// cameraView is the capture of one camera view: its page, the engine that drives the page, the device it asks for,
// and whether the palette shows it as the active page.
type cameraView struct {
	page      platform.WebPage
	engine    *cameraEngine
	key       string
	memory    CameraMemory
	selection cameraSelection
	config    cameraPageConfig
	switcher  bool
	active    bool
	ready     bool
	devices   cameraDeviceList
	// Before the driver initializes, only the latest desired capture and configuration can still apply.
	pendingCapture   *cameraCommand
	pendingConfigure *cameraConfigureCommand
}

// openCamera makes the camera's page and its engine. A system without a web view leaves the page nil, and the view
// then says so; nothing starts.
func (s *Session) openCamera() {
	spec := s.view.Camera
	cam := &cameraView{
		key:    cameraStorageKey(s.view),
		memory: s.deps.Cameras,
		config: cameraPageConfig{
			Muted: spec.Muted == nil || *spec.Muted, Controls: spec.Controls,
			Mirrored: spec.Mirrored, Framing: cameraFraming(spec.Framing),
		},
		switcher: spec.ShowDeviceSwitcher == nil || *spec.ShowDeviceSwitcher,
	}
	cam.selection = initialCameraSelection(spec.DeviceID, cam.memory, cam.key)
	cam.devices = cameraDeviceList{source: s.deps.CameraList, onUI: s.onUI}
	cam.engine = &cameraEngine{
		send:    cam.send,
		access:  func() string { return cameraAccessMessage(s.deps.Permissions) },
		forget:  func() { cam.memory.Forget(cam.key) },
		onState: s.refreshHost,
		relist:  cam.loadHostDevices,
	}
	cam.engine.state.Status = cameraIdle
	s.camera = cam
	page, err := s.openPage(platform.WebPageSpec{
		Background:   pageBackground(),
		Grant:        webviewGrant([]api.WebviewPermission{api.WebviewCamera}),
		Navigate:     webviewNavigationAllowed,
		OpenExternal: externalOpener(s.deps.OpenURL),
		Title:        cam.handleTitle,
	})
	if err != nil {
		return
	}
	cam.page = page
	page.Load(cameraPageHTML(cam.config))
	cam.loadHostDevices()
}

// cameraStorageKey names the view's remembered camera, as the Electron view does: by its id, else its title.
func cameraStorageKey(view api.View) string {
	if view.ID != "" {
		return "camera-device:" + view.ID
	}
	return "camera-device:" + view.Title
}

// cameraFraming is cover unless the view asks for contain.
func cameraFraming(framing string) string {
	if framing == "contain" {
		return "contain"
	}
	return "cover"
}

// initialCameraSelection picks the device a view starts with: the explicit one, else the remembered one, else the
// system default.
func initialCameraSelection(explicit string, memory CameraMemory, key string) cameraSelection {
	if explicit != "" {
		return cameraSelection{DeviceID: explicit, Source: cameraSourceExplicit}
	}
	if saved, ok := memory.Saved(key); ok && saved != "" {
		return cameraSelection{DeviceID: saved, Source: cameraSourceSaved}
	}
	return cameraSelection{Source: cameraSourceDefault}
}

// cameraAccessMessage is the reason the system refuses the camera before any stream is asked for, or "" when it
// does not refuse it. A system that cannot report the permission (unknown) lets the page ask, and the system then
// prompts or refuses on its own.
func cameraAccessMessage(permissions platform.Permissions) string {
	if permissions == nil {
		return ""
	}
	state, err := permissions.State(platform.PermissionCamera)
	if err == nil && state == platform.PermissionDenied {
		return "Camera access is denied in system privacy settings."
	}
	return ""
}

func (c *cameraView) send(command any) {
	if c.page == nil {
		return
	}
	if !c.ready {
		switch command := command.(type) {
		case cameraCommand:
			c.pendingCapture = &command
		case cameraConfigureCommand:
			c.pendingConfigure = &command
		}
		return
	}
	c.page.Run(cameraCommandScript(command))
}

func (c *cameraView) handleTitle(title string) {
	if c.page == nil {
		return
	}
	if event, ok := parseCameraTitle(title); ok && event.Event == "ready" {
		c.driverReady()
	} else if ok && c.ready {
		c.engine.Handle(event)
	}
}

func (c *cameraView) driverReady() {
	if c.ready {
		return
	}
	c.ready = true
	if command := c.pendingConfigure; command != nil {
		c.send(*command)
	}
	if command := c.pendingCapture; command != nil {
		c.send(*command)
	}
	c.pendingConfigure, c.pendingCapture = nil, nil
}

// setActive starts the capture while the view is the active page of a shown palette, and stops it otherwise.
func (c *cameraView) setActive(active bool) {
	if c.page == nil || active == c.active {
		return
	}
	c.active = active
	if active {
		c.start()
		return
	}
	c.devices.startDeferred = false
	c.engine.Stop()
}

// close stops the capture and destroys the page, when the view leaves.
func (c *cameraView) close() {
	if c.page == nil {
		return
	}
	c.engine.Stop()
	c.page.Destroy()
	c.page = nil
	c.pendingConfigure, c.pendingCapture = nil, nil
}

// operate runs a camera action: switching devices, muting, or the controls.
func (c *cameraView) operate(op string) {
	switch op {
	case "switch-device", "next-device":
		c.switchDevice("next")
	case "previous-device":
		c.switchDevice("previous")
	case "toggle-muted":
		c.config.Muted = !c.config.Muted
		c.configure()
	case "toggle-controls":
		c.config.Controls = !c.config.Controls
		c.configure()
	}
}

// switchDevice moves to the next or previous camera.
func (c *cameraView) switchDevice(direction string) {
	c.selectDevice(nextCameraDeviceID(c.engine.devices, c.currentDeviceID(), direction))
}

// currentDeviceID is the camera that is live, else the one the view asks for.
func (c *cameraView) currentDeviceID() string {
	if c.engine.state.DeviceID != "" {
		return c.engine.state.DeviceID
	}
	return c.selection.DeviceID
}

// selectDevice shows the camera with deviceID, remembers it, and restarts the capture when it is running.
func (c *cameraView) selectDevice(deviceID string) {
	if deviceID == "" {
		return
	}
	c.memory.Remember(c.key, deviceID)
	c.selection = cameraSelection{DeviceID: deviceID, Source: cameraSourceSaved}
	if c.active {
		c.start()
	}
}

func (c *cameraView) configure() {
	c.send(cameraConfigureCommand{Op: "configure", Options: c.config})
}

func (c *cameraView) showsSwitcher() bool {
	return c.switcher && len(c.engine.devices) > 1
}

// operateCamera runs a camera action of the view, or says the view has no camera.
func (s *Session) operateCamera(h search.Host, action api.Action) {
	if s.camera == nil || s.camera.page == nil {
		h.Toast(unavailableMessage)
		return
	}
	if action.Op == api.CameraSelectDevice {
		s.camera.selectDevice(action.Target)
		return
	}
	s.camera.operate(action.Op)
}

// drawCamera draws the camera's page with its status over it, the error when the stream failed, and the switch
// button when the system has more than one camera.
func drawCamera(cam *cameraView) {
	if cam == nil || cam.page == nil {
		drawNotice(webViewUnavailableMessage)
		return
	}
	drawPage(cam.page, func() { drawCameraOverlay(cam) })
}

func drawCameraOverlay(cam *cameraView) {
	t := design.Tokens()
	state := cam.engine.state
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.Status == cameraError {
		drawCameraIssue(state.Message)
	} else {
		// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(cameraStatusText(state)).Style(style.Position(style.Absolute), style.Bottom(10), style.Left(12), style.FontSize(11), style.TextColor(t.Secondary))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cam.showsSwitcher() {
		switchButton := ui.Button(cameraSwitchTitle(state.Label)).Style(style.Position(style.Absolute), style.Bottom(8), style.Right(12))
		switchButton.OnClick(func() {
			cam.switchDevice("next")
		})
	}
}

// drawCameraIssue is the notice state of the camera card: the reason the capture stopped and its status, centered
// where the picture would be, so the status is never a stray line apart from the card.
func drawCameraIssue(message string) {
	t := design.Tokens()
	ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(t.Raised) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(16), style.Gap(6), style.Radius(12), style.Background(t.Raised)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Camera Issue").Style(style.FontSize(13), style.TextColor(t.Strong))
			// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(message).Style(style.FontSize(11), style.TextColor(t.Secondary))
			// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cameraStatusText(cameraState{Status: cameraError})).Style(style.FontSize(11), style.TextColor(t.Secondary))
		})
	})
}

// cameraStatusText is the status line of the view: what the capture is doing, or that it is paused.
func cameraStatusText(state cameraState) string {
	switch state.Status {
	case cameraStarting:
		return "Requesting camera…"
	case cameraLive:
		if state.Playing {
			return "Live"
		}
		return "Starting…"
	case cameraError:
		return "Camera unavailable"
	}
	return "Paused"
}
