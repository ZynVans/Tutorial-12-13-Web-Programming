package main

import (
	"database/sql"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Product struct {
	ID         int
	Name       string
	Price      float64
	URLImage   string
	CategoryID int
	Category   string // comes from the categories table through the JOIN
}

type Category struct {
	ID   int
	Name string
}

type ProductForm struct {
	ID         int
	Name       string
	Price      string
	URLImage   string
	CategoryID int
}

type IndexPage struct {
	User     Session
	Products []Product
}

type FormPage struct {
	User       Session
	Product    ProductForm
	Categories []Category
	Error      string
	Edit       bool
}

const productSelect = `
SELECT p.id, p.name, p.price, p.url_image, p.category_id, c.name
FROM product p
JOIN categories c ON p.category_id = c.id`

func formatPrice(p float64) string {
	return strconv.FormatFloat(math.Round(p*100)/100, 'f', -1, 64)
}

func listCategories() ([]Category, error) {
	rows, err := db.Query("SELECT id, name FROM categories ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func getProduct(id int) (Product, error) {
	var p Product
	err := db.QueryRow(productSelect+" WHERE p.id = ?", id).
		Scan(&p.ID, &p.Name, &p.Price, &p.URLImage, &p.CategoryID, &p.Category)
	return p, err
}

// validateProductData is shared by the HTML forms and the JSON API.
func validateProductData(name string, price float64, imageURL string, categoryID int) string {
	switch {
	case name == "":
		return "Product name is required."
	case utf8.RuneCountInString(name) > 100:
		return "Product name is too long (max 100 characters)."
	case math.IsNaN(price) || math.IsInf(price, 0) || price < 0 || price > 100000000:
		return "Price must be a number between 0 and 100000000."
	case len(imageURL) > 255:
		return "Image URL is too long (max 255 characters)."
	case categoryID == 0:
		return "Please choose a category."
	}
	u, err := url.Parse(imageURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "Image URL must start with http:// or https://"
	}
	return ""
}

func productFromForm(r *http.Request) ProductForm {
	categoryID, _ := strconv.Atoi(r.FormValue("category_id"))
	return ProductForm{
		Name:       strings.TrimSpace(r.FormValue("name")),
		Price:      strings.TrimSpace(r.FormValue("price")),
		URLImage:   strings.TrimSpace(r.FormValue("url_image")),
		CategoryID: categoryID,
	}
}

func validateForm(f ProductForm) (float64, string) {
	price, err := strconv.ParseFloat(f.Price, 64)
	if err != nil {
		return 0, "Price must be a valid number!"
	}
	return price, validateProductData(f.Name, price, f.URLImage, f.CategoryID)
}

func saveError(err error) string {
	if mysqlErrNo(err) == 1452 {
		return "That category does not exist."
	}
	log.Println(err)
	return "Could not save the product."
}

// ---------- Menu ----------

func indexHandler(w http.ResponseWriter, r *http.Request, s Session) {
	rows, err := db.Query(productSelect + " ORDER BY p.id")
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	page := IndexPage{User: s}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.URLImage, &p.CategoryID, &p.Category); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Products = append(page.Products, p)
	}
	tpl.ExecuteTemplate(w, "index.html", page)
}

// orderHandler replaces the old GET index.php?order_id=...: ordering changes
// state, so it is a POST that carries the CSRF token.
func orderHandler(w http.ResponseWriter, r *http.Request, s Session) {
	if s.CanManage() {
		http.Error(w, "403 - Admin and staff accounts cannot place orders.", http.StatusForbidden)
		return
	}
	id, _ := strconv.Atoi(r.PostFormValue("id"))
	var one int
	err := db.QueryRow("SELECT 1 FROM product WHERE id = ?", id).Scan(&one)
	if err == nil {
		addOrdered(s.Token, id)
	} else if !errors.Is(err, sql.ErrNoRows) {
		log.Println(err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ---------- Create ----------

func createHandler(w http.ResponseWriter, r *http.Request, s Session) {
	cats, err := listCategories()
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	page := FormPage{User: s, Categories: cats}
	if r.Method == http.MethodPost {
		page.Product = productFromForm(r)
		price, msg := validateForm(page.Product)
		page.Error = msg
		if msg == "" {
			_, err := db.Exec(
				"INSERT INTO product (name, price, url_image, category_id) VALUES (?, ?, ?, ?)",
				page.Product.Name, price, page.Product.URLImage, page.Product.CategoryID)
			if err == nil {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			page.Error = saveError(err)
		}
	}
	tpl.ExecuteTemplate(w, "product_form.html", page)
}

// ---------- Edit ----------

func editHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	current, err := getProduct(id)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Product not found.", http.StatusNotFound)
		return
	} else if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	cats, err := listCategories()
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	page := FormPage{User: s, Categories: cats, Edit: true, Product: ProductForm{
		ID: current.ID, Name: current.Name, Price: formatPrice(current.Price),
		URLImage: current.URLImage, CategoryID: current.CategoryID,
	}}
	if r.Method == http.MethodPost {
		page.Product = productFromForm(r)
		page.Product.ID = id
		price, msg := validateForm(page.Product)
		page.Error = msg
		if msg == "" {
			_, err := db.Exec(
				"UPDATE product SET name = ?, price = ?, url_image = ?, category_id = ? WHERE id = ?",
				page.Product.Name, price, page.Product.URLImage, page.Product.CategoryID, id)
			if err == nil {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			page.Error = saveError(err)
		}
	}
	tpl.ExecuteTemplate(w, "product_form.html", page)
}

// ---------- Delete (POST only, admin only) ----------

func deleteHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, _ := strconv.Atoi(r.PostFormValue("id"))
	if _, err := db.Exec("DELETE FROM product WHERE id = ?", id); err != nil {
		log.Println(err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
