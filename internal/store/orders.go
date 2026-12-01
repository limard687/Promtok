package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"promtok/internal/domain"
)

// ErrInsufficientStock возвращается, если по запрошенной позиции
// недостаточно доступного для заказа количества.
var ErrInsufficientStock = errors.New("недостаточно доступного количества товара")

// InsufficientStockError — структурированная ошибка недостаточного остатка.
// Тогда как ErrInsufficientStock — маркер, эта ошибка передаёт детали:
// какую позицию (модель и размер) нельзя заказать, сколько запрошено
// и сколько доступно. Обработчик использует эти данные для понятного
// сообщения в интерфейсе.
type InsufficientStockError struct {
	ModelID   int64
	SizeID    int64
	ModelName string
	SizeName  string
	Requested int
	Available int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("недостаточно остатка для «%s» (размер %s): запрошено %d, доступно %d",
		e.ModelName, e.SizeName, e.Requested, e.Available)
}

// Is делает InsufficientStockError совместимым с ErrInsufficientStock,
// чтобы ошибку можно было ловить через errors.Is.
func (e *InsufficientStockError) Is(target error) bool {
	return target == ErrInsufficientStock
}

// ErrOrderNotActive возвращается при операциях с отменённым заказом.
var ErrOrderNotActive = errors.New("заказ отменён, операция невозможна")

// ErrPositionNotFound возвращается, если товарная позиция
// (модель + размер) не найдена в каталоге.
var ErrPositionNotFound = errors.New("товарная позиция не найдена в каталоге")

// CreateOrder формирует заказ: блокирует строки остатков, проверяет
// доступность, списывает количество, сохраняет дату заказа и позиции
// со ценой на момент оформления. Всё выполняется в транзакции.
func (s *Store) CreateOrder(ctx context.Context, userID int64, items []domain.NewOrderItem) (*domain.Order, error) {
	if len(items) == 0 {
		return nil, errors.New("не выбраны товарные позиции для заказа")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("начало транзакции заказа: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Номер заказа — последовательное число из последовательности,
	// начинающееся с 1001. Гарантированно уникально даже при одновременных
	// заказах и выглядит естественно (1001, 1002, ...).
	var seq int64
	if err := tx.QueryRowContext(ctx,
		`SELECT nextval('orders_number_seq')`).Scan(&seq); err != nil {
		return nil, fmt.Errorf("выдача номера заказа: %w", err)
	}
	number := strconv.FormatInt(seq, 10)

	// Резервируем идентификатор заказа через RETURNING id.
	var orderID int64
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO orders (number, order_date, user_id, status)
		 VALUES ($1, now(), $2, $3)
		 RETURNING id`,
		number, userID, domain.StatusNew).Scan(&orderID); err != nil {
		return nil, fmt.Errorf("сохранение заказа: %w", err)
	}

	total := int64(0)
	for _, item := range items {
		// Цена за единицу на момент оформления — цена со скидкой:
		// 25% скидка на товары без заказов в предыдущем календарном месяце.
		var unitPrice int64
		if err := tx.QueryRowContext(ctx,
			`SELECT base_price FROM models WHERE id = $1`, item.ModelID).
			Scan(&unitPrice); errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("модель %d не найдена в каталоге", item.ModelID)
		} else if err != nil {
			return nil, fmt.Errorf("чтение цены модели %d: %w", item.ModelID, err)
		}
		var orderedPrev bool
		prevStart, prevEnd := domain.PreviousMonthRange(time.Now())
		err = tx.QueryRowContext(ctx,
			"SELECT "+orderedPrevMonthExpr("$1", "$2", "$3"),
			item.ModelID, prevStart, prevEnd).Scan(&orderedPrev)
		if err != nil {
			return nil, fmt.Errorf("проверка заказов модели %d: %w", item.ModelID, err)
		}
		unitPrice = domain.PriceWithDiscount(unitPrice, orderedPrev)

		if err := lockAndConsumeStock(ctx, tx, item.ModelID, item.SizeID, item.Quantity); err != nil {
			return nil, err
		}

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO order_items (order_id, model_id, size_id, quantity, unit_price)
			 VALUES ($1, $2, $3, $4, $5)`,
			orderID, item.ModelID, item.SizeID, item.Quantity, unitPrice); err != nil {
			return nil, fmt.Errorf("сохранение позиции заказа: %w", err)
		}
		total += unitPrice * int64(item.Quantity)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("подтверждение заказа: %w", err)
	}
	return s.GetOrder(ctx, orderID)
}

// lockAndConsumeStock блокирует строку остатка (SELECT ... FOR UPDATE),
// проверяет количество и списывает его. Все действия — в текущей транзакции.
func lockAndConsumeStock(ctx context.Context, tx *sql.Tx, modelID, sizeID int64, quantity int) error {
	// Блокируем строку остатка с названиями модели и размера, чтобы в случае
	// недостатка остатка можно было вернуть понятную структурированную ошибку.
	var available int
	var modelName, sizeName string
	err := tx.QueryRowContext(ctx,
		`SELECT s.quantity, m.name, sz.name
		   FROM stock s
		   JOIN models m ON m.id = s.model_id
		   JOIN sizes sz ON sz.id = s.size_id
		  WHERE s.model_id = $1 AND s.size_id = $2
		  FOR UPDATE`,
		modelID, sizeID).Scan(&available, &modelName, &sizeName)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: модель %d, размер %d", ErrPositionNotFound, modelID, sizeID)
	}
	if err != nil {
		return fmt.Errorf("блокировка остатка: %w", err)
	}
	if available < quantity {
		return &InsufficientStockError{
			ModelID:   modelID,
			SizeID:    sizeID,
			ModelName: modelName,
			SizeName:  sizeName,
			Requested: quantity,
			Available: available,
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE stock SET quantity = quantity - $1 WHERE model_id = $2 AND size_id = $3`,
		quantity, modelID, sizeID); err != nil {
		return fmt.Errorf("списание остатка: %w", err)
	}
	return nil
}

// restoreStock возвращает количество пар на склад при отмене/удалении позиции.
func restoreStock(ctx context.Context, tx *sql.Tx, modelID, sizeID int64, quantity int) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE stock SET quantity = quantity + $1 WHERE model_id = $2 AND size_id = $3`,
		quantity, modelID, sizeID); err != nil {
		return fmt.Errorf("возврат остатка: %w", err)
	}
	return nil
}

// ListOrders возвращает все заказы с датой, ФИО клиента и итогом
// для интерфейсов Менеджера и Администратора.
func (s *Store) ListOrders(ctx context.Context) ([]domain.OrderSummary, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.id, o.number, o.order_date,
		        u.last_name || ' ' || u.first_name || ' ' || u.middle_name,
		        o.status,
		        COALESCE(SUM(oi.unit_price * oi.quantity), 0)
		   FROM orders o
		   JOIN users u ON u.id = o.user_id
		   LEFT JOIN order_items oi ON oi.order_id = o.id
		  GROUP BY o.id, o.number, o.order_date, u.last_name, u.first_name, u.middle_name, o.status
		  ORDER BY o.order_date DESC, o.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("загрузка списка заказов: %w", err)
	}
	defer rows.Close()

	var out []domain.OrderSummary
	for rows.Next() {
		var o domain.OrderSummary
		if err := rows.Scan(&o.ID, &o.Number, &o.OrderDate, &o.ClientFIO, &o.Status, &o.Total); err != nil {
			return nil, fmt.Errorf("чтение заказа: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListUserOrders возвращает историю заказов одного покупателя.
func (s *Store) ListUserOrders(ctx context.Context, userID int64) ([]domain.OrderSummary, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.id, o.number, o.order_date,
		        u.last_name || ' ' || u.first_name || ' ' || u.middle_name,
		        o.status,
		        COALESCE(SUM(oi.unit_price * oi.quantity), 0)
		   FROM orders o
		   JOIN users u ON u.id = o.user_id
		   LEFT JOIN order_items oi ON oi.order_id = o.id
		  WHERE o.user_id = $1
		  GROUP BY o.id, o.number, o.order_date, u.last_name, u.first_name, u.middle_name, o.status
		  ORDER BY o.order_date DESC, o.id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("загрузка истории заказов: %w", err)
	}
	defer rows.Close()

	var out []domain.OrderSummary
	for rows.Next() {
		var o domain.OrderSummary
		if err := rows.Scan(&o.ID, &o.Number, &o.OrderDate, &o.ClientFIO, &o.Status, &o.Total); err != nil {
			return nil, fmt.Errorf("чтение заказа: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetOrder загружает заказ со списком товарных позиций и итоговой суммой.
func (s *Store) GetOrder(ctx context.Context, orderID int64) (*domain.Order, error) {
	var o domain.Order
	err := s.db.QueryRowContext(ctx,
		`SELECT id, number, order_date, user_id, status, cancel_reason
		   FROM orders WHERE id = $1`, orderID).
		Scan(&o.ID, &o.Number, &o.OrderDate, &o.UserID, &o.Status, &o.CancelReason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("загрузка заказа %d: %w", orderID, err)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT oi.id, oi.order_id, oi.model_id, m.name, m.brand,
		        oi.size_id, sz.name, oi.quantity, oi.unit_price
		   FROM order_items oi
		   JOIN models m ON m.id = oi.model_id
		   JOIN sizes sz ON sz.id = oi.size_id
		  WHERE oi.order_id = $1
		  ORDER BY oi.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("загрузка состава заказа: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it domain.OrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ModelID, &it.ModelName,
			&it.Brand, &it.SizeID, &it.SizeName, &it.Quantity, &it.UnitPrice); err != nil {
			return nil, fmt.Errorf("чтение позиции заказа: %w", err)
		}
		o.Items = append(o.Items, it)
		o.Total += it.UnitPrice * int64(it.Quantity)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение состава заказа: %w", err)
	}
	return &o, nil
}

// AddOrderItem добавляет товарную позицию в существующий заказ
// (Менеджер/Администратор): проверка остатков и списание в транзакции.
func (s *Store) AddOrderItem(ctx context.Context, orderID int64, item domain.NewOrderItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).
		Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("чтение статуса заказа: %w", err)
	}
	if status == domain.StatusCancelled {
		return ErrOrderNotActive
	}

	var unitPrice int64
	if err := tx.QueryRowContext(ctx,
		`SELECT base_price FROM models WHERE id = $1`, item.ModelID).Scan(&unitPrice); err != nil {
		return fmt.Errorf("чтение цены модели: %w", err)
	}
	if err := lockAndConsumeStock(ctx, tx, item.ModelID, item.SizeID, item.Quantity); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO order_items (order_id, model_id, size_id, quantity, unit_price)
		 VALUES ($1, $2, $3, $4, $5)`,
		orderID, item.ModelID, item.SizeID, item.Quantity, unitPrice); err != nil {
		return fmt.Errorf("сохранение позиции: %w", err)
	}
	return tx.Commit()
}

// DeleteOrderItem удаляет товарную позицию из заказа и возвращает
// списанное ранее количество на склад (в транзакции).
func (s *Store) DeleteOrderItem(ctx context.Context, orderID, itemID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var modelID, sizeID int64
	var quantity int
	err = tx.QueryRowContext(ctx,
		`SELECT model_id, size_id, quantity FROM order_items
		  WHERE id = $1 AND order_id = $2 FOR UPDATE`, itemID, orderID).
		Scan(&modelID, &sizeID, &quantity)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("чтение позиции: %w", err)
	}
	if err := restoreStock(ctx, tx, modelID, sizeID, quantity); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM order_items WHERE id = $1 AND order_id = $2`, itemID, orderID); err != nil {
		return fmt.Errorf("удаление позиции: %w", err)
	}
	return tx.Commit()
}

// UpdateOrderDate изменяет дату заказа (Администратор).
func (s *Store) UpdateOrderDate(ctx context.Context, orderID int64, date time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE orders SET order_date = $1 WHERE id = $2`, date, orderID)
	if err != nil {
		return fmt.Errorf("изменение даты заказа: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateOrderStatus изменяет статус заказа (Менеджер/Администратор).
// При установке статуса «отменён» товарные позиции возвращаются на склад,
// так как заказ прекращает существование как активный. Проверка прав:
// отменённый заказ нельзя вернуть в активные статусы.
func (s *Store) UpdateOrderStatus(ctx context.Context, orderID int64, status string) error {
	if status == "" {
		return errors.New("не указан новый статус")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции смены статуса: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var current string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).
		Scan(&current); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("чтение статуса заказа: %w", err)
	}

	// Отменённый заказ нельзя вернуть в активный статус.
	if current == domain.StatusCancelled {
		return ErrOrderNotActive
	}

	// При переходе в «отменён» возвращаем остатки на склад.
	if status == domain.StatusCancelled {
		rows, err := tx.QueryContext(ctx,
			`SELECT model_id, size_id, quantity FROM order_items WHERE order_id = $1`, orderID)
		if err != nil {
			return fmt.Errorf("загрузка позиций: %w", err)
		}
		type item struct {
			modelID, sizeID int64
			quantity        int
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.modelID, &it.sizeID, &it.quantity); err != nil {
				rows.Close()
				return fmt.Errorf("чтение позиции: %w", err)
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("чтение позиций: %w", err)
		}
		for _, it := range items {
			if err := restoreStock(ctx, tx, it.modelID, it.sizeID, it.quantity); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE orders SET status = $1, cancel_reason = $2 WHERE id = $3`,
			domain.StatusCancelled, "отменён администратором/менеджером", orderID); err != nil {
			return fmt.Errorf("отмена заказа: %w", err)
		}
		return tx.Commit()
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET status = $1 WHERE id = $2`, status, orderID); err != nil {
		return fmt.Errorf("изменение статуса заказа: %w", err)
	}
	return tx.Commit()
}

// CancelOrder отменяет заказ: проверяет, что заказ не «готов к выдаче»,
// возвращает все позиции на склад и сохраняет историю отмены.
func (s *Store) CancelOrder(ctx context.Context, orderID int64, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).
		Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("чтение статуса заказа: %w", err)
	}
	if status == domain.StatusCancelled {
		return errors.New("заказ уже отменён")
	}
	if status == domain.StatusReadyForPickup {
		return errors.New("заказ готов к выдаче, отмена запрещена")
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT model_id, size_id, quantity FROM order_items WHERE order_id = $1`, orderID)
	if err != nil {
		return fmt.Errorf("загрузка позиций: %w", err)
	}
	type item struct {
		modelID, sizeID int64
		quantity        int
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.modelID, &it.sizeID, &it.quantity); err != nil {
			rows.Close()
			return fmt.Errorf("чтение позиции: %w", err)
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("чтение позиций: %w", err)
	}

	for _, it := range items {
		if err := restoreStock(ctx, tx, it.modelID, it.sizeID, it.quantity); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET status = $1, cancel_reason = $2 WHERE id = $3`,
		domain.StatusCancelled, reason, orderID); err != nil {
		return fmt.Errorf("отмена заказа: %w", err)
	}
	return tx.Commit()
}

// ListUserByID загружает пользователя по идентификатору
// (например, для проверки владельца заказа).
func (s *Store) ListUserByID(ctx context.Context, userID int64) (*domain.User, error) {
	var u domain.User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, login, first_name, last_name, middle_name, role
		   FROM users WHERE id = $1`, userID).
		Scan(&u.ID, &u.Login, &u.FirstName, &u.LastName, &u.MiddleName, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("загрузка пользователя %d: %w", userID, err)
	}
	return &u, nil
}
