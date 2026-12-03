(function () {
  var csrf = document.querySelector('meta[name="csrf-token"]').content;
  var isAdmin = document.querySelector('meta[name="user-role"]').content === "admin";

  async function api(method, url, body) {
    var res = await fetch(url, {
      method: method,
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
      body: body ? JSON.stringify(body) : undefined,
    });
    var data = res.status === 204 ? null : await res.json();
    if (!res.ok) throw new Error(res.status + " " + data.error);
    return data;
  }

  function show(text, ok) {
    var box = document.getElementById("message");
    box.textContent = text;
    box.className = "alert " + (ok ? "alert-success" : "alert-danger");
  }

  function cell(tr, text) {
    var td = document.createElement("td");
    td.textContent = text;
    tr.appendChild(td);
  }

  async function loadProducts() {
    var products = await api("GET", "/api/products");
    var tbody = document.getElementById("rows");
    tbody.replaceChildren();
    products.forEach(function (p) {
      var tr = document.createElement("tr");
      cell(tr, p.id);
      cell(tr, p.name);
      cell(tr, p.category);
      cell(tr, p.price);
      var td = document.createElement("td");
      if (isAdmin) {
        var btn = document.createElement("button");
        btn.className = "btn btn-danger btn-sm";
        btn.textContent = "DELETE";
        btn.onclick = function () { removeProduct(p.id); };
        td.appendChild(btn);
      }
      tr.appendChild(td);
      tbody.appendChild(tr);
    });
  }

  async function removeProduct(id) {
    try {
      await api("DELETE", "/api/products/" + id);
      show("Deleted product " + id + " (204 No Content).", true);
      loadProducts();
    } catch (e) { show(e.message, false); }
  }

  async function loadCategories() {
    var cats = await api("GET", "/api/categories");
    var select = document.getElementById("category");
    cats.forEach(function (c) { select.add(new Option(c.name, c.id)); });
  }

  document.getElementById("addForm").onsubmit = async function (e) {
    e.preventDefault();
    try {
      var created = await api("POST", "/api/products", {
        name: document.getElementById("name").value,
        price: Number(document.getElementById("price").value),
        url_image: document.getElementById("url_image").value,
        category_id: Number(document.getElementById("category").value),
      });
      show("Created product " + created.id + " (201 Created).", true);
      e.target.reset();
      loadProducts();
    } catch (err) { show(err.message, false); }
  };

  loadCategories();
  loadProducts();
})();
