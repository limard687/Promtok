// Package web содержит встраиваемые в бинарник ресурсы интерфейса:
// html/template-шаблоны страниц и статичные файлы (CSS, JS, изображения).
package web

import "embed"

//go:embed templates/*.html
var Templates embed.FS

//go:embed static/*
var Static embed.FS
