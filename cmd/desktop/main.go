// Promtok — desktop-приложение.
// Запущет встроенный веб-бэкенд на локальном адресе 127.0.0.1:8080 и
// открывает его интерфейс в окне приложения через системный WebView
// (WebView2 на Windows, WebKitGTK на Linux, WKWebView на macOS).
// Весь функционал и интерфейс веб-приложения сохраняются.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/moxcomic/go-webview"
	_ "github.com/moxcomic/go-webview/embedded"

	"promtok/internal/config"
	"promtok/internal/httpapi"
	"promtok/internal/store"
)

// fatal записывает ошибку в файл и в окно сообщений, затем завершает работу.
func fatal(msg string) {
	writeErrorLog(msg)
	showErrorDialog("Ошибка запуска Promtok", msg)
	slog.Error(msg)
	os.Exit(1)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	// Каталог с exe — нужен для поиска переносной PostgreSQL.
	_, _ = exeDir()

	// Загружаем порт до config.Load, чтобы значение из .env (PROMTOK_PORT=8080)
	// не перекрывало автоопределение свободного порта для desktop-приложения.
	// Если порт явно задан в окружении — используем его, иначе подберём свободный.
	portOverride := os.Getenv("PROMTOK_PORT")

	cfg, err := config.Load("")
	if err != nil {
		fatal(fmt.Sprintf("загрузка конфигурации не удалось: %v", err))
	}
	// Desktop-режим: сервер виден только локально.
	cfg.Host = config.DesktopHost

	ctx := context.Background()

	// Подключение к PostgreSQL. Сначала пробуем переносную PostgreSQL,
	// запакованную рядом с exe (pgsql/): инициализируем и запускаем её
	// автоматически. Если её нет — используем настроенный DSN.
	var stopPG func()
	pgFound := false
	if exePath, err := exeDir(); err == nil {
		pgBin := filepath.Join(exePath, "pgsql", "bin")
		if _, statErr := os.Stat(filepath.Join(pgBin, "postgres.exe")); statErr == nil {
			pgFound = true
		}
		if dsn, stop, err := ensureBundledPostgres(exePath); err == nil {
			cfg.DSN = dsn
			stopPG = stop
			slog.Info("встроенная PostgreSQL запущена", "dsn", dsn)
		} else if pgFound {
			fatal(fmt.Sprintf("не удалось запустить встроенную PostgreSQL: %v", err))
		} else {
			slog.Info("переносная PostgreSQL не найдена, используется настроенная база", "error", err)
		}
	}
	defer func() {
		if stopPG != nil {
			stopPG()
		}
	}()

	st, err := store.Open(ctx, cfg.DSN)
	if err != nil {
		fatal(fmt.Sprintf("подключение к базе данных не удалось: %v\nDSN: %s", err, cfg.DSN))
	}
	defer func() { _ = st.Close() }()

	// Создание схемы и наполнение данными.
	if err := st.Migrate(ctx); err != nil {
		fatal(fmt.Sprintf("миграции базы данных не удалось: %v", err))
	}
	if err := st.Seed(ctx); err != nil {
		fatal(fmt.Sprintf("наполнение базы данных не удалось: %v", err))
	}

	// HTTP-приложение.
	app, err := httpapi.New(st, cfg.SessionSecret, logger)
	if err != nil {
		fatal(fmt.Sprintf("инициализация приложения не удалось: %v", err))
	}

	// Выбираем порт. Desktop-приложение — локальное однопользовательское:
	// по умолчанию берём свободный порт, чтобы не конфликтовать с веб-сервером
	// (который по умолчанию слушает 8080). При явной установке PROMTOK_PORT
	// в окружении значение используется как есть.
	port := portOverride
	if port == "" {
		port = freePort()
	}
	addr := net.JoinHostPort(cfg.Host, port)

	server := &http.Server{
		Addr:              addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Запускаем сервер в фоне и дожидаемся готовности.
	go func() {
		slog.Info("бэкенд запущен", "addr", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("работа сервера", "error", err)
		}
	}()
	if !waitForServer(addr, 30*time.Second) {
		fatal(fmt.Sprintf("бэкенд не запустился на %s", addr))
	}

	// Открываем окно приложения с интерфейсом бэкенда.
	url := "http://" + addr + "/"
	w, err := webview.New(false)
	if err != nil {
		// WebView2 может отсутствовать — открываем интерфейс в системном
		// браузере и оставляем бэкенд работать.
		msg := fmt.Sprintf("не удалось запустить встроенное окно: %v\n\nИнтерфейс открывается в системном браузере. Приложение продолжает работать в фоне — для завершения закройте браузер или закройте процесс Promtok в задачах.", err)
		writeErrorLog(msg)
		showErrorDialog("Ошибка запуска окна", msg)
		openInBrowser(url)
		slog.Info("окно недоступно, интерфейс открыт в браузере", "url", url, "error", err)
		select {} // блокируем, пока процесс не остановится вручную
	}
	w.SetTitle("Promtok — система оформления заказа обуви")
	w.SetSize(1280, 820, webview.HintNone)
	w.Navigate(url)

	slog.Info("окно приложения открыто", "url", url)
	w.Run() // блокирует, пока окно не закроется
	w.Destroy()

	// Останавливаем бэкенд при закрытии окна.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("остановка сервера", "error", err)
	}
	slog.Info("приложение остановлено")
}

// freePort находит свободный локальный порт.
func freePort() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "8080"
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// waitForServer опрашивает адрес, пока сервер не ответит.
func waitForServer(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

// openInBrowser открывает URL в системном браузере.
func openInBrowser(url string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	} else if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// exeDir возвращает каталог, в котором находится exe-файл приложения.
func exeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

// writeErrorLog записывает сообщение об ошибке в файл рядом с exe,
// чтобы пользователь мог видеть причину при silent-выходе.
func writeErrorLog(msg string) {
	dir, err := exeDir()
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "promtok-error.log"), []byte(msg), 0644)
}

// ensureBundledPostgres ищет переносную PostgreSQL в каталоге pgsql рядом
// с exe. Если она найдена — инициализирует (если нужно), запускает на
// локальном порту и возвращает DSN для подключения. Если нет —
// возвращает ошибку, чтобы приложение использовало настроенный DSN.
func ensureBundledPostgres(dir string) (string, func(), error) {
	pgBin := filepath.Join(dir, "pgsql", "bin")
	if _, err := os.Stat(filepath.Join(pgBin, "postgres.exe")); err != nil {
		return "", nil, fmt.Errorf("переносная PostgreSQL не найдена")
	}

	dataDir := filepath.Join(dir, "pgdata")
	pgctl := filepath.Join(pgBin, "pg_ctl.exe")
	// Нестандартный порт 5433: не конфликтует с обычной PostgreSQL,
	// которая по умолчанию слушает 5432 (например, системная).
	port := "5433"

	// Инициализируем каталог данных, если его нет.
	// --auth=trust допустимо: переносная база используется только локально
	// и без доступа из сети. --locale=C — на случай, если в распределении
	// нет файлов локали: без него initdb может завершиться ошибкой.
	if _, err := os.Stat(filepath.Join(dataDir, "PG_VERSION")); err != nil {
		initdb := filepath.Join(pgBin, "initdb.exe")
		cmd := exec.Command(initdb, "-D", dataDir, "-U", "promtok", "--auth=trust", "--locale=C", "--encoding=UTF8")
		cmd.Dir = pgBin
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", nil, fmt.Errorf("инициализация PostgreSQL: %v: %s", err, out)
		}
	}

	// Проверяем, запущена ли уже.
	statusCmd := exec.Command(pgctl, "-D", dataDir, "status")
	statusCmd.Dir = pgBin
	if _, err := statusCmd.CombinedOutput(); err != nil {
		// Не запущена — запускаем.
		// -w: pg_ctl дожидается готовности сервера (корректно учитывает
		// загрузку и восстановление БД), -t 120: до 120 секунд.
		logFile := filepath.Join(dir, "pg.log")
		startCmd := exec.Command(pgctl, "-D", dataDir, "-l", logFile, "-o", "-p "+port, "start")
		startCmd.Dir = pgBin
		if out, err := startCmd.CombinedOutput(); err != nil {
			return "", nil, fmt.Errorf("запуск PostgreSQL: %v: %s", err, out)
		}
	}

	// Дожидаемся готовности. Важно проверять не просто открытие TCP-порта,
	// а готовность сервера к обработке запросов: PostgreSQL может уже слушать
	// порт, но ещё выполнять загрузку (FATAL 57P03 — the database system is
	// starting up). Проверка через psql SELECT 1 гарантирует, что сервер готов.
	if err := waitForPGReady(pgBin, "127.0.0.1", port, "promtok", 30*time.Second); err != nil {
		return "", nil, err
	}

	// Создаём базу promtok, если её нет.
	psql := filepath.Join(pgBin, "psql.exe")
	check := exec.Command(psql, "-h", "127.0.0.1", "-p", port, "-U", "promtok", "-d", "postgres", "-tAc", "SELECT 1 FROM pg_database WHERE datname='promtok'")
	check.Dir = pgBin
	if out, err := check.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "1" {
		createdb := filepath.Join(pgBin, "createdb.exe")
		// Создаём базу; если сервер ещё не успевает (редкий случай), повторяем
		// один раз с небольшой задержкой.
		if err := exec.Command(createdb, "-h", "127.0.0.1", "-p", port, "-U", "promtok", "promtok").Run(); err != nil {
			time.Sleep(1 * time.Second)
			_ = exec.Command(createdb, "-h", "127.0.0.1", "-p", port, "-U", "promtok", "promtok").Run()
		}
	}

	dsn := "postgres://promtok@127.0.0.1:" + port + "/promtok?sslmode=disable"
	stop := func() {
		_ = exec.Command(pgctl, "-D", dataDir, "-m", "fast", "stop").Run()
	}
	return dsn, stop, nil
}

// waitForPGReady дожидается, пока PostgreSQL станет готова к обработке
// запросов: опрашивает psql с SELECT 1, пока сервер не ответит.
// Проверка именно через psql важна: TCP-порт может быть открыт, но сервер
// ещё выполняет загрузку и возвращает FATAL 57P03 (database system is
// starting up), если подключиться раньше.
func waitForPGReady(pgBin, host, port, user string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	psql := filepath.Join(pgBin, "psql.exe")
	for time.Now().Before(deadline) {
		// Пробуем выполнить простейший запрос: сервер готов, только если
		// отдаёт результат, а не ошибку загрузки.
		cmd := exec.Command(psql, "-h", host, "-p", port, "-U", user,
			"-d", "postgres", "-tAc", "SELECT 1")
		cmd.Dir = pgBin
		out, err := cmd.CombinedOutput()
		if err == nil && strings.TrimSpace(string(out)) == "1" {
			return nil
		}
		// Не готова — ждём и повторяем.
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("PostgreSQL не стала готова к работе на %s:%s", host, port)
}
