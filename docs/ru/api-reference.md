# API Reference

Справочник по всем типам и методам SDK. Если вы только начинаете — лучше начните
с раздела «Быстрый старт».

Все методы, которые ходят в сеть, принимают `context.Context` первым аргументом —
отмена контекста немедленно прерывает запрос. Все ошибки типизированы и
совместимы с `errors.As`.

## Тип Scraper

HTTP-скрейпер — быстрое извлечение контента со страниц без запуска браузера.
Использует TLS-fingerprinting для обхода антибот-защит. Безопасен для
параллельного использования из нескольких горутин.

### Создание клиента

```go
import dawgsdk "github.com/dawgswarm/dawg-sdk-go"

s := dawgsdk.NewScraper("ваш_ключ")
```

`NewScraper(apiKey string, opts ...ScraperOption)`. Опции конструктора:

- `ScraperBaseURL(u string)` — переопределить бэкенд (по умолчанию `https://dawgswarm.ru`)
- `ScraperHTTPClient(h *http.Client)` — свой `*http.Client` (тогда `ScraperTimeout` игнорируется)
- `ScraperTimeout(d time.Duration)` — таймаут HTTP-запроса (по умолчанию 60с)

### Методы

#### `Scrape(ctx, ScrapeRequest) (*ScrapeResult, error)`

Скрейпит одну страницу.

```go
res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{
	URL:    "https://example.com",
	Format: dawgsdk.FormatMarkdown,
})
fmt.Println(res.Content)          // чистый markdown
fmt.Println(res.Metadata["title"]) // {"title": "...", "word_count": 42, ...}
```

Поля `ScrapeRequest` (обязательно только `URL`):

| Поле | Тип | По умолчанию | Описание |
|---|---|---|---|
| `URL`          | `string`            | обязательно | URL страницы |
| `Format`       | `Format`            | `FormatMarkdown` | `FormatMarkdown` / `FormatText` / `FormatHTML` |
| `Headers`      | `map[string]string` | пропущено | кастомные HTTP-заголовки |
| `TimeoutMS`    | `int`               | `30000` | таймаут загрузки страницы в мс |
| `MainContent`  | `bool`              | `false` | убрать навигацию, футер, рекламу |
| `IncludeLinks` | `bool`              | `false` | заполнить `Links` найденными ссылками |
| `Render`       | `RenderMode`        | выбор сервера | `RenderAuto` / `RenderHTTP` / `RenderBrowser` |

Режимы рендеринга (`RenderMode`):

- `RenderAuto` — HTTP с автоматическим фолбеком в браузер для SPA
- `RenderHTTP` — строго HTTP, без браузерного фолбека (дешевле)
- `RenderBrowser` — принудительный рендеринг в браузере (дороже, 0.5 мин за запрос)
- пустое значение (zero value) — поле опускается, сервер выбирает сам

Возвращает `ScrapeResult`:

| Поле | Тип | Описание |
|---|---|---|
| `Success`    | `bool`           | успешно ли |
| `URL`        | `string`         | запрошенный URL |
| `FinalURL`   | `string`         | финальный URL после редиректов |
| `StatusCode` | `int`            | HTTP-статус целевой страницы |
| `Content`    | `string`         | извлечённый контент в запрошенном формате |
| `Metadata`   | `map[string]any` | `{"title", "description", "language", "word_count"}` |
| `Links`      | `[]string`       | список ссылок (если `IncludeLinks=true`) |
| `Error`      | `string`         | текст ошибки скрейпинга, если была |
| `ElapsedMS`  | `int`            | время выполнения |

#### `Crawl(ctx, CrawlRequest) (*Job, error)`

Рекурсивный обход сайта по ссылкам. Возвращает `*Job` — задачу, выполняемую в
фоне (поллится через `Wait`).

```go
job, err := s.Crawl(ctx, dawgsdk.CrawlRequest{
	URL:      "https://example.com",
	MaxDepth: 2,
	MaxPages: 20,
})
if err := job.Wait(ctx, 2*time.Second); err != nil { /* ... */ }

for _, p := range job.Pages {
	fmt.Println(p.URL, p.Metadata["title"])
}
```

Поля `CrawlRequest`:

| Поле | Тип | По умолчанию | Описание |
|---|---|---|---|
| `URL`             | `string`   | обязательно | стартовый URL |
| `Format`          | `Format`   | `FormatMarkdown` | формат контента |
| `MaxDepth`        | `int`      | `2` | глубина обхода (макс 5) |
| `MaxPages`        | `int`      | `50` | максимум страниц (макс 200) |
| `Concurrency`     | `int`      | `3` | параллельные запросы (макс 10) |
| `IncludePatterns` | `[]string` | — | glob-паттерны URL для включения |
| `ExcludePatterns` | `[]string` | — | glob-паттерны URL для исключения |
| `MainContent`     | `bool`     | `false` | убрать шаблонные элементы |
| `TimeoutMS`       | `int`      | `30000` | таймаут на каждую страницу |

#### `Batch(ctx, BatchRequest) (*Job, error)`

Параллельный скрейпинг списка URL. Возвращает `*Job`.

```go
job, err := s.Batch(ctx, dawgsdk.BatchRequest{
	URLs:   []string{"https://example.com", "https://httpbin.org/html"},
	Format: dawgsdk.FormatText,
})
job.Wait(ctx, 2*time.Second)

for _, p := range job.Pages {
	fmt.Printf("%s: %d символов\n", p.URL, len(p.Content))
}
```

Поля `BatchRequest`: `URLs []string` (макс 100), `Format`, `Concurrency`
(по умолчанию 5), `TimeoutMS`, `MainContent`.

#### `GetJob(ctx, jobID) (*Job, error)` / `CancelJob(ctx, jobID) error`

Получить текущее состояние задачи по ID или отменить её.

### Работа с задачами (`*Job`)

`Crawl()` и `Batch()` возвращают `*Job`. Поля отражают последний снапшот с
сервера: `JobID`, `Type`, `Status`, `Progress`, `Pages`, `Errors`, `CreatedAt`,
`CompletedAt`, `ElapsedMS`.

```go
// Дождаться завершения (поллинг каждые 2 секунды)
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
defer cancel()
if err := job.Wait(ctx, 2*time.Second); err != nil {
	// *JobTimeoutError, если истёк ctx
}

// Или обновить состояние вручную
job.Refresh(ctx)
fmt.Println(job.Status)   // JobRunning | JobCompleted | JobFailed | JobCancelled
fmt.Println(job.Progress) // {Total: 10, Completed: 5}

// Отменить
job.Cancel(ctx)
```

- `Wait(ctx, pollInterval)` блокируется, пока `Status` не выйдет из `JobRunning`
  или не истечёт `ctx`. При нулевом `pollInterval` берётся 2с. При отмене `ctx`
  возвращает `*JobTimeoutError`.
- `Refresh(ctx)` — один опрос сервера, обновляет `Job` на месте.
- `Cancel(ctx)` — отменяет задачу на сервере и обновляет локальное состояние.

---

## Тип Baas

Основной тип для работы с облачным пулом браузеров. Выделяет инстанс Chromium и
возвращает CDP WebSocket URL для управления через playwright-go, chromedp или
любой другой CDP-клиент.

Один `*Baas` отслеживает **одну** активную сессию за раз. Для параллельной работы
с несколькими браузерами создавайте несколько `*Baas` (это дёшево; общий
`*http.Client` через `BaasHTTPClient` переиспользует пул соединений).

### Создание клиента

```go
b := dawgsdk.NewBaas("ваш_ключ")
```

`NewBaas(apiKey string, opts ...BaasOption)`. Опции конструктора:

- `BaasBaseURL(u string)` — переопределить бэкенд (отсюда выводится схема `ws://`/`wss://`)
- `BaasHTTPClient(h *http.Client)` — свой `*http.Client`
- `BaasReadyTimeout(d time.Duration)` — сколько `Create` опрашивает готовность браузера (по умолчанию 60с)
- `BaasPollInterval(d time.Duration)` — интервал между опросами при прогреве (по умолчанию 2с)

### Методы

#### `Create(ctx, CreateRequest) (*Session, error)`

Выделяет браузер из пула и блокируется, пока он не сообщит о готовности CDP-эндпоинта.
Возвращает `*Session`, чей `WSURL` готов к передаче в CDP-клиент.

```go
sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
// sess.WSURL — готовый CDP WebSocket URL
```

Поллинг учитывает и родительский `ctx` (отмена прерывает сразу), и
`ReadyTimeout`/`PollInterval` клиента. При таймауте возвращает
`*BrowserNotReadyError`.

`CreateRequest` — все поля опциональны:

- `Proxy *Proxy` — апстрим-прокси для браузера
- `Geo *Geo` — геолокация браузера

> Вызов `Create` при уже активной сессии перезапишет её; предыдущая сессия
> **не** освобождается автоматически. Сначала вызовите `Release`.

`Session` содержит: `BrowserID`, `SessionID`, `EphemeralToken`, `WSURL`.
В `WSURL` подставляется нужный auth-суффикс: `?token=...`, если сервер выдал
эфемерный токен, иначе `?apiKey=...`.

#### `Release(ctx) error`

Возвращает активный браузер в пул. **Обязательно вызывать после работы!** Если
активной сессии нет — no-op (возвращает `nil`). После успешного `Release` метод
`Session()` возвращает `nil`.

```go
defer func() {
	rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = b.Release(rctx)
}()
```

Свежий `context.Background()` для освобождения гарантирует, что оно переживёт
отмену родительского контекста.

#### `ListSessions(ctx) ([]SessionInfo, error)`

Возвращает живые сессии аккаунта (статусы `ACTIVE` и `IDLE`), новые первыми.
Это серверное состояние, а не состояние клиента: сюда попадают браузеры,
запущенные другим процессом или предыдущим запуском.

`SessionInfo`: `ID`, `BrowserInstanceID`, `Status`, `StartedAt`,
`LastActivityAt`, `TerminatedAt`, `TotalMinutes`.

#### `ReleaseSession(ctx, sessionID) error`

Освобождает браузер по ID сессии — независимо от того, создавал его этот клиент
или нет. Вместе с `ListSessions` это восстановление после падения: процесс
умер, `SessionID` потерян, браузер висит и жжёт минуты до таймаута фермы.

```go
sessions, err := b.ListSessions(ctx)
if err != nil {
	return err
}
for _, s := range sessions {
	log.Printf("%s %s %.1f мин", s.ID, s.Status, s.TotalMinutes)
	_ = b.ReleaseSession(ctx, s.ID)
}
```

#### `Session() *Session`

Возвращает копию текущей сессии или `nil`, если активной нет. Удобно для отладки
(`BrowserID`, `SessionID`).

---

## Прокси и геолокация

### `Proxy`

Описывает апстрим-прокси, через который ходит облачный браузер. Поддерживаются
SOCKS5 и HTTP.

```go
// Из URL вида scheme://[user:pass@]host:port
proxy, err := dawgsdk.ParseProxyURL("socks5://user:pass@host:1080")

// Или вручную
proxy := dawgsdk.Proxy{
	Server:   "http://host:8080",
	Username: "user",
	Password: "pass",
}

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
```

`ParseProxyURL` выносит логин/пароль из URL в поля `Username`/`Password`, оставляя
в `Server` чистый `scheme://host:port`.

### `Geo`

Закрепляет видимую геолокацию браузера — по слагу города или по координатам.

```go
geo := dawgsdk.GeoSlug("moskva")          // известный сервису город
geo := dawgsdk.GeoCoords(55.7558, 37.6173) // явные координаты

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Geo: &geo})
```

---

## Обработка ошибок

Все ошибки типизированы и совместимы с `errors.As`. Базовый тип — `*APIError`,
специализированные ошибки встраивают его.

| Тип | Когда |
|---|---|
| `*APIError`             | базовый тип; любая HTTP-ошибка или обёрнутая сетевая ошибка |
| `*AuthError`            | HTTP 401 — ключ отсутствует или отклонён |
| `*RateLimitError`       | HTTP 429; `RetryAfter` из `detail.retry_after_seconds` (по умолчанию 60с) |
| `*BrowserNotReadyError` | `Baas.Create` не дождался готовности браузера за `ReadyTimeout` |
| `*JobTimeoutError`      | `Job.Wait` исчерпал свой контекст |

`*APIError` несёт `StatusCode` (0 для не-HTTP ошибок, например сетевых),
`Message` и `Err` (обёрнутая первопричина — доступна через `errors.Unwrap`).

### Пример

```go
import (
	"errors"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

_, err := s.Scrape(ctx, req)

var auth *dawgsdk.AuthError
if errors.As(err, &auth) {
	log.Fatal("неверный API-ключ")
}

var rl *dawgsdk.RateLimitError
if errors.As(err, &rl) {
	time.Sleep(rl.RetryAfter) // можно повторить
}

var api *dawgsdk.APIError
if errors.As(err, &api) {
	fmt.Printf("ошибка API %d: %s\n", api.StatusCode, api.Message)
}
```
