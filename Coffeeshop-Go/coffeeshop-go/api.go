package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
)

type ProductJSON struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	Price      float64 `json:"price"`
	URLImage   string  `json:"url_image"`
	CategoryID int     `json:"category_id"`
	Category   string  `json:"category"` // filled by the JOIN, ignored on input
}

type CategoryJSON struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type MeJSON struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CSRFToken string `json:"csrf_token"` // send back in X-CSRF-Token
}

// ---------- JSON helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body is too large.")
			return false
		}
		writeError(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	return id, err == nil && id > 0
}

// ---------- Guards: they answer in JSON ----------

func apiRequireLogin(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := currentSession(r)
		if !ok || !s.LoggedIn() {
			writeError(w, http.StatusUnauthorized, "Login required.")
			return
		}
		if !csrfOK(r, s) {
			writeError(w, http.StatusForbidden, "Invalid or missing CSRF token.")
			return
		}
		next(w, r, s)
	}
}

func apiRequireRole(allowed func(Session) bool, msg string, next protectedHandler) http.HandlerFunc {
	return apiRequireLogin(func(w http.ResponseWriter, r *http.Request, s Session) {
		if !allowed(s) {
			writeError(w, http.StatusForbidden, msg)
			return
		}
		next(w, r, s)
	})
}

func apiRequireStaff(next protectedHandler) http.HandlerFunc {
	return apiRequireRole(Session.CanManage, "Staff and admins only.", next)
}

func apiRequireAdmin(next protectedHandler) http.HandlerFunc {
	return apiRequireRole(Session.IsAdmin, "Admins only.", next)
}

// ---------- Login ----------

func meOf(s Session) MeJSON {
	return MeJSON{ID: s.UserID, Username: s.Username, Role: s.Role, CSRFToken: s.CSRF}
}

func apiLoginHandler(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if wait := loginLimiter.blocked(ip); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "Too many failed attempts. Try again later.")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s, ok, err := authenticate(in.Username, in.Password)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	if !ok {
		loginLimiter.fail(ip)
		writeError(w, http.StatusUnauthorized, "Incorrect username or password.")
		return
	}
	loginLimiter.reset(ip)
	s = loginSession(w, r, s)
	writeJSON(w, http.StatusOK, meOf(s))
}

func apiMeHandler(w http.ResponseWriter, r *http.Request, s Session) {
	writeJSON(w, http.StatusOK, meOf(s))
}

func apiLogoutHandler(w http.ResponseWriter, r *http.Request, s Session) {
	endSession(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Read (public, like the menu page) ----------

func apiListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := listCategories()
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	list := []CategoryJSON{}
	for _, c := range cats {
		list = append(list, CategoryJSON{ID: c.ID, Name: c.Name})
	}
	writeJSON(w, http.StatusOK, list)
}

func toJSON(p Product) ProductJSON {
	return ProductJSON{ID: p.ID, Name: p.Name, Price: p.Price, URLImage: p.URLImage,
		CategoryID: p.CategoryID, Category: p.Category}
}

func apiListProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(productSelect + " ORDER BY p.id")
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	defer rows.Close()
	list := []ProductJSON{} // not "var list": that would encode as null
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.URLImage, &p.CategoryID, &p.Category); err != nil {
			log.Println(err)
			writeError(w, http.StatusInternalServerError, "Server error.")
			return
		}
		list = append(list, toJSON(p))
	}
	writeJSON(w, http.StatusOK, list)
}

func apiGetProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "The id must be a positive number.")
		return
	}
	p, err := getProduct(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Product not found.")
		return
	} else if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	writeJSON(w, http.StatusOK, toJSON(p))
}

// ---------- Write ----------

func validateInput(in ProductJSON) string {
	return validateProductData(in.Name, in.Price, in.URLImage, in.CategoryID)
}

func apiCreateProduct(w http.ResponseWriter, r *http.Request, s Session) {
	var in ProductJSON
	if !readJSON(w, r, &in) {
		return
	}
	if msg := validateInput(in); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	res, err := db.Exec("INSERT INTO product (name, price, url_image, category_id) VALUES (?, ?, ?, ?)",
		in.Name, in.Price, in.URLImage, in.CategoryID)
	if err != nil {
		status := http.StatusInternalServerError
		if mysqlErrNo(err) == 1452 {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, saveError(err))
		return
	}
	id, _ := res.LastInsertId()
	created, _ := getProduct(int(id))
	w.Header().Set("Location", "/api/products/"+strconv.Itoa(int(id)))
	writeJSON(w, http.StatusCreated, toJSON(created))
}

func apiUpdateProduct(w http.ResponseWriter, r *http.Request, s Session) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "The id must be a positive number.")
		return
	}
	if _, err := getProduct(id); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Product not found.")
		return
	} else if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	var in ProductJSON
	if !readJSON(w, r, &in) {
		return
	}
	if msg := validateInput(in); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if _, err := db.Exec("UPDATE product SET name = ?, price = ?, url_image = ?, category_id = ? WHERE id = ?",
		in.Name, in.Price, in.URLImage, in.CategoryID, id); err != nil {
		status := http.StatusInternalServerError
		if mysqlErrNo(err) == 1452 {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, saveError(err))
		return
	}
	updated, _ := getProduct(id)
	writeJSON(w, http.StatusOK, toJSON(updated))
}

func apiDeleteProduct(w http.ResponseWriter, r *http.Request, s Session) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "The id must be a positive number.")
		return
	}
	res, err := db.Exec("DELETE FROM product WHERE id = ?", id)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "Server error.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Product not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Demo page ----------

type APIPage struct {
	User Session
}

func apiDemoHandler(w http.ResponseWriter, r *http.Request, s Session) {
	tpl.ExecuteTemplate(w, "api.html", APIPage{User: s})
}
