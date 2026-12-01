package domain

import "time"

// Коэффициент скидки по ТЗ: 25% на товары, по которым отсутствуют
// заказы в предыдущем календарном месяце относительно даты расчёта.
const DiscountPercent = 25

// Пороговые значения по ТЗ:
// «много» — если суммарное количество пар модели больше пяти,
// подсветка — если суммарное количество не более трёх пар.
const (
	ManyStockThreshold = 5
	LowStockThreshold  = 3
)

// PreviousMonthRange возвращает границы предыдущего календарного месяца
// относительно даты now: [start, end), где end — первый день текущего месяца.
func PreviousMonthRange(now time.Time) (start, end time.Time) {
	year, month, _ := now.Date()
	firstOfCurrent := time.Date(year, month, 1, 0, 0, 0, 0, now.Location())
	start = firstOfCurrent.AddDate(0, -1, 0)
	end = firstOfCurrent
	return start, end
}

// PriceWithDiscount рассчитывает цену товара (в копейках) с учётом скидки:
// скидка 25% применяется, если в предыдущем календарном месяце
// по товару отсутствуют заказы.
func PriceWithDiscount(basePrice int64, orderedInPrevMonth bool) int64 {
	if orderedInPrevMonth {
		// Без скидки — товар заказывали в предыдущем месяце.
		return basePrice
	}
	// Цена со скидки 25%. Все расчёты — в копейках: сначала умножение,
	// потом целочисленное деление, поэтому дробные копейки округляются
	// в меньшую сторону (погрешность не более 1 копейки).
	return basePrice * (100 - DiscountPercent) / 100
}

// QuantityLabel возвращает итог по количеству пар модели:
// «много», если суммарное количество больше пяти, иначе «мало».
func QuantityLabel(totalStock int) string {
	if totalStock > ManyStockThreshold {
		return "много"
	}
	return "мало"
}

// IsLowStock проверяет, требуется ли подсветить товар светло-красным
// цветом: доступное для заказа количество не более трёх пар.
func IsLowStock(totalStock int) bool {
	return totalStock <= LowStockThreshold
}
