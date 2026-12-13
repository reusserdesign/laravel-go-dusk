package dusk

// Page is a page of the application, as Laravel Dusk's Page class describes
// one: its URL, and optionally how to check the browser is on it and
// shortcuts for its selectors. Visit a page with [Browser.VisitPage]:
//
//	type Login struct{ pages.Page }
//
//	func (Login) URL() string { return "/login" }
//
//	func (p Login) Assert(b *dusk.Browser) { b.AssertPathIs(p.URL()) }
//
//	func (Login) Elements() map[string]string {
//		return map[string]string{"@email": "input[name=email]"}
//	}
//
// A page's own actions are functions or methods that take the browser:
//
//	func (Login) SignIn(b *dusk.Browser, email, password string) {
//		b.Type("@email", email).Type("password", password).Press("Log in")
//	}
type Page interface {
	// URL returns the page's path, or its full URL.
	URL() string
}

// PageAssertion is a [Page] or [Component] that checks the browser is on it
// when the browser arrives.
type PageAssertion interface {
	Assert(b *Browser)
}

// PageElements is a [Page] or [Component] with shortcuts for its selectors,
// such as "@submit": "button[type=submit]".
type PageElements interface {
	Elements() map[string]string
}

// SiteElements is a [Page] with shortcuts every page of the site shares,
// as Laravel Dusk's static siteElements gives them. The page dusk:install
// writes has them, for the application's pages to embed.
type SiteElements interface {
	SiteElements() map[string]string
}

// Component is a part of a page that appears on many, such as a date
// picker, as Laravel Dusk's Component class describes one: its root
// selector, and optionally an Assert method and Elements shortcuts. Scope a
// browser to one with [Browser.WithinComponent] or [Browser.Component].
type Component interface {
	// Selector returns the component's root selector.
	Selector() string
}

func elementsOf(v any) map[string]string {
	if e, ok := v.(PageElements); ok {
		return e.Elements()
	}

	return nil
}
