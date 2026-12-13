package webdriver

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Mouse buttons for pointer actions.
const (
	LeftButton   = 0
	MiddleButton = 1
	RightButton  = 2
)

// Actions builds a sequence of low-level input actions, a mouse and a
// keyboard, and performs them with [Actions.Perform]. Each method returns a
// for chaining, as php-webdriver's WebDriverActions does:
//
//	err := webdriver.NewActions(session).MoveTo(source, 0, 0).PointerDown(webdriver.LeftButton).
//		MoveTo(target, 0, 0).PointerUp(webdriver.LeftButton).Perform(ctx)
type Actions struct {
	session  *Session
	pointer  []map[string]any
	keyboard []map[string]any
}

// NewActions returns an empty action sequence for session.
func NewActions(session *Session) *Actions {
	return &Actions{session: session}
}

// tick adds one action to the pointer and one to the keyboard, padding the
// other with a pause, since W3C actions run their sources tick by tick.
func (a *Actions) tick(pointer, keyboard map[string]any) *Actions {
	if pointer == nil {
		pointer = map[string]any{"type": "pause", "duration": 0}
	}
	if keyboard == nil {
		keyboard = map[string]any{"type": "pause", "duration": 0}
	}
	a.pointer = append(a.pointer, pointer)
	a.keyboard = append(a.keyboard, keyboard)

	return a
}

// MoveTo moves the mouse to the center of element, offset by x and y.
func (a *Actions) MoveTo(element *Element, x, y int) *Actions {
	return a.tick(map[string]any{"type": "pointerMove", "duration": 100, "origin": element.Reference(), "x": x, "y": y}, nil)
}

// MoveBy moves the mouse by x and y from where it is.
func (a *Actions) MoveBy(x, y int) *Actions {
	return a.tick(map[string]any{"type": "pointerMove", "duration": 100, "origin": "pointer", "x": x, "y": y}, nil)
}

// MoveToPoint moves the mouse to x and y in the viewport.
func (a *Actions) MoveToPoint(x, y int) *Actions {
	return a.tick(map[string]any{"type": "pointerMove", "duration": 0, "origin": "viewport", "x": x, "y": y}, nil)
}

// PointerDown presses a mouse button.
func (a *Actions) PointerDown(button int) *Actions {
	return a.tick(map[string]any{"type": "pointerDown", "button": button}, nil)
}

// PointerUp releases a mouse button.
func (a *Actions) PointerUp(button int) *Actions {
	return a.tick(map[string]any{"type": "pointerUp", "button": button}, nil)
}

// Click clicks a mouse button where the mouse is.
func (a *Actions) Click(button int) *Actions {
	return a.PointerDown(button).PointerUp(button)
}

// DoubleClick double-clicks the left button where the mouse is.
func (a *Actions) DoubleClick() *Actions {
	return a.Click(LeftButton).Click(LeftButton)
}

// KeyDown presses key, such as [Shift], and holds it.
func (a *Actions) KeyDown(key string) *Actions {
	return a.tick(nil, map[string]any{"type": "keyDown", "value": key})
}

// KeyUp releases key.
func (a *Actions) KeyUp(key string) *Actions {
	return a.tick(nil, map[string]any{"type": "keyUp", "value": key})
}

// SendKeys types text on the keyboard, pressing and releasing each
// character. A [Keys] modifier such as [Shift] stays down until [Null] or
// the end of text.
func (a *Actions) SendKeys(text string) *Actions {
	var held []string
	for _, char := range text {
		key := string(char)
		switch {
		case key == Null:
			for i := len(held) - 1; i >= 0; i-- {
				a.KeyUp(held[i])
			}
			held = nil
		case IsModifier(key):
			a.KeyDown(key)
			held = append(held, key)
		default:
			a.KeyDown(key).KeyUp(key)
		}
	}
	for i := len(held) - 1; i >= 0; i-- {
		a.KeyUp(held[i])
	}

	return a
}

// Pause waits for d before the next action.
func (a *Actions) Pause(d time.Duration) *Actions {
	return a.tick(map[string]any{"type": "pause", "duration": d.Milliseconds()}, nil)
}

// Perform sends the sequence to the session.
func (a *Actions) Perform(ctx context.Context) error {
	return a.session.Do(ctx, http.MethodPost, "/actions", map[string]any{"actions": []map[string]any{
		{"type": "pointer", "id": "mouse", "parameters": map[string]string{"pointerType": "mouse"}, "actions": nonEmpty(a.pointer)},
		{"type": "key", "id": "keyboard", "actions": nonEmpty(a.keyboard)},
	}}, nil)
}

func nonEmpty(actions []map[string]any) []map[string]any {
	if actions == nil {
		return []map[string]any{}
	}

	return actions
}

// ReleaseActions releases every key and button the session holds down.
func (s *Session) ReleaseActions(ctx context.Context) error {
	return s.Do(ctx, http.MethodDelete, "/actions", nil, nil)
}

// IsModifier reports whether key is a modifier key that stays down while
// other keys are typed: Shift, Control, Alt, or Meta.
func IsModifier(key string) bool {
	switch key {
	case Shift, Control, Alt, Meta:
		return true
	}

	return false
}

// Keys are the WebDriver codes of the keys that have no character of their
// own, by the names Laravel Dusk's {key} syntax uses, such as enter and
// arrow_left.
var Keys = map[string]string{
	"null":             Null,
	"cancel":           "\ue001",
	"help":             "\ue002",
	"backspace":        "\ue003",
	"tab":              "\ue004",
	"clear":            "\ue005",
	"return":           "\ue006",
	"enter":            "\ue007",
	"shift":            Shift,
	"left_shift":       Shift,
	"control":          Control,
	"left_control":     Control,
	"alt":              Alt,
	"left_alt":         Alt,
	"pause":            "\ue00b",
	"escape":           "\ue00c",
	"space":            "\ue00d",
	"page_up":          "\ue00e",
	"pageup":           "\ue00e",
	"page_down":        "\ue00f",
	"pagedown":         "\ue00f",
	"end":              "\ue010",
	"home":             "\ue011",
	"left":             "\ue012",
	"arrow_left":       "\ue012",
	"up":               "\ue013",
	"arrow_up":         "\ue013",
	"right":            "\ue014",
	"arrow_right":      "\ue014",
	"down":             "\ue015",
	"arrow_down":       "\ue015",
	"insert":           "\ue016",
	"delete":           "\ue017",
	"semicolon":        "\ue018",
	"equals":           "\ue019",
	"numpad0":          "\ue01a",
	"numpad1":          "\ue01b",
	"numpad2":          "\ue01c",
	"numpad3":          "\ue01d",
	"numpad4":          "\ue01e",
	"numpad5":          "\ue01f",
	"numpad6":          "\ue020",
	"numpad7":          "\ue021",
	"numpad8":          "\ue022",
	"numpad9":          "\ue023",
	"multiply":         "\ue024",
	"add":              "\ue025",
	"separator":        "\ue026",
	"subtract":         "\ue027",
	"decimal":          "\ue028",
	"divide":           "\ue029",
	"f1":               "\ue031",
	"f2":               "\ue032",
	"f3":               "\ue033",
	"f4":               "\ue034",
	"f5":               "\ue035",
	"f6":               "\ue036",
	"f7":               "\ue037",
	"f8":               "\ue038",
	"f9":               "\ue039",
	"f10":              "\ue03a",
	"f11":              "\ue03b",
	"f12":              "\ue03c",
	"meta":             Meta,
	"command":          Meta,
	"zenkaku_hankaku":  "\ue040",
	"right_shift":      "\ue050",
	"right_control":    "\ue051",
	"right_alt":        "\ue052",
	"right_meta":       "\ue053",
	"numpad_page_up":   "\ue054",
	"numpad_page_down": "\ue055",
	"numpad_end":       "\ue056",
	"numpad_home":      "\ue057",
	"numpad_left":      "\ue058",
	"numpad_up":        "\ue059",
	"numpad_right":     "\ue05a",
	"numpad_down":      "\ue05b",
	"numpad_insert":    "\ue05c",
	"numpad_delete":    "\ue05d",
}

// Keys every chord needs by name.
const (
	Null    = "\ue000"
	Shift   = "\ue008"
	Control = "\ue009"
	Alt     = "\ue00a"
	Meta    = "\ue03d"
	Enter   = "\ue007"
)

// Key returns the code of the key called name, with or without braces, such
// as "{enter}" or "enter", and whether there is such a key.
func Key(name string) (string, bool) {
	code, ok := Keys[strings.ToLower(strings.Trim(name, "{}"))]

	return code, ok
}
