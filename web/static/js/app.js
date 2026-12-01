/* Promtok — клиентская логика интерфейса.
   Основная задача: real-time поиск, фильтрация по категории и
   сортировка по цене без перезагрузки страницы. Каталог отображается
   как список по макету ТЗ: каждая строка — изображение слева и
   блок полей справа (Производство|Наименование, Категория|Цена,
   Количество, Состав). Вся карточки товара кликабельна — переход
   к товару, где можно добавить товар в заказ. */
(function () {
  "use strict";

  var list = document.getElementById("catalog-list");
  if (!list) {
    return;
  }

  var searchInput = document.getElementById("catalog-search");
  var categorySelect = document.getElementById("catalog-category");
  var sortSelect = document.getElementById("catalog-sort");
  var emptyNote = document.getElementById("catalog-empty");
  var orderId = list.getAttribute("data-order-id") || "";

  // formatMoney печатает цену в копейках в рублях.
  function formatMoney(kopecks) {
    var rubles = Math.floor(kopecks / 100);
    var cents = kopecks % 100;
    return rubles.toLocaleString("ru-RU") + "." + cents + " ₽";
  }

  // escapeHtml экранирует текст для вставки в HTML.
  function escapeHtml(s) {
    return String(s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  // buildRow создаёт строку списка товаров: слева — изображение,
  // справа — блок полей. Вся карточки кликабельна (переход к товару).
  // Показатели: Наименование, Производство, Категория, Количество,
  // Состав, Цена со скидки.
  function buildRow(item) {
    var li = document.createElement("li");
    li.className = item.LowStock ? "catalog-row catalog-row-low" : "catalog-row";

    var orderQuery = orderId ? "?order=" + orderId : "";

    var image = item.ImagePath
      ? '<img src="' + escapeHtml(item.ImagePath) + '" alt="' + escapeHtml(item.Name) + '">'
      : '<img src="/static/img/picture.png" alt="Изображение отсутствует" class="product-thumb">';

    li.innerHTML =
      '<a class="catalog-card" href="/products/' + item.ModelID + orderQuery + '">' +
        '<div class="row-image">' + image + "</div>" +
        '<div class="row-fields">' +
          '<div class="fields-main">' +
            '<div class="field-line">' +
              '<span class="field-label">Наименование:</span>' +
              '<span class="field-value-strong">' + escapeHtml(item.Name) + "</span>" +
            "</div>" +
            '<div class="field-line">' +
              '<span class="field-label">Производство:</span>' +
              '<span class="field-value">' + escapeHtml(item.Brand) + "</span>" +
            "</div>" +
            '<div class="field-line">' +
              '<span class="field-label">Категория:</span>' +
              '<span class="field-value">' + escapeHtml(item.CategoryName) + "</span>" +
            "</div>" +
            '<div class="field-line">' +
              '<span class="field-label">Количество:</span>' +
              '<span class="quantity ' + (item.LowStock ? "quantity-low" : "quantity-ok") +
              '">' + escapeHtml(item.QuantityLabel) + "</span>" +
            "</div>" +
            '<div class="field-line">' +
              '<span class="field-label">Состав:</span>' +
              '<span class="field-value">' + escapeHtml(item.Composition) + "</span>" +
            "</div>" +
          "</div>" +
          '<div class="row-price">' +
            '<span class="field-label">Цена со скидки:</span>' +
            '<span class="price-value">' + formatMoney(item.PriceWithDiscount) + "</span>" +
          "</div>" +
        "</div>" +
      "</a>";
    return li;
  }

  // loadCatalog запрашивает каталог с текущими параметрами и обновляет список.
  function loadCatalog() {
    var params = new URLSearchParams();
    if (searchInput.value.trim()) {
      params.set("search", searchInput.value.trim());
    }
    if (categorySelect.value && categorySelect.value !== "0") {
      params.set("category", categorySelect.value);
    }
    if (sortSelect.value) {
      params.set("sort", sortSelect.value);
    }

    fetch("/api/catalog?" + params.toString(), { headers: { "Accept": "application/json" } })
      .then(function (response) {
        if (!response.ok) {
          throw new Error("Сервер вернул ошибку: " + response.status);
        }
        return response.json();
      })
      .then(function (data) {
        list.innerHTML = "";
        var items = data.items || [];
        items.forEach(function (item) {
          list.appendChild(buildRow(item));
        });
        if (emptyNote) {
          emptyNote.classList.toggle("hidden", items.length > 0);
        }
      })
      .catch(function (err) {
        if (emptyNote) {
          emptyNote.textContent = "Не удалось обновить каталог: " + err.message;
          emptyNote.classList.remove("hidden");
        }
      });
  }

  // Режим real-time: любое изменение параметров обновляет каталог без
  // нажатия кнопки «найти». Поиск и фильтр применяются совместно,
  // сортировка сохраняется.
  var debounceTimer = null;
  function onChange() {
    clearTimeout(debounceTimer);
    debounceTimer = setTimeout(loadCatalog, 200);
  }

  searchInput.addEventListener("input", onChange);
  categorySelect.addEventListener("change", onChange);
  sortSelect.addEventListener("change", onChange);

  // Функция проверки формы входа: непустое поле логина.
  var loginForm = document.getElementById("login-form");
  if (loginForm) {
    loginForm.addEventListener("submit", function (event) {
      if (!document.getElementById("login").value.trim()) {
        event.preventDefault();
        window.alert("Укажите логин из списка пользователей системы.");
      }
    });
  }

  // Функция проверки формы добавления товара в заказ.
  var orderForm = document.getElementById("order-form");
  if (orderForm) {
    orderForm.addEventListener("submit", function (event) {
      var qty = orderForm.querySelector('input[name="quantity"]');
      if (qty && (qty.value < 1 || qty.value > 10)) {
        event.preventDefault();
        window.alert("Количество должно быть от 1 до 10 пар.");
      }
    });
  }
})();
