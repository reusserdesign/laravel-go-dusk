package dusk

import (
	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// MoveMouse moves the mouse by xOffset and yOffset pixels.
func (b *Browser) MoveMouse(xOffset, yOffset int) *Browser {
	b.t.Helper()
	b.check(webdriver.NewActions(b.Driver).MoveBy(xOffset, yOffset).Perform(b.ctx))

	return b
}

// Mouseover moves the mouse over the element.
func (b *Browser) Mouseover(selector string) *Browser {
	b.t.Helper()
	b.check(webdriver.NewActions(b.Driver).MoveTo(b.find(selector), 0, 0).Perform(b.ctx))

	return b
}

// Click clicks the element selector matches, trying the next match when
// another element would receive the click. Without a selector, it clicks
// where the mouse is.
func (b *Browser) Click(selector ...string) *Browser {
	b.t.Helper()
	if len(selector) == 0 || selector[0] == "" {
		b.check(webdriver.NewActions(b.Driver).Click(webdriver.LeftButton).Perform(b.ctx))

		return b
	}

	var intercepted error
	for _, element := range b.Resolver.All(b.ctx, selector[0]) {
		err := element.Click(b.ctx)
		if err == nil {
			return b
		}
		if !webdriver.IsCode(err, webdriver.CodeElementClickIntercepted) {
			b.check(err)
		}
		intercepted = err
	}
	if intercepted != nil {
		b.check(intercepted)
	}
	b.check(errNoSuchElement(selector[0]))

	return b
}

// ClickAtPoint clicks the element at x and y in the viewport.
func (b *Browser) ClickAtPoint(x, y int) *Browser {
	b.t.Helper()
	b.script("document.elementFromPoint(arguments[0], arguments[1]).click()", x, y)

	return b
}

// ClickAtXPath clicks the element the XPath expression finds.
func (b *Browser) ClickAtXPath(expression string) *Browser {
	b.t.Helper()
	element, err := b.Driver.FindElement(b.ctx, webdriver.ByXPath, expression)
	b.check(err)
	b.check(element.Click(b.ctx))

	return b
}

// ClickAndHold presses the mouse button on the element, or where the mouse
// is without a selector, and holds it.
func (b *Browser) ClickAndHold(selector ...string) *Browser {
	b.t.Helper()
	actions := webdriver.NewActions(b.Driver)
	if len(selector) > 0 && selector[0] != "" {
		actions.MoveTo(b.find(selector[0]), 0, 0)
	}
	b.check(actions.PointerDown(webdriver.LeftButton).Perform(b.ctx))

	return b
}

// ClickWhenEnabled waits for the element to be enabled, then clicks it.
func (b *Browser) ClickWhenEnabled(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitUntilEnabled(selector, seconds...).Click(selector)
}

// ClickWhenVisible waits for the element to be visible, then clicks it.
func (b *Browser) ClickWhenVisible(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitFor(selector, seconds...).Click(selector)
}

// DoubleClick double-clicks the element, or where the mouse is without a
// selector.
func (b *Browser) DoubleClick(selector ...string) *Browser {
	b.t.Helper()
	actions := webdriver.NewActions(b.Driver)
	if len(selector) > 0 && selector[0] != "" {
		actions.MoveTo(b.find(selector[0]), 0, 0)
	}
	b.check(actions.DoubleClick().Perform(b.ctx))

	return b
}

// RightClick right-clicks the element, or where the mouse is without a
// selector.
func (b *Browser) RightClick(selector ...string) *Browser {
	b.t.Helper()
	actions := webdriver.NewActions(b.Driver)
	if len(selector) > 0 && selector[0] != "" {
		actions.MoveTo(b.find(selector[0]), 0, 0)
	}
	b.check(actions.Click(webdriver.RightButton).Perform(b.ctx))

	return b
}

// ControlClick clicks the element while holding Control, or Command on a
// Mac, such as to open a link in a new tab.
func (b *Browser) ControlClick(selector ...string) *Browser {
	b.t.Helper()

	return b.WithKeyboard(func(keyboard *Keyboard) {
		key := webdriver.Control
		if OperatingSystem() == Mac || OperatingSystem() == MacArm || OperatingSystem() == MacIntel {
			key = webdriver.Meta
		}
		keyboard.Press(key)
		b.Click(selector...)
		keyboard.Release(key)
	})
}

// ReleaseMouse releases the mouse button.
func (b *Browser) ReleaseMouse() *Browser {
	b.t.Helper()
	b.check(webdriver.NewActions(b.Driver).PointerUp(webdriver.LeftButton).Perform(b.ctx))

	return b
}
