package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"promtok/internal/domain"
)

// newTestStore подключается к тестовой базе, если задана переменная
// PROMTOK_TEST_DSN. Пропускает тесты, когда база недоступна.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("PROMTOK_TEST_DSN")
	if dsn == "" {
		t.Skip("пропуск: не задана PROMTOK_TEST_DSN (интеграционные тесты требуют PostgreSQL)")
	}
	ctx := context.Background()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("открытие тестовой базы: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("миграции: %v", err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatalf("наполнение тестовой базы: %v", err)
	}
	return st
}

// TestOrderFlow проверяет полный цикл: оформление заказа списывает
// остатки, отмена заказа возвращает их.
func TestOrderFlow(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// Возьмём пользователя и модель с остатком.
	user, err := st.GetUserByLogin(ctx, "client")
	if err != nil {
		t.Fatalf("получение пользователя: %v", err)
	}
	items, err := st.ListModels(ctx, ListFilter{})
	if err != nil || len(items) == 0 {
		t.Fatalf("загрузка каталога: %v", err)
	}
	model := items[0]

	detail, err := st.GetModel(ctx, model.ModelID)
	if err != nil {
		t.Fatalf("получение модели: %v", err)
	}
	if len(detail.Sizes) == 0 {
		t.Fatal("в модели нет доступных размеров")
	}
	size := detail.Sizes[0]

	beforeStock := size.Quantity
	order, err := st.CreateOrder(ctx, user.ID, []domain.NewOrderItem{
		{ModelID: model.ModelID, SizeID: size.SizeID, Quantity: 1},
	})
	if err != nil {
		t.Fatalf("оформление заказа: %v", err)
	}
	if order.Number == "" {
		t.Fatal("заказ не получил номер")
	}

	// Проверка списания остатка.
	detail, err = st.GetModel(ctx, model.ModelID)
	if err != nil {
		t.Fatalf("повторное получение модели: %v", err)
	}
	if got := detail.Sizes[0].Quantity; got != beforeStock-1 {
		t.Errorf("остаток после оформления: получили %d, ожидали %d", got, beforeStock-1)
	}

	// Отмена заказа возвращает остаток.
	if err := st.CancelOrder(ctx, order.ID, "тест"); err != nil {
		t.Fatalf("отмена заказа: %v", err)
	}
	detail, err = st.GetModel(ctx, model.ModelID)
	if err != nil {
		t.Fatalf("повторное получение модели: %v", err)
	}
	if got := detail.Sizes[0].Quantity; got != beforeStock {
		t.Errorf("остаток после отмены: получили %d, ожидали %d", got, beforeStock)
	}
}

// TestInsufficientStock проверяет отклонение оформления при недостаточном остатке.
func TestInsufficientStock(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	user, err := st.GetUserByLogin(ctx, "client")
	if err != nil {
		t.Fatalf("получение пользователя: %v", err)
	}
	items, err := st.ListModels(ctx, ListFilter{})
	if err != nil || len(items) == 0 {
		t.Fatalf("загрузка каталога: %v", err)
	}
	model := items[0]
	detail, err := st.GetModel(ctx, model.ModelID)
	if err != nil {
		t.Fatalf("получение модели: %v", err)
	}
	if len(detail.Sizes) == 0 {
		t.Fatal("в модели нет доступных размеров")
	}
	size := detail.Sizes[0]

	// Запросить больше, чем в наличии.
	_, err = st.CreateOrder(ctx, user.ID, []domain.NewOrderItem{
		{ModelID: model.ModelID, SizeID: size.SizeID, Quantity: size.Quantity + 100},
	})
	if err == nil {
		t.Fatal("ожидалась ошибка недостаточного остатка")
	}
	if !errors.Is(err, ErrInsufficientStock) {
		t.Errorf("ожидалась ErrInsufficientStock, получена: %v", err)
	}
}

// TestPreviousMonthDiscount проверяет, что заказ в предыдущем месяце
// «закрывает» скидку для модели.
func TestPreviousMonthDiscount(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// Найдём модель, без заказов в прошлом месяце.
	items, err := st.ListModels(ctx, ListFilter{})
	if err != nil || len(items) == 0 {
		t.Fatalf("загрузка каталога: %v", err)
	}
	var freeModel domain.CatalogItem
	for _, it := range items {
		detail, err := st.GetModel(ctx, it.ModelID)
		if err != nil {
			continue
		}
		if len(detail.Sizes) == 0 {
			continue
		}
		freeModel = it
		freeDetail := detail
		// Если цена со скидкой < базовой, скидка уже применяется.
		if freeDetail.PriceWithDiscount >= freeModel.BasePrice {
			continue
		}
		break
	}
	if freeModel.ModelID == 0 {
		t.Skip("в тестовой базе нет модели со скидкой для проверки")
	}

	user, err := st.GetUserByLogin(ctx, "client")
	if err != nil {
		t.Fatalf("получение пользователя: %v", err)
	}
	detail, _ := st.GetModel(ctx, freeModel.ModelID)
	size := detail.Sizes[0]

	order, err := st.CreateOrder(ctx, user.ID, []domain.NewOrderItem{
		{ModelID: freeModel.ModelID, SizeID: size.SizeID, Quantity: 1},
	})
	if err != nil {
		t.Fatalf("оформление заказа: %v", err)
	}
	// Перенесём заказ в предыдущий месяц.
	prev := time.Now().AddDate(0, -1, 0)
	if err := st.UpdateOrderDate(ctx, order.ID, prev); err != nil {
		t.Fatalf("изменение даты заказа: %v", err)
	}

	// Повторный расчёт должен показать цену без скидки.
	updated, err := st.GetModel(ctx, freeModel.ModelID)
	if err != nil {
		t.Fatalf("получение модели: %v", err)
	}
	if updated.PriceWithDiscount != freeModel.BasePrice {
		t.Errorf("после заказа в прошлом месяце цена должна быть базовой: получили %d, ожидали %d",
			updated.PriceWithDiscount, freeModel.BasePrice)
	}
}
