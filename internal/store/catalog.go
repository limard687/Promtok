package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"promtok/internal/domain"
)

// ErrNotFound возвращается, когда запрос не нашёл нужную строку.
var ErrNotFound = errors.New("запись не найдена")

// ListFilter — параметры просмотра каталога:
// поиск по наименованию и описанию, фильтр по категории, сортировка по цене.
type ListFilter struct {
	Search     string
	CategoryID int64
	Sort       string // "", "price_asc", "price_desc"
}

// ListCategories возвращает все категории из базы данных
// для выпадающего списка фильтрации.
func (s *Store) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("загрузка категорий: %w", err)
	}
	defer rows.Close()

	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, fmt.Errorf("чтение категории: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// orderedPrevMonthExpr возвращает SQL-фрагмент EXISTS-подзапроса, который
// проверяет, был ли товар заказан в предыдущем календарном месяце
// (отменённые заказы не учитываются). Параметры: modelRef — SQL-выражение
// идентификатора модели (корреляция m.id либо параметр $1), startParam и
// endParam — SQL-параметры границ прошлого месяца [start, end).
// Фрагмент используется в ListModels, GetModel и CreateOrder: для применения
// скидки 25% и для сортировки каталога по цене со скидки.
func orderedPrevMonthExpr(modelRef, startParam, endParam string) string {
	return fmt.Sprintf(`EXISTS(
            SELECT 1 FROM order_items oi
            JOIN orders o ON o.id = oi.order_id
           WHERE oi.model_id = %s AND o.status <> 'отменён'
             AND o.order_date >= %s AND o.order_date < %s)`,
		modelRef, startParam, endParam)
}

// ListModels возвращает каталог моделей с вычисленными значениями:
// цена со скидкой, суммарное количество пар, итог «много»/«мало»,
// подсветка низкого остатка.
func (s *Store) ListModels(ctx context.Context, f ListFilter) ([]domain.CatalogItem, error) {
	// Предыдущий календарный месяц относительно момента расчёта
	// используется для проверки наличия заказов и применения скидки.
	prevStart, prevEnd := domain.PreviousMonthRange(time.Now())

	query := `
SELECT m.id, m.category_id, c.name, m.name, m.brand, m.composition,
       m.description, m.image_path, m.base_price,
       COALESCE(SUM(st.quantity), 0) AS total_stock,
       ` + orderedPrevMonthExpr("m.id", "$1", "$2") + ` AS ordered_prev_month
  FROM models m
  JOIN categories c ON c.id = m.category_id
  LEFT JOIN stock st ON st.model_id = m.id
 WHERE ($3 = '' OR m.name ILIKE '%' || $3 || '%'
         OR m.description ILIKE '%' || $3 || '%')
   AND ($4 = 0 OR m.category_id = $4)
 GROUP BY m.id, m.category_id, c.name, m.name, m.brand, m.composition,
          m.description, m.image_path, m.base_price`

	// Сортировка по цене со скидкой: скидка 25% на товары без заказов
	// в предыдущем календарном месяце. Поскольку PostgreSQL не разрешает
	// использовать алиасы SELECT-списка внутри выражений ORDER BY,
	// подзапрос EXISTS повторяется в выражении сортировки.
	// Сортировка по цене со скидки. Поскольку PostgreSQL не разрешает
	// использовать алиасы SELECT-списка внутри выражений ORDER BY,
	// EXISTS-подзапрос строится повторно через orderedPrevMonthExpr.
	orderedExpr := orderedPrevMonthExpr("m.id", "$1", "$2")
	switch f.Sort {
	case "price_asc":
		query += " ORDER BY (CASE WHEN " + orderedExpr +
			` THEN m.base_price ELSE m.base_price * 75 / 100 END) ASC, m.name`
	case "price_desc":
		query += " ORDER BY (CASE WHEN " + orderedExpr +
			` THEN m.base_price ELSE m.base_price * 75 / 100 END) DESC, m.name`
	default:
		query += ` ORDER BY m.name`
	}

	rows, err := s.db.QueryContext(ctx, query, prevStart, prevEnd, f.Search, f.CategoryID)
	if err != nil {
		return nil, fmt.Errorf("загрузка каталога: %w", err)
	}
	defer rows.Close()

	// Инициализируем пустым срезом, чтобы пустой каталог отдавался
	// как [], а не null в JSON.
	out := []domain.CatalogItem{}
	for rows.Next() {
		var (
			item        domain.CatalogItem
			orderedThis bool
		)
		if err := rows.Scan(&item.ModelID, &item.CategoryID, &item.CategoryName,
			&item.Name, &item.Brand, &item.Composition, &item.Description,
			&item.ImagePath, &item.BasePrice, &item.TotalStock, &orderedThis); err != nil {
			return nil, fmt.Errorf("чтение позиции каталога: %w", err)
		}
		item.PriceWithDiscount = domain.PriceWithDiscount(item.BasePrice, orderedThis)
		item.QuantityLabel = domain.QuantityLabel(item.TotalStock)
		item.LowStock = domain.IsLowStock(item.TotalStock)
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetModel загружает модель с размерным рядом и доступными размерами
// для формы просмотра данных выбранного объекта.
func (s *Store) GetModel(ctx context.Context, modelID int64) (*domain.ModelDetail, error) {
	var (
		m           domain.Model
		categoryID  int64
		categoryName string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT m.id, m.category_id, c.name, m.name, m.brand, m.composition,
		        m.description, m.image_path, m.base_price
		   FROM models m JOIN categories c ON c.id = m.category_id
		  WHERE m.id = $1`, modelID).
		Scan(&m.ID, &categoryID, &categoryName, &m.Name, &m.Brand,
			&m.Composition, &m.Description, &m.ImagePath, &m.BasePrice)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("загрузка модели %d: %w", modelID, err)
	}

	// Размерный ряд модели — все размеры, известные для этой модели.
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT s.id, s.name
		   FROM sizes s JOIN stock st ON st.size_id = s.id
		  WHERE st.model_id = $1 ORDER BY s.name`, modelID)
	if err != nil {
		return nil, fmt.Errorf("загрузка размерного ряда: %w", err)
	}
	var chart []domain.Size
	for rows.Next() {
		var sz domain.Size
		if err := rows.Scan(&sz.ID, &sz.Name); err != nil {
			rows.Close()
			return nil, fmt.Errorf("чтение размера: %w", err)
		}
		chart = append(chart, sz)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение размерного ряда: %w", err)
	}

	// Доступные для заказа размеры — с актуальным остатком.
	rows, err = s.db.QueryContext(ctx,
		`SELECT st.size_id, s.name, st.quantity
		   FROM stock st JOIN sizes s ON s.id = st.size_id
		  WHERE st.model_id = $1 AND st.quantity > 0
		  ORDER BY s.name`, modelID)
	if err != nil {
		return nil, fmt.Errorf("загрузка доступных размеров: %w", err)
	}
	var available []domain.SizeStock
	var totalStock int
	for rows.Next() {
		var ss domain.SizeStock
		if err := rows.Scan(&ss.SizeID, &ss.SizeName, &ss.Quantity); err != nil {
			rows.Close()
			return nil, fmt.Errorf("чтение размера: %w", err)
		}
		available = append(available, ss)
		totalStock += ss.Quantity
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение доступных размеров: %w", err)
	}

	prevStart, prevEnd := domain.PreviousMonthRange(time.Now())
	var orderedPrev bool
	err = s.db.QueryRowContext(ctx,
		"SELECT "+orderedPrevMonthExpr("$1", "$2", "$3"),
		modelID, prevStart, prevEnd).Scan(&orderedPrev)
	if err != nil {
		return nil, fmt.Errorf("проверка заказов в прошлом месяце: %w", err)
	}

	detail := &domain.ModelDetail{
		CatalogItem: domain.CatalogItem{
			ModelID:           m.ID,
			CategoryID:        m.CategoryID,
			CategoryName:      categoryName,
			Name:              m.Name,
			Brand:             m.Brand,
			Composition:       m.Composition,
			Description:       m.Description,
			ImagePath:         m.ImagePath,
			BasePrice:         m.BasePrice,
			PriceWithDiscount: domain.PriceWithDiscount(m.BasePrice, orderedPrev),
			TotalStock:        totalStock,
			QuantityLabel:     domain.QuantityLabel(totalStock),
			LowStock:          domain.IsLowStock(totalStock),
		},
		Sizes:     available,
		SizeChart: chart,
	}
	return detail, nil
}

// TrimSearch очищает строку поиска от лишних пробелов.
func TrimSearch(q string) string {
	return strings.TrimSpace(q)
}


