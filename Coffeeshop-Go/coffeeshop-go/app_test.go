package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func ok200(w http.ResponseWriter, r *http.Request, s Session) { w.WriteHeader(200) }

func login(t *testing.T, role string) (Session, *http.Cookie) {
	rec := httptest.NewRecorder()
	s := startSession(rec, httptest.NewRequest("GET", "/", nil), Session{UserID: 1, Username: "u", Role: role})
	return s, rec.Result().Cookies()[0]
}

func do(h http.Handler, method, path, body string, c *http.Cookie, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if c != nil {
		req.AddCookie(c)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTemplatesRender(t *testing.T) {
	prods := []Product{{ID: 1, Name: "<b>Latte</b>", Price: 20000, URLImage: "https://x.test/a.jpg", Category: "Coffee"}}
	render := func(s Session) string {
		var b bytes.Buffer
		if err := tpl.ExecuteTemplate(&b, "index.html", IndexPage{User: s, Products: prods}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	guest := render(Session{Role: "guest", CSRF: "tok", Ordered: map[int]bool{}})
	if !strings.Contains(guest, `action="/order"`) || strings.Contains(guest, "<s>") || strings.Contains(guest, "<b>Latte") {
		t.Error("guest page wrong")
	}
	if !strings.Contains(render(Session{Role: "guest", CSRF: "tok", Ordered: map[int]bool{1: true}}), "Ordered") {
		t.Error("ordered state missing")
	}
	cust := render(Session{UserID: 2, Username: "c", Role: "customer", CSRF: "tok"})
	if !strings.Contains(cust, "<s>20000</s>") || !strings.Contains(cust, "18000") {
		t.Error("customer discount missing")
	}
	staff := render(Session{UserID: 3, Username: "s", Role: "staff", CSRF: "tok"})
	if !strings.Contains(staff, "/edit?id=1") || strings.Contains(staff, `action="/delete"`) || strings.Contains(staff, `action="/order"`) {
		t.Error("staff page wrong")
	}
	admin := render(Session{UserID: 4, Username: "a", Role: "admin", CSRF: "tok"})
	if !strings.Contains(admin, `action="/delete"`) || !strings.Contains(admin, "/users") {
		t.Error("admin page wrong")
	}
	if !strings.Contains(render(Session{Role: "guest"}), "Busy") {
		t.Error("cap fallback missing")
	}
	for _, n := range []string{"login.html", "register.html"} {
		var b bytes.Buffer
		if err := tpl.ExecuteTemplate(&b, n, struct {
			Error    string
			Success  bool
			Username string
		}{"e", true, "u"}); err != nil {
			t.Fatal(n, err)
		}
	}
	for _, p := range []any{
		FormPage{User: admin2(), Edit: true, Categories: []Category{{1, "Coffee"}}, Product: ProductForm{ID: 1, CategoryID: 1}},
		FormPage{User: admin2(), Categories: []Category{{1, "Coffee"}}},
	} {
		var b bytes.Buffer
		if err := tpl.ExecuteTemplate(&b, "product_form.html", p); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := tpl.ExecuteTemplate(&b, "users.html", UsersPage{User: admin2(), Users: []UserRow{{1, "a", "admin"}, {2, "b", "customer"}}}); err != nil {
		t.Fatal(err)
	}
	if err := tpl.ExecuteTemplate(&b, "api.html", APIPage{User: admin2()}); err != nil {
		t.Fatal(err)
	}
}

func admin2() Session { return Session{UserID: 1, Username: "a", Role: "admin", CSRF: "tok"} }

func TestWebGuards(t *testing.T) {
	staffH := requireStaff(ok200)
	adminH := requireAdmin(ok200)
	if r := do(staffH, "GET", "/create", "", nil, nil); r.Code != 303 || r.Header().Get("Location") != "/login" {
		t.Errorf("anon: %d", r.Code)
	}
	cs, cc := login(t, "customer")
	if r := do(staffH, "GET", "/create", "", cc, nil); r.Code != 403 {
		t.Errorf("customer GET: %d", r.Code)
	}
	ss, sc := login(t, "staff")
	if r := do(staffH, "GET", "/create", "", sc, nil); r.Code != 200 {
		t.Errorf("staff GET: %d", r.Code)
	}
	if r := do(adminH, "POST", "/delete", "id=1&csrf="+ss.CSRF, sc, nil); r.Code != 403 {
		t.Errorf("staff delete: %d", r.Code)
	}
	as, ac := login(t, "admin")
	if r := do(adminH, "POST", "/delete", "id=1", ac, nil); r.Code != 403 {
		t.Errorf("no csrf: %d", r.Code)
	}
	if r := do(adminH, "POST", "/delete", "id=1&csrf=wrong", ac, nil); r.Code != 403 {
		t.Errorf("bad csrf: %d", r.Code)
	}
	if r := do(adminH, "POST", "/delete", "id=1&csrf="+as.CSRF, ac, nil); r.Code != 200 {
		t.Errorf("good csrf: %d", r.Code)
	}
	_ = cs
}

func TestGuestSessionCSRF(t *testing.T) {
	h := withSession(ok200)
	rec := do(h, "GET", "/", "", nil, nil)
	cs := rec.Result().Cookies()
	if rec.Code != 200 || len(cs) != 1 {
		t.Fatal("guest session not created")
	}
	if r := do(h, "POST", "/order", "id=1", cs[0], nil); r.Code != 403 {
		t.Errorf("guest no csrf: %d", r.Code)
	}
	if r := do(h, "POST", "/order", "id=1", nil, nil); r.Code != 303 {
		t.Errorf("no cookie POST: %d", r.Code)
	}
	sessionsMu.Lock()
	var tok string
	for _, s := range sessions {
		if s.Token == cs[0].Value {
			tok = s.CSRF
		}
	}
	sessionsMu.Unlock()
	if r := do(h, "POST", "/order", "id=1&csrf="+tok, cs[0], nil); r.Code != 200 {
		t.Errorf("guest ok: %d", r.Code)
	}
	if csrfOK(httptest.NewRequest("POST", "/", nil), Session{}) {
		t.Error("empty csrf must not match empty token")
	}
}

func TestOrderedCarriesOverLogin(t *testing.T) {
	rec := httptest.NewRecorder()
	g := guestSession(rec)
	addOrdered(g.Token, 7)
	req := httptest.NewRequest("POST", "/login", nil)
	req.AddCookie(rec.Result().Cookies()[0])
	rec2 := httptest.NewRecorder()
	s := loginSession(rec2, req, Session{UserID: 9, Role: "customer"})
	if !s.Ordered[7] || s.Token == g.Token {
		t.Error("cart lost or token reused")
	}
	if _, ok := currentSession(req); ok {
		t.Error("old guest token still valid")
	}
}

func TestAPIGuards(t *testing.T) {
	h := apiRequireAdmin(ok200)
	if r := do(h, "DELETE", "/api/products/1", "", nil, nil); r.Code != 401 || !strings.Contains(r.Body.String(), "Login required") {
		t.Errorf("401: %d %s", r.Code, r.Body.String())
	}
	_, g := func() (Session, *http.Cookie) {
		rec := httptest.NewRecorder()
		s := guestSession(rec)
		return s, rec.Result().Cookies()[0]
	}()
	if r := do(h, "DELETE", "/", "", g, nil); r.Code != 401 {
		t.Errorf("guest cookie should be 401: %d", r.Code)
	}
	ss, sc := login(t, "staff")
	if r := do(h, "DELETE", "/", "", sc, map[string]string{"X-CSRF-Token": ss.CSRF}); r.Code != 403 || !strings.Contains(r.Body.String(), "Admins only") {
		t.Errorf("403: %d", r.Code)
	}
	as, ac := login(t, "admin")
	if r := do(h, "DELETE", "/", "", ac, nil); r.Code != 403 || !strings.Contains(r.Body.String(), "CSRF") {
		t.Errorf("csrf: %d", r.Code)
	}
	if r := do(h, "DELETE", "/", "", ac, map[string]string{"X-CSRF-Token": as.CSRF}); r.Code != 200 {
		t.Errorf("ok: %d", r.Code)
	}
}

func TestReadJSONAndValidation(t *testing.T) {
	rec := httptest.NewRecorder()
	var in ProductJSON
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"nmae":"x"}`))
	if readJSON(rec, req, &in) || rec.Code != 400 || !strings.Contains(rec.Body.String(), "unknown field") {
		t.Error("unknown field not rejected")
	}
	rec = httptest.NewRecorder()
	big := strings.NewReader(`{"name":"` + strings.Repeat("a", 2<<20) + `"}`)
	req = httptest.NewRequest("POST", "/", big)
	req.Body = http.MaxBytesReader(rec, req.Body, 1<<20)
	if readJSON(rec, req, &in) || rec.Code != 413 {
		t.Errorf("413 expected, got %d", rec.Code)
	}
	cases := []struct {
		n   string
		p   float64
		u   string
		c   int
		bad bool
	}{
		{"Latte", 10, "https://a.b/c.jpg", 1, false},
		{"", 10, "https://a.b/c.jpg", 1, true},
		{"x", -1, "https://a.b/c.jpg", 1, true},
		{"x", 10, "javascript:alert(1)", 1, true},
		{"x", 10, "ftp://a.b/c", 1, true},
		{"x", 10, "https://a.b/c.jpg", 0, true},
	}
	for _, c := range cases {
		if (validateProductData(c.n, c.p, c.u, c.c) != "") != c.bad {
			t.Errorf("%+v", c)
		}
	}
	if _, m := validateForm(ProductForm{Name: "x", Price: "NaN", URLImage: "https://a.b/c", CategoryID: 1}); m == "" {
		t.Error("NaN accepted")
	}
	if formatPrice(18000.000000000004) != "18000" || formatPrice(12.5) != "12.5" {
		t.Error("formatPrice")
	}
}

func TestLimiterExpiryHeaders(t *testing.T) {
	l := newLimiter(5, time.Minute)
	for i := 0; i < 5; i++ {
		if l.blocked("ip") != 0 {
			t.Fatal("blocked too early")
		}
		l.fail("ip")
	}
	if l.blocked("ip") <= 0 {
		t.Error("6th should be blocked")
	}
	l.reset("ip")
	if l.blocked("ip") != 0 {
		t.Error("reset failed")
	}

	rec := httptest.NewRecorder()
	s := guestSession(rec)
	sessionsMu.Lock()
	x := sessions[s.Token]
	x.Expires = time.Now().Add(-time.Second)
	sessions[s.Token] = x
	sessionsMu.Unlock()
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(rec.Result().Cookies()[0])
	if _, ok := currentSession(req); ok {
		t.Error("expired session accepted")
	}

	h := securityHeaders(limitBody(http.NotFoundHandler()))
	r := do(h, "GET", "/", "", nil, nil)
	for _, k := range []string{"Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy"} {
		if r.Header().Get(k) == "" {
			t.Error("missing", k)
		}
	}
	if strings.Contains(r.Header().Get("Content-Security-Policy"), "unsafe-inline") {
		t.Error("unsafe-inline present")
	}
	fs := http.FileServer(noListingFS{http.Dir("static")})
	if r := do(http.StripPrefix("/static/", fs), "GET", "/static/", "", nil, nil); r.Code != 404 {
		t.Errorf("listing: %d", r.Code)
	}
	if r := do(http.StripPrefix("/static/", fs), "GET", "/static/app.js", "", nil, nil); r.Code != 200 {
		t.Errorf("static: %d", r.Code)
	}
	_ = url.Values{}
}
