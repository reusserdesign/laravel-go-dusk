package webdriver

import (
	"context"
	"net/http"
	"net/url"
)

// Element is a reference to an element in a session's page.
type Element struct {
	// ID is the element's web element reference.
	ID string

	session *Session
}

// NewElement returns the element with the web element reference id in
// session, such as one a script returned.
func NewElement(session *Session, id string) *Element {
	return &Element{ID: id, session: session}
}

// Reference returns the element as a script argument or frame ID.
func (e *Element) Reference() map[string]string {
	return map[string]string{ElementKey: e.ID}
}

// MarshalJSON encodes the element as its web element reference, so an
// element can be passed to [Session.ExecuteScript].
func (e *Element) MarshalJSON() ([]byte, error) {
	return []byte(`{"` + ElementKey + `":"` + e.ID + `"}`), nil
}

// Session returns the session the element belongs to.
func (e *Element) Session() *Session {
	return e.session
}

// Equals reports whether e and other are the same element.
func (e *Element) Equals(other *Element) bool {
	return other != nil && e.ID == other.ID
}

func (e *Element) do(ctx context.Context, method, path string, body, out any) error {
	return e.session.Do(ctx, method, "/element/"+url.PathEscape(e.ID)+path, body, out)
}

// FindElement returns the first element inside e matching value with the
// locator strategy using.
func (e *Element) FindElement(ctx context.Context, using, value string) (*Element, error) {
	return e.session.findElement(ctx, "/element/"+url.PathEscape(e.ID), using, value)
}

// FindElements returns every element inside e matching value with the
// locator strategy using.
func (e *Element) FindElements(ctx context.Context, using, value string) ([]*Element, error) {
	return e.session.findElements(ctx, "/element/"+url.PathEscape(e.ID), using, value)
}

// Text returns the element's rendered text.
func (e *Element) Text(ctx context.Context) (string, error) {
	var text string
	err := e.do(ctx, http.MethodGet, "/text", nil, &text)

	return text, err
}

// attributeAtom reads an attribute the way Selenium's getAttribute atom
// does, which php-webdriver runs too: boolean attributes come back as
// "true" or null, and properties such as value take precedence over the
// attribute the page was served with.
const attributeAtom = `var e = arguments[0], name = arguments[1], n = name.toLowerCase();
var bools = ['allowfullscreen', 'allowpaymentrequest', 'allowusermedia', 'async', 'autofocus', 'autoplay', 'checked',
	'compact', 'complete', 'controls', 'declare', 'default', 'defaultchecked', 'defaultselected', 'defer', 'disabled',
	'ended', 'formnovalidate', 'hidden', 'indeterminate', 'iscontenteditable', 'ismap', 'itemscope', 'loop', 'multiple',
	'muted', 'nohref', 'nomodule', 'noresize', 'noshade', 'novalidate', 'nowrap', 'open', 'paused', 'playsinline',
	'pubdate', 'readonly', 'required', 'reversed', 'scoped', 'seamless', 'seeking', 'selected', 'truespeed',
	'typemustmatch', 'willvalidate'];
var attr = function (a) { return e.hasAttribute(a) ? e.getAttribute(a) : null; };
if (n === 'style') { return e.style && typeof e.style !== 'string' ? e.style.cssText : attr(name); }
if ((n === 'selected' || n === 'checked') && (e.tagName === 'OPTION' || (e.tagName === 'INPUT' && /^(checkbox|radio)$/i.test(e.type)))) {
	return (e.selected || e.checked) ? 'true' : null;
}
if ((e.tagName === 'IMG' && n === 'src') || (e.tagName === 'A' && n === 'href')) { var link = attr(n); return link ? e[n] : link; }
if (n === 'spellcheck') {
	var spell = attr(n);
	if (spell !== null && /^(true|false)$/i.test(spell)) { return spell.toLowerCase(); }
	return e.spellcheck + '';
}
var prop = {'class': 'className', 'readonly': 'readOnly'}[name] || name;
if (bools.indexOf(n) !== -1) { return (attr(name) !== null || !!e[prop]) ? 'true' : null; }
var p;
try { p = e[prop]; } catch (x) {}
var value = (p === undefined || p === null || typeof p === 'object' || typeof p === 'function') ? attr(name) : p;
return value === null || value === undefined ? null : String(value);`

// Attribute returns the element's attribute called name, the way Selenium's
// getAttribute reads it: boolean attributes come back as "true", and
// properties such as value and indeterminate are read from the element, so
// an input's value is what was typed into it. ok is false when the element
// has no such attribute.
func (e *Element) Attribute(ctx context.Context, name string) (value string, ok bool, err error) {
	result, err := e.session.ExecuteScript(ctx, attributeAtom, e, name)
	if err != nil {
		return "", false, err
	}
	text, ok := result.(string)

	return text, ok, nil
}

// DOMAttribute returns the attribute called name as the page's HTML has
// it, ignoring properties. ok is false when the element has no such
// attribute.
func (e *Element) DOMAttribute(ctx context.Context, name string) (value string, ok bool, err error) {
	var attribute *string
	if err := e.do(ctx, http.MethodGet, "/attribute/"+url.PathEscape(name), nil, &attribute); err != nil {
		return "", false, err
	}
	if attribute == nil {
		return "", false, nil
	}

	return *attribute, true, nil
}

// Property returns the element's DOM property called name.
func (e *Element) Property(ctx context.Context, name string) (any, error) {
	var property any
	err := e.do(ctx, http.MethodGet, "/property/"+url.PathEscape(name), nil, &property)

	return property, err
}

// TagName returns the element's tag name in lower case.
func (e *Element) TagName(ctx context.Context) (string, error) {
	var name string
	err := e.do(ctx, http.MethodGet, "/name", nil, &name)

	return name, err
}

// IsDisplayed reports whether the element is visible.
func (e *Element) IsDisplayed(ctx context.Context) (bool, error) {
	var displayed bool
	err := e.do(ctx, http.MethodGet, "/displayed", nil, &displayed)

	return displayed, err
}

// IsEnabled reports whether the element is enabled.
func (e *Element) IsEnabled(ctx context.Context) (bool, error) {
	var enabled bool
	err := e.do(ctx, http.MethodGet, "/enabled", nil, &enabled)

	return enabled, err
}

// IsSelected reports whether the checkbox, radio button, or option is
// selected.
func (e *Element) IsSelected(ctx context.Context) (bool, error) {
	var selected bool
	err := e.do(ctx, http.MethodGet, "/selected", nil, &selected)

	return selected, err
}

// Rect returns the element's position and size.
func (e *Element) Rect(ctx context.Context) (Rect, error) {
	var rect Rect
	err := e.do(ctx, http.MethodGet, "/rect", nil, &rect)

	return rect, err
}

// Click clicks the element's center.
func (e *Element) Click(ctx context.Context) error {
	return e.do(ctx, http.MethodPost, "/click", nil, nil)
}

// Clear empties the input or textarea.
func (e *Element) Clear(ctx context.Context) error {
	return e.do(ctx, http.MethodPost, "/clear", nil, nil)
}

// SendKeys types text into the element. Use the [Keys] constants for keys
// such as Enter, and a file's path for a file input.
func (e *Element) SendKeys(ctx context.Context, text string) error {
	return e.do(ctx, http.MethodPost, "/value", map[string]string{"text": text}, nil)
}

// Screenshot returns a PNG of the element.
func (e *Element) Screenshot(ctx context.Context) ([]byte, error) {
	return screenshot(ctx, e.session, "/element/"+url.PathEscape(e.ID)+"/screenshot")
}
