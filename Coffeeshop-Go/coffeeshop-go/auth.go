package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"sync"
	"time"
)

// Session is what the server remembers about a visitor. Guests (not logged
// in) get one too, because their cart (Ordered) and CSRF token live here.
type Session struct {
	Token    string
	UserID   int
	Username string
	Role     string // admin, staff, customer, guest
	CSRF     string
	Expires  time.Time
	Ordered  map[int]bool
}

func (s Session) LoggedIn() bool  { return s.UserID > 0 }
func (s Session) IsAdmin() bool   { return s.Role == "admin" }
func (s Session) CanManage() bool { return s.Role == "admin" || s.Role == "staff" }

const (
	cookieName       = "session_id"
	maxGuestSessions = 5000
	maxOrdered       = 200
)

var (
	sessions   = map[string]Session{}
	sessionsMu sync.Mutex

	sessionTTL = 30 * time.Minute

	// Set SECURE_COOKIES=1 when the site runs behind HTTPS.
	secureCookies = os.Getenv("SECURE_COOKIES") == "1"
)

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// storeSession saves s under a brand-new token and sets the cookie.
func storeSession(w http.ResponseWriter, s Session) Session {
	s.Token = newToken()
	s.CSRF = newToken()
	s.Expires = time.Now().Add(sessionTTL)
	if s.Ordered == nil {
		s.Ordered = map[int]bool{}
	}
	sessionsMu.Lock()
	sessions[s.Token] = s
	sessionsMu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    s.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	return s
}

// startSession is used at login: the old token (if any) is destroyed and a
// new one is issued, which prevents session fixation.
func startSession(w http.ResponseWriter, r *http.Request, s Session) Session {
	if c, err := r.Cookie(cookieName); err == nil {
		sessionsMu.Lock()
		delete(sessions, c.Value)
		sessionsMu.Unlock()
	}
	return storeSession(w, s)
}

// loginSession keeps what a guest already ordered when they log in.
func loginSession(w http.ResponseWriter, r *http.Request, s Session) Session {
	if old, ok := currentSession(r); ok && !old.LoggedIn() {
		s.Ordered = old.Ordered
	}
	return startSession(w, r, s)
}

// guestSession creates an anonymous session. The number of guest sessions is
// capped so that anonymous visitors cannot fill the server memory.
func guestSession(w http.ResponseWriter) Session {
	sessionsMu.Lock()
	guests := 0
	for _, s := range sessions {
		if !s.LoggedIn() {
			guests++
		}
	}
	sessionsMu.Unlock()
	if guests >= maxGuestSessions {
		return Session{Role: "guest"}
	}
	return storeSession(w, Session{Role: "guest"})
}

// currentSession returns a copy of the session and pushes its idle deadline.
func currentSession(r *http.Request) (Session, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return Session{}, false
	}
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	s, ok := sessions[c.Value]
	if !ok {
		return Session{}, false
	}
	now := time.Now()
	if now.After(s.Expires) {
		delete(sessions, c.Value)
		return Session{}, false
	}
	s.Expires = now.Add(sessionTTL)
	sessions[c.Value] = s
	out := s
	out.Ordered = make(map[int]bool, len(s.Ordered))
	for k, v := range s.Ordered {
		out.Ordered[k] = v
	}
	return out, true
}

func addOrdered(token string, productID int) {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	s, ok := sessions[token]
	if !ok || len(s.Ordered) >= maxOrdered {
		return
	}
	s.Ordered[productID] = true
}

func endSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		sessionsMu.Lock()
		delete(sessions, c.Value)
		sessionsMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureCookies})
}

func cleanupSessions() {
	for range time.Tick(time.Minute) {
		now := time.Now()
		sessionsMu.Lock()
		for token, s := range sessions {
			if now.After(s.Expires) {
				delete(sessions, token)
			}
		}
		sessionsMu.Unlock()
		loginLimiter.sweep()
		registerLimiter.sweep()
	}
}

// csrfOK: reading is always fine; anything that changes data must carry the
// session's secret token, in a header (API) or a hidden form field (HTML).
func csrfOK(r *http.Request, s Session) bool {
	if safeMethod(r.Method) {
		return true
	}
	if s.CSRF == "" {
		return false
	}
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		token = r.PostFormValue("csrf")
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.CSRF)) == 1
}

// ---------- Middleware ----------

type protectedHandler func(w http.ResponseWriter, r *http.Request, s Session)

// withSession is for pages that guests may use (the menu, ordering).
func withSession(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := currentSession(r)
		if !ok {
			if !safeMethod(r.Method) {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			s = guestSession(w)
		}
		if !csrfOK(r, s) {
			http.Error(w, "403 - Invalid or missing CSRF token.", http.StatusForbidden)
			return
		}
		next(w, r, s)
	}
}

func requireLogin(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := currentSession(r)
		if !ok || !s.LoggedIn() {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !csrfOK(r, s) {
			http.Error(w, "403 - Invalid or missing CSRF token.", http.StatusForbidden)
			return
		}
		next(w, r, s)
	}
}

func requireRole(allowed func(Session) bool, msg string, next protectedHandler) http.HandlerFunc {
	return requireLogin(func(w http.ResponseWriter, r *http.Request, s Session) {
		if !allowed(s) {
			http.Error(w, "403 - "+msg, http.StatusForbidden)
			return
		}
		next(w, r, s)
	})
}

func requireStaff(next protectedHandler) http.HandlerFunc {
	return requireRole(Session.CanManage, "Access denied. This page is for staff and admins only.", next)
}

func requireAdmin(next protectedHandler) http.HandlerFunc {
	return requireRole(Session.IsAdmin, "Access denied. This page is for admins only.", next)
}
