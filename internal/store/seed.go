package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"promtok/internal/domain"
)

// Seed наполняет базу данных начальными данными (импорт каталога и
// демонстрационные пользователи), если таблицы ещё пусты.
// Повторный вызов не перезаписывает существующие данные.
func (s *Store) Seed(ctx context.Context) error {
	// Проверим, что база ещё не наполнена.
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("проверка наполнения базы: %w", err)
	}
	if count > 0 {
		// База уже наполнена — не перезаписываем данные. Но дополним
		// каталог картинками товаров, если картинки ещё не заданы,
		// и назначаем производителя (бренд) для моделей, у которых
		// значение ещё не заполнено. Это нужно, чтобы изображения и
		// производители появлялись даже при запуске на существующей
		// базе (например, после обновления приложения).
		if err := s.fillMissingImages(ctx); err != nil {
			return fmt.Errorf("наполнение картинок каталога: %w", err)
		}
		if err := s.fillMissingBrands(ctx); err != nil {
			return fmt.Errorf("наполнение производителей каталога: %w", err)
		}
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции наполнения: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Список пользователей (вход по логину, пароль не требуется по ТЗ).
	users := []domain.User{
		{Login: "client", FirstName: "Иван", LastName: "Иванов", MiddleName: "Иванович", Role: domain.RoleClient},
		{Login: "manager", FirstName: "Пётр", LastName: "Петров", MiddleName: "Петрович", Role: domain.RoleManager},
		{Login: "admin", FirstName: "Сидор", LastName: "Сидоров", MiddleName: "Сидорович", Role: domain.RoleAdmin},
	}
	for _, u := range users {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO users (login, first_name, last_name, middle_name, role)
			 VALUES ($1, $2, $3, $4, $5)`,
			u.Login, u.FirstName, u.LastName, u.MiddleName, u.Role); err != nil {
			return fmt.Errorf("сохранение пользователя %s: %w", u.Login, err)
		}
	}

	// Категории обуви.
	categories := []string{"Туфли", "Ботинки", "Сапоги", "Кроссовки"}
	categoryIDs := map[string]int64{}
	for _, name := range categories {
		var id int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO categories (name) VALUES ($1) RETURNING id`, name).
			Scan(&id); err != nil {
			return fmt.Errorf("сохранение категории %s: %w", name, err)
		}
		categoryIDs[name] = id
	}

	// Размерный ряд.
	sizes := []string{"38", "39", "40", "41", "42", "43", "44", "45"}
	sizeIDs := map[string]int64{}
	for _, name := range sizes {
		var id int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO sizes (name) VALUES ($1) RETURNING id`, name).
			Scan(&id); err != nil {
			return fmt.Errorf("сохранение размера %s: %w", name, err)
		}
		sizeIDs[name] = id
	}

	// Каталог моделей обуви. image_path указывает на картинку товара в интерфейсе.
	type modelSeed struct {
		name, brand, composition, description, category, image string
		price                                                  int64
		stock                                                  map[string]int
	}
	catalog := []modelSeed{
		{"Классические туфли «Аврора»", "ООО «Вера»", "натуральная кожа, замша",
			"Классические женские туфли на каблуке. Универсальный модельный ряд для офиса и вечерних выходов.",
			"Туфли", "/static/img/avrora.png", 225000, map[string]int{"38": 2, "39": 3, "40": 2}},
		{"Оксфордские туфли «Бристоль»", "ООО «Иванов и К»", "натуральная кожа",
			"Мужские оксфордские туфли ручной сборки, плотная подошва на специализированной цепи.",
			"Туфли", "/static/img/bristol.png", 278000, map[string]int{"41": 4, "42": 3, "43": 1}},
		{"Зимние ботинки «Фрост»", "ООО «Поляр»", "кожа, подкладка из натурального меха",
			"Утеплённые зимние ботинки с утеплённой подошвой, рассчитаны на сильные морозы.",
			"Ботинки", "/static/img/frost.png", 349000, map[string]int{"39": 2, "40": 2, "41": 2, "42": 1}},
		{"Демисезонные ботинки «Филадельфия»", "ООО «Атлант»", "кожа, текстиль",
			"Асимметричные демисезонные ботинки на гладкой подошве, лёгкие и удобные в повседневной носке.",
			"Ботинки", "/static/img/philadelphia.png", 259500, map[string]int{"40": 3, "41": 3, "42": 2}},
		{"Утеплённые сапоги «Тайга»", "ООО «Север»", "кожа, мех",
			"Прочные утеплённые сапоги с высоким верхом, идеален для прогулок в холодную погоду.",
			"Сапоги", "/static/img/taiga.png", 312000, map[string]int{"38": 1, "39": 1, "40": 1}},
		{"Кроссовки «Спринт»", "ООО «Динамо»", "текстиль, синтетическая подошва",
			"Лёгкие спортивные кроссовки с амортизирующей подошвой для бега и повседневной активности.",
			"Кроссовки", "/static/img/sprint.png", 198000, map[string]int{"42": 3, "43": 3, "44": 3}},
	}

	for _, m := range catalog {
		var modelID int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO models (category_id, name, brand, composition, description, image_path, base_price)
			 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			categoryIDs[m.category], m.name, m.brand, m.composition, m.description, m.image, m.price).
			Scan(&modelID); err != nil {
			return fmt.Errorf("сохранение модели %s: %w", m.name, err)
		}
		for sizeName, qty := range m.stock {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO stock (model_id, size_id, quantity) VALUES ($1, $2, $3)`,
				modelID, sizeIDs[sizeName], qty); err != nil {
				return fmt.Errorf("сохранение остатка %s/%s: %w", m.name, sizeName, err)
			}
		}
	}

	// Демонстрационные заказы: один в текущем месяце, один — в предыдущем.
	// Заказ в прошлом месяце «закрывает» скидку для своей модели.
	now := time.Now()
	type demoItem struct {
		modelName, sizeName string
		quantity            int
	}
	demoOrders := []struct {
		userLogin string
		status    string
		date      time.Time
		items     []demoItem
	}{
		{
			userLogin: "client",
			status:    domain.StatusNew,
			date:      now,
			items: []demoItem{
				{"Классические туфли «Аврора»", "39", 1},
			},
		},
		{
			userLogin: "client",
			status:    domain.StatusProcessing,
			date:      now.AddDate(0, -1, 0),
			items: []demoItem{
				{"Кроссовки «Спринт»", "43", 2},
			},
		},
	}

	for _, o := range demoOrders {
		var userID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE login = $1`, o.userLogin).
			Scan(&userID); err != nil {
			return fmt.Errorf("поиск пользователя %s: %w", o.userLogin, err)
		}
		// Номер заказа — из общей последовательности (как у реальных заказов).
		var seq int64
		if err := tx.QueryRowContext(ctx,
			`SELECT nextval('orders_number_seq')`).Scan(&seq); err != nil {
			return fmt.Errorf("выдача номера заказа: %w", err)
		}
		number := strconv.FormatInt(seq, 10)
		var orderID int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO orders (number, order_date, user_id, status)
			 VALUES ($1, $2, $3, $4) RETURNING id`,
			number, o.date, userID, o.status).
			Scan(&orderID); err != nil {
			return fmt.Errorf("сохранение демонстрационного заказа: %w", err)
		}
		for _, it := range o.items {
			var modelID, sizeID, basePrice int64
			if err := tx.QueryRowContext(ctx,
				`SELECT m.id, st.size_id, m.base_price
				   FROM models m JOIN stock st ON st.model_id = m.id
				   JOIN sizes sz ON sz.id = st.size_id
				  WHERE m.name = $1 AND sz.name = $2`, it.modelName, it.sizeName).
				Scan(&modelID, &sizeID, &basePrice); err != nil {
				return fmt.Errorf("поиск позиции %s/%s: %w", it.modelName, it.sizeName, err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO order_items (order_id, model_id, size_id, quantity, unit_price)
				 VALUES ($1, $2, $3, $4, $5)`,
				orderID, modelID, sizeID, it.quantity, basePrice); err != nil {
				return fmt.Errorf("сохранение позиции демонстрационного заказа: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE stock SET quantity = quantity - $1
				  WHERE model_id = $2 AND size_id = $3`, it.quantity, modelID, sizeID); err != nil {
				return fmt.Errorf("списание остатка демонстрационного заказа: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("подтверждение наполнения базы: %w", err)
	}
	return nil
}

// imageByName сопоставляет названию модели путь к картинке.
var imageByName = map[string]string{
	"Классические туфли «Аврора»":        "/static/img/avrora.png",
	"Оксфордские туфли «Бристоль»":       "/static/img/bristol.png",
	"Зимние ботинки «Фрост»":             "/static/img/frost.png",
	"Демисезонные ботинки «Филадельфия»": "/static/img/philadelphia.png",
	"Утеплённые сапоги «Тайга»":          "/static/img/taiga.png",
	"Кроссовки «Спринт»":                 "/static/img/sprint.png",
}

// fillMissingImages назначает картинки товаров тем моделям, у которых
// image_path ещё пуст. Вызывается при запуске на уже наполненной базе,
// чтобы изображения появлялись после обновления приложения без
// пересоздаваемой чистой базы.
func (s *Store) fillMissingImages(ctx context.Context) error {
	for name, path := range imageByName {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE models SET image_path = $1 WHERE name = $2 AND image_path = ''`,
			path, name); err != nil {
			return fmt.Errorf("назначение картинки для %s: %w", name, err)
		}
	}
	return nil
}

// brandByName сопоставляет названию модели производителя (бренда).
var brandByName = map[string]string{
	"Классические туфли «Аврора»":        "ООО «Вера»",
	"Оксфордские туфли «Бристоль»":       "ООО «Иванов и К»",
	"Зимние ботинки «Фрост»":             "ООО «Поляр»",
	"Демисезонные ботинки «Филадельфия»": "ООО «Атлант»",
	"Утеплённые сапоги «Тайга»":          "ООО «Север»",
	"Кроссовки «Спринт»":                 "ООО «Динамо»",
}

// fillMissingBrands назначает производителя всем известным моделям
// каталога. Запускается при запуске на уже наполненной базе, чтобы
// значения «Производство» на каждой карточке товара всегда соответствовали
// организациям-производителям (даже если в базе ещё остались старые значения).
func (s *Store) fillMissingBrands(ctx context.Context) error {
	for name, brand := range brandByName {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE models SET brand = $1 WHERE name = $2`,
			brand, name); err != nil {
			return fmt.Errorf("назначение производителя для %s: %w", name, err)
		}
	}
	return nil
}
