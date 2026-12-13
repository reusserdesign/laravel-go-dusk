package dusk

import (
	"cmp"
	"os"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/crypt"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// Cookie returns the decrypted value of the cookie called name, or "" if
// there is none. Cookies are decrypted with the application's key: the
// served application's, or else APP_KEY's.
func (b *Browser) Cookie(name string) string {
	b.t.Helper()
	value, ok := b.cookie(name, true)
	if !ok {
		return ""
	}

	return value
}

// PlainCookie returns the value of the unencrypted cookie called name, or ""
// if there is none.
func (b *Browser) PlainCookie(name string) string {
	b.t.Helper()
	value, _ := b.cookie(name, false)

	return value
}

// cookie returns the cookie's value, decrypted when decrypt is true, and
// whether there is such a cookie.
func (b *Browser) cookie(name string, decrypt bool) (string, bool) {
	b.t.Helper()
	found, err := b.Driver.Cookie(b.ctx, name)
	if webdriver.IsCode(err, webdriver.CodeNoSuchCookie) {
		return "", false
	}
	b.check(err)

	value := cookie.Unescape(found.Value)
	if !decrypt {
		return value, true
	}
	decrypted, ok := cookie.Decrypt(b.encrypter(), name, value)
	if !ok {
		b.fail("dusk: the cookie [%s] couldn't be decrypted with the application's key", name)
	}

	return decrypted, true
}

// encrypter returns the application's encrypter.
func (b *Browser) encrypter() *crypt.Encrypter {
	b.t.Helper()
	if b.d.client != nil {
		encrypter, err := crypt.From(b.d.client.Context())
		b.check(err)

		return encrypter
	}

	cipher, err := crypt.ParseCipher(cmp.Or(os.Getenv("APP_CIPHER"), "AES-256-CBC"))
	b.check(err)
	encrypter, err := crypt.New(os.Getenv("APP_KEY"), cipher)
	if err != nil {
		b.fail("dusk: encrypted cookies need the application's key in APP_KEY: %v", err)
	}

	return encrypter
}

// AddCookie sets the cookie called name to value, encrypted with the
// application's key as Laravel's EncryptCookies middleware expects, expiring
// at expiry if given.
func (b *Browser) AddCookie(name, value string, expiry ...time.Time) *Browser {
	b.t.Helper()

	return b.SetCookie(webdriver.Cookie{Name: name, Value: value, Expiry: expires(expiry)}, true)
}

// AddPlainCookie sets the cookie called name to value unencrypted.
func (b *Browser) AddPlainCookie(name, value string, expiry ...time.Time) *Browser {
	b.t.Helper()

	return b.SetCookie(webdriver.Cookie{Name: name, Value: value, Expiry: expires(expiry)}, false)
}

func expires(expiry []time.Time) int64 {
	if len(expiry) == 0 || expiry[0].IsZero() {
		return 0
	}

	return expiry[0].Unix()
}

// SetCookie sets c, with options such as its path and domain, encrypting
// its value first when encrypt is true.
func (b *Browser) SetCookie(c webdriver.Cookie, encrypt bool) *Browser {
	b.t.Helper()
	if encrypt {
		c.Value = cookie.Escape(cookie.Encrypt(b.encrypter(), c.Name, c.Value))
	}
	b.check(b.Driver.AddCookie(b.ctx, c))

	return b
}

// DeleteCookie deletes the cookie called name.
func (b *Browser) DeleteCookie(name string) *Browser {
	b.t.Helper()
	b.check(b.Driver.DeleteCookie(b.ctx, name))

	return b
}

// Script runs each script in the page and returns their results.
func (b *Browser) Script(scripts ...string) []any {
	b.t.Helper()
	results := make([]any, len(scripts))
	for i, script := range scripts {
		results[i] = b.script(script)
	}

	return results
}
