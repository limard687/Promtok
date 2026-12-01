#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Генерация руководства пользователя системы Promtok (PDF)
с иллюстрациями: архитектура, навигация, ER-диаграмма, алгоритм цены,
макеты экранов интерфейса."""

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import FancyBboxPatch, FancyArrowPatch, Rectangle
from matplotlib.backends.backend_pdf import PdfPages
import matplotlib.image as mpimg
import os

# Цвета дизайн-системы Promtok.
C_PRIMARY = "#1f4e79"
C_PRIMARY_D = "#16395a"
C_ACCENT = "#2e75b6"
C_BG = "#f4f6f8"
C_SURFACE = "#ffffff"
C_TEXT = "#1c2733"
C_MUTED = "#6b7a89"
C_BORDER = "#d7dee5"
C_DANGER = "#b3261e"
C_LOW = "#f8d7da"
C_OK = "#1e7e34"

OUT_DIR = "/home/user/promtok/docs/manual_imgs"
os.makedirs(OUT_DIR, exist_ok=True)


# --------------------------------------------------------------------------
# Общие helpers
# --------------------------------------------------------------------------

def box(ax, x, y, w, h, text="", fc=C_SURFACE, ec=C_PRIMARY, fs=9,
        bold=False, tc=C_TEXT, radius=0.02, style="round,pad=0.006", lw=1.4):
    p = FancyBboxPatch((x, y), w, h, boxstyle=style, linewidth=lw,
                       edgecolor=ec, facecolor=fc)
    ax.add_patch(p)
    if text:
        ax.text(x + w / 2, y + h / 2, text, ha="center", va="center",
                fontsize=fs, fontweight="bold" if bold else "normal", color=tc)


def arrow(ax, x1, y1, x2, y2, color=C_ACCENT, lw=1.6):
    ax.add_patch(FancyArrowPatch((x1, y1), (x2, y2), arrowstyle="-|>",
                                 mutation_scale=14, linewidth=lw, color=color))


# --------------------------------------------------------------------------
# 1. Архитектурная схема
# --------------------------------------------------------------------------

def render_arch():
    fig, ax = plt.subplots(figsize=(11, 6.2))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 56)
    ax.axis("off")
    ax.set_title("Архитектура системы Promtok", fontsize=14, fontweight="bold",
                 color=C_PRIMARY_D, pad=10)

    # Уровни систем.
    box(ax, 6, 40, 22, 12, "Пользователь\n(браузер)", fs=10, bold=True)
    box(ax, 38, 40, 24, 12, "HTTP-сервер\nGo (net/http)", fs=10, bold=True,
        fc="#e8f1f8")
    box(ax, 68, 40, 26, 12, "Модули приложения\nconfig, domain, httpapi", fs=9.5,
        bold=True, fc="#e8f1f8")
    box(ax, 6, 14, 22, 11, "Фронтенд\nHTML/CSS/JS\nhtml/template", fs=9.5,
        bold=True, fc="#f4f8fc")
    box(ax, 38, 14, 24, 11, "Хранилище данных\nstore (database/sql)", fs=9.5,
        bold=True, fc="#f4f8fc")
    box(ax, 68, 14, 26, 11, "СУБД PostgreSQL\nтаблицы в 3NF", fs=9.5, bold=True,
        fc="#e9f7ed", ec=C_OK)

    # Пользователь -> сервер.
    arrow(ax, 28, 46, 38, 46)
    ax.text(33, 47.4, "HTTP-запрос", ha="center", fontsize=8.5, color=C_MUTED)
    # Сервер -> модули.
    arrow(ax, 62, 46, 68, 46)
    ax.text(65, 47.4, "обработка", ha="center", fontsize=8.5, color=C_MUTED)
    # Сервер -> фронтенд (статические файлы и шаблоны).
    arrow(ax, 50, 40, 50, 25)
    ax.text(51.4, 32.5, "HTML-страницы\n+ /api/catalog (JSON)", ha="left",
            fontsize=8.5, color=C_MUTED)
    # Модули -> хранилище.
    arrow(ax, 75, 39, 75, 25.5)
    ax.text(76.4, 32, "SQL-запросы\n( миграции, каталог,\n заказы )", ha="left",
            fontsize=8.5, color=C_MUTED)
    # Хранилище -> СУБД.
    arrow(ax, 50, 19, 68, 19)
    ax.text(59, 20.2, "SQL", ha="center", fontsize=8.5, color=C_MUTED)

    ax.text(50, 6,
            "Данные (каталог, остатки, заказы, пользователи) хранятся в PostgreSQL;\n"
            "сессия авторизации — на сервере, логи — JSON через slog.",
            ha="center", fontsize=9, color=C_MUTED)
    path = os.path.join(OUT_DIR, "arch.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


# --------------------------------------------------------------------------
# 2. Схема навигации (последовательный интерфейс)
# --------------------------------------------------------------------------

def render_nav():
    fig, ax = plt.subplots(figsize=(11, 6.4))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 56)
    ax.axis("off")
    ax.set_title("Схема навигации между окнами системы", fontsize=14,
                 fontweight="bold", color=C_PRIMARY_D, pad=10)

    nodes = [
        (8, 44, "Вход\n(логин)"),
        (24, 44, "Каталог\n(главная форма)"),
        (44, 44, "Форма просмотра\ntoвара"),
        (66, 44, "Оформление\nзаказа"),
        (84, 44, "Заказы\n(история)"),
        (44, 18, "Список заказов\n(Менеджер/Админ)"),
        (66, 18, "Состав заказа\n(позиция, итог)"),
        (84, 18, "Редактирование\n(Администратор)"),
    ]
    for x, y, t in nodes:
        fc = "#e9f7ed" if "Менеджер" in t or "Администратор" in t or "Админ" in t else "#e8f1f8"
        box(ax, x, y, 13, 9, t, fs=8.6, bold=True, fc=fc)

    # Прямые переходы.
    arrow(ax, 21, 48.5, 24, 48.5)
    arrow(ax, 37, 48.5, 44, 48.5)
    arrow(ax, 57, 48.5, 66, 48.5)
    arrow(ax, 79, 48.5, 84, 48.5)
    # С каталога напрямую в список заказов (по уже созданным заказам).
    arrow(ax, 30.5, 44, 50, 23, lw=1.2)
    ax.text(33, 35, "навигация «Заказы»", fontsize=8, color=C_MUTED, rotation=35)
    # Список -> состав -> редактирование.
    arrow(ax, 57, 22.5, 66, 22.5)
    arrow(ax, 79, 22.5, 84, 22.5)
    # Кнопка «Назад».
    ax.text(10, 36, "Кнопка «Назад» на каждом окне\nвозвращает на предыдущую страницу",
            fontsize=9, color=C_PRIMARY_D, fontweight="bold")
    arrow(ax, 26, 40.5, 15, 40.5, color=C_DANGER, lw=1.8)
    ax.text(18, 38.4, "«Назад»", fontsize=8.5, color=C_DANGER)

    path = os.path.join(OUT_DIR, "nav.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


# --------------------------------------------------------------------------
# 3. ER-диаграмма (переиспользуем схему из скрипта er_diagram)
# --------------------------------------------------------------------------

def render_er():
    import sys
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    from er_diagram import TABLES, RELATIONS, POSITIONS, draw_table

    fig, ax = plt.subplots(figsize=(12.6, 7.4))
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    ax.axis("off")
    ax.set_title("ER-диаграмма базы данных Promtok", fontsize=13,
                 fontweight="bold", color=C_PRIMARY_D, pad=10)
    bounds = {}
    for name, attrs in TABLES.items():
        x, y = POSITIONS[name]
        x, y, w, h = draw_table(ax, name, attrs, x, y)
        bounds[name] = (x, y, w, h)
    for parent, child, pk, fk, *_rest in RELATIONS:
        px, py, pw, ph = bounds[parent]
        cx, cy, cw, ch = bounds[child]
        arrow(ax, px + pw, py + ph / 2, cx, cy + ch / 2, color=C_ACCENT, lw=1.1)
    path = os.path.join(OUT_DIR, "er.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


# --------------------------------------------------------------------------
# 4. Алгоритм расчёта цены со скидкой
# --------------------------------------------------------------------------

def render_pricing():
    fig, ax = plt.subplots(figsize=(10, 6.4))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 62)
    ax.axis("off")
    ax.set_title("Алгоритм расчёта цены товара с учётом скидки", fontsize=14,
                 fontweight="bold", color=C_PRIMARY_D, pad=10)

    box(ax, 34, 50, 32, 8, "Цена товара (в копейках)\n+ запрос на расчёт", fs=9.5, bold=True,
        fc="#e8f1f8")
    arrow(ax, 50, 50, 50, 44)

    # Условие: были заказы в прошлом месяце?
    diamond = FancyBboxPatch((36, 34), 28, 8, boxstyle="round,pad=0.02",
                              linewidth=1.6, edgecolor=C_PRIMARY,
                              facecolor="#fff7e6")
    ax.add_patch(diamond)
    ax.text(50, 38, "Есть заказы по товару\nв прошлом календарном месяце?",
            ha="center", va="center", fontsize=8.6, color=C_TEXT, fontweight="bold")
    arrow(ax, 50, 44, 50, 42)

    # Нет -> скидка.
    arrow(ax, 36, 38, 24, 38, color=C_OK)
    ax.text(28, 40.4, "Нет", ha="center", fontsize=9, color=C_OK, fontweight="bold")
    box(ax, 4, 32, 20, 8, "Скидка 25%\nцена × 0.75", fs=9.5, bold=True,
        fc="#e9f7ed", ec=C_OK)

    # Да -> без скидки.
    arrow(ax, 64, 38, 76, 38, color=C_DANGER)
    ax.text(70, 40.4, "Да", ha="center", fontsize=9, color=C_DANGER, fontweight="bold")
    box(ax, 68, 32, 24, 8, "Цена без скидки\n(товар заказывали\nв прошлом месяце)",
        fs=9, bold=True, fc="#fdecea", ec=C_DANGER)

    # Правила вывода каталога.
    box(ax, 4, 12, 44, 14,
        "Итог по количеству пар модели:\n"
        "«много» — если суммарное количество > 5,\n"
        "«мало» — если 5 или менее",
        fs=9, fc="#f4f8fc")
    box(ax, 54, 12, 42, 14,
        "Подсветка товаров:\n"
        "светло-красным — если доступное количество\n"
        "(суммарно по всем размерам) ≤ 3 пар",
        fs=9, fc=C_LOW, ec=C_DANGER)

    ax.text(50, 5,
            "Расчёт выполняется в коде (internal/domain/pricing.go) и покрыт unit-тестами.",
            ha="center", fontsize=9, color=C_MUTED)
    path = os.path.join(OUT_DIR, "pricing.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


# --------------------------------------------------------------------------
# 5. Макет экранов интерфейса
# --------------------------------------------------------------------------

def draw_chrome(ax, title, fio=None, show_nav=True):
    """Рисует окно приложения: шапку, навигацию, ФИО справа."""
    # Внешнее окно.
    ax.add_patch(Rectangle((2, 2), 96, 96 - 4, facecolor=C_BG,
                           edgecolor=C_BORDER, linewidth=1.4))
    # Шапка.
    ax.add_patch(Rectangle((2, 84), 96, 10, facecolor=C_PRIMARY, edgecolor="none"))
    ax.text(6, 89, "Promtok", fontsize=11, fontweight="bold", color="white",
            va="center")
    ax.add_patch(Rectangle((15, 86.5), 2.4, 5, facecolor="#2e75b6", edgecolor="none"))
    if show_nav:
        ax.text(24, 89, "Каталог", fontsize=9, color="#dce8f2", va="center")
        ax.text(36, 89, "Заказы", fontsize=9, color="#dce8f2", va="center")
    if fio:
        ax.text(82, 89, fio, fontsize=8.5, color="white", va="center",
                ha="right", fontweight="bold")
        ax.text(79, 89, "Выйти", fontsize=8.5, color="#b9cde2", va="center")
    # Заголовок страницы.
    ax.text(8, 78.5, title, fontsize=11.5, fontweight="bold",
            color=C_PRIMARY_D, va="center")


def render_screen_catalog():
    fig, ax = plt.subplots(figsize=(6.6, 7.2))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 100)
    ax.axis("off")
    draw_chrome(ax, "Каталог обуви", fio="Иванов Иван Иванович")

    # Инструменты: поиск, категория, сортировка.
    for x, lbl, w in [(6, "Поиск", 24), (32, "Категория", 22), (56, "Сортировка", 32)]:
        ax.add_patch(FancyBboxPatch((x, 72), w, 3.6, boxstyle="round,pad=0.2",
                                    linewidth=1.1, edgecolor=C_BORDER,
                                    facecolor=C_SURFACE))
        ax.text(x + 0.8, 73.8, lbl + " ▾", fontsize=7, color=C_MUTED, va="center")

    # Список товаров по макете ТЗ: каждая строка — блок с изображением
    # слева и блоком полей справа.
    rows = [
        ("Стиль", "Классические туфли «Аврора»", "Туфли", "1 687.50 ₽",
         "много", False, "нат. кожа, замша"),
        ("Стиль", "Оксфордские туфли «Бристоль»", "Туфли", "2 085.00 ₽",
         "много", False, "нат. кожа"),
        ("Двигатель", "Кроссовки «Спринт»", "Кроссовки", "1 980.00 ₽",
         "много", False, "текстиль"),
        ("Север", "Утеплённые сапоги «Тайга»", "Сапоги", "2 340.00 ₽",
         "мало", True, "кожа, мех"),
    ]
    top = 67
    row_h = 13.5
    for i, (brand, name, cat, price, qty, low, comp) in enumerate(rows):
        y0 = top - (i + 1) * row_h
        fc = C_LOW if low else C_SURFACE
        ax.add_patch(Rectangle((4, y0), 95, row_h - 1, facecolor=fc,
                               edgecolor=C_BORDER))
        # Блок изображения слева.
        ax.add_patch(Rectangle((5.5, y0 + 1.4), 15, row_h - 3.8,
                               facecolor="#eef2f6", edgecolor=C_BORDER))
        ax.text(13, y0 + row_h / 2, "[ фото ]", fontsize=6, color=C_MUTED,
                va="center", ha="center")
        # Блок полей справа: Production/Name по центру, затем
        # Категория, Количество, Состав; Цена — в самый конец, справа.
        tx = 22.5
        y_base = y0 + row_h - 3.6
        # Производство и Наименование — по центру.
        ax.text(tx + 14, y_base, "Производство:", fontsize=6.1, color=C_MUTED,
                va="center", ha="center")
        ax.text(tx + 33, y_base, brand, fontsize=6.3, color=C_TEXT,
                va="center", ha="center")
        ax.text(tx + 53, y_base, "Наименование:", fontsize=6.1, color=C_MUTED,
                va="center", ha="center")
        ax.text(tx + 72, y_base, name, fontsize=6.4, color=C_PRIMARY_D,
                va="center", ha="center", fontweight="bold")
        ax.text(tx, y_base - 3.2, "Категория:", fontsize=6.1, color=C_MUTED,
                va="center")
        ax.text(tx + 17, y_base - 3.2, cat, fontsize=6.3, color=C_TEXT, va="center")
        ax.text(tx, y_base - 6.4, "Количество:", fontsize=6.1, color=C_MUTED,
                va="center")
        ax.text(tx + 17, y_base - 6.4, qty, fontsize=6.4,
                color=C_DANGER if low else C_OK, va="center", fontweight="bold")
        ax.text(tx, y_base - 9.6, "Состав:", fontsize=6.1, color=C_MUTED,
                va="center")
        ax.text(tx + 17, y_base - 9.6, comp, fontsize=6.2, color=C_TEXT,
                va="center")
        # Цена — самый конец строки, справа.
        ax.text(96.5, y_base, "Цена со скидки:", fontsize=6.1, color=C_MUTED,
                va="center", ha="right")
        ax.text(96.5, y_base - 2.8, price, fontsize=6.7,
                color=C_PRIMARY_D, va="center", ha="right", fontweight="bold")
    ax.text(50, 12,
            "Строки с доступным количеством ≤ 3 пар\n"
            "подсвечиваются светло-красным",
            ha="center", fontsize=7.5, color=C_DANGER, fontweight="bold")
    ax.text(50, 5, "Нажатие на наименование открывает форму просмотра товара",
            ha="center", fontsize=7, color=C_MUTED)

    path = os.path.join(OUT_DIR, "screen_catalog.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


def render_screen_product():
    fig, ax = plt.subplots(figsize=(6.4, 7.2))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 100)
    ax.axis("off")
    draw_chrome(ax, "Классические туфли «Аврора»", fio="Иванов Иван Иванович")
    ax.text(8, 75.5, "← Назад к каталогу", fontsize=8, color=C_ACCENT)

    # Изображение слева.
    ax.add_patch(Rectangle((6, 40), 30, 30, facecolor="#eef2f6",
                           edgecolor=C_BORDER))
    ax.text(21, 55, "[ фото товара ]", fontsize=8, color=C_MUTED,
            ha="center", va="center")
    # Информация справа.
    rows = [
        ("Категория:", "Туфли"),
        ("Производство:", "Стиль"),
        ("Цена со скидкой:", "1 687.50 ₽"),
        ("Состав:", "натуральная кожа, замша"),
        ("Количество пар:", "много"),
    ]
    for i, (lbl, val) in enumerate(rows):
        ax.text(42, 72 - i * 5.4, lbl, fontsize=7.6, color=C_MUTED)
        ax.text(62, 72 - i * 5.4, val, fontsize=7.8, color=C_TEXT,
                fontweight="bold" if i == 2 else "normal")
    ax.text(42, 44, "Описание: классические туфли на каблуке, универсальный",
            fontsize=6.8, color=C_TEXT, wrap=True)

    # Размерный ряд и форма оформления.
    ax.text(6, 35, "Размерный ряд: 38, 39, 40 — доступны для заказа",
            fontsize=7.5, color=C_MUTED)
    ax.add_patch(FancyBboxPatch((6, 22), 22, 5, boxstyle="round,pad=0.2",
                                linewidth=1.1, edgecolor=C_BORDER,
                                facecolor=C_SURFACE))
    ax.text(17, 24.5, "Размер: 39 ▾", fontsize=7.5, color=C_MUTED, ha="center",
            va="center")
    ax.add_patch(FancyBboxPatch((30, 22), 14, 5, boxstyle="round,pad=0.2",
                                linewidth=1.1, edgecolor=C_BORDER,
                                facecolor=C_SURFACE))
    ax.text(37, 24.5, "Кол-во: 1", fontsize=7.5, color=C_MUTED, ha="center",
            va="center")
    ax.add_patch(FancyBboxPatch((48, 22), 26, 5.4, boxstyle="round,pad=0.2",
                                linewidth=1.2, edgecolor=C_PRIMARY,
                                facecolor=C_PRIMARY))
    ax.text(61, 24.7, "Оформить заказ", fontsize=8.2, color="white", ha="center",
            va="center", fontweight="bold")

    path = os.path.join(OUT_DIR, "screen_product.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


def render_screen_orders():
    fig, ax = plt.subplots(figsize=(6.4, 7.2))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 100)
    ax.axis("off")
    draw_chrome(ax, "Заказы", fio="Петров Пётр Петрович")

    # Заголовок таблицы.
    cols = [(6, "Номер"), (26, "Дата заказа"), (50, "ФИО клиента"), (72, "Статус"), (86, "Итого")]
    for x, t in cols:
        ax.text(x, 74, t, fontsize=7.5, color=C_PRIMARY_D, fontweight="bold")
    ax.plot([6, 94], [72.5, 72.5], color=C_BORDER, lw=1)
    rows = [
        ("P-20261201-0915-a1b2", "01.12.2026", "Иванов Иван Иванович", "новый", "1 687.50 ₽"),
        ("P-DEMO-2", "17.11.2026", "Иванов Иван Иванович", "в работе", "3 960.00 ₽"),
        ("P-DEMO-1", "30.11.2026", "Иванов Иван Иванович", "новый", "2 250.00 ₽"),
    ]
    for i, r in enumerate(rows):
        y = 69 - i * 6.5
        for x, t in zip([6, 26, 50, 72, 86], r):
            ax.text(x, y, t, fontsize=7, color=C_TEXT)
        ax.plot([6, 94], [y - 2.6, y - 2.6], color=C_BORDER, lw=0.6)
    ax.text(8, 40, "Менеджер и Администратор видят все заказы;\n"
                   "клиент — только свои.", fontsize=7.5, color=C_MUTED)
    # Кнопки действий.
    ax.add_patch(FancyBboxPatch((6, 20), 30, 5, boxstyle="round,pad=0.2",
                                linewidth=1.1, edgecolor=C_BORDER,
                                facecolor=C_SURFACE))
    ax.text(21, 22.5, "Добавить позицию", fontsize=7.2, color=C_PRIMARY,
            ha="center", va="center")
    ax.text(6, 12, "Состав заказа: позиция (модель, производство, размер),\n"
                   "количество, цена за единицу, итоговая сумма.",
            fontsize=7, color=C_MUTED)

    path = os.path.join(OUT_DIR, "screen_orders.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


def render_screen_detail():
    fig, ax = plt.subplots(figsize=(6.4, 7.2))
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 100)
    ax.axis("off")
    draw_chrome(ax, "Заказ №P-20261201-0915-a1b2", fio="Сидоров Сидор Сидорович")
    ax.text(8, 75.5, "← Назад к списку заказов", fontsize=8, color=C_ACCENT)

    ax.text(6, 72, "Дата заказа: 01.12.2026     Статус: новый", fontsize=7.8,
            color=C_TEXT)
    # Таблица состава.
    cols = [(6, "Товарная позиция"), (50, "Размер"), (62, "Кол-во"), (72, "Цена"), (82, "Итого")]
    for x, t in cols:
        ax.text(x, 66, t, fontsize=7, color=C_PRIMARY_D, fontweight="bold")
    ax.plot([6, 94], [64.5, 64.5], color=C_BORDER, lw=1)
    rows = [
        ("Классические туфли «Аврора»\nСтиль", "39", "1", "1 687.50 ₽", "1 687.50 ₽"),
    ]
    for i, r in enumerate(rows):
        y = 59 - i * 7
        for x, t in zip([6, 50, 62, 72, 82], r):
            ax.text(x, y, t, fontsize=6.8, color=C_TEXT)
    ax.plot([6, 94], [52.5, 52.5], color=C_BORDER, lw=1)
    ax.text(6, 49.5, "Итоговая сумма по заказу", fontsize=8, color=C_PRIMARY_D,
            fontweight="bold")
    ax.text(82, 49.5, "1 687.50 ₽", fontsize=8.5, color=C_PRIMARY_D,
            fontweight="bold")

    # Редактирование (Администратор).
    ax.text(6, 42, "Редактирование заказа (Администратор):", fontsize=7.5,
            color=C_PRIMARY_D, fontweight="bold")
    ax.add_patch(FancyBboxPatch((6, 34), 26, 4.6, boxstyle="round,pad=0.2",
                                linewidth=1.1, edgecolor=C_BORDER,
                                facecolor=C_SURFACE))
    ax.text(19, 36.3, "Дата: 01.12.2026", fontsize=7, color=C_MUTED,
            ha="center", va="center")
    ax.add_patch(FancyBboxPatch((36, 34), 18, 4.6, boxstyle="round,pad=0.2",
                                linewidth=1.2, edgecolor=C_PRIMARY,
                                facecolor=C_SURFACE))
    ax.text(45, 36.3, "Изменить", fontsize=7, color=C_PRIMARY, ha="center",
            va="center")
    # Отмена.
    ax.text(6, 24, "Отмена заказа: возврат количества на склад", fontsize=7.5,
            color=C_PRIMARY_D, fontweight="bold")
    ax.add_patch(FancyBboxPatch((6, 16), 22, 4.6, boxstyle="round,pad=0.2",
                                linewidth=1.2, edgecolor=C_DANGER,
                                facecolor=C_SURFACE))
    ax.text(17, 18.3, "Отменить заказ", fontsize=7, color=C_DANGER, ha="center",
            va="center")

    path = os.path.join(OUT_DIR, "screen_detail.png")
    fig.savefig(path, dpi=150, bbox_inches="tight", facecolor="white")
    plt.close(fig)
    return path


# --------------------------------------------------------------------------
# Сборка PDF-руководства
# --------------------------------------------------------------------------

def wrap(text, width):
    words, lines, cur = text.split(), [], ""
    for w in words:
        if len(cur) + len(w) + 1 <= width:
            cur = (cur + " " + w).strip()
        else:
            lines.append(cur)
            cur = w
    if cur:
        lines.append(cur)
    return "\n".join(lines)


def build_pdf(images):
    pdf_path = "/home/user/promtok/docs/Promtok_Руководство_пользователя.pdf"
    with PdfPages(pdf_path) as pdf:
        # ---- Первая страница: титул ----
        fig = plt.figure(figsize=(8.27, 11.69))
        fig.suptitle("", y=0.97)
        ax = fig.add_axes([0, 0, 1, 1])
        ax.axis("off")
        ax.add_patch(Rectangle((0, 0.88), 1, 0.12, facecolor=C_PRIMARY, edgecolor="none"))
        ax.text(0.5, 0.78, "Promtok", fontsize=42, fontweight="bold",
                color=C_PRIMARY_D, ha="center")
        ax.text(0.5, 0.70, "Руководство пользователя", fontsize=24,
                color=C_TEXT, ha="center")
        ax.text(0.5, 0.63, "Система оформления заказа обуви", fontsize=15,
                color=C_MUTED, ha="center")
        ax.plot([0.25, 0.75], [0.58, 0.58], color=C_BORDER, lw=1)
        ax.text(0.5, 0.52,
                wrap("В этом руководстве описано, как работает система, "
                     "как её запустить и какие задачи реализованы в соответствии "
                     "с техничением заданием (МДК 01.01. РПМ, 4 курс, 54 ч). "
                     "Система позволяет клиентам выбирать и заказывать одну или "
                     "несколько моделей обуви из каталога.", 78),
                fontsize=11, color=C_TEXT, ha="center", va="center")
        contents = [
            "1.  Как работает система (архитектура)",
            "2.  Запуск системы",
            "3.  Авторизация и роли пользователей",
            "4.  Задание 1 — База данных",
            "5.  Задание 2 — Алгоритм цены и каталог",
            "6.  Задание 3 — Интерфейс оформления заказа",
            "7.  Задание 4 — Менеджер и Администратор",
            "8.  Сообщения, проверка и состав проекта",
        ]
        ax.text(0.1, 0.42, "Содержание", fontsize=14, fontweight="bold",
                color=C_PRIMARY_D)
        for i, t in enumerate(contents):
            ax.text(0.14, 0.37 - i * 0.035, t, fontsize=11, color=C_TEXT)
        ax.text(0.5, 0.06, "Го / PostgreSQL / VS Code", fontsize=10,
                color=C_MUTED, ha="center")
        pdf.savefig(fig)
        plt.close(fig)

        def page(title, body_lines, img=None, img_size=3.0, img_xy=(0.5, 0.5),
                 caption=None):
            fig = plt.figure(figsize=(8.27, 11.69))
            ax = fig.add_axes([0, 0, 1, 1])
            ax.axis("off")
            ax.add_patch(Rectangle((0, 0.955), 1, 0.045, facecolor=C_PRIMARY,
                                   edgecolor="none"))
            ax.text(0.08, 0.93, title, fontsize=15, fontweight="bold",
                    color=C_PRIMARY_D, va="top")
            y = 0.885
            for line in body_lines:
                for sub in line if isinstance(line, list) else [line]:
                    ax.text(0.08, y, sub, fontsize=10, color=C_TEXT, va="top",
                            wrap=True)
                    y -= 0.045 * (1 + sub.count("\n"))
            if img:
                img_w = img_size * 7.0
                img_h = img_w * 0.62
                ax.imshow(mpimg.imread(img), extent=(
                    0.5 - img_w / 7.0, 0.5 + img_w / 7.0,
                    img_xy[1] - img_h / 11.69 * 11.69 / 11.69,
                    img_xy[1]))
                ax.set_xlim(0, 1)
                ax.set_ylim(0, 1)
                ax.axis("off")
                if caption:
                    ax.text(0.5, img_xy[1] - img_h / 11.69 * 11.69 / 11.69 - 0.03,
                            caption, fontsize=9, color=C_MUTED, ha="center")
            pdf.savefig(fig)
            plt.close(fig)

        # ---- 1. Архитектура ----
        page("1. Как работает система",
             [wrap("Система Promtok — это веб-приложение: пользователь открывает "
                   "страницы в браузере, запросы уходят на HTTP-сервер, написанный "
                   "на Go. Сервер обрабатывает запросы, сохраняет и читает данные "
                   "в PostgreSQL. Фронтенд — HTML/CSS/JavaScript без сборщика, "
                   "сгенерирован с помощью html/template.", 82),
                  "Следующая схема показывает, как связаны компоненты системы."],
             img=images["arch"], img_size=5.2, caption="Рис. 1. Архитектура системы Promtok")

        # ---- 2. Запуск ----
        page("2. Запуск системы",
             [[wrap("1) Поднимите базу данных в Docker (из корня проекта):", 82)],
              ["     docker compose up -d"],
              [wrap("2) Создайте конфигурацию (файл .env со случайным секретом сессий):", 82)],
              ["     go run ./cmd/setup"],
              [wrap("3) Запущу сервер:", 82)],
              ["     go run ./cmd/server"],
              [wrap("4) Откройте http://localhost:8080 в браузере. При первом запуске "
                    "сервер автоматически создаёт схему базы и наполняет начальными "
                    "данными: каталог из 6 моделей, пользователи и два демонстрационных "
                    "заказа.", 82)],
              [wrap("Если порт 8080 занят — измените PROMTOK_PORT в файле .env или "
                    "освободите порт.", 82)]],
              None)

        # ---- 3. Авторизация и роли ----
        page("3. Авторизация и роли пользователей",
             [wrap("Вход в систему производится только по логину из списка "
                   "пользователей; пароль по ТЗ вводить не требуется. После входа "
                   "в правом верхнем углу отображается ФИО пользователя. Права "
                   "проверяет сервер — клиент не может управлять заказами других "
                   "пользователей, менеджер и администратор видят все заказы.", 82),
                  "",
                  "Для просмотра каталога вход не обязателен; оформление заказа "
                  "и управление заказами доступны только авторизованным пользователям.",
                  "",
                  "Логины для демонстрационного входа:",
                  "      client    — покупатель (оформление и история своих заказов)",
                  "      manager   — менеджер (все заказы, добавление/удаление позиций)",
                  "      admin     — администратор (всё, что у менеджера, плюс редактирование даты заказа)"],
              None)

        # ---- 4. Задание 1 ----
        page("4. Задание 1 — База данных",
             [wrap("Схема базы данных приведена к третьей нормальной форме со "
                   "ссылочной целостностью. Ведущие таблицы: users (пользователи и "
                   "роли), categories (категории), models (модели с изображением), "
                   "sizes (размерный ряд), stock (доступное количество по сочетанию "
                   "модель+размер), orders (заказы) и order_items (товарные позиции). "
                   "Связи обеспечиваются внешними ключами с ограничениями.", 82),
                  ""],
             img=images["er"], img_size=5.6, caption="Рис. 2. ER-диаграмма базы данных")

        # ---- 5. Задание 2 ----
        page("5. Задание 2 — Алгоритм цены и каталог",
             [wrap("Главная форма выводит каталог моделей: изображение, категория, "
                   "наименование, производство, состав, цена со скидкой и количество "
                   "пар («много» — больше пяти, «мало» — пять или менее). При "
                   "отсутствии изображения показывается заглушка picture.png. Товары "
                   "с доступным количеством не более трёх пар подсвечиваются "
                   "светло-красным.", 82),
                  ""],
             img=images["pricing"], img_size=4.6,
             caption="Рис. 3. Алгоритм расчёта цены со скидкой и правила каталога")

        # ---- 6. Задание 3 ----
        page("6. Задание 3 — Интерфейс оформления заказа",
             [wrap("Интерфейс является последовательным: между окнами можно "
                   "перемещаться вперёд и назад (кнопка «Назад»), каждый экран имеет "
                   "свой заголовок. Авторизованные пользователи могут сортировать "
                   "товары по цене, фильтровать по категории и искать по наименованию "
                   "и описанию — всё в реальном времени, совместно, без кнопки «найти».", 82),
                  ""],
             img=images["nav"], img_size=5.4,
             caption="Рис. 4. Навигация между окнами системы")

        # ---- 7. Экраны (задания 2–3) ----
        page("7. Экран каталога и форма товара",
             [wrap("Главная форма показывает список товаров в виде таблицы "
                   "соответствующей макету ТЗ: столбцы «Изображение, Категория, "
                   "Наименование, Производство, Состав, Цена со скидкой, Количество» "
                   "(много/мало). Строки с доступным количеством не более трёх пар "
                   "подсвечиваются светло-красным. Нажатие на наименование товара "
                   "открывает форму просмотра: изображение, производство, наименование, "
                   "категория, цена со скидки, состав, описание, размерный ряд и "
                   "доступные для заказа размеры. На этой форме выбирается размер и "
                   "количество, после чего выполняется оформление заказа.", 82),
                  ""],
             None)
        # Страница с двумя изображениями.
        fig = plt.figure(figsize=(8.27, 11.69))
        ax = fig.add_axes([0, 0, 1, 1])
        ax.axis("off")
        ax.add_patch(Rectangle((0, 0.955), 1, 0.045, facecolor=C_PRIMARY, edgecolor="none"))
        ax.text(0.08, 0.93, "7. Экран каталога и форма товара (иллюстрации)",
                fontsize=15, fontweight="bold", color=C_PRIMARY_D, va="top")
        for img_key, x0 in [("screen_catalog", 0.04), ("screen_product", 0.55)]:
            ax.imshow(mpimg.imread(images[img_key]), extent=(x0, x0 + 0.42, 0.10, 0.75))
        ax.text(0.25, 0.065, "Рис. 5. Главная форма — каталог обуви", fontsize=9,
                color=C_MUTED, ha="center")
        ax.text(0.76, 0.065, "Рис. 6. Форма просмотра товара", fontsize=9,
                color=C_MUTED, ha="center")
        pdf.savefig(fig)
        plt.close(fig)

        # ---- 8. Задание 4 ----
        page("8. Задание 4 — Менеджер и Администратор",
             [wrap("В интерфейсах Менеджера и Администратора доступен список "
                   "заказов с датой заказа и ФИО клиента. В заказ можно добавлять "
                   "новые позиции (выбор из каталога с поиском по наименованию, "
                   "форма просмотра, выбор размера и количества) и удалять "
                   "существующие. Состав заказа показывает товарную позицию (модель — "
                   "наименование и производство, размер), количество, цену за единицу "
                   "и итоговую сумму. Администратор additionally может изменять дату "
                   "заказа и удалять позиции.", 82)],
             None)
        # Экраны ролей.
        fig = plt.figure(figsize=(8.27, 11.69))
        ax = fig.add_axes([0, 0, 1, 1])
        ax.axis("off")
        ax.add_patch(Rectangle((0, 0.955), 1, 0.045, facecolor=C_PRIMARY, edgecolor="none"))
        ax.text(0.08, 0.93, "8. Экран списка заказов и состав заказа",
                fontsize=15, fontweight="bold", color=C_PRIMARY_D, va="top")
        for img_key, x0 in [("screen_orders", 0.04), ("screen_detail", 0.55)]:
            ax.imshow(mpimg.imread(images[img_key]), extent=(x0, x0 + 0.42, 0.10, 0.75))
        ax.text(0.25, 0.065, "Рис. 7. Список заказов (Менеджер/Администратор)",
                fontsize=9, color=C_MUTED, ha="center")
        ax.text(0.76, 0.065, "Рис. 8. Состав заказа и редактирование",
                fontsize=9, color=C_MUTED, ha="center")
        pdf.savefig(fig)
        plt.close(fig)

        # ---- 9. Сообщения, проверка, состав ----
        page("9. Сообщения, проверка и состав проекта",
             [wrap("Окна сообщений раздельны по типам: ошибка (✗), предупреждение (⚠), "
                   "информация (ℹ) и успех (✓) — с соответствующими заголовками и "
                   "пиктограммами. Сообщения содержат информацию об ошибке и способы "
                   "её исправления. Некорректный ввод в текстовые поля блокируется "
                   "с подсказкой.", 82),
                  "",
                  "Проверка работы:",
                  "      go vet ./...         — статический анализ",
                  "      go test -race ./...  — unit- и интеграционные тесты",
                  "",
                  "Состав проекта:",
                  "      cmd/          — запуск сервера и настройки",
                  "      internal/     — конфигурация, доменная логика, store, HTTP-API",
                  "      web/          — шаблоны и статика интерфейса",
                  "      sql/          — скрипт базы данных со схемой и данными",
                  "      1c/           — файл конфигурации с данными (.dt) для 1С",
                  "      docs/         — ER-диаграмма, API, план, это руководство",
                  "",
                  "Практические результаты ТЗ: README.md, исходный код, исполняемый "
                  "файл, скрипт БД с данными, файл .dt, ER-диаграмма в PDF."],
             None)

    return pdf_path


def main():
    images = {
        "arch": render_arch(),
        "nav": render_nav(),
        "er": render_er(),
        "pricing": render_pricing(),
        "screen_catalog": render_screen_catalog(),
        "screen_product": render_screen_product(),
        "screen_orders": render_screen_orders(),
        "screen_detail": render_screen_detail(),
    }
    path = build_pdf(images)
    print("Руководство пользователя:", path)


if __name__ == "__main__":
    main()
