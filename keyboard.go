package dusk

import (
	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// Keyboard presses and releases keys on its own, for shortcuts that span
// several steps. Get one with [Browser.WithKeyboard].
type Keyboard struct {
	browser *Browser
}

// WithKeyboard calls callback with the browser's keyboard:
//
//	b.WithKeyboard(func(k *dusk.Keyboard) {
//		k.Press("{control}").Type("c").Release("{control}")
//	})
func (b *Browser) WithKeyboard(callback func(keyboard *Keyboard)) *Browser {
	b.t.Helper()
	callback(&Keyboard{browser: b})

	return b
}

// Press presses key, a key's name in braces such as "{shift}", a
// [webdriver.Keys] code, or a character, and holds it.
func (k *Keyboard) Press(key string) *Keyboard {
	k.browser.t.Helper()
	k.browser.check(webdriver.NewActions(k.browser.Driver).KeyDown(keyCode(key)).Perform(k.browser.ctx))

	return k
}

// Release releases key.
func (k *Keyboard) Release(key string) *Keyboard {
	k.browser.t.Helper()
	k.browser.check(webdriver.NewActions(k.browser.Driver).KeyUp(keyCode(key)).Perform(k.browser.ctx))

	return k
}

// Type types keys into the element that has focus, which take the forms
// [Browser.Keys] takes.
func (k *Keyboard) Type(keys ...any) *Keyboard {
	k.browser.t.Helper()
	k.browser.check(webdriver.NewActions(k.browser.Driver).SendKeys(k.browser.parseKeys(keys)).Perform(k.browser.ctx))

	return k
}

// Pause waits for milliseconds.
func (k *Keyboard) Pause(milliseconds int) *Keyboard {
	k.browser.Pause(milliseconds)

	return k
}
