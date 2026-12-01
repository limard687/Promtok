// Package httpapi implements HTTP-сервер системы оформления заказа обуви:
// маршруты, сессии авторизации, проверки ролей и обработчики страниц.
package httpapi

import (
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"promtok/internal/domain"
	"promtok/internal/store"
	"promtok/web"
)

// App — приложение: хранилище данных, шаблоны и сессия авторизации.
type App struct {
	store     *store.Store
	templates map[string]*template.Template
	sessions  *sessionStore
	log       *slog.Logger
}

// pageNames — список страниц соответствующих шаблонов.
var pageNames = []string{"login", "catalog", "product", "orders", "order_detail", "error"}

// flashMessage — сообщение об операции (ошибка, предупреждение, информация)
// с типом для выбора пиктограммы и заголовка окна сообщений.
type flashMessage struct {
	Type string // error, warning, info, success
	Text string
}

// pageData — общие данные, передаваемые шаблону на странице.
type pageData struct {
	Title string
	User  *domain.User
	Flash *flashMessage
	Data  map[string]any
	// Nav — активный раздел навигации (catalog, orders).
	// Позволяет подсветить выбранный раздел в интерфейсе приложения.
	Nav string
	// BackURL и BackLabel — кнопка «назад» на страницах-подробностях,
	// которая возвращает на страницу, откуда пришёл пользователь.
	// На главных страницах (каталог) навигация остаётся в виде кнопок
	// разделов; на страницах перехода кнопки разделов скрыты и вместо
	// них показывается только «назад».
	BackURL   string
	BackLabel string
}

// New создаёт приложение, разбирает шаблоны и подключает статику.
func New(st *store.Store, secret string, log *slog.Logger) (*App, error) {
	templates, err := loadTemplates()
	if err != nil {
		return nil, err
	}
	return &App{
		store:     st,
		templates: templates,
		sessions:  newSessionStore(secret),
		log:       log,
	}, nil
}

// loadTemplates разбирает каждый шаблон страницы вместе с общими частями.
func loadTemplates() (map[string]*template.Template, error) {
	funcs := template.FuncMap{
		// money печатает цену в копейках в рублях: 225000 -> "2 250 ₽".
		"money": func(kopecks int64) string {
			return formatMoney(kopecks)
		},
		// date печатает дату в удобном для восприятия формате.
		"date": func(t time.Time) string {
			return t.Format("02.01.2006 15:04")
		},
		// datetimeLocal печатает дату и время в формате для input datetime-local.
		"datetimeLocal": func(t time.Time) string {
			return t.Format("2006-01-02T15:04")
		},
		// mul умножает цену за единицу на количество для итогов в шаблоне.
		"mul": func(price int64, quantity int) int64 { return price * int64(quantity) },
	}

	out := make(map[string]*template.Template, len(pageNames))
	for _, name := range pageNames {
		t, err := template.New(name).Funcs(funcs).ParseFS(
			web.Templates, "templates/partials.html", "templates/"+name+".html")
		if err != nil {
			return nil, fmt.Errorf("разбор шаблона страницы %s: %w", name, err)
		}
		out[name] = t
	}
	return out, nil
}

// formatMoney форматирует сумму в копейках для вывода в интерфейсе:
// 225000 -> "2 250.00 ₽". Целые рубли группируются пробелами по три цифры.
func formatMoney(kopecks int64) string {
	sign := ""
	if kopecks < 0 {
		sign = "-"
		kopecks = -kopecks
	}
	return fmt.Sprintf("%s%s.%02d ₽", sign, groupDigits(kopecks/100), kopecks%100)
}

// groupDigits группирует цифры числа пробелами по три digits:
// 2250 -> "2 250", 19800 -> "19 800".
func groupDigits(n int64) string {
	s := fmt.Sprintf("%d", n)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += " "
		}
		result += p
	}
	return result
}

// Handler возвращает обработчик HTTP-запросов со всей middleware-цепочкой.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()

	// Страницы интерфейса.
	mux.HandleFunc("GET /{$}", a.handleCatalogPage)
	mux.HandleFunc("GET /login", a.handleLoginPage)
	mux.HandleFunc("POST /login", a.handleLoginSubmit)
	mux.HandleFunc("POST /logout", a.handleLogout)
	mux.HandleFunc("GET /products/{id}", a.handleProductPage)
	mux.HandleFunc("GET /orders", a.handleOrdersList)
	mux.HandleFunc("GET /orders/{id}", a.handleOrderDetail)

	// Операции с заказами.
	mux.HandleFunc("POST /orders", a.handleCreateOrder)
	mux.HandleFunc("POST /orders/{id}/add", a.handleAddOrderItem)
	mux.HandleFunc("POST /orders/{id}/items/{itemID}/delete", a.handleDeleteOrderItem)
	mux.HandleFunc("POST /orders/{id}/date", a.handleUpdateOrderDate)
	mux.HandleFunc("POST /orders/{id}/status", a.handleUpdateOrderStatus)
	mux.HandleFunc("POST /orders/{id}/cancel", a.handleCancelOrder)


	// JSON-API каталога дляreal-time поиска, фильтрации и сортировки.
	mux.HandleFunc("GET /api/catalog", a.handleCatalogJSON)

	// Статичные файлы интерфейса.
	staticFS, err := fs.Sub(web.Static, "static")
	if err != nil {
		// Ошибка fs.Sub невозможна при встраиваемых ресурсах.
		panic(err)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	return a.withRecovery(a.withSession(mux))
}

// render выводит страницу по её наименованию.
func (a *App) render(w http.ResponseWriter, status int, page string, pd pageData) {
	// Определяем активный раздел навигации и кнопку «назад»:
	// главные страницы (каталог, черновик заказа) показывают кнопки
	// разделов, а страницы перехода (карточка товара, список и детали
	// заказа) — только кнопку «назад» туда, откуда пользователь пришёл.
	switch page {
	case "catalog":
		pd.Nav = "catalog"
	case "product":
		pd.Nav = "catalog"
		// Если товар открыт из заказа (перешёл из детали заказа),
		// кнопка «назад» возвращает в заказ, а не в каталог.
		if orderID, ok := pd.Data["OrderID"].(string); ok && orderID != "" {
			pd.BackURL = "/orders/" + orderID
			pd.BackLabel = "← Заказ"
		} else {
			pd.BackURL = "/"
			pd.BackLabel = "← Каталог"
		}
	case "orders":
		pd.Nav = "orders"
		pd.BackURL = "/"
		pd.BackLabel = "← Каталог"
	case "order_detail":
		pd.Nav = "orders"
		pd.BackURL = "/orders"
		pd.BackLabel = "← Заказы"
	}

	t, ok := a.templates[page]
	if !ok {
		http.Error(w, "шаблон не найден", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "page", pd); err != nil {
		// Ошибка шаблона уже начала отдавать — логику для этого случая
		// обозначаем в логах, клиент получил разметку до сбоя.
		a.log.Error("рендеринг шаблона", "page", page, "error", err)
	}
}

// withRecovery перехватывает паники в обработчиках, чтобы приложение
// не завершалось аварийно (требование ТЗ к отладке модуля).
func (a *App) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				a.log.Error("паника в обработчике", "path", r.URL.Path, "panic", rec)
				a.render(w, http.StatusInternalServerError, "error", pageData{
					Title: "Ошибка системы",
					Flash: &flashMessage{Type: "error", Text: "Произошла внутренняя ошибка системы. Попробуйте выполнить действие позже или обратитесь к администратору."},
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withSession заполняет контекст данными авторизованного пользователя,
// если сессия существует и не истекла.
func (a *App) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			if sess, ok := a.sessions.get(cookie.Value); ok {
				if user, err := a.store.GetUserByLogin(ctx, sess.login); err == nil {
					ctx = withUser(ctx, user)
					r = r.WithContext(ctx)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// currentUser возвращает пользователя из контекста запроса.
func currentUser(ctx context.Context) *domain.User {
	user, _ := ctx.Value(userContextKey{}).(*domain.User)
	return user
}

// requireLogin перенаправляет на страницу входа, если пользователь
// не авторизован. Используется для функций, доступных только
// авторизованным пользователям (оформление заказа и управление).
func (a *App) requireLogin(w http.ResponseWriter, r *http.Request) *domain.User {
	user := currentUser(r.Context())
	if user == nil {
		a.flashAndRedirect(w, r, http.StatusSeeOther, "/login",
			flashMessage{Type: "warning", Text: "Для выполнения этого действия требуется вход в систему. Укажите ваш логин из списка пользователей."})
		return nil
	}
	return user
}

// requireRole проверяет, что авторизованный пользователь имеет нужную
// роль (покупатель/менеджер/администратор). Права проверяет сервер.
func (a *App) requireRole(w http.ResponseWriter, r *http.Request, roles ...string) *domain.User {
	user := a.requireLogin(w, r)
	if user == nil {
		return nil
	}
	for _, role := range roles {
		if user.Role == role {
			return user
		}
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders",
		flashMessage{Type: "error", Text: fmt.Sprintf("Действие запрещено: для выполнения этого действия требуется роль «%s». Ваш текущий уровень доступа — «%s».", roleName(roles[0]), roleName(user.Role))})
	return nil
}

// roleName возвращает русское наименование роли для сообщений.
func roleName(role string) string {
	switch role {
	case domain.RoleClient:
		return "клиент"
	case domain.RoleManager:
		return "менеджер"
	case domain.RoleAdmin:
		return "администратор"
	default:
		return role
	}
}

// flashAndRedirect добавляет сообщение в URL-параметры и перенаправляет.
func (a *App) flashAndRedirect(w http.ResponseWriter, r *http.Request, status int, url string, msg flashMessage) {
	// Сообщение передаётся через URL-параметры, чтобы не требовать
	// хранения состояния на сервере.
	target := url
	if msg.Text != "" {
		target += "?msg=" + urlEscape(msg.Text) + "&type=" + msg.Type
	}
	// Всегда используем 303 See Other для редиректа. Важно: браузеры и
	// WebView2 следует redirect-ам только при статусах 3xx — если подать
	// ошибочный статус (4xx/5xx) с заголовком Location, вместо
	// перенаправления и flash-сообщения откроется браузерная страница
	// ошибки «Эта страница не работает». Ошибка передаётся в параметрах
	// и показывается в интерфейсе как flash-блок, поэтому для редиректа
	// нужен именно 3xx-статус, независимо от типа сообщения.
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// readFlash извлекает сообщение из URL-параметры запроса.
func readFlash(r *http.Request) *flashMessage {
	msg := r.URL.Query().Get("msg")
	if msg == "" {
		return nil
	}
	return &flashMessage{Type: r.URL.Query().Get("type"), Text: msg}
}

// urlEscape экранирует текст сообщения для встраивания в URL.
func urlEscape(s string) string {
	return strings.ReplaceAll(template.URLQueryEscaper(s), "+", "%20")
}

// parseID разбирает идентификатор из пути запроса.
func parseID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	var id int64
	if _, err := fmt.Sscanf(raw, "%d", &id); err != nil || id <= 0 {
		return 0, fmt.Errorf("некорректный идентификатор %q", raw)
	}
	return id, nil
}
