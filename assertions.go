package dusk

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// assert fails the test with message unless ok.
func (b *Browser) assert(ok bool, format string, args ...any) *Browser {
	b.t.Helper()
	if !ok {
		b.fail(format, args...)
	}

	return b
}

// contains reports whether haystack contains needle, ignoring case when
// asked.
func contains(haystack, needle string, ignoreCase bool) bool {
	if ignoreCase {
		return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
	}

	return strings.Contains(haystack, needle)
}

func ignoring(ignoreCase []bool) bool {
	return len(ignoreCase) > 0 && ignoreCase[0]
}

// AssertTitle asserts the page's title is title.
func (b *Browser) AssertTitle(title string) *Browser {
	b.t.Helper()
	actual, err := b.Driver.Title(b.ctx)
	b.check(err)

	return b.assert(actual == title, "Expected title [%s] does not equal actual title [%s].", title, actual)
}

// AssertTitleContains asserts the page's title contains title.
func (b *Browser) AssertTitleContains(title string) *Browser {
	b.t.Helper()
	actual, err := b.Driver.Title(b.ctx)
	b.check(err)

	return b.assert(strings.Contains(actual, title), "Did not see expected text [%s] within title [%s].", title, actual)
}

// AssertHasCookie asserts the encrypted cookie called name exists.
func (b *Browser) AssertHasCookie(name string) *Browser {
	b.t.Helper()
	_, ok := b.cookie(name, true)

	return b.assert(ok, "Did not find expected cookie [%s].", name)
}

// AssertHasPlainCookie asserts the unencrypted cookie called name exists.
func (b *Browser) AssertHasPlainCookie(name string) *Browser {
	b.t.Helper()
	_, ok := b.cookie(name, false)

	return b.assert(ok, "Did not find expected cookie [%s].", name)
}

// AssertCookieMissing asserts there's no encrypted cookie called name.
func (b *Browser) AssertCookieMissing(name string) *Browser {
	b.t.Helper()
	_, ok := b.cookie(name, true)

	return b.assert(!ok, "Found unexpected cookie [%s].", name)
}

// AssertPlainCookieMissing asserts there's no unencrypted cookie called name.
func (b *Browser) AssertPlainCookieMissing(name string) *Browser {
	b.t.Helper()
	_, ok := b.cookie(name, false)

	return b.assert(!ok, "Found unexpected cookie [%s].", name)
}

// AssertCookieValue asserts the encrypted cookie called name has value.
func (b *Browser) AssertCookieValue(name, value string) *Browser {
	b.t.Helper()
	actual, _ := b.cookie(name, true)

	return b.assert(actual == value, "Cookie [%s] had value [%s], but expected [%s].", name, actual, value)
}

// AssertPlainCookieValue asserts the unencrypted cookie called name has
// value.
func (b *Browser) AssertPlainCookieValue(name, value string) *Browser {
	b.t.Helper()
	actual, _ := b.cookie(name, false)

	return b.assert(actual == value, "Cookie [%s] had value [%s], but expected [%s].", name, actual, value)
}

// AssertSee asserts the page shows text, ignoring case if ignoreCase is
// true.
func (b *Browser) AssertSee(text string, ignoreCase ...bool) *Browser {
	b.t.Helper()

	return b.AssertSeeIn("", text, ignoreCase...)
}

// AssertDontSee asserts the page doesn't show text.
func (b *Browser) AssertDontSee(text string, ignoreCase ...bool) *Browser {
	b.t.Helper()

	return b.AssertDontSeeIn("", text, ignoreCase...)
}

// AssertSeeIn asserts the element shows text. An empty text asserts the
// element shows nothing.
func (b *Browser) AssertSeeIn(selector, text string, ignoreCase ...bool) *Browser {
	b.t.Helper()
	if text == "" {
		return b.AssertSeeNothingIn(selector)
	}
	full := b.Resolver.Format(selector)
	actual, err := b.find(selector).Text(b.ctx)
	b.check(err)

	return b.assert(contains(actual, text, ignoring(ignoreCase)), "Did not see expected text [%s] within element [%s].", text, full)
}

// AssertDontSeeIn asserts the element doesn't show text.
func (b *Browser) AssertDontSeeIn(selector, text string, ignoreCase ...bool) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual, err := b.find(selector).Text(b.ctx)
	b.check(err)

	return b.assert(!contains(actual, text, ignoring(ignoreCase)), "Saw unexpected text [%s] within element [%s].", text, full)
}

// AssertSeeAnythingIn asserts the element shows some text.
func (b *Browser) AssertSeeAnythingIn(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual, err := b.find(selector).Text(b.ctx)
	b.check(err)

	return b.assert(actual != "", "Saw unexpected text [''] within element [%s].", full)
}

// AssertSeeNothingIn asserts the element shows no text.
func (b *Browser) AssertSeeNothingIn(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual, err := b.find(selector).Text(b.ctx)
	b.check(err)

	return b.assert(actual == "", "Did not see expected text [''] within element [%s].", full)
}

// AssertCount asserts selector matches exactly expected elements.
func (b *Browser) AssertCount(selector string, expected int) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual := len(b.Resolver.All(b.ctx, selector))

	return b.assert(actual == expected, "Expected element [%s] exactly %d times, but found it %d times.", full, expected, actual)
}

// AssertScript asserts the JavaScript expression returns expected: true
// unless expected is given.
func (b *Browser) AssertScript(expression string, expected ...any) *Browser {
	b.t.Helper()
	if !strings.HasPrefix(expression, "return ") {
		expression = "return " + expression
	}
	var want any = true
	if len(expected) > 0 {
		want = expected[0]
	}
	actual := b.script(expression)

	return b.assert(looseEqual(want, actual), "JavaScript expression [%s] mismatched: expected %s, got %s.", expression, quote(want), quote(actual))
}

// looseEqual compares values as JSON, so 1 equals 1.0.
func looseEqual(a, b any) bool {
	return reflect.DeepEqual(normalizeJSON(a), normalizeJSON(b))
}

func normalizeJSON(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var decoded any
	if json.Unmarshal(encoded, &decoded) != nil {
		return value
	}

	return decoded
}

// AssertSourceHas asserts the page's source contains code.
func (b *Browser) AssertSourceHas(code string) *Browser {
	b.t.Helper()
	b.state.madeSourceAssertion = true
	source, err := b.Driver.PageSource(b.ctx)
	b.check(err)

	return b.assert(strings.Contains(source, code), "Did not find expected source code [%s].", code)
}

// AssertSourceMissing asserts the page's source doesn't contain code.
func (b *Browser) AssertSourceMissing(code string) *Browser {
	b.t.Helper()
	b.state.madeSourceAssertion = true
	source, err := b.Driver.PageSource(b.ctx)
	b.check(err)

	return b.assert(!strings.Contains(source, code), "Found unexpected source code [%s].", code)
}

// AssertSeeLink asserts the page shows a link whose text contains link.
func (b *Browser) AssertSeeLink(link string) *Browser {
	b.t.Helper()
	if b.Resolver.Prefix != "" {
		return b.assert(b.SeeLink(link), "Did not see expected link [%s] within [%s].", link, b.Resolver.Prefix)
	}

	return b.assert(b.SeeLink(link), "Did not see expected link [%s].", link)
}

// AssertDontSeeLink asserts the page shows no link whose text contains link.
func (b *Browser) AssertDontSeeLink(link string) *Browser {
	b.t.Helper()
	if b.Resolver.Prefix != "" {
		return b.assert(!b.SeeLink(link), "Saw unexpected link [%s] within [%s].", link, b.Resolver.Prefix)
	}

	return b.assert(!b.SeeLink(link), "Saw unexpected link [%s].", link)
}

// SeeLink reports whether the page shows a link whose text contains link.
func (b *Browser) SeeLink(link string) bool {
	b.t.Helper()
	selector := strings.TrimSpace(b.Resolver.Format("a"))

	return b.script(visibleWithText+"return found.length > 0;", selector, link) == true
}

// AssertInputValue asserts the field's value is value.
func (b *Browser) AssertInputValue(field, value string) *Browser {
	b.t.Helper()
	actual := b.InputValue(field)

	return b.assert(actual == value, "Expected value [%s] for the [%s] input does not equal the actual value [%s].", value, field, actual)
}

// AssertInputValueIsNot asserts the field's value isn't value.
func (b *Browser) AssertInputValueIsNot(field, value string) *Browser {
	b.t.Helper()

	return b.assert(b.InputValue(field) != value, "Value [%s] for the [%s] input should not equal the actual value.", value, field)
}

// InputValue returns the field's value, or the text of an element that
// isn't an input or textarea.
func (b *Browser) InputValue(field string) string {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForTyping(b.ctx, field))
	tag, err := element.TagName(b.ctx)
	b.check(err)
	if tag == "input" || tag == "textarea" {
		value, _, err := element.Attribute(b.ctx, "value")
		b.check(err)

		return value
	}
	text, err := element.Text(b.ctx)
	b.check(err)

	return text
}

func inputSelector(field string) string {
	return "input[name='" + field + "'], textarea[name='" + field + "'], select[name='" + field + "']"
}

// AssertInputPresent asserts there's an input, textarea, or select called
// field.
func (b *Browser) AssertInputPresent(field string) *Browser {
	b.t.Helper()

	return b.AssertPresent(inputSelector(field))
}

// AssertInputMissing asserts there's no visible input, textarea, or select
// called field.
func (b *Browser) AssertInputMissing(field string) *Browser {
	b.t.Helper()

	return b.AssertMissing(inputSelector(field))
}

// AssertChecked asserts the checkbox called field, with value if given, is
// checked.
func (b *Browser) AssertChecked(field string, value ...string) *Browser {
	b.t.Helper()
	selected, err := b.resolved(b.Resolver.ResolveForChecking(b.ctx, field, first(value))).IsSelected(b.ctx)
	b.check(err)

	return b.assert(selected, "Expected checkbox [%s] to be checked, but it wasn't.", field)
}

// AssertNotChecked asserts the checkbox called field isn't checked.
func (b *Browser) AssertNotChecked(field string, value ...string) *Browser {
	b.t.Helper()
	selected, err := b.resolved(b.Resolver.ResolveForChecking(b.ctx, field, first(value))).IsSelected(b.ctx)
	b.check(err)

	return b.assert(!selected, "Checkbox [%s] was unexpectedly checked.", field)
}

// AssertIndeterminate asserts the checkbox is in its indeterminate state.
func (b *Browser) AssertIndeterminate(field string, value ...string) *Browser {
	b.t.Helper()
	b.AssertNotChecked(field, value...)
	indeterminate, _, err := b.find(field).Attribute(b.ctx, "indeterminate")
	b.check(err)

	return b.assert(indeterminate == "true", "Checkbox [%s] was not in indeterminate state.", field)
}

// AssertRadioSelected asserts the radio button called field with value is
// selected.
func (b *Browser) AssertRadioSelected(field, value string) *Browser {
	b.t.Helper()
	selected, err := b.resolved(b.Resolver.ResolveForRadioSelection(b.ctx, field, value)).IsSelected(b.ctx)
	b.check(err)

	return b.assert(selected, "Expected radio [%s] to be selected, but it wasn't.", field)
}

// AssertRadioNotSelected asserts the radio button called field with value
// isn't selected.
func (b *Browser) AssertRadioNotSelected(field string, value ...string) *Browser {
	b.t.Helper()
	selected, err := b.resolved(b.Resolver.ResolveForRadioSelection(b.ctx, field, first(value))).IsSelected(b.ctx)
	b.check(err)

	return b.assert(!selected, "Radio [%s] was unexpectedly selected.", field)
}

// AssertSelected asserts the option with value is selected in the select
// field.
func (b *Browser) AssertSelected(field, value string) *Browser {
	b.t.Helper()

	return b.assert(b.Selected(field, value), "Expected value [%s] to be selected for [%s], but it wasn't.", value, field)
}

// AssertNotSelected asserts the option with value isn't selected.
func (b *Browser) AssertNotSelected(field, value string) *Browser {
	b.t.Helper()

	return b.assert(!b.Selected(field, value), "Unexpected value [%s] selected for [%s].", value, field)
}

// AssertSelectHasOptions asserts the select field has an option for each of
// values.
func (b *Browser) AssertSelectHasOptions(field string, values []string) *Browser {
	b.t.Helper()
	options, err := b.Resolver.ResolveSelectOptions(b.ctx, field, values)
	b.check(err)
	unique := map[string]bool{}
	for _, option := range options {
		value, _, _ := option.Attribute(b.ctx, "value")
		unique[value] = true
	}

	return b.assert(len(unique) == len(values), "Expected options [%s] for selection field [%s] to be available.", strings.Join(values, ","), field)
}

// AssertSelectMissingOptions asserts the select field has none of values.
func (b *Browser) AssertSelectMissingOptions(field string, values []string) *Browser {
	b.t.Helper()
	options, err := b.Resolver.ResolveSelectOptions(b.ctx, field, values)
	b.check(err)

	return b.assert(len(options) == 0, "Unexpected options [%s] for selection field [%s].", strings.Join(values, ","), field)
}

// AssertSelectHasOption asserts the select field has an option with value.
func (b *Browser) AssertSelectHasOption(field, value string) *Browser {
	b.t.Helper()

	return b.AssertSelectHasOptions(field, []string{value})
}

// AssertSelectMissingOption asserts the select field has no option with
// value.
func (b *Browser) AssertSelectMissingOption(field, value string) *Browser {
	b.t.Helper()

	return b.AssertSelectMissingOptions(field, []string{value})
}

// Selected reports whether the option with value is selected in the select
// field.
func (b *Browser) Selected(field, value string) bool {
	b.t.Helper()
	options, err := b.Resolver.ResolveSelectOptions(b.ctx, field, []string{value})
	b.check(err)
	for _, option := range options {
		if selected, _ := option.IsSelected(b.ctx); selected {
			return true
		}
	}

	return false
}

var valueElements = []string{"textarea", "select", "button", "input", "li", "meter", "option", "param", "progress"}

// valueOf returns the value of the element selector matches, failing the
// test if the element has no value attribute.
func (b *Browser) valueOf(selector string) (string, string) {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	element := b.find(selector)
	tag, err := element.TagName(b.ctx)
	b.check(err)
	b.assert(slices.Contains(valueElements, tag), "This assertion cannot be used with the element [%s].", full)
	value, _, err := element.Attribute(b.ctx, "value")
	b.check(err)

	return value, full
}

// AssertValue asserts the element's value is value.
func (b *Browser) AssertValue(selector, value string) *Browser {
	b.t.Helper()
	actual, full := b.valueOf(selector)

	return b.assert(actual == value, "Did not see expected value [%s] within element [%s].", value, full)
}

// AssertValueIsNot asserts the element's value isn't value.
func (b *Browser) AssertValueIsNot(selector, value string) *Browser {
	b.t.Helper()
	actual, full := b.valueOf(selector)

	return b.assert(actual != value, "Saw unexpected value [%s] within element [%s].", value, full)
}

// AssertAttribute asserts the element's attribute is value.
func (b *Browser) AssertAttribute(selector, attribute, value string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual, ok, err := b.find(selector).Attribute(b.ctx, attribute)
	b.check(err)
	b.assert(ok, "Did not see expected attribute [%s] within element [%s].", attribute, full)

	return b.assert(actual == value, "Expected '%s' attribute [%s] does not equal actual value [%s].", attribute, value, actual)
}

// AssertAttributeMissing asserts the element has no attribute called
// attribute.
func (b *Browser) AssertAttributeMissing(selector, attribute string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	_, ok, err := b.find(selector).Attribute(b.ctx, attribute)
	b.check(err)

	return b.assert(!ok, "Saw unexpected attribute [%s] within element [%s].", attribute, full)
}

// AssertAttributeContains asserts the element's attribute contains value.
func (b *Browser) AssertAttributeContains(selector, attribute, value string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	actual, ok, err := b.find(selector).Attribute(b.ctx, attribute)
	b.check(err)
	b.assert(ok, "Did not see expected attribute [%s] within element [%s].", attribute, full)

	return b.assert(strings.Contains(actual, value), "Attribute '%s' does not contain [%s]. Full attribute value was [%s].", attribute, value, actual)
}

// AssertAttributeDoesntContain asserts the element's attribute, if it has
// one, doesn't contain value.
func (b *Browser) AssertAttributeDoesntContain(selector, attribute, value string) *Browser {
	b.t.Helper()
	actual, ok, err := b.find(selector).Attribute(b.ctx, attribute)
	b.check(err)
	if !ok {
		return b
	}

	return b.assert(!strings.Contains(actual, value), "Attribute '%s' contains [%s]. Full attribute value was [%s].", attribute, value, actual)
}

// AssertAriaAttribute asserts the element's aria-attribute is value.
func (b *Browser) AssertAriaAttribute(selector, attribute, value string) *Browser {
	b.t.Helper()

	return b.AssertAttribute(selector, "aria-"+attribute, value)
}

// AssertDataAttribute asserts the element's data-attribute is value.
func (b *Browser) AssertDataAttribute(selector, attribute, value string) *Browser {
	b.t.Helper()

	return b.AssertAttribute(selector, "data-"+attribute, value)
}

// AssertVisible asserts the element is visible.
func (b *Browser) AssertVisible(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)
	displayed, err := b.find(selector).IsDisplayed(b.ctx)
	b.check(err)

	return b.assert(displayed, "Element [%s] is not visible.", full)
}

// AssertPresent asserts the element is in the page, visible or not.
func (b *Browser) AssertPresent(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)

	return b.assert(b.Resolver.Find(b.ctx, selector) != nil, "Element [%s] is not present.", full)
}

// AssertNotPresent asserts the element isn't in the page.
func (b *Browser) AssertNotPresent(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)

	return b.assert(b.Resolver.Find(b.ctx, selector) == nil, "Element [%s] is present.", full)
}

// AssertMissing asserts the element is hidden or not in the page.
func (b *Browser) AssertMissing(selector string) *Browser {
	b.t.Helper()
	full := b.Resolver.Format(selector)

	return b.assert(b.missing(selector), "Saw unexpected element [%s].", full)
}

// missing reports whether the element is hidden or not in the page.
func (b *Browser) missing(selector string) bool {
	b.t.Helper()
	element, err := b.Resolver.FindOrFail(b.ctx, selector)
	if webdriver.IsCode(err, webdriver.CodeNoSuchElement) {
		return true
	}
	b.check(err)
	displayed, err := element.IsDisplayed(b.ctx)
	if webdriver.IsCode(err, webdriver.CodeStaleElement) {
		return true
	}
	b.check(err)

	return !displayed
}

// AssertDialogOpened asserts a JavaScript dialog with message is open.
func (b *Browser) AssertDialogOpened(message string) *Browser {
	b.t.Helper()
	actual, err := b.Driver.AlertText(b.ctx)
	b.check(err)

	return b.assert(actual == message, "Expected dialog message [%s] does not equal actual message [%s].", message, actual)
}

// AssertEnabled asserts the field is enabled.
func (b *Browser) AssertEnabled(field string) *Browser {
	b.t.Helper()
	enabled, err := b.resolved(b.Resolver.ResolveForField(b.ctx, field)).IsEnabled(b.ctx)
	b.check(err)

	return b.assert(enabled, "Expected element [%s] to be enabled, but it wasn't.", field)
}

// AssertDisabled asserts the field is disabled.
func (b *Browser) AssertDisabled(field string) *Browser {
	b.t.Helper()
	enabled, err := b.resolved(b.Resolver.ResolveForField(b.ctx, field)).IsEnabled(b.ctx)
	b.check(err)

	return b.assert(!enabled, "Expected element [%s] to be disabled, but it wasn't.", field)
}

// AssertButtonEnabled asserts the button is enabled.
func (b *Browser) AssertButtonEnabled(button string) *Browser {
	b.t.Helper()
	enabled, err := b.resolved(b.Resolver.ResolveForButtonPress(b.ctx, button)).IsEnabled(b.ctx)
	b.check(err)

	return b.assert(enabled, "Expected button [%s] to be enabled, but it wasn't.", button)
}

// AssertButtonDisabled asserts the button is disabled.
func (b *Browser) AssertButtonDisabled(button string) *Browser {
	b.t.Helper()
	enabled, err := b.resolved(b.Resolver.ResolveForButtonPress(b.ctx, button)).IsEnabled(b.ctx)
	b.check(err)

	return b.assert(!enabled, "Expected button [%s] to be disabled, but it wasn't.", button)
}

// focused reports whether the field has focus.
func (b *Browser) focused(field string) bool {
	b.t.Helper()
	element := b.resolved(b.Resolver.ResolveForField(b.ctx, field))
	active, err := b.Driver.ActiveElement(b.ctx)
	b.check(err)

	return active.Equals(element)
}

// AssertFocused asserts the field has focus.
func (b *Browser) AssertFocused(field string) *Browser {
	b.t.Helper()

	return b.assert(b.focused(field), "Expected element [%s] to be focused, but it wasn't.", field)
}

// AssertNotFocused asserts the field doesn't have focus.
func (b *Browser) AssertNotFocused(field string) *Browser {
	b.t.Helper()

	return b.assert(!b.focused(field), "Expected element [%s] not to be focused, but it was.", field)
}

// AssertVue asserts the Vue component's data at key equals value. The
// component is the one componentSelector selects, or the scope's root.
func (b *Browser) AssertVue(key string, value any, componentSelector ...string) *Browser {
	b.t.Helper()
	actual := b.VueAttribute(first(componentSelector), key)

	return b.assert(looseEqual(value, actual), "Did not see expected value [%s] at the key [%s].", quote(value), key)
}

// AssertVueIsNot asserts the Vue component's data at key doesn't equal
// value.
func (b *Browser) AssertVueIsNot(key string, value any, componentSelector ...string) *Browser {
	b.t.Helper()
	actual := b.VueAttribute(first(componentSelector), key)

	return b.assert(!looseEqual(value, actual), "Saw unexpected value [%s] at the key [%s].", quote(value), key)
}

// AssertVueContains asserts the Vue component's array at key contains
// value.
func (b *Browser) AssertVueContains(key string, value any, componentSelector ...string) *Browser {
	b.t.Helper()
	list, ok := b.VueAttribute(first(componentSelector), key).([]any)
	b.assert(ok, "The attribute for key [%s] is not an array.", key)

	return b.assert(slices.ContainsFunc(list, func(item any) bool { return looseEqual(item, value) }),
		"Failed asserting that the array at key [%s] contains %s.", key, quote(value))
}

// AssertVueDoesntContain asserts the Vue component's array at key doesn't
// contain value.
func (b *Browser) AssertVueDoesntContain(key string, value any, componentSelector ...string) *Browser {
	b.t.Helper()

	return b.AssertVueDoesNotContain(key, value, componentSelector...)
}

// AssertVueDoesNotContain asserts the Vue component's array at key doesn't
// contain value.
func (b *Browser) AssertVueDoesNotContain(key string, value any, componentSelector ...string) *Browser {
	b.t.Helper()
	list, ok := b.VueAttribute(first(componentSelector), key).([]any)
	b.assert(ok, "The attribute for key [%s] is not an array.", key)

	return b.assert(!slices.ContainsFunc(list, func(item any) bool { return looseEqual(item, value) }),
		"Failed asserting that the array at key [%s] does not contain %s.", key, quote(value))
}

// VueAttribute returns the data at key of the Vue 2 or Vue 3 component
// componentSelector selects.
func (b *Browser) VueAttribute(componentSelector, key string) any {
	b.t.Helper()
	full := b.Resolver.Format(componentSelector)

	return b.script("var el = document.querySelector(" + quote(full) + ");" +
		"if (typeof el.__vue__ !== 'undefined')" +
		"    return el.__vue__." + key + ";" +
		"try {" +
		"    var attr = el.__vueParentComponent.ctx." + key + ";" +
		"    if (typeof attr !== 'undefined')" +
		"        return attr;" +
		"} catch (e) {}" +
		"return el.__vueParentComponent.setupState." + key + ";")
}
