package platform

// HeadlessWindow is a deterministic in-memory Window implementation used by
// unit tests and headless CLI runs without requiring a GPU or display server.
type HeadlessWindow struct {
	title       string
	width       int
	height      int
	focused     bool
	shouldClose bool
	closed      bool
	device      *NullRenderDevice

	queue    []InputSnapshot
	captured bool

	// Diagnostics incremented on each call for test assertions.
	PollCalls  int
	ClearCalls int
	SwapCalls  int
	LastClear  [4]float32
	CallLog    []string
}

// NewHeadlessWindow constructs a HeadlessWindow with cfg dimensions.
func NewHeadlessWindow(cfg WindowConfig) *HeadlessWindow {
	w, h := cfg.Width, cfg.Height
	if w <= 0 {
		w = DefaultWidth
	}
	if h <= 0 {
		h = DefaultHeight
	}
	title := cfg.Title
	if title == "" {
		title = DefaultWindowTitle
	}
	return &HeadlessWindow{
		title:   title,
		width:   w,
		height:  h,
		focused: true,
		device:  NewNullRenderDevice(),
	}
}

// EnqueueInput schedules an InputSnapshot to be returned by the next PollEvents.
func (h *HeadlessWindow) EnqueueInput(snap InputSnapshot) {
	h.queue = append(h.queue, snap)
}

// SetFocused changes the simulated focus state.
func (h *HeadlessWindow) SetFocused(v bool) {
	h.focused = v
}

func (h *HeadlessWindow) PollEvents() InputSnapshot {
	h.PollCalls++
	h.CallLog = append(h.CallLog, "poll")
	if len(h.queue) > 0 {
		snap := h.queue[0]
		h.queue = h.queue[1:]
		h.focused = snap.Focused
		if snap.CloseRequested {
			h.shouldClose = true
		}
		return snap
	}
	return InputSnapshot{
		Focused:        h.focused,
		CloseRequested: h.shouldClose,
	}
}

func (h *HeadlessWindow) Clear(r, g, b, a float32) {
	h.ClearCalls++
	h.LastClear = [4]float32{r, g, b, a}
	h.CallLog = append(h.CallLog, "clear")
}

func (h *HeadlessWindow) SwapBuffers() {
	h.SwapCalls++
	h.CallLog = append(h.CallLog, "swap")
}

func (h *HeadlessWindow) ShouldClose() bool {
	return h.shouldClose
}

func (h *HeadlessWindow) SetShouldClose(v bool) {
	h.shouldClose = v
}

func (h *HeadlessWindow) FramebufferSize() (int, int) {
	return h.width, h.height
}

func (h *HeadlessWindow) SetTitle(title string) {
	h.title = title
}

func (h *HeadlessWindow) Focused() bool {
	return h.focused
}

func (h *HeadlessWindow) GLVersion() string {
	return "headless"
}

func (h *HeadlessWindow) RenderDevice() RenderDevice {
	return h.device
}

// NullDevice returns the concrete *NullRenderDevice for test inspection.
func (h *HeadlessWindow) NullDevice() *NullRenderDevice {
	return h.device
}

func (h *HeadlessWindow) Close() {
	h.closed = true
	h.shouldClose = true
}

// Closed reports whether Close has been called.
func (h *HeadlessWindow) Closed() bool {
	return h.closed
}

// SetCursorCaptured records the capture state (no real cursor).
func (h *HeadlessWindow) SetCursorCaptured(captured bool) { h.captured = captured }

// CursorCaptured reports the recorded capture state.
func (h *HeadlessWindow) CursorCaptured() bool { return h.captured }
