package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"promtok/internal/store"
)



// handleLoginPage показывает форму входа.
func (a *App) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if user := currentUser(r.Context()); user != nil {
		// Уже авторизован — перенаправляем в каталог.
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, http.StatusOK, "login", pageData{
		Title: "Вход в систему Promtok",
		Flash: readFlash(r),
	})
}

// handleLoginSubmit выполняет вход по логину из списка пользователей.
// Пароль, по ТЗ, вводить не требуется.
func (a *App) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, "Некорректные данные формы входа.")
		return
	}
	login := trimSpace(r.PostFormValue("login"))
	if login == "" {
		a.render(w, http.StatusOK, "login", pageData{
			Title: "Вход в систему Promtok",
			Flash: &flashMessage{
				Type: "error",
				Text: "Не указан логин. Укажите логин из списка пользователей системы.",
			},
		})
		return
	}

	user, err := a.store.GetUserByLogin(r.Context(), login)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Пользователь не найден в списке — сообщение об ошибке.
			a.render(w, http.StatusOK, "login", pageData{
				Title: "Вход в систему Promtok",
				Flash: &flashMessage{
					Type: "error",
					Text: "Пользователь с логином «" + login + "» не найден в списке пользователей системы. Проверьте введённый логин.",
				},
			})
			return
		}
		a.log.Error("вход в систему", slog.String("login", login), slog.Any("error", err))
		a.renderError(w, r, "Не удалось выполнить вход. Попробуйте позже.")
		return
	}

	token, err := a.sessions.create(user.Login)
	if err != nil {
		a.renderError(w, r, "Не удалось создать сессию. Попробуйте выполнить вход позже.")
		return
	}
	setSessionCookie(w, token)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleLogout завершает сессию и возвращает на страницу входа.
func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.sessions.destroy(cookie.Value)
	}
	clearSessionCookie(w)
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/login",
		flashMessage{Type: "info", Text: "Вы успешно вышли из системы."})
}

// renderError отображает страницу ошибки с корректным статусом.
func (a *App) renderError(w http.ResponseWriter, r *http.Request, message string) {
	// Страница ошибки всегда отдаётся со статусом 500: конкретная причина
	// передаётся пользователю через сообщение, раздельный статус не нужен.
	a.render(w, http.StatusInternalServerError, "error", pageData{
		Title: "Ошибка",
		User:  currentUser(r.Context()),
		Flash: &flashMessage{Type: "error", Text: message},
	})
}

// trimSpace удаляет лишние пробелы.
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
