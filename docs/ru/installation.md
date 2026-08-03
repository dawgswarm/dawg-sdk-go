# Установка

dawg-sdk-go — Go-клиент для DAWG. Два клиента в одном пакете:

- **`Scraper`** — REST-скрейпинг с извлечением контента в markdown/text/html,
  пакетные (batch) и обходные (crawl) задачи.
- **`Baas`** — облачный пул headless-браузеров. Выделяет инстанс Chromium и
  возвращает CDP WebSocket URL, готовый для playwright-go, chromedp, rod или
  любого другого CDP-клиента.

Без внешних зависимостей. Go 1.22 или выше.

## Требования

- Go 1.22 или выше

## Установка через go get

```bash
go get github.com/dawgswarm/dawg-sdk-go@latest
```

## Импорт

Путь импорта содержит дефисы, поэтому имя пакета (`dawgsdk`) задаётся через псевдоним:

```go
import dawgsdk "github.com/dawgswarm/dawg-sdk-go"
```

## Зависимости

Сам SDK не тянет ни одной внешней зависимости — только стандартная библиотека.

Для управления браузером рекомендуем установить одну из CDP-библиотек:

```bash
# Playwright (playwright-go)
go get github.com/playwright-community/playwright-go

# Или chromedp
go get github.com/chromedp/chromedp
```

Для Playwright дополнительно нужно один раз установить драйвер (сам Chromium
запускается в облаке, локально нужен только драйвер):

```bash
go run github.com/playwright-community/playwright-go/cmd/playwright@latest install --with-deps
```

## Проверка установки

```go
package main

import (
	"fmt"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	fmt.Println("dawg-sdk-go версия", dawgsdk.Version)
}
```
