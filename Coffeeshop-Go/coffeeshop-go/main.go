package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"time"
)

var tpl = template.Must(
	template.New("").Funcs(template.FuncMap{
		"inc":      func(i int) int { return i + 1 },
		"price":    formatPrice,
		"discount": func(p float64) float64 { return p * 0.9 },
	}).ParseGlob("templates/*.html"))

func main() {
	connectDB()
	defer db.Close()

	go cleanupSessions()

	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/",
		http.FileServer(noListingFS{http.Dir("static")})))

	// Public pages
	mux.HandleFunc("/login", loginHandler)
	mux.HandleFunc("/register", registerHandler)

	// Guests may browse the menu and order
	mux.HandleFunc("GET /{$}", withSession(indexHandler))
	mux.HandleFunc("POST /order", withSession(orderHandler))

	// Any logged-in user
	mux.HandleFunc("POST /logout", requireLogin(logoutHandler))

	// Staff and admins: manage the menu
	mux.HandleFunc("/create", requireStaff(createHandler))
	mux.HandleFunc("/edit", requireStaff(editHandler))
	mux.HandleFunc("GET /api-demo", requireStaff(apiDemoHandler))

	// Admins only
	mux.HandleFunc("POST /delete", requireAdmin(deleteHandler))
	mux.HandleFunc("/users", requireAdmin(usersHandler))

	// JSON API (answers 401/403 as JSON instead of redirecting)
	mux.HandleFunc("POST /api/login", apiLoginHandler)
	mux.HandleFunc("GET /api/me", apiRequireLogin(apiMeHandler))
	mux.HandleFunc("POST /api/logout", apiRequireLogin(apiLogoutHandler))
	mux.HandleFunc("GET /api/categories", apiListCategories)
	mux.HandleFunc("GET /api/products", apiListProducts)
	mux.HandleFunc("GET /api/products/{id}", apiGetProduct)
	mux.HandleFunc("POST /api/products", apiRequireStaff(apiCreateProduct))
	mux.HandleFunc("PUT /api/products/{id}", apiRequireStaff(apiUpdateProduct))
	mux.HandleFunc("DELETE /api/products/{id}", apiRequireAdmin(apiDeleteProduct))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(limitBody(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Println("Coffee shop running at http://localhost" + addr)
	log.Fatal(srv.ListenAndServe())
}
