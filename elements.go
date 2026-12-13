package dusk

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// Elements returns every element selector matches.
func (b *Browser) Elements(selector string) []*webdriver.Element {
	return b.Resolver.All(b.ctx, selector)
}

// Element returns the element selector matches, or nil if there is none.
func (b *Browser) Element(selector string) *webdriver.Element {
	return b.Resolver.Find(b.ctx, selector)
}

// visibleWithText defines found: the visible elements matching arguments[0]
// whose text contains arguments[1], as jQuery's :contains and :visible find
// them in Laravel Dusk.
const visibleWithText = `var visible = function (el) { return !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length); };
var text = arguments[1];
var found = Array.prototype.filter.call(document.querySelectorAll(arguments[0]), function (el) {
	return (el.textContent || '').indexOf(text) !== -1 && visible(el);
});
`

// ClickLink clicks the first visible link whose text contains link. Pass
// element to click another element by its text, such as button.
func (b *Browser) ClickLink(link string, element ...string) *Browser {
	b.t.Helper()
	tag := "a"
	if len(element) > 0 && element[0] != "" {
		tag = element[0]
	}
	selector := strings.TrimSpace(b.Resolver.Format(tag))
	clicked := b.script(visibleWithText+`if (found.length === 0) { return false; }
found[0].click();
return true;`, selector, link)
	if clicked != true {
		b.fail("dusk: unable to locate link [%s] within [%s]", link, selector)
	}

	return b
}

// Value returns the value of the element selector matches.
func (b *Browser) Value(selector string) string {
	b.t.Helper()
	value, _, err := b.find(selector).Attribute(b.ctx, "value")
	b.check(err)

	return value
}

// SetValue sets the value of the element selector matches directly, without
// typing it.
func (b *Browser) SetValue(selector, value string) *Browser {
	b.t.Helper()
	b.script("document.querySelector(arguments[0]).value = arguments[1];", b.Resolver.Format(selector), value)

	return b
}

// Text returns the text of the element selector matches.
func (b *Browser) Text(selector string) string {
	b.t.Helper()
	text, err := b.find(selector).Text(b.ctx)
	b.check(err)

	return text
}

// Attribute returns the attribute of the element selector matches, or ""
// if it has none.
func (b *Browser) Attribute(selector, attribute string) string {
	b.t.Helper()
	value, _, err := b.find(selector).Attribute(b.ctx, attribute)
	b.check(err)

	return value
}

// Keys sends keys to the element selector matches. A key may be text, a
// key's name in braces such as "{enter}", or a []string chord whose first
// keys are modifiers held while the rest is typed:
//
//	b.Keys("input", []string{"{shift}", "taylor"}, "swift")
//	b.Keys(".app", []string{"{command}", "j"})
func (b *Browser) Keys(selector string, keys ...any) *Browser {
	b.t.Helper()
	b.check(b.find(selector).SendKeys(b.ctx, b.parseKeys(keys)))

	return b
}

// parseKeys turns Dusk's key arguments into WebDriver text.
func (b *Browser) parseKeys(keys []any) string {
	b.t.Helper()
	var text strings.Builder
	for _, key := range keys {
		switch key := key.(type) {
		case string:
			text.WriteString(keyCode(key))
		case []string:
			for _, part := range key {
				text.WriteString(keyCode(part))
			}
			text.WriteString(webdriver.Null)
		default:
			b.fail("dusk: a key is a string or a []string chord, not %T", key)
		}
	}

	return text.String()
}

// keyCode returns the code of a {name} key, or key itself.
func keyCode(key string) string {
	if strings.HasPrefix(key, "{") && strings.HasSuffix(key, "}") {
		if code, ok := webdriver.Key(key); ok {
			return code
		}
	}

	return key
}

// Type clears the field and types value into it.
func (b *Browser) Type(field, value string) *Browser {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForTyping(b.ctx, field))
	b.check(element.Clear(b.ctx))
	b.check(element.SendKeys(b.ctx, value))

	return b
}

// TypeSlowly clears the field and types value a character at a time,
// pausing between them: 100 milliseconds unless pause says otherwise.
func (b *Browser) TypeSlowly(field, value string, pause ...int) *Browser {
	b.t.Helper()

	return b.Clear(field).AppendSlowly(field, value, pause...)
}

// Append types value at the end of the field.
func (b *Browser) Append(field, value string) *Browser {
	b.t.Helper()
	b.check(b.resolved(b.Resolver.ResolveForTyping(b.ctx, field)).SendKeys(b.ctx, value))

	return b
}

// AppendSlowly types value at the end of the field a character at a time.
func (b *Browser) AppendSlowly(field, value string, pause ...int) *Browser {
	b.t.Helper()
	milliseconds := 100
	if len(pause) > 0 {
		milliseconds = pause[0]
	}
	for _, character := range value {
		b.Append(field, string(character)).Pause(milliseconds)
	}

	return b
}

// Clear empties the field.
func (b *Browser) Clear(field string) *Browser {
	b.t.Helper()
	b.check(b.resolved(b.Resolver.ResolveForTyping(b.ctx, field)).Clear(b.ctx))

	return b
}

// Select picks the option with value in the select field, or every option
// with one of the values for a multiple select. Without a value, it picks a
// random option. A value may be a string, number, bool ("1" or "0"), or a
// slice of them.
func (b *Browser) Select(field string, value ...any) *Browser {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForSelection(b.ctx, field))
	options, err := element.FindElements(b.ctx, webdriver.ByCSSSelector, "option:not([disabled])")
	b.check(err)

	tag, err := element.TagName(b.ctx)
	b.check(err)
	multiple := false
	if tag == "select" {
		attribute, ok, err := element.Attribute(b.ctx, "multiple")
		b.check(err)
		multiple = ok && attribute != "false"
		if multiple {
			for _, option := range options {
				if selected, _ := option.IsSelected(b.ctx); selected {
					b.check(option.Click(b.ctx))
				}
			}
		}
	}

	if len(value) == 0 {
		if len(options) == 0 {
			b.fail("dusk: the select [%s] has no options to pick from", field)
		}
		b.check(options[rand.IntN(len(options))].Click(b.ctx))

		return b
	}

	wanted := selectValues(value)
	for _, option := range options {
		optionValue, _, err := option.Attribute(b.ctx, "value")
		b.check(err)
		if wanted[optionValue] {
			b.check(option.Click(b.ctx))
			if !multiple {
				break
			}
		}
	}

	return b
}

// selectValues returns the option values Select picks, as strings.
func selectValues(values []any) map[string]bool {
	wanted := map[string]bool{}
	var add func(v any)
	add = func(v any) {
		switch v := v.(type) {
		case []string:
			for _, s := range v {
				wanted[s] = true
			}
		case []any:
			for _, item := range v {
				add(item)
			}
		case []int:
			for _, i := range v {
				wanted[strconv.Itoa(i)] = true
			}
		case bool:
			if v {
				wanted["1"] = true
			} else {
				wanted["0"] = true
			}
		default:
			wanted[fmt.Sprint(v)] = true
		}
	}
	for _, v := range values {
		add(v)
	}

	return wanted
}

// Radio selects the radio button called field with value.
func (b *Browser) Radio(field, value string) *Browser {
	b.t.Helper()
	b.check(b.resolved(b.Resolver.ResolveForRadioSelection(b.ctx, field, value)).Click(b.ctx))

	return b
}

// Check checks the checkbox called field, with value if given, unless it
// is checked.
func (b *Browser) Check(field string, value ...string) *Browser {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForChecking(b.ctx, field, first(value)))
	selected, err := element.IsSelected(b.ctx)
	b.check(err)
	if !selected {
		b.check(element.Click(b.ctx))
	}

	return b
}

// Uncheck unchecks the checkbox called field, with value if given, if it is
// checked.
func (b *Browser) Uncheck(field string, value ...string) *Browser {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForChecking(b.ctx, field, first(value)))
	selected, err := element.IsSelected(b.ctx)
	b.check(err)
	if selected {
		b.check(element.Click(b.ctx))
	}

	return b
}

func first(values []string) string {
	if len(values) > 0 {
		return values[0]
	}

	return ""
}

// Attach attaches the file at path to the file input called field.
func (b *Browser) Attach(field, path string) *Browser {
	b.t.Helper()
	absolute, err := filepath.Abs(path)
	b.check(err)
	b.check(b.resolved(b.Resolver.ResolveForAttachment(b.ctx, field)).SendKeys(b.ctx, absolute))

	return b
}

// Press clicks the button that button names: by #id, selector, name, value,
// or text.
func (b *Browser) Press(button string) *Browser {
	b.t.Helper()
	b.check(b.resolved(b.Resolver.ResolveForButtonPress(b.ctx, button)).Click(b.ctx))

	return b
}

// PressAndWaitFor presses the button and waits until it is enabled again:
// 5 seconds unless seconds says otherwise.
func (b *Browser) PressAndWaitFor(button string, seconds ...int) *Browser {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForButtonPress(b.ctx, button))
	b.check(element.Click(b.ctx))
	wait := 5
	if len(seconds) > 0 {
		wait = seconds[0]
	}

	return b.WaitUsing(wait, 100, func() bool {
		enabled, err := element.IsEnabled(b.ctx)
		return err == nil && enabled
	})
}

// Drag drags the element from selects onto the element to selects.
func (b *Browser) Drag(from, to string) *Browser {
	b.t.Helper()
	source, target := b.find(from), b.find(to)
	b.check(webdriver.NewActions(b.Driver).MoveTo(source, 0, 0).PointerDown(webdriver.LeftButton).
		MoveTo(target, 0, 0).PointerUp(webdriver.LeftButton).Perform(b.ctx))

	return b
}

// DragUp drags the element up by offset pixels.
func (b *Browser) DragUp(selector string, offset int) *Browser {
	b.t.Helper()

	return b.DragOffset(selector, 0, -offset)
}

// DragDown drags the element down by offset pixels.
func (b *Browser) DragDown(selector string, offset int) *Browser {
	b.t.Helper()

	return b.DragOffset(selector, 0, offset)
}

// DragLeft drags the element left by offset pixels.
func (b *Browser) DragLeft(selector string, offset int) *Browser {
	b.t.Helper()

	return b.DragOffset(selector, -offset, 0)
}

// DragRight drags the element right by offset pixels.
func (b *Browser) DragRight(selector string, offset int) *Browser {
	b.t.Helper()

	return b.DragOffset(selector, offset, 0)
}

// DragOffset drags the element by x and y pixels.
func (b *Browser) DragOffset(selector string, x, y int) *Browser {
	b.t.Helper()
	b.check(webdriver.NewActions(b.Driver).MoveTo(b.find(selector), 0, 0).PointerDown(webdriver.LeftButton).
		MoveBy(x, y).PointerUp(webdriver.LeftButton).Perform(b.ctx))

	return b
}

// AcceptDialog accepts the open JavaScript dialog.
func (b *Browser) AcceptDialog() *Browser {
	b.t.Helper()
	b.check(b.Driver.AcceptAlert(b.ctx))

	return b
}

// TypeInDialog types value into the open prompt dialog.
func (b *Browser) TypeInDialog(value string) *Browser {
	b.t.Helper()
	b.check(b.Driver.SendAlertText(b.ctx, value))

	return b
}

// DismissDialog dismisses the open JavaScript dialog.
func (b *Browser) DismissDialog() *Browser {
	b.t.Helper()
	b.check(b.Driver.DismissAlert(b.ctx))

	return b
}
