# MeowSTT

**MeowSTT** — высокопроизводительное, универсальное, модульное и безопасное сетевое ядро на языке Go.
Оно разработано как независимый сетевой фундамент и engine для протоколов (**MeowS**, **VLESS** и др.) и клиентских приложений (**MeowVPN**).

```
        ┌─────────────────────────────────────────┐
        │                 MeowVPN                 │ (UI, управление, подписки)
        └────────────────────┬────────────────────┘
                             │ Management REST API / Go Package
        ┌────────────────────▼────────────────────┐
        │            Protocol Manager             │
        │  ┌─────────────────┬─────────────────┐  │
        │  │  MeowS Adapter  │  VLESS Adapter  │  │ (Pluggable Protocol Layer)
        │  └─────────────────┴─────────────────┘  │
        └────────────────────┬────────────────────┘
                             │
        ┌────────────────────▼────────────────────┐
        │                 MeowSTT                 │ (TCP/UDP sessions, DNS, Routing,
        │                                         │  TUN, Buffer Pool, Stats, Lifecycle)
        └────────────────────┬────────────────────┘
                             │
        ┌────────────────────▼────────────────────┐
        │           Transport Layer               │ (Direct TCP/UDP, TLS, WebSocket,
        │                                         │  HTTP Upgrade, QUIC-ready)
        └────────────────────┬────────────────────┘
                             │
                         [ Network ]
```

---

## Архитектура подсистем

Архитектура MeowSTT строго изолирована по модулям:

| Пакет | Назначение |
|---|---|
| `pkg/core` | Управление жизненным циклом (`Engine`, сессии, graceful shutdown, hot-reload, выбор активного профиля) |
| `pkg/protocol` | Абстракция протоколов: интерфейсы `Adapter` и `Session`, `Manager` для регистрации протоколов |
| `pkg/protocol/vless` | Протокольный адаптер VLESS (RFC-совместимый VLESS фрейминг, валидация UUID, TCP/UDP туннелирование) |
| `pkg/transport` | Независимый транспортный уровень: `Registry`, `DirectTransport`, `TLSTransport`, `WSTransport` (WebSocket upgrade) |
| `pkg/profile` | Нейтральная модель `ServerProfile` для интеграции с подписками (с автоматической маскировкой паролей/ключей в логах) |
| `pkg/platform` | Кроссплатформенный слой (Windows, Linux, Android `VpnService.protect` хуки) |
| `pkg/network` | Высокопроизводительные TCP/UDP серверы, пул сессий, keep-alive, rate/packet limits |
| `pkg/routing` | Маршрутизация на основе правил: CIDR/IP, Domain (exact & suffix), Port, Protocol (tcp/udp) |
| `pkg/dns` | DNS-резолвер с поддержкой UDP/TCP upstream, кэшированием и защитой от зависаний |
| `pkg/tun` | Кроссплатформенная абстракция виртуального TUN интерфейса и разбор IPv4/IPv6 пакетов |
| `pkg/crypto` | Проверенные криптографические примитивы: X25519, HKDF-SHA256, AES-GCM (128/256), ChaCha20-Poly1305 |
| `pkg/buffer` | `sync.Pool` аллокатор байтовых буферов для zero-alloc сетевого ввода-вывода и backpressure |
| `pkg/statistics` | Lock-free атомарный сбор сетевой статистики (TX/RX байты, пакеты, активные сессии, аптайм) |
| `pkg/config` | Типизированная JSON конфигурация со строгой валидацией |
| `pkg/api` | REST API для управления со стороны MeowVPN (статус, статистика, reload, start, stop, profile, health) |
| `pkg/logging` | Потокобезопасный структурированный логгер с защитой от утечек секретов |

---

## Мультипротокольность и адаптеры

Каждый протокол реализует чистый контракт `protocol.Adapter`:

```go
type Adapter interface {
    Name() string
    Version() string
    Capabilities() Capabilities
    Connect(ctx context.Context, prof *profile.ServerProfile, tr transport.Transport) (Session, error)
    Close() error
}
```

Адаптер получает абстрактный `transport.Transport`, поэтому любой протокол может работать поверх обычного TCP, защищенного TLS или WebSocket.

---

## Subscription-Ready API (`ServerProfile`)

Модель `ServerProfile` нейтральна и не привязана к UI:
- Идентификатор и имя (`ID`, `Name`)
- Протокол (`Protocol`: `vless`, `meows`, `direct`)
- Адрес и порт (`Address`, `Port`)
- Транспорт (`Transport`: `tcp`, `tls`, `ws`)
- Параметры TLS (`TLSConfig`: `ServerName`, `ALPN`, `Insecure`)
- Аутентификационные данные (`Credentials`: `UUID`, `Password`, `PrivateKey`)

> **Безопасность учетных данных:** Тип `Credentials` реализует интерфейсы `fmt.Stringer` и `fmt.GoStringer`, маскируя все секреты строкой `[REDACTED_CREDENTIALS]`. Метод `SafeLogSummary()` позволяет безопасно логировать операции подключения без утечки токенов и ключей.

---

## Готовность к Android и кроссплатформенность

- Отсутствуют жесткие зависимости от Windows Registry или CGO.
- `pkg/platform` предоставляет метод `ProtectSocket(fd uintptr)` для интеграции с Android `VpnService.protect(fd)` при компиляции под мобильные ОС.

---

## API для MeowVPN

MeowVPN взаимодействует с MeowSTT по локальному REST API или напрямую в Go-коде:

- `GET /api/v1/health` — проверка здоровья ядра.
- `GET /api/v1/status` — текущий статус (`running: true/false`).
- `GET /api/v1/statistics` — детальная статистика трафика и сессий.
- `GET /api/v1/profile` — получение активного серверного профиля (учетные данные вырезаны).
- `POST /api/v1/profile` — переключение активного профиля (подключение к VLESS / MeowS узлу на лету).
- `DELETE /api/v1/profile` — отключение активного профиля (возврат в direct-режим).
- `POST /api/v1/start` — запуск сетевого движка.
- `POST /api/v1/stop` — остановка сетевого движка.
- `POST /api/v1/reload` — горячая перезагрузка конфигурации маршрутизации и DNS.

---

## Сборка и тестирование

### Требования
- Go 1.22+

### Сборка
```bash
go build -v ./...
```
Сборка бинарного демона ядра:
```bash
go build -o meowstt.exe ./cmd/meowstt
```

### Запуск тестов
```bash
# Все unit- и интеграционные тесты
go test -v ./...

# Проверка на статический анализ
go vet ./...

# Запуск fuzz-тестирования
go test -fuzz=FuzzAEADRoundtrip -fuzztime=5s ./pkg/crypto
```
