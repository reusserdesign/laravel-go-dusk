package dusk

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// ElementResolver finds the elements a browser's selectors name, as Laravel
// Dusk's ElementResolver does. Selectors are scoped to Prefix ("body" for a
// page, the component's or [Browser.Within] selector's otherwise), may use
// the page's and component's element shortcuts, such as @submit, and fall
// back to [dusk="name"] for an @name without a shortcut.
type ElementResolver struct {
	// Prefix scopes every selector, such as "body" or "body #modal".
	Prefix string
	// Elements are the shortcuts of the current page and component, such as
	// "@submit": "button[type=submit]".
	Elements map[string]string

	session   *webdriver.Session
	attribute string
}

// NewElementResolver returns a resolver for session whose selectors are
// scoped to prefix ("body" when prefix is "") and whose @name selectors
// match the attribute, such as dusk.
func NewElementResolver(session *webdriver.Session, prefix, attribute string) *ElementResolver {
	prefix = strings.TrimSpace(prefix)
	if attribute == "" {
		attribute = "dusk"
	}

	return &ElementResolver{Prefix: prefix, Elements: map[string]string{}, session: session, attribute: attribute}
}

var idSelector = regexp.MustCompile(`^#[\w\-:]+$`)

var duskSelector = regexp.MustCompile(`@([^\s\)]+)`)

// Format returns selector with the element shortcuts replaced and the
// resolver's prefix prepended, as the browser queries it.
func (r *ElementResolver) Format(selector string) string {
	keys := make([]string, 0, len(r.Elements))
	for key := range r.Elements {
		keys = append(keys, key)
	}
	// Longer shortcuts replace first, so @submit-button isn't taken for
	// @submit followed by -button.
	sort.SliceStable(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}

		return keys[i] < keys[j]
	})

	original := selector
	if len(keys) > 0 {
		pairs := make([]string, 0, len(keys)*2)
		for _, key := range keys {
			pairs = append(pairs, key, r.Elements[key])
		}
		selector = replaceInOrder(selector, pairs)
	}
	if strings.HasPrefix(selector, "@") && selector == original {
		selector = duskSelector.ReplaceAllString(selector, `[`+r.attribute+`="$1"]`)
	}

	return strings.TrimSpace(r.Prefix + " " + selector)
}

// replaceInOrder replaces each search string in turn, over the result of the
// previous replacement, as PHP's str_replace does with arrays.
func replaceInOrder(subject string, pairs []string) string {
	for i := 0; i < len(pairs); i += 2 {
		subject = strings.ReplaceAll(subject, pairs[i], pairs[i+1])
	}

	return subject
}

func (r *ElementResolver) findByID(ctx context.Context, selector string) (*webdriver.Element, error, bool) {
	if !idSelector.MatchString(selector) {
		return nil, nil, false
	}
	element, err := r.session.FindElement(ctx, webdriver.ByCSSSelector, "#"+cssEscape(selector[1:]))

	return element, err, true
}

// cssEscape escapes the characters of an ID that CSS gives meaning to, as
// WebDriver's ID strategy does.
func cssEscape(id string) string {
	var b strings.Builder
	for i, c := range id {
		switch {
		case c == ':' || c == '.' || c == '[' || c == ']':
			b.WriteString(`\` + string(c))
		case i == 0 && c >= '0' && c <= '9':
			fmt.Fprintf(&b, `\%x `, c)
		default:
			b.WriteRune(c)
		}
	}

	return b.String()
}

// Find returns the element selector matches, or nil if there is none.
func (r *ElementResolver) Find(ctx context.Context, selector string) *webdriver.Element {
	element, err := r.FindOrFail(ctx, selector)
	if err != nil {
		return nil
	}

	return element
}

// FindOrFail returns the element selector matches.
func (r *ElementResolver) FindOrFail(ctx context.Context, selector string) (*webdriver.Element, error) {
	if element, err, ok := r.findByID(ctx, selector); ok && err == nil {
		return element, nil
	}

	return r.session.FindElement(ctx, webdriver.ByCSSSelector, r.Format(selector))
}

// FirstOrFail returns the element the first of selectors that matches
// finds, or the last selector's error.
func (r *ElementResolver) FirstOrFail(ctx context.Context, selectors ...string) (*webdriver.Element, error) {
	var last error
	for _, selector := range selectors {
		element, err := r.FindOrFail(ctx, selector)
		if err == nil {
			return element, nil
		}
		last = err
	}

	return nil, last
}

// All returns every element selector matches, or none if the query fails.
func (r *ElementResolver) All(ctx context.Context, selector string) []*webdriver.Element {
	elements, err := r.session.FindElements(ctx, webdriver.ByCSSSelector, r.Format(selector))
	if err != nil {
		return nil
	}

	return elements
}

// byID returns the element an #id selector finds, or ok false for any other
// selector or a missing element, so the resolve methods try their fallbacks.
func (r *ElementResolver) byID(ctx context.Context, field string) (*webdriver.Element, bool) {
	element, err, ok := r.findByID(ctx, field)

	return element, ok && err == nil
}

// ResolveForTyping returns the input or textarea called field, or the
// element field selects.
func (r *ElementResolver) ResolveForTyping(ctx context.Context, field string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}

	return r.FirstOrFail(ctx, "input[name='"+field+"']", "textarea[name='"+field+"']", field)
}

// ResolveForSelection returns the select called field, or the element field
// selects.
func (r *ElementResolver) ResolveForSelection(ctx context.Context, field string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}

	return r.FirstOrFail(ctx, "select[name='"+field+"']", field)
}

// ResolveSelectOptions returns the options of the select field whose values
// are among values.
func (r *ElementResolver) ResolveSelectOptions(ctx context.Context, field string, values []string) ([]*webdriver.Element, error) {
	element, err := r.ResolveForSelection(ctx, field)
	if err != nil {
		return nil, err
	}
	options, err := element.FindElements(ctx, webdriver.ByTagName, "option")
	if err != nil {
		return nil, err
	}

	var matching []*webdriver.Element
	for _, option := range options {
		value, _, err := option.Attribute(ctx, "value")
		if err != nil {
			return nil, err
		}
		for _, want := range values {
			if value == want {
				matching = append(matching, option)
				break
			}
		}
	}

	return matching, nil
}

// ResolveForRadioSelection returns the radio button called field with value,
// or the element field selects.
func (r *ElementResolver) ResolveForRadioSelection(ctx context.Context, field, value string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}
	if value == "" {
		return nil, fmt.Errorf("no value was provided for radio button [%s]", field)
	}

	return r.FirstOrFail(ctx, "input[type=radio][name='"+field+"'][value='"+value+"']", field)
}

// ResolveForChecking returns the checkbox called field (with value, unless
// value is ""), or the element field selects.
func (r *ElementResolver) ResolveForChecking(ctx context.Context, field, value string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}
	selector := "input[type=checkbox]"
	if field != "" {
		selector += "[name='" + field + "']"
	}
	if value != "" {
		selector += "[value='" + value + "']"
	}

	return r.FirstOrFail(ctx, selector, field)
}

// ResolveForAttachment returns the file input called field, or the element
// field selects.
func (r *ElementResolver) ResolveForAttachment(ctx context.Context, field string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}

	return r.FirstOrFail(ctx, "input[type=file][name='"+field+"']", field)
}

// ResolveForField returns the input, textarea, select, or button called
// field, or the element field selects.
func (r *ElementResolver) ResolveForField(ctx context.Context, field string) (*webdriver.Element, error) {
	if element, ok := r.byID(ctx, field); ok {
		return element, nil
	}

	return r.FirstOrFail(ctx,
		"input[name='"+field+"']", "textarea[name='"+field+"']",
		"select[name='"+field+"']", "button[name='"+field+"']", field,
	)
}

// ResolveForButtonPress returns the button that button names: by #id, by
// selector, by name, by value, or by its text, exactly then containing.
func (r *ElementResolver) ResolveForButtonPress(ctx context.Context, button string) (*webdriver.Element, error) {
	finders := []func(context.Context, string) *webdriver.Element{
		func(ctx context.Context, button string) *webdriver.Element {
			element, _ := r.byID(ctx, button)
			return element
		},
		r.Find,
		r.findButtonByName,
		r.findButtonByValue,
		r.findButtonByText,
	}
	for _, find := range finders {
		if element := find(ctx, button); element != nil {
			return element, nil
		}
	}

	return nil, fmt.Errorf("unable to locate button [%s]", button)
}

func (r *ElementResolver) findButtonByName(ctx context.Context, button string) *webdriver.Element {
	for _, selector := range []string{
		"input[type=submit][name='" + button + "']",
		"input[type=button][value='" + button + "']",
		"button[name='" + button + "']",
	} {
		if element := r.Find(ctx, selector); element != nil {
			return element
		}
	}

	return nil
}

func (r *ElementResolver) findButtonByValue(ctx context.Context, button string) *webdriver.Element {
	for _, element := range r.All(ctx, "input[type=submit]") {
		if value, _, _ := element.Attribute(ctx, "value"); value == button {
			return element
		}
	}

	return nil
}

func (r *ElementResolver) findButtonByText(ctx context.Context, button string) *webdriver.Element {
	buttons := r.All(ctx, "button")
	texts := make([]string, len(buttons))
	for i, element := range buttons {
		texts[i], _ = element.Text(ctx)
		if strings.TrimSpace(texts[i]) == button {
			return element
		}
	}
	for i, element := range buttons {
		if strings.Contains(texts[i], button) {
			return element
		}
	}

	return nil
}

// errNoSuchElement reports a selector that matched nothing.
func errNoSuchElement(selector string) error {
	return &webdriver.Error{Code: webdriver.CodeNoSuchElement, Message: "Unable to locate element with selector [" + selector + "]."}
}
