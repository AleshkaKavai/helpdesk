# ⚙️ Конфигурация Helpdesk приложения

## 📋 Основной конфиг

**Файл:** `config.yaml`

Это главный конфиг файл приложения. Используется при запуске.

---

## 🔍 Структура config.yaml

### 1. **Helpdesk (Mail Provider & Settings)**

```yaml
helpdesk:
  # Выбор способа подключения
  mail_provider: "imap"                  # "imap" или "gmail"
  
  # IMAP параметры (если mail_provider: "imap")
  imap_server: "imap.gmail.com:993"
  imap_username: "your@gmail.com"
  imap_password: "app-password"
  imap_use_tls: true
  imap_insecure: false
  mail_folder: "INBOX"
  
  # Обработка писем
  max_mails_to_process: 20
  max_mail_age_hours: 1
  
  # Куда отправлять данные
  forward_endpoint: "https://backend.com/mail"
```

### 2. **Database**

```yaml
database:
  connection: "user:pass@host/database"
```

### 3. **Mail (Legacy)**

```yaml
mail:
  gmail_query: "..."
  credentials_file: "..."
  # ... и прочие параметры (в основном не используются)
```

### 4. **Server**

```yaml
server:
  port: ":8888"
```

### 5. **Log (Логирование)**

```yaml
log:
  level: "debug"              # debug/info/warn/error
  path: "./logs/helpdesk.log"
  max_size: 10                # MB
  max_backups: 5
  max_age: 30                 # дней
  compress: true
  log_type: "json"
  log_output: "file"
```

### 6. **Token (для Gmail OAuth2)**

```yaml
token:
  path: "helpdesk"            # Где сохранять token.json
  name: "token.json"
```

### 7. **Run (Цикл обработки)**

```yaml
run:
  timeout: "10s"              # Интервал проверки
  count_run: 10               # Кол-во итераций (0 = бесконечно)
```

---

## 📦 Примеры конфигов

В папке `configs/` есть готовые примеры:

### **1. `config.example.imap-dev.yaml`** - Локальная разработка

```bash
cp configs/config.example.imap-dev.yaml configs/config.yaml
```

**Особенности:**
- ✅ IMAP подключение (быстрое)
- ✅ Локальный backend (localhost:3000)
- ✅ DEBUG логирование
- ✅ Частая проверка (5 сек)
- ✅ Конечное количество итераций (для тестирования)

**Когда использовать:**
- 💻 Локальная разработка
- 🧪 Тестирование
- ⚡ Быстрая настройка

---

### **2. `config.example.gmail-prod.yaml`** - Production с OAuth2

```bash
cp configs/config.example.gmail-prod.yaml configs/config.yaml
nano configs/config.yaml  # Заполнить параметры
```

**Особенности:**
- ✅ Gmail OAuth2 (безопасно)
- ✅ Production backend (https://api.your-domain.com)
- ✅ INFO логирование (экономит место)
- ✅ Абсолютные пути для логов и токенов
- ✅ Бесконечный цикл (count_run: 0)

**Когда использовать:**
- 🚀 Production окружение
- 🔒 Когда нужна безопасность
- 🌐 Когда есть доменное имя

**Шаги настройки:**
1. Получить `client_id` и `client_secret` из Google Cloud Console
2. Заполнить `redirect_urls` (ваш домен)
3. Заполнить `expected_email` (опционально)
4. Заполнить `forward_endpoint` (ваш backend)

---

### **3. `config.example.docker.yaml`** - Docker с env переменными

```bash
cp configs/config.example.docker.yaml configs/config.yaml
```

**Особенности:**
- ✅ Все параметры из переменных окружения
- ✅ Удобно для Docker/Kubernetes
- ✅ Безопасно (пароли в env, не в коде)
- ✅ Гибко (переопределяется при запуске)

**Использование с Docker:**

```dockerfile
FROM golang:1.26

# ... build ...

ENV MAIL_PROVIDER=imap
ENV IMAP_SERVER=imap.gmail.com:993
ENV IMAP_USERNAME=your@gmail.com
ENV IMAP_PASSWORD=app-password
ENV FORWARD_ENDPOINT=http://backend:8000/mail
ENV DB_CONNECTION=user:pass@db:5432/helpdesk

CMD ["./helpdesk"]
```

**Или с docker-compose:**

```yaml
services:
  helpdesk:
    image: helpdesk:latest
    environment:
      MAIL_PROVIDER: imap
      IMAP_SERVER: imap.gmail.com:993
      IMAP_USERNAME: ${IMAP_EMAIL}
      IMAP_PASSWORD: ${IMAP_PASSWORD}
      FORWARD_ENDPOINT: http://backend:8000/mail
      DB_CONNECTION: user:pass@db:5432/helpdesk
      LOG_LEVEL: info
```

---

## 🔑 Ключевые параметры

### **mail_provider** - ГЛАВНЫЙ ВЫБОР

```yaml
mail_provider: "imap"
```

или

```yaml
mail_provider: "gmail"
```

**Это определяет как подключиться к почте:**

| Значение | Метод | Параметры | Браузер? |
|----------|-------|-----------|----------|
| `"imap"` | IMAP | `imap_*` параметры | Нет |
| `"gmail"` | OAuth2 | `client_*` параметры | Да |

---

### **timeout** - Интервал проверки

```yaml
run:
  timeout: "30s"
```

**Как часто проверять почту:**
- `"5s"` - каждые 5 секунд (для разработки)
- `"30s"` - каждые 30 секунд (по умолчанию)
- `"1m"` - каждую минуту (для production)
- `"5m"` - каждые 5 минут (редко нужно)

---

### **count_run** - Количество итераций

```yaml
run:
  count_run: 0
```

**Сколько раз запустить цикл:**
- `0` - бесконечно (для production/docker)
- `1` - одна итерация
- `10` - 10 итераций (для тестирования)
- `100` - 100 итераций

---

### **log.level** - Уровень логирования

```yaml
log:
  level: "debug"
```

**Уровни (от многословного к лаконичному):**
- `"debug"` - все детали (для разработки)
- `"info"` - информационные сообщения (по умолчанию)
- `"warn"` - только предупреждения
- `"error"` - только ошибки

---

## 🚀 Quick Start

### Вариант 1: IMAP (5 минут)

```bash
# 1. Скопировать пример
cp configs/config.example.imap-dev.yaml configs/config.yaml

# 2. Заполнить параметры
nano configs/config.yaml
# Заполнить:
# - imap_username: your@gmail.com
# - imap_password: app-password (Google App Password!)
# - forward_endpoint: http://localhost:3000/mail

# 3. Запустить
go run cmd/helpdesk/main.go
```

---

### Вариант 2: Gmail OAuth2 (10 минут)

```bash
# 1. Скопировать пример
cp configs/config.example.gmail-prod.yaml configs/config.yaml

# 2. Получить client_id и client_secret
# Google Cloud Console → OAuth 2.0 Credentials
# https://console.cloud.google.com/

# 3. Заполнить параметры
nano configs/config.yaml
# Заполнить:
# - client_id: xxx...
# - client_secret: yyy...
# - redirect_urls: http://ваш-домен:8080/
# - forward_endpoint: https://ваш-backend

# 4. Запустить
go run cmd/helpdesk/main.go
# Откроется браузер → авторизуйтесь → готово!
```

---

### Вариант 3: Docker (15 минут)

```bash
# 1. Скопировать пример
cp configs/config.example.docker.yaml configs/config.yaml

# 2. Создать .env файл
cat > .env << EOF
MAIL_PROVIDER=imap
IMAP_SERVER=imap.gmail.com:993
IMAP_USERNAME=your@gmail.com
IMAP_PASSWORD=app-password
FORWARD_ENDPOINT=http://backend:8000/mail
DB_CONNECTION=user:pass@db:5432/helpdesk
LOG_LEVEL=info
EOF

# 3. Запустить Docker
docker-compose up -d
```

---

## ✅ Чеклист перед запуском

- [ ] Выбран `mail_provider` ("imap" или "gmail")
- [ ] Если IMAP:
  - [ ] `imap_server` заполнен
  - [ ] `imap_username` заполнен
  - [ ] `imap_password` заполнен (Google App Password!)
  - [ ] `imap_use_tls: true`
- [ ] Если Gmail:
  - [ ] `client_id` заполнен
  - [ ] `client_secret` заполнен
  - [ ] `redirect_urls` правильные
- [ ] `forward_endpoint` указывает на backend
- [ ] `log.path` существует или создастся
- [ ] `token.path` существует (если Gmail)

---

## 🔒 Безопасность

### **Пароли в конфиге**

❌ **НЕ ДЕЛАЙТЕ:**
```yaml
imap_password: "my-secret-password"  # Коммитить в git!
```

✅ **ДЕЛАЙТЕ:**
```yaml
# Вариант 1: Переменные окружения
imap_password: "${IMAP_PASSWORD}"

# Вариант 2: Прочитать из файла
# Создать .env (в .gitignore!)
# И источить перед запуском
export $(cat .env | xargs)
```

### **.env файл**

```bash
# .env (добавить в .gitignore!)
IMAP_PASSWORD=your-app-password
FORWARD_ENDPOINT=https://backend.com/mail
DB_CONNECTION=user:pass@host/db

# Использование:
export $(cat .env | xargs)
go run cmd/helpdesk/main.go
```

---

## 📝 Примеры параметров

### Для Gmail IMAP:

```yaml
imap_server: "imap.gmail.com:993"
imap_username: "your@gmail.com"
imap_password: "xyzabc123def"          # Google App Password!
```

### Для Yandex IMAP:

```yaml
imap_server: "imap.yandex.com:993"
imap_username: "your@yandex.com"
imap_password: "your-password"
```

### Для Corporate Exchange:

```yaml
imap_server: "mail.company.com:993"
imap_username: "user@company.com"
imap_password: "corporate-password"
imap_insecure: false                   # Зависит от сертификата
```

---

## 🆘 Ошибки конфигурации

### **Ошибка: "imap_server not configured"**

```
Причина: imap_server пусто или неправильного формата
Решение: Проверить что в config.yaml:
  imap_server: "imap.gmail.com:993"
```

### **Ошибка: "imap_password not configured"**

```
Причина: imap_password пусто
Решение: Заполнить пароль (для Gmail используйте App Password)
```

### **Ошибка: "unknown mail provider"**

```
Причина: mail_provider = неверное значение
Решение: Должно быть "imap" или "gmail" (case-sensitive)
```

---

## 📊 Полный пример config.yaml

```yaml
helpdesk:
  mail_provider: "imap"
  imap_server: "imap.gmail.com:993"
  imap_username: "your@gmail.com"
  imap_password: "app-password"
  imap_use_tls: true
  imap_insecure: false
  mail_folder: "INBOX"
  max_mails_to_process: 20
  max_mail_age_hours: 1
  forward_endpoint: "http://localhost:3000/api/mail"

database:
  connection: "SYSDBA:O7uf12B8n@172.25.9.2/d:/databases/helpdesk.gdb"

mail:
  gmail_query: "category:personal is:unread after:2019/11/11"
  credentials_file: "helpdesk.json"
  file_path: "d:/wrem/mail"
  read_mail: "0"
  send_chat: "0"
  poll_interval: "2m"

server:
  port: ":8888"

log:
  level: "debug"
  path: "./logs/helpdesk.log"
  max_size: 10
  max_backups: 5
  max_age: 30
  compress: true
  log_type: "json"
  log_output: "file"

token:
  path: "helpdesk"
  name: "token.json"

run:
  timeout: "10s"
  count_run: 10
```

---

*Дата: 27 мая 2026*
