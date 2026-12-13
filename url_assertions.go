package dusk

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// wildcard returns a pattern that matches text exactly, with * matching
// anything.
func wildcard(text string) *regexp.Regexp {
	return regexp.MustCompile(`^` + strings.ReplaceAll(regexp.QuoteMeta(text), `\*`, `.*`) + `$`)
}

// AssertURLIs asserts the page's URL, without its query string and
// fragment, is url. A * in url matches anything.
func (b *Browser) AssertURLIs(url string) *Browser {
	b.t.Helper()
	current := b.currentURL()
	actual := current.Scheme + "://" + current.Host + current.Path

	return b.assert(wildcard(url).MatchString(actual), "Actual URL [%s] does not equal expected URL [%s].", current.String(), url)
}

// AssertSchemeIs asserts the page's scheme is scheme, where * matches
// anything.
func (b *Browser) AssertSchemeIs(scheme string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Scheme

	return b.assert(wildcard(scheme).MatchString(actual), "Actual scheme [%s] does not equal expected scheme [%s].", actual, scheme)
}

// AssertSchemeIsNot asserts the page's scheme isn't scheme.
func (b *Browser) AssertSchemeIsNot(scheme string) *Browser {
	b.t.Helper()

	return b.assert(b.currentURL().Scheme != scheme, "Scheme [%s] should not equal the actual value.", scheme)
}

// AssertHostIs asserts the page's host is host, where * matches anything.
func (b *Browser) AssertHostIs(host string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Hostname()

	return b.assert(wildcard(host).MatchString(actual), "Actual host [%s] does not equal expected host [%s].", actual, host)
}

// AssertHostIsNot asserts the page's host isn't host.
func (b *Browser) AssertHostIsNot(host string) *Browser {
	b.t.Helper()

	return b.assert(b.currentURL().Hostname() != host, "Host [%s] should not equal the actual value.", host)
}

// AssertPortIs asserts the page's port is port, where * matches anything.
func (b *Browser) AssertPortIs(port string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Port()

	return b.assert(wildcard(port).MatchString(actual), "Actual port [%s] does not equal expected port [%s].", actual, port)
}

// AssertPortIsNot asserts the page's port isn't port.
func (b *Browser) AssertPortIsNot(port string) *Browser {
	b.t.Helper()

	return b.assert(b.currentURL().Port() != port, "Port [%s] should not equal the actual value.", port)
}

// AssertPathBeginsWith asserts the page's path begins with path.
func (b *Browser) AssertPathBeginsWith(path string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Path

	return b.assert(strings.HasPrefix(actual, path), "Actual path [%s] does not begin with expected path [%s].", actual, path)
}

// AssertPathEndsWith asserts the page's path ends with path.
func (b *Browser) AssertPathEndsWith(path string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Path

	return b.assert(strings.HasSuffix(actual, path), "Actual path [%s] does not end with expected path [%s].", actual, path)
}

// AssertPathContains asserts the page's path contains path.
func (b *Browser) AssertPathContains(path string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Path

	return b.assert(strings.Contains(actual, path), "Actual path [%s] does not contain the expected string [%s].", actual, path)
}

// AssertPathIs asserts the page's path is path, where * matches anything.
func (b *Browser) AssertPathIs(path string) *Browser {
	b.t.Helper()
	actual := b.currentURL().Path

	return b.assert(wildcard(path).MatchString(actual), "Actual path [%s] does not equal expected path [%s].", actual, path)
}

// AssertPathIsNot asserts the page's path isn't path.
func (b *Browser) AssertPathIsNot(path string) *Browser {
	b.t.Helper()

	return b.assert(b.currentURL().Path != path, "Path [%s] should not equal the actual value.", path)
}

// AssertRouteIs asserts the page's path is the named route's with params.
func (b *Browser) AssertRouteIs(name string, params ...any) *Browser {
	b.t.Helper()

	return b.AssertPathIs(b.routePath(name, params...))
}

// routePath returns the path of the named route's URL.
func (b *Browser) routePath(name string, params ...any) string {
	b.t.Helper()
	parsed, err := url.Parse(b.route(name, params...))
	b.check(err)

	return parsed.Path
}

// AssertQueryStringHas asserts the page's query string has the parameter
// name, with value if given. A []string value asserts the values of a list
// parameter, such as tags[]=a&tags[]=b.
func (b *Browser) AssertQueryStringHas(name string, value ...any) *Browser {
	b.t.Helper()
	current := b.currentURL()
	b.assert(current.RawQuery != "", "Did not see expected query string in [%s].", current.String())
	query := current.Query()
	values, found := query[name]
	if !found {
		values, found = query[name+"[]"]
	}
	b.assert(found, "Did not see expected query string parameter [%s] in [%s].", name, current.String())
	if len(value) == 0 {
		return b
	}

	switch want := value[0].(type) {
	case []string:
		return b.assert(slices.Equal(values, want), "Query string parameter [%s] had value [%s], but expected [%s].",
			name, strings.Join(values, ","), strings.Join(want, ","))
	default:
		actual := values[len(values)-1]
		expected := quote(want)
		if s, ok := want.(string); ok {
			expected = s
		}

		return b.assert(actual == expected, "Query string parameter [%s] had value [%s], but expected [%s].", name, actual, expected)
	}
}

// AssertQueryStringMissing asserts the page's query string has no parameter
// name.
func (b *Browser) AssertQueryStringMissing(name string) *Browser {
	b.t.Helper()
	current := b.currentURL()
	query := current.Query()
	_, found := query[name]
	if !found {
		_, found = query[name+"[]"]
	}

	return b.assert(!found, "Found unexpected query string parameter [%s] in [%s].", name, current.String())
}

// fragment returns the page's fragment, as JavaScript sees it.
func (b *Browser) fragment() string {
	b.t.Helper()
	href, _ := b.script("return window.location.href;").(string)
	parsed, err := url.Parse(href)
	b.check(err)

	return parsed.Fragment
}

// AssertFragmentIs asserts the page's fragment is fragment, where *
// matches anything.
func (b *Browser) AssertFragmentIs(fragment string) *Browser {
	b.t.Helper()
	actual := b.fragment()

	return b.assert(wildcard(fragment).MatchString(actual), "Actual fragment [%s] does not equal expected fragment [%s].", actual, fragment)
}

// AssertFragmentBeginsWith asserts the page's fragment begins with fragment.
func (b *Browser) AssertFragmentBeginsWith(fragment string) *Browser {
	b.t.Helper()
	actual := b.fragment()

	return b.assert(strings.HasPrefix(actual, fragment), "Actual fragment [%s] does not begin with expected fragment [%s].", actual, fragment)
}

// AssertFragmentIsNot asserts the page's fragment isn't fragment.
func (b *Browser) AssertFragmentIsNot(fragment string) *Browser {
	b.t.Helper()

	return b.assert(b.fragment() != fragment, "Fragment [%s] should not equal the actual value.", fragment)
}
