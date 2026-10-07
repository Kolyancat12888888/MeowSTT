# MeowSTT

**MeowSTT** — высокопроизводительное, модульное и безопасное сетевое ядро на языке Go. 
Оно разработано в качестве базового сетевого фундамента для стека проектов **MeowS** (протокол) и **MeowVPN** (клиент/сервис).

```
   ┌─────────────┐
   │   MeowVPN   │ (UI, системная интеграция, профили)
   └──────┬──────┘
          │ Management API / Go Library
   ┌──────▼──────┐
   │   MeowSTT   │ (Сетевое ядро: TCP/UDP, DNS, TUN, Routing, Buffer Pool, Stats)
   └──────┬──────┘
          │ Transport Interface
   ┌──────▼──────┐
   │    MeowS    │ (Протокол обфускации / безопасного туннелирования)
   └──────┬──────┘
          │
      [ Network ]
```

---

## Архитектура подсистем

Архитектура MeowSTT строго изолирована по модулям:

| Пакет | Назначение |
|---|---|
| `pkg/core` | Управление жизненным циклом (Lifecycle, graceful start/stop, hot-reload) |
| `pkg/network` | Высокопроизводительные TCP- и UDP-серверы, пул сессий, keep-alive, rate/packet limits |
| `pkg/routing` | Маршрутизация на основе правил: CIDR/IP, Domain (exact & suffix), Port, Protocol (tcp/udp) |
| `pkg/dns` | DNS-резолвер с поддержкой UDP/TCP upstream, кэшированием и защитой от зависаний |
| `pkg/transport` | Чистые абстракции `Transport`, `Stream` и `PacketConn` для подключения `MeowS` |
| `pkg/tun` | Кроссплатформенная абстракция виртуального TUN интерфейса и разбор IPv4/IPv6 пакетов |
| `pkg/crypto` | Криптографические примитивы: X25519, HKDF-SHA256, AES-GCM (128/256), ChaCha20-Poly1305 |
| `pkg/buffer` | `sync.Pool` аллокатор байтовых буферов для zero-alloc сетевого ввода-вывода и backpressure |
| `pkg/statistics` | Lock-free атомарный сбор сетевой статистики (TX/RX байты, пакеты, активные сессии, аптайм) |
| `pkg/config` | Типизированная JSON конфигурация со строгой валидацией |
| `pkg/api` | REST API для управления со стороны MeowVPN (статус, статистика, reload, start, stop, health) |
| `pkg/logging` | Потокобезопасный структурированный логгер |

---

## Безопасность и надежность

- **Bounds Checking & Malformed Inputs:** Защита от переполнений и парсинг поврежденных пакетов без `panic`.
- **Fuzz Testing:** Покрытие ключевых механизмов разбора сетевых данных и криптографии фаззинг-тестами.
- **Resource Exhaustion Protection:** Лимиты на максимальное количество одновременных TCP/UDP соединений и размер пакетов.
- **Graceful Shutdown:** Корректный drain открытых соединений и тайм-ауты без утечек горутин.

---

## Интеграция

### 1. Интеграция с MeowS (Транспортный уровень)
`pkg/transport` предоставляет универсальный интерфейс для MeowS:

```go
type Transport interface {
    Name() string
    DialStream(ctx context.Context, opts DialOptions) (Stream, error)
    DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error)
    Close() error
}
```

Любой протокол MeowS регистрируется в ядре без изменения остальной логики маршрутизации и соединений.

### 2. Интеграция с MeowVPN (Уровень управления)
MeowVPN взаимодействует с MeowSTT как библиотечно в Go-коде через `core.Engine`, так и по локальному REST API:

- `GET /api/v1/health` — проверка работоспособности ядра.
- `GET /api/v1/status` — статус работы (`running: true/false`).
- `GET /api/v1/statistics` — TX/RX трафик, число активных соединений, DNS метрики.
- `POST /api/v1/start` — запуск движка.
- `POST /api/v1/stop` — остановка движка.
- `POST /api/v1/reload` — горячая перезагрузка конфигурации (маршруты, DNS) без разрыва основного процесса.

---

## Сборка и тестирование

### Требования
- Go 1.22+

### Сборка
```bash
go build -v ./...
```
Бинарный файл ядра компилируется из `cmd/meowstt`:
```bash
go build -o meowstt.exe ./cmd/meowstt
```

### Запуск тестов
```bash
# Все юнит- и интеграционные тесты
go test -v ./...

# Запуск фаззинг-тестирования
go test -fuzz=FuzzAEADRoundtrip -fuzztime=5s ./pkg/crypto
```
