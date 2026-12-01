// Package domain содержит модель предметной области системы оформления
// заказа обуви и доменную логику (расчёт цены, итоговые маркеры).
package domain

import "time"

// Роли пользователей системы.
const (
	RoleClient  = "client"
	RoleManager = "manager"
	RoleAdmin   = "admin"
)

// Статусы заказа.
const (
	StatusNew            = "новый"
	StatusProcessing     = "в работе"
	StatusReadyForPickup = "готов к выдаче"
	StatusCancelled      = "отменён"
)

// StatusOptions — перечисление статусов заказа в порядке для выбора.
var StatusOptions = []string{
	StatusNew,
	StatusProcessing,
	StatusReadyForPickup,
	StatusCancelled,
}

// CancelReasonOptions — основные причины отказа при отмене заказа
// администратором/менеджером. Последний пункт «Другое» открывает
// свободный ввод причины в интерфейсе.
var CancelReasonOptions = []string{
	"Клиент отказался от заказа",
	"Недостаточно товара на складе",
	"Ошибка в оформлении заказа",
	"Сбой в обработке заказа",
	"Другое",
}

// CancelReasonOther — значение выбора «Другое», при котором интерфейс
// показывает поле для ввода своей причины.
const CancelReasonOther = "Другое"

// User — пользователь системы. Авторизация по ТЗ производится
// только по логину из списка пользователей, пароль не требуется.
type User struct {
	ID         int64
	Login      string
	FirstName  string
	LastName   string
	MiddleName string
	Role       string
}

// FullName возвращает ФИО пользователя.
func (u User) FullName() string {
	return u.LastName + " " + u.FirstName + " " + u.MiddleName
}

// Category — категория обуви (туфли, ботинки, сапоги, кроссовки).
type Category struct {
	ID   int64
	Name string
}

// Model — модель обуви из каталога.
type Model struct {
	ID          int64
	CategoryID  int64
	Name        string
	Brand       string
	Composition string
	Description string
	ImagePath   string
	BasePrice   int64 // цена без скидки, в копейках
}

// Size — наименование размера обуви.
type Size struct {
	ID   int64
	Name string
}

// Stock — доступное для заказа количество по сочетанию модель + размер.
type Stock struct {
	ID      int64
	ModelID int64
	SizeID  int64
	Quantity int
}

// CatalogItem — позиция каталога для главной формы:
// поля модели плюс вычисленные значений (цена со скидкой, итог по количеству).
type CatalogItem struct {
	ModelID      int64
	CategoryID   int64
	CategoryName string
	Name         string
	Brand        string
	Composition  string
	Description  string
	ImagePath    string
	BasePrice    int64
	// PriceWithDiscount — цена товара с учётом скидки, в копейках.
	PriceWithDiscount int64
	// TotalStock — суммарное количество пар по всем размерам.
	TotalStock int
	// QuantityLabel — «много»/«мало» по правилу ТЗ.
	QuantityLabel string
	// LowStock — подсветка товаров с количеством не более трёх пар.
	LowStock bool
}

// ModelDetail — карточка товара на форме просмотра данных выбранного объекта.
type ModelDetail struct {
	CatalogItem
	// Sizes — доступные для заказа размеры с актуальным остатком.
	Sizes []SizeStock
	// SizeChart — полный размерный ряд модели.
	SizeChart []Size
}

// SizeStock — размер модели с доступным для заказа количеством.
type SizeStock struct {
	SizeID  int64
	SizeName string
	Quantity int
}

// Order — заказ клиента.
type Order struct {
	ID          int64
	Number      string
	OrderDate   time.Time
	UserID      int64
	Status      string
	CancelReason string
	Items       []OrderItem
	// Total — итоговая сумма по заказу, в копейках.
	Total int64
}

// OrderItem — товарная позиция заказа: модель, размер, количество, цена.
type OrderItem struct {
	ID         int64
	OrderID    int64
	ModelID    int64
	ModelName  string
	Brand      string
	SizeID     int64
	SizeName   string
	Quantity   int
	UnitPrice  int64 // цена за единицу товара при оформлении, в копейках
}

// OrderSummary — строка списка заказов с ключевой информацией
// (дата заказа, ФИО клиента) и итоговой суммой.
type OrderSummary struct {
	ID        int64
	Number    string
	OrderDate time.Time
	ClientFIO string
	Status    string
	Total     int64
}

// NewOrderItem — заявка на добавление товарной позиции в заказ.
type NewOrderItem struct {
	ModelID int64
	SizeID  int64
	Quantity int
}
