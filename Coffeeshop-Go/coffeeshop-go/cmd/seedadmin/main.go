// Run ONCE: go run ./cmd/seedadmin   (then delete this folder)
// Set ADMIN_PASSWORD to choose the password; the default is admin123.
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "root:@tcp(127.0.0.1:3306)/Coffeeshop1?charset=utf8mb4"
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if password == "" {
		password = "admin123"
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO users (username, password, role) VALUES (?, ?, ?)",
		"admin", string(hash), "admin")
	if me, ok := err.(*mysql.MySQLError); ok && me.Number == 1062 {
		fmt.Println("The admin account already exists. Nothing to do.")
		return
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Admin account created. Username: admin. Delete this folder now!")
}
