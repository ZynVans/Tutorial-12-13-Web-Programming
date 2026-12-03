package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type LoginPage struct {
	Error string
}

type RegisterPage struct {
	Error    string
	Success  bool
	Username string
}

// authenticate checks a username and password against the users table.
// bcrypt also verifies the $2y$ hashes that PHP's password_hash() produced.
func authenticate(username, password string) (s Session, ok bool, err error) {
	var hash string
	err = db.QueryRow(
		"SELECT id, username, password, role FROM users WHERE username = ?", username).
		Scan(&s.UserID, &s.Username, &hash, &s.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Session{}, false, nil
	}
	return s, true, nil
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if s, ok := currentSession(r); ok && s.LoggedIn() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	page := LoginPage{}
	if r.Method == http.MethodPost {
		ip := clientIP(r)
		if wait := loginLimiter.blocked(ip); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			w.WriteHeader(http.StatusTooManyRequests)
			page.Error = "Too many failed attempts. Please wait a minute and try again."
			tpl.ExecuteTemplate(w, "login.html", page)
			return
		}
		s, ok, err := authenticate(r.FormValue("username"), r.FormValue("password"))
		if err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		if ok {
			loginLimiter.reset(ip)
			loginSession(w, r, s)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		loginLimiter.fail(ip)
		page.Error = "Incorrect username or password."
	}
	tpl.ExecuteTemplate(w, "login.html", page)
}

func logoutHandler(w http.ResponseWriter, r *http.Request, s Session) {
	endSession(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if s, ok := currentSession(r); ok && s.LoggedIn() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	page := RegisterPage{}
	if r.Method == http.MethodPost {
		ip := clientIP(r)
		if wait := registerLimiter.blocked(ip); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			w.WriteHeader(http.StatusTooManyRequests)
			page.Error = "Too many attempts. Please wait a minute and try again."
			tpl.ExecuteTemplate(w, "register.html", page)
			return
		}
		registerLimiter.fail(ip)
		page.Username = strings.TrimSpace(r.FormValue("username"))
		// The role is fixed to customer; the form has no role field at all.
		msg, ok := createUser(page.Username, r.FormValue("password"), "customer")
		page.Error, page.Success = msg, ok
		if ok {
			page.Username = ""
		}
	}
	tpl.ExecuteTemplate(w, "register.html", page)
}

func validUsername(u string) bool {
	return u != "" && utf8.RuneCountInString(u) <= 50
}
