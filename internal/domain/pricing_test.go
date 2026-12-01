package domain

import (
	"testing"
	"time"
)

// TestPriceWithDiscount проверяет алгоритм расчёта цены со скидкой.
func TestPriceWithDiscount(t *testing.T) {
	tests := []struct {
		name         string
		basePrice    int64
		orderedInPrev bool
		want         int64
	}{
		{"скидка 25% применяется без заказов в прошлом месяце", 225000, false, 168750},
		{"без скидки при наличии заказов в прошлом месяце", 225000, true, 225000},
		{"цена 1000 копеек со скидкой", 1000, false, 750},
		{"цена 1000 копеек без скидки", 1000, true, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PriceWithDiscount(tt.basePrice, tt.orderedInPrev)
			if got != tt.want {
				t.Errorf("PriceWithDiscount(%d, %v) = %d, хотим %d",
					tt.basePrice, tt.orderedInPrev, got, tt.want)
			}
		})
	}
}

// TestPreviousMonthRange проверяет границы предыдущего календарного месяца.
func TestPreviousMonthRange(t *testing.T) {
	// 15 ноября 2026 года: предыдущий месяц — октябрь.
	now := time.Date(2026, 11, 15, 10, 30, 0, 0, time.UTC)
	start, end := PreviousMonthRange(now)
	if start.Year() != 2026 || start.Month() != time.October || start.Day() != 1 {
		t.Errorf("неверная нижняя граница: %v", start)
	}
	if end.Year() != 2026 || end.Month() != time.November || end.Day() != 1 {
		t.Errorf("неверная верхняя граница: %v", end)
	}

	// Перенос года: 10 января — предыдущий месяц — декабрь прошлого года.
	now = time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	start, end = PreviousMonthRange(now)
	if start.Year() != 2025 || start.Month() != time.December {
		t.Errorf("неверные границы для января: start=%v", start)
	}
	if end.Year() != 2026 || end.Month() != time.January {
		t.Errorf("неверные границы для января: end=%v", end)
	}
}

// TestQuantityLabel проверяет итог «много»/«мало».
func TestQuantityLabel(t *testing.T) {
	if got := QuantityLabel(6); got != "много" {
		t.Errorf("QuantityLabel(6) = %q, хотим «много»", got)
	}
	if got := QuantityLabel(5); got != "мало" {
		t.Errorf("QuantityLabel(5) = %q, хотим «мало»", got)
	}
	if got := QuantityLabel(0); got != "мало" {
		t.Errorf("QuantityLabel(0) = %q, хотим «мало»", got)
	}
}

// TestIsLowStock проверяет подсветку товаров с остатком не более трёх пар.
func TestIsLowStock(t *testing.T) {
	if !IsLowStock(3) {
		t.Error("3 пары должны быть подсвечены")
	}
	if IsLowStock(4) {
		t.Error("4 пары подсвечивать не должны")
	}
}
