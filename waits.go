package dusk

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// waitSeconds returns the seconds a wait waits: the given ones, or
// [Dusk.WaitSeconds].
func (b *Browser) waitSeconds(seconds []int) int {
	if len(seconds) > 0 {
		return seconds[0]
	}

	return b.d.WaitSeconds
}

// escapePercent escapes text that goes in a wait's message, whose %s is the
// seconds waited.
func escapePercent(text string) string {
	return strings.ReplaceAll(text, "%", "%%")
}

func timeoutMessage(message, expected string) string {
	return message + " [" + escapePercent(expected) + "]."
}

// WaitUsing calls callback every interval milliseconds until it returns
// true, for up to seconds seconds, failing the test with message when time
// runs out. A %s in message is the seconds waited.
func (b *Browser) WaitUsing(seconds, interval int, callback func() bool, message ...string) *Browser {
	b.t.Helper()
	format := "Waited %s seconds for callback."
	if len(message) > 0 && message[0] != "" {
		format = message[0]
	}

	return b.waitUsing(seconds, interval, callback, format)
}

func (b *Browser) waitUsing(seconds, interval int, callback func() bool, format string) *Browser {
	b.t.Helper()
	if b.d.PauseBeforeWaiting {
		b.Pause(interval)
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for {
		if callback() {
			return b
		}
		if time.Now().After(deadline) {
			b.fail("%s", formatTimeout(format, seconds))
		}
		time.Sleep(time.Duration(interval) * time.Millisecond)
	}
}

// formatTimeout puts the seconds waited in a wait's message, as Laravel
// Dusk's sprintf does.
func formatTimeout(format string, seconds int) string {
	if !strings.Contains(strings.ReplaceAll(format, "%%", ""), "%s") {
		return strings.ReplaceAll(format, "%%", "%")
	}

	return fmt.Sprintf(format, fmt.Sprint(seconds))
}

// WhenAvailable waits for the element, then runs callback scoped to it.
func (b *Browser) WhenAvailable(selector string, callback func(b *Browser), seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitFor(selector, seconds...).With(selector, callback)
}

// WaitFor waits for the element to be visible.
func (b *Browser) WaitFor(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		element, err := b.Resolver.FindOrFail(b.ctx, selector)
		if err != nil {
			return false
		}
		displayed, err := element.IsDisplayed(b.ctx)

		return err == nil && displayed
	}, timeoutMessage("Waited %s seconds for selector", selector))
}

// WaitUntilPresent waits for the element to be in the page, visible or not.
func (b *Browser) WaitUntilPresent(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		return b.Resolver.Find(b.ctx, selector) != nil
	}, timeoutMessage("Waited %s seconds for presence of selector", selector))
}

// WaitUntilMissing waits for the element to be hidden or gone.
func (b *Browser) WaitUntilMissing(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		element, err := b.Resolver.FindOrFail(b.ctx, selector)
		if webdriver.IsCode(err, webdriver.CodeNoSuchElement) {
			return true
		}
		if err != nil {
			return false
		}
		displayed, err := element.IsDisplayed(b.ctx)
		if webdriver.IsCode(err, webdriver.CodeStaleElement) {
			return true
		}

		return err == nil && !displayed
	}, timeoutMessage("Waited %s seconds for removal of selector", selector))
}

// scopeText returns the text of the browser's scope.
func (b *Browser) scopeText() (string, error) {
	element, err := b.Resolver.FindOrFail(b.ctx, "")
	if err != nil {
		return "", err
	}

	return element.Text(b.ctx)
}

// containsAnyOf reports whether text contains any of texts.
func containsAnyOf(text string, texts []string, ignoreCase bool) bool {
	for _, t := range texts {
		if contains(text, t, ignoreCase) {
			return true
		}
	}

	return false
}

// WaitUntilMissingText waits until the page shows none of texts.
func (b *Browser) WaitUntilMissingText(text string, seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitUntilMissingTexts([]string{text}, seconds...)
}

// WaitUntilMissingTexts waits until the page shows none of texts.
func (b *Browser) WaitUntilMissingTexts(texts []string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		text, err := b.scopeText()
		return err == nil && !containsAnyOf(text, texts, false)
	}, timeoutMessage("Waited %s seconds for removal of text", strings.Join(texts, "', '")))
}

// WaitForText waits until the page shows text.
func (b *Browser) WaitForText(text string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitForTexts([]string{text}, b.waitSeconds(seconds), false)
}

// WaitForTexts waits until the page shows any of texts, ignoring case if
// ignoreCase is true.
func (b *Browser) WaitForTexts(texts []string, ignoreCase bool, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitForTexts(texts, b.waitSeconds(seconds), ignoreCase)
}

func (b *Browser) waitForTexts(texts []string, seconds int, ignoreCase bool) *Browser {
	b.t.Helper()

	return b.waitUsing(seconds, 100, func() bool {
		text, err := b.scopeText()
		return err == nil && containsAnyOf(text, texts, ignoreCase)
	}, timeoutMessage("Waited %s seconds for text", strings.Join(texts, "', '")))
}

// WaitForTextIn waits until the element shows text.
func (b *Browser) WaitForTextIn(selector, text string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitForTextIn(selector, text, b.waitSeconds(seconds), false)
}

// WaitForTextInIgnoringCase waits until the element shows text in any case.
func (b *Browser) WaitForTextInIgnoringCase(selector, text string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitForTextIn(selector, text, b.waitSeconds(seconds), true)
}

func (b *Browser) waitForTextIn(selector, text string, seconds int, ignoreCase bool) *Browser {
	b.t.Helper()

	return b.waitUsing(seconds, 100, func() bool {
		if text == "" {
			actual, err := b.textIn(selector)
			return err == nil && actual == ""
		}
		actual, err := b.textIn(selector)
		return err == nil && contains(actual, text, ignoreCase)
	}, `Waited %s seconds for text "`+escapePercent(text)+`" in selector `+escapePercent(selector))
}

func (b *Browser) textIn(selector string) (string, error) {
	element, err := b.Resolver.FindOrFail(b.ctx, selector)
	if err != nil {
		return "", err
	}

	return element.Text(b.ctx)
}

// WaitForAttributeIn waits until the element's attribute is value.
func (b *Browser) WaitForAttributeIn(selector, attribute, value string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		element, err := b.Resolver.FindOrFail(b.ctx, selector)
		if err != nil {
			return false
		}
		actual, ok, err := element.Attribute(b.ctx, attribute)

		return err == nil && ok && actual == value
	}, `Waited %s seconds for attribute [`+escapePercent(attribute)+`] with value "`+escapePercent(value)+`" in selector `+escapePercent(selector))
}

// WaitForLink waits until the page shows a link whose text contains link.
func (b *Browser) WaitForLink(link string, seconds ...int) *Browser {
	b.t.Helper()
	selector := strings.TrimSpace(b.Resolver.Format("a"))

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		found, err := b.Driver.ExecuteScript(b.ctx, visibleWithText+"return found.length > 0;", selector, link)
		return err == nil && found == true
	}, timeoutMessage("Waited %s seconds for link", link))
}

// WaitForInput waits for the input, textarea, or select called field to be
// visible.
func (b *Browser) WaitForInput(field string, seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitFor(inputSelector(field), seconds...)
}

// WaitForLocation waits until the page's path is path, or its URL without
// the query string is path when path is a full URL.
func (b *Browser) WaitForLocation(path string, seconds ...int) *Browser {
	b.t.Helper()
	message := timeoutMessage("Waited %s seconds for location", path)
	if isURL(path) {
		return b.waitUntil("`${location.protocol}//${location.host}${location.pathname}` == "+quote(path), b.waitSeconds(seconds), message)
	}

	return b.waitUntil("window.location.pathname == "+quote(path), b.waitSeconds(seconds), message)
}

// WaitForRoute waits until the page's path is the named route's with
// params.
func (b *Browser) WaitForRoute(name string, params ...any) *Browser {
	b.t.Helper()

	return b.WaitForLocation(b.routePath(name, params...))
}

// WaitUntilEnabled waits for the element to be enabled.
func (b *Browser) WaitUntilEnabled(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		element, err := b.Resolver.FindOrFail(b.ctx, selector)
		if err != nil {
			return false
		}
		enabled, err := element.IsEnabled(b.ctx)

		return err == nil && enabled
	}, timeoutMessage("Waited %s seconds for element to be enabled", selector))
}

// WaitUntilDisabled waits for the element to be disabled.
func (b *Browser) WaitUntilDisabled(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		element, err := b.Resolver.FindOrFail(b.ctx, selector)
		if err != nil {
			return false
		}
		enabled, err := element.IsEnabled(b.ctx)

		return err == nil && !enabled
	}, timeoutMessage("Waited %s seconds for element to be disabled", selector))
}

// WaitUntil waits until the JavaScript expression is truthy.
func (b *Browser) WaitUntil(script string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUntil(script, b.waitSeconds(seconds), "Waited %s seconds for callback.")
}

func (b *Browser) waitUntil(script string, seconds int, message string) *Browser {
	b.t.Helper()
	if !strings.HasPrefix(script, "return ") {
		script = "return " + script
	}
	if !strings.HasSuffix(script, ";") {
		script += ";"
	}

	return b.waitUsing(seconds, 100, func() bool {
		result, err := b.Driver.ExecuteScript(b.ctx, script)
		return err == nil && truthy(result)
	}, message)
}

// truthy reports whether a script's result is truthy, as PHP sees it.
func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != "" && v != "0"
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}

	return true
}

// WaitUntilVue waits until the Vue component's data at key equals value.
func (b *Browser) WaitUntilVue(key string, value any, componentSelector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		actual, err := b.vueAttribute(componentSelector, key)
		return err == nil && looseEqual(value, actual)
	}, "Waited %s seconds for callback.")
}

// WaitUntilVueIsNot waits until the Vue component's data at key doesn't
// equal value.
func (b *Browser) WaitUntilVueIsNot(key string, value any, componentSelector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		actual, err := b.vueAttribute(componentSelector, key)
		return err == nil && !looseEqual(value, actual)
	}, "Waited %s seconds for callback.")
}

func (b *Browser) vueAttribute(componentSelector, key string) (any, error) {
	full := b.Resolver.Format(componentSelector)

	return b.Driver.ExecuteScript(b.ctx, "var el = document.querySelector("+quote(full)+");"+
		"if (typeof el.__vue__ !== 'undefined') return el.__vue__."+key+";"+
		"try { var attr = el.__vueParentComponent.ctx."+key+"; if (typeof attr !== 'undefined') return attr; } catch (e) {}"+
		"return el.__vueParentComponent.setupState."+key+";")
}

// WaitForDialog waits for a JavaScript dialog to open.
func (b *Browser) WaitForDialog(seconds ...int) *Browser {
	b.t.Helper()
	wait := b.waitSeconds(seconds)

	return b.waitUsing(wait, 100, func() bool {
		_, err := b.Driver.AlertText(b.ctx)
		return err == nil
	}, "Waited %s seconds for dialog.")
}

// WaitForReload runs callback, if given, and waits for the page to reload.
func (b *Browser) WaitForReload(callback func(b *Browser), seconds ...int) *Browser {
	b.t.Helper()
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	token := "dusk" + hex.EncodeToString(random)
	b.script("window['" + token + "'] = {};")
	if callback != nil {
		callback(b)
	}

	return b.waitUsing(b.waitSeconds(seconds), 100, func() bool {
		result, err := b.Driver.ExecuteScript(b.ctx, "return typeof window['"+token+"'] === 'undefined';")
		return err == nil && result == true
	}, "Waited %s seconds for page reload.")
}

// ClickAndWaitForReload clicks the element, or where the mouse is when
// selector is "", and waits for the page to reload.
func (b *Browser) ClickAndWaitForReload(selector string, seconds ...int) *Browser {
	b.t.Helper()

	return b.WaitForReload(func(b *Browser) {
		b.Click(selector)
	}, seconds...)
}

// WaitForEvent waits for an event of type on target: the element target
// selects, "document", "window", or the browser's scope when target is "".
func (b *Browser) WaitForEvent(eventType, target string, seconds ...int) *Browser {
	b.t.Helper()
	wait := b.waitSeconds(seconds)
	var on any = target
	if target != "document" && target != "window" {
		on = b.find(target)
	}
	b.check(b.Driver.SetTimeouts(b.ctx, webdriver.Timeouts{Script: time.Duration(wait) * time.Second}))
	_, err := b.Driver.ExecuteAsyncScript(b.ctx,
		"eval(arguments[0]).addEventListener(arguments[1], () => arguments[2](), { once: true });", on, eventType)
	if webdriver.IsCode(err, webdriver.CodeScriptTimeout) || webdriver.IsCode(err, webdriver.CodeTimeout) {
		b.fail("Waited %d seconds for event [%s].", wait, eventType)
	}
	b.check(err)

	return b
}
