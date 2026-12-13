package dusk

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"

	"go.laravel.com/auth"
)

// loginPath returns the path of one of the routes [Register] adds, such as
// login/5, for the application the test serves or, testing a URL, under
// DUSK_PATH.
func (b *Browser) loginPath(route string, params ...any) string {
	b.t.Helper()
	if b.d.client != nil {
		return b.d.client.Route("dusk."+route, params...)
	}

	path := "/" + strings.Trim(cmp.Or(os.Getenv("DUSK_PATH"), "_dusk"), "/") + "/" + route
	for i := 1; i < len(params); i += 2 {
		path += "/" + url.PathEscape(fmt.Sprint(params[i]))
	}

	return path
}

// identifier returns the ID [Browser.LoginAs] logs in: a user's
// AuthIdentifier, or the ID or email address itself.
func identifier(user any) string {
	switch user := user.(type) {
	case auth.Authenticatable:
		return user.AuthIdentifier()
	case string:
		return user
	}

	value := reflect.ValueOf(user)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		if authenticatable, ok := value.Elem().Interface().(auth.Authenticatable); ok {
			return authenticatable.AuthIdentifier()
		}
	}

	return fmt.Sprint(user)
}

// Login logs in the user [Dusk.User] returns.
func (b *Browser) Login() *Browser {
	b.t.Helper()
	if b.d.User == nil {
		b.fail("dusk: the user resolver has not been set: set Dusk.User")
	}

	return b.LoginAs(b.d.User())
}

// LoginAs logs in user, a user model, its ID, or its email address, through
// the route [Register] adds.
func (b *Browser) LoginAs(user any) *Browser {
	b.t.Helper()

	return b.Visit(strings.TrimRight(b.loginPath("login", "userId", identifier(user)), "/"))
}

// Logout logs the user out through the route [Register] adds.
func (b *Browser) Logout() *Browser {
	b.t.Helper()

	return b.Visit(strings.TrimRight(b.loginPath("logout"), "/"))
}

// userInfo is what the user route returns: the user's ID and type, or
// nothing for a guest.
type userInfo struct {
	ID        string `json:"id"`
	ClassName string `json:"className"`
}

var tags = regexp.MustCompile(`<[^>]*>`)

// currentUserInfo opens the user route and returns what it says.
func (b *Browser) currentUserInfo() *userInfo {
	b.t.Helper()
	b.Visit(b.loginPath("user"))
	source, err := b.Driver.PageSource(b.ctx)
	b.check(err)
	text := strings.TrimSpace(tags.ReplaceAllString(source, ""))
	if text == "" || text == "[]" || text == "{}" || text == "null" {
		return nil
	}
	var info userInfo
	if err := json.Unmarshal([]byte(text), &info); err != nil {
		b.fail("dusk: the user route returned %q, not the user: register dusk.Register in the application", text)
	}

	return &info
}

// returnTo opens url again after an assertion that visited the user route.
func (b *Browser) returnTo(url string) *Browser {
	b.t.Helper()
	b.check(b.Driver.Navigate(b.ctx, url))

	return b
}

// AssertAuthenticated asserts a user is logged in.
func (b *Browser) AssertAuthenticated() *Browser {
	b.t.Helper()
	current, err := b.Driver.CurrentURL(b.ctx)
	b.check(err)
	b.assert(b.currentUserInfo() != nil, "The user is not authenticated.")

	return b.returnTo(current)
}

// AssertGuest asserts no user is logged in.
func (b *Browser) AssertGuest() *Browser {
	b.t.Helper()
	current, err := b.Driver.CurrentURL(b.ctx)
	b.check(err)
	b.assert(b.currentUserInfo() == nil, "The user is unexpectedly authenticated.")

	return b.returnTo(current)
}

// AssertAuthenticatedAs asserts user is the logged-in user: the same type
// with the same AuthIdentifier.
func (b *Browser) AssertAuthenticatedAs(user auth.Authenticatable) *Browser {
	b.t.Helper()
	current, err := b.Driver.CurrentURL(b.ctx)
	b.check(err)
	expected := userInfo{ID: user.AuthIdentifier(), ClassName: className(user)}
	actual := b.currentUserInfo()
	b.assert(actual != nil && *actual == expected, "The currently authenticated user is not who was expected: expected %s, got %s.", quote(expected), quote(actual))

	return b.returnTo(current)
}

// className returns the name of a user's type, as the user route reports
// it, such as models.User.
func className(user any) string {
	t := reflect.TypeOf(user)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.String()
}
