package dusk

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Config configures the routes [Register] adds.
type Config[U auth.Authenticatable] struct {
	// Path is where the routes go: DUSK_PATH, or _dusk.
	Path string
	// Domain is the domain the routes answer on: DUSK_DOMAIN, or any.
	Domain string
	// Middleware runs on the routes besides the web group's.
	Middleware []web.Middleware
	// Environments are the environments that get the routes, as
	// Dusk::register's environments option names them. Empty means every
	// environment except production.
	Environments []string
	// Users finds the users the login route logs in. Nil means the
	// application's own model users, auth.ModelUsers.
	Users auth.Users[U]
}

type pkg[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
}

// Register returns the package that adds Dusk's commands to an application,
// and, outside production, the routes that log users of type U in and out
// for [Browser.LoginAs]. Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{dusk.Register[models.User]()},
//
// The routes, in the web group under Config.Path, are Laravel Dusk's:
//
//	GET /_dusk/login/{userId}/{guard?}  dusk.login
//	GET /_dusk/logout/{guard?}          dusk.logout
//	GET /_dusk/user/{guard?}            dusk.user
//
// Laravel for Go has one session guard, for U, so the guard segment is
// accepted and ignored.
func Register[U auth.Authenticatable](configure ...func(cfg *Config[U])) laravel.Package {
	return &pkg[U]{configure: configure}
}

func (p *pkg[U]) Register(app *laravel.Registrar) error {
	cfg := Config[U]{
		Path:   app.Env().String("DUSK_PATH", "_dusk"),
		Domain: app.Env().String("DUSK_DOMAIN", ""),
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	cfg.Path = strings.Trim(cmp.Or(cfg.Path, "_dusk"), "/")
	if cfg.Users == nil {
		cfg.Users = auth.ModelUsers[U]{}
	}

	app.Commands(Commands()...)

	env := string(app.Config().App.Env)
	if len(cfg.Environments) > 0 && !slices.Contains(cfg.Environments, env) ||
		len(cfg.Environments) == 0 && env == string(config.Production) {
		return nil
	}

	app.Web(func(route *routing.Router, _ *config.Config) {
		routes(route, cfg)
	})

	return nil
}

// routes adds the login routes to route.
func routes[U auth.Authenticatable](route *routing.Router, cfg Config[U]) {
	route = route.Prefix("/" + cfg.Path)
	if cfg.Domain != "" {
		route = route.Domain(cfg.Domain)
	}
	if len(cfg.Middleware) > 0 {
		route = route.Middleware(cfg.Middleware...)
	}

	route.Get("/login/{userId}/{guard?}", login(cfg.Users)).Name("dusk.login")
	route.Get("/logout/{guard?}", logout).Name("dusk.logout")
	route.Get("/user/{guard?}", currentUser[U]).Name("dusk.user")
}

// login logs in the user whose ID, or email address, the route names.
func login[U auth.Authenticatable](users auth.Users[U]) web.Handler {
	return func(r *web.Request) *web.Response {
		id := r.PathValue("userId")
		var user *U
		var err error
		if strings.Contains(id, "@") {
			user, err = users.FindForLogin(r, id)
		} else {
			user, err = users.Find(r, id)
		}
		if err != nil {
			return web.Fail(err)
		}
		if user == nil {
			return web.Abortf(http.StatusNotFound, "There's no user [%s] to log in.", id)
		}
		if err := auth.Login(r, user, false); err != nil {
			return web.Fail(err)
		}

		return web.Text("")
	}
}

// logout logs the user out.
func logout(r *web.Request) *web.Response {
	if !auth.Check(r) {
		return web.Text("")
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.Text("")
}

// currentUser returns the logged-in user's ID and type, or [] for a guest,
// as Laravel Dusk's user route does.
func currentUser[U auth.Authenticatable](r *web.Request) *web.Response {
	if !auth.Check(r) {
		return web.JSON([]any{})
	}
	user := auth.User[U](r)
	if user == nil {
		return web.Fail(errors.New("dusk: the logged-in user couldn't be loaded"))
	}

	return web.JSON(userInfo{ID: (*user).AuthIdentifier(), ClassName: className(user)})
}
