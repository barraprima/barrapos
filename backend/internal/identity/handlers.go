package identity

import (
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// CookieName holds the portal session token (HTTP-only).
const CookieName = "bp_session"

// CookieSettings control the session cookie. The portal and API share a
// registrable domain (app.<domain>, api.<domain>), so SameSite=Lax works.
type CookieSettings struct {
	Domain string
	Secure bool
}

// RegisterAuth adds sign-in routes (no session needed).
func (s *Service) RegisterAuth(g *echo.Group, cookie CookieSettings) {
	g.POST("/otp", func(c echo.Context) error {
		var in struct {
			Phone string `json:"phone"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.RequestOTP(c.Request().Context(), in.Phone); err != nil {
			return err
		}
		return c.JSON(http.StatusAccepted, map[string]string{"status": "sent"})
	})
	g.POST("/verify", func(c echo.Context) error {
		var in struct {
			Phone string `json:"phone"`
			Code  string `json:"code"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		sess, err := s.VerifyOTP(c.Request().Context(), in.Phone, strings.TrimSpace(in.Code))
		if err != nil {
			return err
		}
		return withCookie(c, cookie, sess, http.StatusOK)
	})
	g.POST("/signup", func(c echo.Context) error {
		var in SignUp
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		sess, err := s.SignUpOwner(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return withCookie(c, cookie, sess, http.StatusCreated)
	})
	g.POST("/login", func(c echo.Context) error {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		sess, err := s.LoginPassword(c.Request().Context(), in.Email, in.Password)
		if err != nil {
			return err
		}
		return withCookie(c, cookie, sess, http.StatusOK)
	})
	g.POST("/logout", func(c echo.Context) error {
		if t := SessionToken(c.Request()); t != "" {
			_ = s.SignOut(c.Request().Context(), t)
		}
		c.SetCookie(&http.Cookie{Name: CookieName, Value: "", Path: "/", Domain: cookie.Domain,
			Expires: time.Unix(0, 0), MaxAge: -1, HttpOnly: true, Secure: cookie.Secure, SameSite: http.SameSiteLaxMode})
		return c.NoContent(http.StatusNoContent)
	})
}

func withCookie(c echo.Context, cookie CookieSettings, sess Session, status int) error {
	c.SetCookie(&http.Cookie{
		Name: CookieName, Value: sess.Token, Path: "/", Domain: cookie.Domain,
		Expires: sess.ExpiresAt, HttpOnly: true, Secure: cookie.Secure, SameSite: http.SameSiteLaxMode,
	})
	return c.JSON(status, sess)
}

// RegisterPortal adds routes that need a session but no business scope.
func (s *Service) RegisterPortal(g *echo.Group) {
	g.GET("/me", func(c echo.Context) error {
		u, _ := access.UserFrom(c.Request().Context())
		ms, err := s.Memberships(c.Request().Context(), u.ID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"user_id": u.ID, "phone": u.Phone, "email": u.Email, "name": u.Name, "memberships": ms})
	})
	g.POST("/password", func(c echo.Context) error {
		u, _ := access.UserFrom(c.Request().Context())
		var in struct {
			Current string `json:"current_password"`
			New     string `json:"new_password"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.ChangePassword(c.Request().Context(), u.ID, in.Current, in.New, SessionToken(c.Request())); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
}

// RegisterBusiness adds routes scoped to one business.
func (s *Service) RegisterBusiness(g *echo.Group, scopes ScopeValidator) {
	g.GET("/members", func(c echo.Context) error {
		ms, err := s.Members(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"members": ms})
	})
	g.POST("/members", func(c echo.Context) error {
		var in NewMember
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		m, err := s.AddMember(c.Request().Context(), scopes, in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, m)
	})
	g.PATCH("/members/:id", func(c echo.Context) error {
		var in MemberUpdate
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.UpdateMember(c.Request().Context(), scopes, c.Param("id"), in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
}

// SessionMiddleware requires a valid session (cookie or Bearer token).
func (s *Service) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		u, err := s.Authenticate(c.Request().Context(), SessionToken(c.Request()))
		if err != nil {
			return err
		}
		c.SetRequest(c.Request().WithContext(access.WithUser(c.Request().Context(), u)))
		return next(c)
	}
}

// ScopeMiddleware resolves the caller's scope for :business_id.
func (s *Service) ScopeMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		u, ok := access.UserFrom(ctx)
		if !ok {
			return httpx.ErrUnauthorized
		}
		sc, err := s.ResolveScope(ctx, u.ID, c.Param("business_id"))
		if err != nil {
			return err
		}
		c.SetRequest(c.Request().WithContext(access.WithScope(ctx, sc)))
		return next(c)
	}
}

// SessionToken reads the session from the cookie or an Authorization header.
func SessionToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[len("Bearer "):])
	}
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value
	}
	return ""
}
