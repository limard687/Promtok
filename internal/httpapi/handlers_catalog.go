package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"promtok/internal/store"
)

// handleCatalogPage выводит главную форму: каталог моделей обуви
// с изображением, категорией, наименованием, производством, составом,
// ценой со скидкой и количеством пар.
func (a *App) handleCatalogPage(w http.ResponseWriter, r *http.Request) {
	categories, err := a.store.ListCategories(r.Context())
	if err != nil {
		a.renderError(w, r, "Не удалось загрузить категории товаров.")
		return
	}
	items, err := a.store.ListModels(r.Context(), store.ListFilter{})
	if err != nil {
		a.renderError(w, r, "Не удалось загрузить каталог товаров.")
		return
	}
	a.render(w, http.StatusOK, "catalog", pageData{
		Title: "Каталог обуви — Promtok",
		User:  currentUser(r.Context()),
		Flash: readFlash(r),
		Data: map[string]any{
			"Items":      items,
			"Categories": categories,
			// OrderID передаёт контекст «добавить в существующий заказ»
			// (выбор позиции для заказа Менеджера/Администратора).
			"OrderID": r.URL.Query().Get("order"),
		},
	})
}

// handleCatalogJSON возвращает каталог в JSON для real-time поиска,
// фильтрации по категории и сортировки по цене без перезагрузки страницы.
func (a *App) handleCatalogJSON(w http.ResponseWriter, r *http.Request) {
	// Поиск, фильтрация и сортировка доступны авторизованным пользователям
	// по ТЗ, но читать каталог могут и гости.
	q := r.URL.Query()
	filter := store.ListFilter{
		Search:     store.TrimSearch(q.Get("search")),
		CategoryID: parseCategoryID(q.Get("category")),
		Sort:       q.Get("sort"),
	}
	items, err := a.store.ListModels(r.Context(), filter)
	if err != nil {
		a.log.Error("загрузка каталога в JSON-API", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "Не удалось загрузить каталог")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

// handleProductPage показывает форму просмотра данных выбранного объекта:
// изображение, производство, наименование, категория, цена со скидкой,
// состав, описание, размерный ряд и доступные для заказа размеры.
func (a *App) handleProductPage(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		a.renderError(w, r, "Некорректный адрес страницы товара.")
		return
	}
	detail, err := a.store.GetModel(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.renderError(w, r, "Товар не найден в каталоге. Проверьте адрес страницы.")
			return
		}
		a.renderError(w, r, "Не удалось загрузить данные товара.")
		return
	}
	a.render(w, http.StatusOK, "product", pageData{
		Title: detail.Name + " — Promtok",
		User:  currentUser(r.Context()),
		Flash: readFlash(r),
		Data: map[string]any{
			"Product": detail,
			// OrderID — идентификатор заказа, в который можно добавить товар
			// (режим добавления позиции для Менеджера/Администратора).
			"OrderID": r.URL.Query().Get("order"),
		},
	})
}

// parseCategoryID разбирает идентификатор категории из запроса
// («0» или пустое значение — фильтр отключён). Некорректное значение
// также приводит к отключённому фильтру, чтобы интерфейс не ронялся
// на неверных параметрах.
func parseCategoryID(raw string) int64 {
	if raw == "" || raw == "0" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// writeJSONError отправляет JSON-ошибку.
func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
