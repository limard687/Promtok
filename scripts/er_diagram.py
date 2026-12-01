#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Генерация ER-диаграммы базы данных системы оформления заказа обуви
Promtok в формате PDF. Таблицы, их атрибуты, ключи и связи."""

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import FancyBboxPatch, FancyArrowPatch

# Определение таблиц: название, список атрибутов ((имя, тип ключа, тип)),
# где тип ключа: "PK" — первичный, "FK" — внешний, "" — обычный атрибут.
TABLES = {
    "users": [
        ("id", "PK", "bigint"),
        ("login", "", "text"),
        ("first_name", "", "text"),
        ("last_name", "", "text"),
        ("middle_name", "", "text"),
        ("role", "", "text"),
    ],
    "categories": [
        ("id", "PK", "bigint"),
        ("name", "", "text"),
    ],
    "models": [
        ("id", "PK", "bigint"),
        ("category_id", "FK", "bigint"),
        ("name", "", "text"),
        ("brand", "", "text"),
        ("composition", "", "text"),
        ("description", "", "text"),
        ("image_path", "", "text"),
        ("base_price", "", "bigint"),
    ],
    "sizes": [
        ("id", "PK", "bigint"),
        ("name", "", "text"),
    ],
    "stock": [
        ("id", "PK", "bigint"),
        ("model_id", "FK", "bigint"),
        ("size_id", "FK", "bigint"),
        ("quantity", "", "integer"),
    ],
    "orders": [
        ("id", "PK", "bigint"),
        ("number", "", "text"),
        ("order_date", "", "timestamptz"),
        ("user_id", "FK", "bigint"),
        ("status", "", "text"),
        ("cancel_reason", "", "text"),
    ],
    "order_items": [
        ("id", "PK", "bigint"),
        ("order_id", "FK", "bigint"),
        ("model_id", "FK", "bigint"),
        ("size_id", "FK", "bigint"),
        ("quantity", "", "integer"),
        ("unit_price", "", "bigint"),
    ],
}

# Связи: (таблица-родитель, таблица-ребёнок, атрибут-родитель, атрибут-ребёнок,
#         x_родитель, y_родитель, x_ребёнок, y_ребёнок, метка)
RELATIONS = [
    ("categories", "models", "id", "category_id", 0.12, 0.05, 0.12, 0.05, "1 : N"),
    ("sizes", "stock", "id", "size_id", 0.86, 0.40, 0.86, 0.40, "1 : N"),
    ("models", "stock", "id", "model_id", 0.40, 0.05, 0.40, 0.05, "1 : N"),
    ("users", "orders", "id", "user_id", 0.40, 0.86, 0.40, 0.86, "1 : N"),
    ("orders", "order_items", "id", "order_id", 0.72, 0.86, 0.28, 0.86, "1 : N"),
    ("models", "order_items", "id", "model_id", 0.72, 0.05, 0.28, 0.05, "1 : N"),
    ("sizes", "order_items", "id", "size_id", 0.86, 0.72, 0.28, 0.72, "1 : N"),
]

# Размещение таблиц на диаграмме (x, y — левый верхний угол).
POSITIONS = {
    "users": (0.06, 0.88),
    "categories": (0.06, 0.50),
    "models": (0.34, 0.50),
    "sizes": (0.64, 0.50),
    "stock": (0.64, 0.10),
    "orders": (0.34, 0.88),
    "order_items": (0.60, 0.88),
}

TABLE_W = 0.20
ROW_H = 0.042


def table_height(rows):
    return 0.035 + ROW_H * len(rows)


def draw_table(ax, name, attrs, x, y):
    w = TABLE_W
    h = table_height(attrs)
    box = FancyBboxPatch((x, y), w, h, boxstyle="round,pad=0.004",
                         linewidth=1.6, edgecolor="#1f4e79", facecolor="#f4f8fc")
    ax.add_patch(box)
    # Заголовок таблицы.
    ax.text(x + w / 2, y + h - 0.008, name, ha="center", va="top",
            fontsize=11, fontweight="bold", color="#1f4e79")
    # Атрибуты.
    for i, (attr, key, typ) in enumerate(attrs):
        row_y = y + h - 0.035 - ROW_H * i
        prefix = f"[{key}] " if key else ""
        suffix = f"  ({typ})" if typ else ""
        style = "bold" if key else "normal"
        color = "#8a1c12" if key == "PK" else ("#16395a" if key == "FK" else "#1c2733")
        ax.text(x + 0.006, row_y, prefix + attr + suffix, ha="left", va="top",
                fontsize=8.2, fontweight=style, color=color)
    return x, y, w, h


def main():
    fig, ax = plt.subplots(figsize=(16.5, 11.7))  # A3-ish, landscape.
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    ax.axis("off")
    ax.set_title("ER-диаграмма. Система оформления заказа обуви Promtok",
                 fontsize=17, fontweight="bold", color="#16395a", pad=14)
    ax.text(0.5, 0.955,
            "Связи обозначают: [PK] — первичный ключ, [FK] — внешний ключ (ссылочная целостность)",
            ha="center", fontsize=9.5, color="#6b7a89")

    # Рисуем таблицы и запоминаем их границы для связей.
    bounds = {}
    for name, attrs in TABLES.items():
        x, y = POSITIONS[name]
        x, y, w, h = draw_table(ax, name, attrs, x, y)
        bounds[name] = (x, y, w, h)

    # Рисуем связи.
    for parent, child, pk, fk, x1, y1, x2, y2, label in RELATIONS:
        px, py, pw, ph = bounds[parent]
        cx, cy, cw, ch = bounds[child]
        # Координаты центров по реальным позициям таблиц.
        p_x = px + pw
        p_y = py + ph / 2
        c_x = cx
        c_y = cy + ch / 2
        # Небольшие смещения, чтобы линии не ложились на таблицы.
        dx = 0.03
        arrow = FancyArrowPatch((p_x, p_y), (c_x - dx, c_y),
                                arrowstyle="-|>", mutation_scale=14,
                                linewidth=1.3, color="#2e75b6")
        ax.add_patch(arrow)
        mx, my = (p_x + c_x - dx) / 2, (p_y + c_y) / 2
        ax.text(mx + 0.005, my + 0.01, label, fontsize=8.5,
                color="#2e75b6", ha="center", va="bottom", fontweight="bold")

    fig.savefig("/home/user/promtok/docs/er_diagram.pdf", format="pdf",
                bbox_inches="tight", facecolor="white")
    print("ER-диаграмма сохранена: docs/er_diagram.pdf")


if __name__ == "__main__":
    main()
