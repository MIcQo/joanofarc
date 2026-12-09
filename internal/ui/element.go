package ui

// Key is a layer-neutral keyboard key; the engine maps platform keys to these.
type Key int

const (
	KeyNone Key = iota
	KeyEscape
	KeyEnter
	KeyTab
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyF1
	KeyF2
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF12
	KeyM
	KeyO
)

// Element is a node of the UI tree: a rectangle in canvas pixels with
// children. The original has no generic widget tree (each interface is a
// singleton drawing and hit-testing its own rectangles, S11 §2.1); this
// is the shared model the Go interfaces build their `HIT` rectangles from.
type Element struct {
	ID        string
	Rect      Rect
	Visible   bool
	Enabled   bool
	Focusable bool
	// Modal elements capture all pointer input while visible: hits outside
	// them (and their subtree) find nothing.
	Modal bool

	// OnClick runs on a left-button release over the element that received
	// the press. OnKey sees keys while the element (or a descendant) has
	// focus; it returns true when the key was consumed. OnHover is called
	// with true/false as the pointer enters/leaves.
	OnClick func()
	OnKey   func(Key) bool
	OnHover func(bool)

	Parent   *Element
	Children []*Element
}

// NewElement creates a visible, enabled element.
func NewElement(id string, r Rect) *Element {
	return &Element{ID: id, Rect: r, Visible: true, Enabled: true}
}

// Add appends children and sets their parent.
func (e *Element) Add(children ...*Element) *Element {
	for _, c := range children {
		c.Parent = e
		e.Children = append(e.Children, c)
	}
	return e
}

// Find returns the first element with the id in this subtree.
func (e *Element) Find(id string) *Element {
	if e.ID == id {
		return e
	}
	for _, c := range e.Children {
		if f := c.Find(id); f != nil {
			return f
		}
	}
	return nil
}

// Tree owns the root element and the pointer/keyboard state. Child rectangles
// are absolute canvas coordinates (like the original's rects).
type Tree struct {
	Root  *Element
	Focus *Element
	Hover *Element
	press *Element
}

// NewTree creates a tree with an invisible-to-hits root covering the canvas.
func NewTree(l Layout) *Tree {
	return &Tree{Root: NewElement("root", Rect{0, 0, l.W, l.H})}
}

// HitTest returns the topmost visible, enabled element under the point
// (later siblings are drawn on top, so they are tested first). The root is
// never returned. A visible modal element hides everything outside it.
func (t *Tree) HitTest(x, y float32) *Element {
	if m := t.activeModal(t.Root); m != nil {
		return hit(m, x, y, true)
	}
	return hit(t.Root, x, y, false)
}

func hit(e *Element, x, y float32, includeSelf bool) *Element {
	if !e.Visible || !e.Enabled {
		return nil
	}
	for i := len(e.Children) - 1; i >= 0; i-- {
		if h := hit(e.Children[i], x, y, true); h != nil {
			return h
		}
	}
	if includeSelf && e.Rect.Contains(x, y) {
		return e
	}
	return nil
}

func (t *Tree) activeModal(e *Element) *Element {
	var found *Element
	for _, c := range e.Children {
		if !c.Visible {
			continue
		}
		if c.Modal {
			found = c // last visible modal wins (drawn on top)
		} else if m := t.activeModal(c); m != nil {
			found = m
		}
	}
	return found
}

// MouseMove updates hover state and fires OnHover transitions.
func (t *Tree) MouseMove(x, y float32) {
	h := t.HitTest(x, y)
	if h == t.Hover {
		return
	}
	if t.Hover != nil && t.Hover.OnHover != nil {
		t.Hover.OnHover(false)
	}
	t.Hover = h
	if h != nil && h.OnHover != nil {
		h.OnHover(true)
	}
}

// MouseButton handles the left button. Pressing focuses a focusable element;
// releasing over the pressed element clicks it. It returns the element that
// consumed the event (nil when the click hit nothing).
func (t *Tree) MouseButton(x, y float32, down bool) *Element {
	h := t.HitTest(x, y)
	if down {
		t.press = h
		if h != nil {
			if f := focusTarget(h); f != nil {
				t.Focus = f
			}
		}
		return h
	}
	pressed := t.press
	t.press = nil
	if h != nil && h == pressed {
		if h.OnClick != nil {
			h.OnClick()
		}
		return h
	}
	return nil
}

func focusTarget(e *Element) *Element {
	for ; e != nil; e = e.Parent {
		if e.Focusable && e.Enabled && e.Visible {
			return e
		}
	}
	return nil
}

// focusOrder lists focusable, visible, enabled elements in tree order,
// restricted to the active modal subtree.
func (t *Tree) focusOrder() []*Element {
	root := t.Root
	if m := t.activeModal(t.Root); m != nil {
		root = m
	}
	var out []*Element
	var walk func(*Element)
	walk = func(e *Element) {
		if !e.Visible || !e.Enabled {
			return
		}
		if e.Focusable {
			out = append(out, e)
		}
		for _, c := range e.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// FocusNext moves focus forward (or backward) through focusable elements,
// wrapping around.
func (t *Tree) FocusNext(backward bool) *Element {
	order := t.focusOrder()
	if len(order) == 0 {
		t.Focus = nil
		return nil
	}
	idx := -1
	for i, e := range order {
		if e == t.Focus {
			idx = i
		}
	}
	switch {
	case idx < 0 && backward:
		idx = len(order) - 1
	case idx < 0:
		idx = 0
	case backward:
		idx = (idx - 1 + len(order)) % len(order)
	default:
		idx = (idx + 1) % len(order)
	}
	t.Focus = order[idx]
	return t.Focus
}

// KeyDown offers a key to the focused element and its ancestors (innermost
// first); Tab/Shift+Tab move focus, Enter clicks the focused element. It
// reports whether the key was consumed.
func (t *Tree) KeyDown(k Key, shift bool) bool {
	for e := t.Focus; e != nil; e = e.Parent {
		if e.OnKey != nil && e.OnKey(k) {
			return true
		}
	}
	switch k {
	case KeyTab:
		return t.FocusNext(shift) != nil
	case KeyEnter:
		if t.Focus != nil && t.Focus.OnClick != nil {
			t.Focus.OnClick()
			return true
		}
	}
	return false
}
