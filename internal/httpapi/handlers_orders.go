package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"promtok/internal/domain"
	"promtok/internal/store"
)

// handleCreateOrder оформляет заказ из выбранных товарных позиций.
// Доступно только авторизованному пользователю.
func (a *App) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	user := a.requireLogin(w, r)
	if user == nil {
		return
	}
	if err := r.ParseForm(); err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/",
			flashMessage{Type: "error", Text: "Некорректные данные формы заказа."})
		return
	}

	// Форма передаёт несколько позиций: по одному значениям
	// model_id, size_id и quantity для каждой позиции.
	modelIDs := r.PostForm["model_id"]
	sizeIDs := r.PostForm["size_id"]
	quantities := r.PostForm["quantity"]

	if len(modelIDs) == 0 {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/",
			flashMessage{Type: "warning", Text: "Не выбраны товарные позиции для оформления заказа."})
		return
	}

	var items []domain.NewOrderItem
	for i, modelRaw := range modelIDs {
		if i >= len(sizeIDs) || i >= len(quantities) {
			break
		}
		modelID, err1 := strconv.ParseInt(modelRaw, 10, 64)
		sizeID, err2 := strconv.ParseInt(sizeIDs[i], 10, 64)
		qty, err3 := strconv.Atoi(quantities[i])
		if err1 != nil || err2 != nil || err3 != nil || qty <= 0 {
			a.flashAndRedirect(w, r, http.StatusBadRequest, "/",
				flashMessage{Type: "error", Text: "Некорректные данные товарной позиции: проверьте выбранный размер и количество."})
			return
		}
		items = append(items, domain.NewOrderItem{ModelID: modelID, SizeID: sizeID, Quantity: qty})
	}

	order, err := a.store.CreateOrder(r.Context(), user.ID, items)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInsufficientStock):
			// Подробное сообщение: поясняем, в чем ошибка при оформлении
			// заказа, и как ее исправить.
			a.flashAndRedirect(w, r, http.StatusConflict, "/",
				flashMessage{Type: "error", Text: "Недостаточно товара на складе для оформления заказа: выбранное количество больше, чем доступно по выбранной позиции (модель и размер). Чтобы исправить ошибку, уменьшите количество или выберите другой размер данной модели."})
			return
		case errors.Is(err, store.ErrPositionNotFound):
			a.flashAndRedirect(w, r, http.StatusBadRequest, "/",
				flashMessage{Type: "error", Text: "Выбранная товарная позиция не найдена в каталоге. Обновите страницу и выберите товар заново."})
			return
		}
		a.log.Error("оформление заказа", "user", user.Login, "error", err)
		a.flashAndRedirect(w, r, http.StatusInternalServerError, "/",
			flashMessage{Type: "error", Text: "Не удалось оформить заказ. Проверьте выбранные позиции и попробуйте снова."})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders",
		flashMessage{Type: "success", Text: "Заказ №" + order.Number + " успешно оформлен и сохранён."})
}

// handleOrdersList показывает список заказов: для покупателя — собственную
// историю, для Менеджера/Администратора — все заказы с датой и ФИО клиента.
func (a *App) handleOrdersList(w http.ResponseWriter, r *http.Request) {
	user := a.requireLogin(w, r)
	if user == nil {
		return
	}
	var orders []domain.OrderSummary
	var err error
	if user.Role == domain.RoleClient {
		orders, err = a.store.ListUserOrders(r.Context(), user.ID)
	} else {
		orders, err = a.store.ListOrders(r.Context())
	}
	if err != nil {
		a.renderError(w, r, "Не удалось загрузить список заказов.")
		return
	}
	a.render(w, http.StatusOK, "orders", pageData{
		Title: "Заказы — Promtok",
		User:  user,
		Flash: readFlash(r),
		Data: map[string]any{
			"Orders": orders,
			"IsAdmin": user.Role != domain.RoleClient,
		},
	})
}

// handleOrderDetail показывает состав заказа: товарная позиция
// (модель — наименование и производство, размер), количество,
// цена за единицу и итоговая сумма.
func (a *App) handleOrderDetail(w http.ResponseWriter, r *http.Request) {
	user := a.requireLogin(w, r)
	if user == nil {
		return
	}
	orderID, err := parseID(r, "id")
	if err != nil {
		a.renderError(w, r, "Некорректный адрес страницы заказа.")
		return
	}
	order, err := a.store.GetOrder(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.renderError(w, r, "Заказ не найден. Проверьте адрес страницы.")
			return
		}
		a.renderError(w, r, "Не удалось загрузить данные заказа.")
		return
	}
	// Право доступа: владелец заказа, менеджер или администратор.
	if user.Role == domain.RoleClient && order.UserID != user.ID {
		a.flashAndRedirect(w, r, http.StatusForbidden, "/orders",
			flashMessage{Type: "error", Text: "Нет доступа к данному заказу: он принадлежит другому клиенту."})
		return
	}
	a.render(w, http.StatusOK, "order_detail", pageData{
		Title: "Заказ №" + order.Number + " — Promtok",
		User:  user,
		Flash: readFlash(r),
		Data: map[string]any{
			"Order":            order,
			"IsOwner":          order.UserID == user.ID,
			"CanManage":        user.Role == domain.RoleManager || user.Role == domain.RoleAdmin,
			"CanEditDates":     user.Role == domain.RoleAdmin,
			"StatusOptions":     domain.StatusOptions,
			"CancelReasons":     domain.CancelReasonOptions,
			"CancelReasonOther": domain.CancelReasonOther,
			"StatusCancelled":   domain.StatusCancelled,
		},
	})
}

// handleAddOrderItem добавляет товарную позицию в заказ
// (Менеджер/Администратор): выбор из каталога, размер и количество.
func (a *App) handleAddOrderItem(w http.ResponseWriter, r *http.Request) {
	user := a.requireRole(w, r, domain.RoleManager, domain.RoleAdmin)
	if user == nil {
		return
	}
	orderID, err := parseID(r, "id")
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders",
			flashMessage{Type: "error", Text: "Некорректный адрес страницы заказа."})
		return
	}
	if err := r.ParseForm(); err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректные данные формы добавления позиции."})
		return
	}
	modelID, err1 := strconv.ParseInt(r.PostFormValue("model_id"), 10, 64)
	sizeID, err2 := strconv.ParseInt(r.PostFormValue("size_id"), 10, 64)
	qty, err3 := strconv.Atoi(r.PostFormValue("quantity"))
	if err1 != nil || err2 != nil || err3 != nil || qty <= 0 {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректные данные позиции: проверьте модель, размер и количество."})
		return
	}
	err = a.store.AddOrderItem(r.Context(), orderID, domain.NewOrderItem{
		ModelID: modelID, SizeID: sizeID, Quantity: qty,
	})
	if err != nil {
		message := "Не удалось добавить позицию в заказ. Проверьте выбранные данные."
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, store.ErrInsufficientStock):
			message = "Недостаточно доступного количества товара для добавления в заказ."
			status = http.StatusConflict
		case errors.Is(err, store.ErrOrderNotActive):
			message = "Заказ отменён, добавить позиции невозможно."
			status = http.StatusConflict
		case errors.Is(err, store.ErrNotFound):
			message = "Заказ не найден."
			status = http.StatusNotFound
		}
		a.flashAndRedirect(w, r, status, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: message})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
		flashMessage{Type: "success", Text: "Товарная позиция добавлена в заказ."})
}

// handleDeleteOrderItem удаляет товарную позицию из заказа (Менеджер/Администратор).
func (a *App) handleDeleteOrderItem(w http.ResponseWriter, r *http.Request) {
	user := a.requireRole(w, r, domain.RoleManager, domain.RoleAdmin)
	if user == nil {
		return
	}
	orderID, err1 := parseID(r, "id")
	itemID, err2 := parseID(r, "itemID")
	if err1 != nil || err2 != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders",
			flashMessage{Type: "error", Text: "Некорректный адрес операции удаления позиции."})
		return
	}
	if err := a.store.DeleteOrderItem(r.Context(), orderID, itemID); err != nil {
		message := "Не удалось удалить позицию из заказа."
		if errors.Is(err, store.ErrNotFound) {
			message = "Товарная позиция не найдена в заказе."
		}
		a.flashAndRedirect(w, r, http.StatusInternalServerError, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: message})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
		flashMessage{Type: "success", Text: "Товарная позиция удалена из заказа, количество возвращено на склад."})
}

// handleUpdateOrderDate изменяет дату и время заказа одновременно
// (Администратор). После сохранения система подтверждает действие
// flash-сообщением.
func (a *App) handleUpdateOrderDate(w http.ResponseWriter, r *http.Request) {
	user := a.requireRole(w, r, domain.RoleAdmin)
	if user == nil {
		return
	}
	orderID, err := parseID(r, "id")
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders",
			flashMessage{Type: "error", Text: "Некорректный адрес операции редактирования заказа."})
		return
	}
	if err := r.ParseForm(); err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректные данные формы редактирования."})
		return
	}
	// Формат для datetime-local: YYYY-MM-DDTHH:MM.
	dateTime, err := parseDateTime(r.PostFormValue("order_datetime"))
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректная дата и время заказа. Используйте формат ДД.ММ.ГГГГ ЧЧ:ММ."})
		return
	}
	if err := a.store.UpdateOrderDate(r.Context(), orderID, dateTime); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.flashAndRedirect(w, r, http.StatusNotFound, "/orders",
				flashMessage{Type: "error", Text: "Заказ не найден."})
			return
		}
		a.flashAndRedirect(w, r, http.StatusInternalServerError, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Не удалось изменить дату заказа."})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
		flashMessage{Type: "success", Text: "Дата и время заказа успешно изменены."})
}

// handleCancelOrder отменяет заказ: владелец, администратор или менеджер.
// Для администратора/менеджера причина отмены обязательна: она сохраняется
// и будет видна клиенту. После отмены остатки возвращаются на склад.
func (a *App) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	user := a.requireLogin(w, r)
	if user == nil {
		return
	}
	orderID, err := parseID(r, "id")
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders",
			flashMessage{Type: "error", Text: "Некорректный адрес операции отмены заказа."})
		return
	}
	if err := r.ParseForm(); err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректные данные формы отмены."})
		return
	}
	order, err := a.store.GetOrder(r.Context(), orderID)
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusNotFound, "/orders",
			flashMessage{Type: "error", Text: "Заказ не найден."})
		return
	}
	// Право отмены: владелец заказа или администратор/менеджер.
	isManager := user.Role == domain.RoleManager || user.Role == domain.RoleAdmin
	if user.Role == domain.RoleClient && order.UserID != user.ID {
		a.flashAndRedirect(w, r, http.StatusForbidden, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Отменить может только сам клиент или администратор/менеджер."})
		return
	}
	// Для администратора/менеджера причина отмены обязательна:
	// либо выбран вариант из табло, либо для «Другое» введён текст.
	reason := r.PostFormValue("reason")
	if isManager {
		if reason == "" {
			a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
				flashMessage{Type: "error", Text: "Для отмены заказа администратором/менеджером укажите причину отказа."})
			return
		}
		if reason == domain.CancelReasonOther {
			custom := trimSpace(r.PostFormValue("reason_custom"))
			if custom == "" {
				a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
					flashMessage{Type: "error", Text: "При выборе причины «Другое» укажите свою причину отказа в поле ввода."})
				return
			}
			reason = custom
		}
	}
	if err := a.store.CancelOrder(r.Context(), orderID, reason); err != nil {
		message := "Не удалось отменить заказ."
		switch {
		case errors.Is(err, store.ErrOrderNotActive):
			message = "Заказ готов к выдаче, отмена запрещена."
		case errors.Is(err, store.ErrNotFound):
			message = "Заказ не найден."
		case err.Error() == "заказ уже отменён":
			message = "Заказ уже отменён."
		}
		a.flashAndRedirect(w, r, http.StatusConflict, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "warning", Text: message})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
		flashMessage{Type: "info", Text: "Заказ отменён, доступное количество товаров восстановлено."})
}

// parseDate разбирает дату из формы в формате ДД.ММ.ГГГГ.
func parseDate(raw string) (time.Time, error) {
	return time.Parse("02.01.2006", trimSpace(raw))
}

// parseDateTime разбирает дату и время одновременно. Поддерживает
// формат datetime-local YYYY-MM-DDTHH:MM и текстовый ДД.ММ.ГГГГ ЧЧ:ММ.
func parseDateTime(raw string) (time.Time, error) {
	raw = trimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("пустая дата")
	}
	if t, err := time.Parse("2006-01-02T15:04", raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse("02.01.2006 15:04", raw); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("неизвестный формат")
}
// handleUpdateOrderStatus изменяет статус заказа (Менеджер/Администратор).
func (a *App) handleUpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	user := a.requireRole(w, r, domain.RoleManager, domain.RoleAdmin)
	if user == nil {
		return
	}
	orderID, err := parseID(r, "id")
	if err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders",
			flashMessage{Type: "error", Text: "Некорректный адрес операции смены статуса."})
		return
	}
	if err := r.ParseForm(); err != nil {
		a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: "Некорректные данные формы смены статуса."})
		return
	}
	status := r.PostFormValue("status")
	// Отмена заказа выполняется через смену статуса на «отменён».\n// В этом случае требуется причина отказа: либо вариант из табло,
	// либо для «Другое» — введённый текст. Заказ отменяется (остатки
	// возвращаются на склад), и причина сохраняется для клиента.
	if status == domain.StatusCancelled {
		reason := r.PostFormValue("reason")
		if reason == "" {
			a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
				flashMessage{Type: "error", Text: "При отмене заказа укажите причину отказа."})
			return
		}
		if reason == domain.CancelReasonOther {
			custom := trimSpace(r.PostFormValue("reason_custom"))
			if custom == "" {
				a.flashAndRedirect(w, r, http.StatusBadRequest, "/orders/"+strconv.FormatInt(orderID, 10),
					flashMessage{Type: "error", Text: "При выборе причины «Другое» укажите свою причину отказа в поле ввода."})
				return
			}
			reason = custom
		}
		if err := a.store.CancelOrder(r.Context(), orderID, reason); err != nil {
			message := "Не удалось отменить заказ."
			switch {
			case errors.Is(err, store.ErrOrderNotActive):
				message = "Заказ готов к выдаче, отмена запрещена."
			case errors.Is(err, store.ErrNotFound):
				message = "Заказ не найден."
			case err.Error() == "заказ уже отменён":
				message = "Заказ уже отменён."
			}
			a.flashAndRedirect(w, r, http.StatusConflict, "/orders/"+strconv.FormatInt(orderID, 10),
				flashMessage{Type: "warning", Text: message})
			return
		}
		a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "success", Text: "Статус заказа изменён на «отменён», причина отмены сохранена."})
		return
	}

	err = a.store.UpdateOrderStatus(r.Context(), orderID, status)
	if err != nil {
		message := "Не удалось изменить статус заказа."
		switch {
		case errors.Is(err, store.ErrNotFound):
			message = "Заказ не найден."
		case errors.Is(err, store.ErrOrderNotActive):
			message = "Заказ уже отменён, его статус изменить нельзя."
		case err.Error() == "не указан новый статус":
			message = "Не выбран новый статус."
		}
		a.flashAndRedirect(w, r, http.StatusConflict, "/orders/"+strconv.FormatInt(orderID, 10),
			flashMessage{Type: "error", Text: message})
		return
	}
	a.flashAndRedirect(w, r, http.StatusSeeOther, "/orders/"+strconv.FormatInt(orderID, 10),
		flashMessage{Type: "success", Text: "Статус заказа успешно изменён."})
}
