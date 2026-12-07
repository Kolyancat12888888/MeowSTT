<div align="center">

# 🐾 MeowSTT

**High-Performance, Modular & Secure Networking Engine in Go**

[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![CI](https://github.com/shisno2/MeowSTT/actions/workflows/ci.yml/badge.svg)](https://github.com/shisno2/MeowSTT/actions)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20Android--ready-lightgrey.svg)](#future-android-support--cross-platform)

</div>

---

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

## 🚀 Ключевые особенности

- 🧩 **Модульная мультипротокольная архитектура:** чистые абстракции `protocol.Adapter` и `protocol.Session` для подключения любых протоколов без правок сетевого ядра.
- ⚡ **Zero-Allocation I/O:** использование `sync.Pool` для байтовых буферов и отсутствие утечек памяти/горутин.
- 🛡️ **Проверенная криптография:** X25519, HKDF-SHA256, AES-GCM (128/256), ChaCha20-Poly1305. Никаких самодельных шифров.
- 🌐 **Независимые транспорты:** поддержка прямого TCP/UDP, TLS и WebSocket с HTTP/1.1 Upgrade в `pkg/transport`.
- 🏷️ **Поддержка подписок (Subscription-Ready):** нейтральная модель `ServerProfile` с автоматической маскировкой паролей/ключей в логах.
- 📡 **Полноценный DNS & Routing:** встроенный DNS с кэшированием и fallback TCP, маршрутизация по CIDR/IP, доменам, портам и протоколам.
- 📱 **Кроссплатформенность:** готовность к Windows, Linux и мобильным ОС (хуки для Android `VpnService.protect(fd)`).

---

## 📂 Структура проекта

```
MeowSTT/
├── .github/
│   ├── workflows/ci.yml       # GitHub Actions CI workflow
│   └── ISSUE_TEMPLATE/        # Шаблоны issues (bug report, feature request)
├── cmd/
│   └── meowstt/               # Главная точка входа исполняемого файла
├── pkg/
│   ├── api/                   # REST API для интеграции с MeowVPN
│   ├── buffer/                # Zero-allocation пул буферов ввода-вывода
│   ├── config/                # Валидация JSON-конфигурации
│   ├── core/                  # Engine оркестратор, сессии и жизненный цикл
│   ├── crypto/                # X25519, HKDF, AES-GCM, ChaCha20-Poly1305
│   ├── dns/                   # DNS-резолвер с UDP/TCP и кэшем
│   ├── logging/               # Структурированное логирование с защитой секретов
│   ├── network/               # TCP и UDP серверы с таймаутами и keepalive
│   ├── platform/              # Абстракция OS и Android socket protect
│   ├── profile/               # Модель ServerProfile и учетные данные
│   ├── protocol/              # Менеджер и интерфейс протоколов
│   │   └── vless/             # Чистый RFC-совместимый адаптер VLESS
│   ├── routing/               # Движок правил маршрутизации (IP, CIDR, Domain, Port)
│   ├── statistics/            # Lock-free атомарные сетевые счетчики
│   ├── transport/             # Direct, TLS, WebSocket транспорты
│   └── tun/                   # Кроссплатформенная абстракция виртуального TUN
├── CONTRIBUTING.md
├── LICENSE
├── README.md
└── SECURITY.md
```

---

## 🛠️ Сборка и запуск

### Требования
- Go 1.22 или новее

### Сборка
```bash
# Сборка всех пакетов
go build -v ./...

# Сборка исполняемого файла ядра
go build -o meowstt.exe ./cmd/meowstt
```

### Запуск
```bash
# Запуск с конфигурацией по умолчанию
./meowstt.exe

# Запуск с пользовательской конфигурацией
./meowstt.exe -config config.json
```

---

## 🧪 Тестирование

```bash
# Запуск всех unit- и интеграционных тестов
go test -v ./...

# Проверка кода статическим анализатором
go vet ./...

# Запуск fuzzing-тестирования криптографических парсеров
go test -fuzz=FuzzAEADRoundtrip -fuzztime=5s ./pkg/crypto
```

---

## 🔌 Управление и API (для MeowVPN)

MeowSTT предоставляет REST API для управления со стороны MeowVPN:

| Метод | Эндпоинт | Описание |
|---|---|---|
| `GET` | `/api/v1/health` | Проверка жизнеспособности ядра |
| `GET` | `/api/v1/status` | Текущий статус движка (`running: true/false`) |
| `GET` | `/api/v1/statistics` | Детальная сетевая статистика (байты, пакеты, активные сессии) |
| `GET` | `/api/v1/profile` | Получение текущего активного профиля (секреты скрыты) |
| `POST` | `/api/v1/profile` | Переключение активного профиля (VLESS, MeowS) на лету |
| `DELETE`| `/api/v1/profile` | Отключение активного профиля (возврат в прямой режим) |
| `POST` | `/api/v1/start` | Запуск сетевого движка |
| `POST` | `/api/v1/stop` | Корректная остановка сетевого движка |
| `POST` | `/api/v1/reload` | Горячая перезагрузка конфигурации (маршруты, DNS) |

---

## 📄 Лицензия

Проект распространяется под лицензией [AGPL-3.0](LICENSE) (GNU Affero General Public License v3.0).
