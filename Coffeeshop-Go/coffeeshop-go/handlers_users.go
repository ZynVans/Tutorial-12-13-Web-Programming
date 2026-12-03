package main

import (
	"log"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type UserRow struct {
	ID       int
	Username string
	Role     string
}

type UsersPage struct {
	User    Session
	Users   []UserRow
	Message string
	Success bool
}

// createUser hashes the password and inserts the account. It does not check
// "does this username exist?" first: the UNIQUE index decides (error 1062).
func createUser(username, password, role string) (msg string, ok bool) {
	switch {
	case !validUsername(username):
		return "Username is required (max 50 characters).", false
	case len(password) < 6:
		return "Password must be at least 6 characters.", false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil { // bcrypt refuses passwords longer than 72 bytes
		return "Password is too long (max 72 bytes).", false
	}
	_, err = db.Exec("INSERT INTO users (username, password, role) VALUES (?, ?, ?)",
		username, string(hash), role)
	switch {
	case err == nil:
		return "", true
	case mysqlErrNo(err) == 1062:
		return "Username is already taken.", false
	}
	log.Println(err)
	return "Could not add the user.", false
}

func usersHandler(w http.ResponseWriter, r *http.Request, s Session) {
	page := UsersPage{User: s}
	if r.Method == http.MethodPost {
		username := strings.TrimSpace(r.FormValue("username"))
		role := r.FormValue("role")
		if role != "admin" && role != "staff" {
			page.Message = "Invalid role."
		} else if msg, ok := createUser(username, r.FormValue("password"), role); ok {
			page.Message, page.Success = "User added successfully.", true
		} else {
			page.Message = msg
		}
	}

	rows, err := db.Query("SELECT id, username, role FROM users ORDER BY id")
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u UserRow
		if err := rows.Scan(&u.ID, &u.Username, &u.Role); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Users = append(page.Users, u)
	}
	tpl.ExecuteTemplate(w, "users.html", page)
}
