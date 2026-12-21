---
ticket: GEN-21120
title: autogas-kit: вход в кабинет по email, телефону или username
url: https://app.notion.com/p/autogas-kit-email-username-43d15785aa0981c8857cfcbda4887258
branch: feature/GEN-21120
base: main
stage: shipped
mode: full
profile: default
created: 2026-12-21
---

# GEN-21120: autogas-kit: вход в кабинет по email, телефону или username

## Тикет
Зачем
Суперадмин должен входить по логину superadmin; сотрудникам удобнее телефон или username, а не только email.
Что сделать
platform-go: у пользователя кабинета три поля — email, телефон, username; любые, но минимум одно; каждое уникально
Форма входа: одно поле «Логин» + пароль, подходит любое из трёх
/users: создание и правка с этими полями; старые email-учётки работают
Релиз platform-go, обновление autogas-kit
autogas.oiapp.kz: admin@oiapp.kz получает username superadmin, без простоя
Критерии приёмки
Вход по любому из трёх полей
Без всех трёх учётку не создать
Старый вход по email работает
Тесты зелёные

## Решения
Гейт A: вопросов нет (пользователь торопится; всё ниже решено по коду и тикету).
Гейт B (2026-12-21): утверждён как есть.

Решено без вопроса (по коду и тикету):
- API `kit` — только совместимые изменения (без codemod и ручных шагов, `make apicheck` зелёный): `CreateUser(ctx, email, password, roles)` остаётся обёрткой; новое — `Auth.CreateAccount(ctx, adminx.NewAccount{Email, Phone, Username, Password, Roles})`, `Auth.UpdateLogins(ctx, id, email, phone, username)`; в `UserRepo` методы не добавляем (добавление метода в интерфейс — несовместимо), поиск по логину — необязательный интерфейс `adminx.LoginRepo{ByLogin(ctx, login)}`, его реализуют `MemoryStore` и репо модуля; без него `Login` идёт через `ByEmail` (так старые сторонние репо работают). Сторонних реализаций `UserRepo` нет (autogas-kit берёт репо модуля).
- `User` получает `Phone`, `Username`, `DeletedAt` (добавление полей совместимо) и метод `Name()` — подпись учётки: username, иначе email, иначе телефон; им заменяем `user.Email` в аудите (actor/target), шапке, логах, баннерах.
- Форматы не пересекаются, поэтому логин однозначен без перебора: есть `@` → email (lower+trim); начинается с буквы → username (`^[a-z][a-z0-9._-]{2,31}$`, lower); иначе телефон: убрать пробелы, `-`, `(`, `)`, допускается ведущий `+`, 10–15 цифр, `8` + 10 цифр → `+7…`, хранится `+<цифры>`. Неверный формат при создании/правке — понятная ошибка; при входе — та же «неверный логин или пароль».
- Минимум одно из трёх — в `CreateAccount`/`UpdateLogins` (`adminx.ErrNoLogin`) и `CHECK (email <> '' OR phone <> '' OR username <> '')` в БД (CHECK — не функция/триггер). Уникальность — частичные уникальные индексы `… WHERE deleted_at IS NULL AND <col> <> ''` на каждое поле; нарушение (23505) → `adminx.ErrLoginTaken` «логин занят». Без функций, триггеров, `DO $$`.
- Схема admin — шаг 2 `pgdb.MigrateSchema` (шаг 1 не трогаем): `phone`, `username` — `text NOT NULL DEFAULT ''`, `deleted_at timestamptz`; `DROP CONSTRAINT IF EXISTS platform_admin_users_email_key`; три частичных индекса; CHECK. Пусто = `''`, не NULL — чтобы прошлый релиз при откате читал строки (`email` сканируется в string) — правило docs/upgrades.md «шаг читается прошлым релизом». Таблица маленькая — без CONCURRENTLY.
- Удаление учётки — мягкое: `deleted_at = now()` и `disabled = true` (прошлый релиз после отката не пустит удалённого — он не видит `deleted_at`, но видит `disabled`); сессии удалённого удаляются как сейчас (сессии — не данные, их и сейчас удаляют физически). Все чтения (`ByEmail`, `ByLogin`, `ByID`, `List`) — только живые; `ByID` удалённого → `ErrNoUser`, так что его сессия сразу недействительна. `MemoryStore` — так же.
- Форма входа: одно поле «Логин» (`name="login"`, `type="text"`, `autocomplete="username"`); `doLogin` берёт `login`, а если пусто — `email` (старые формы/скрипты/e2e потребителей). Ошибка «Неверный логин или пароль».
- `/users`: колонки Почта / Телефон / Username; форма создания — три поля без `required` + пароль + роли; правка — `POST /users/update` (id + три поля) строкой-формой в таблице, только admin, пишет аудит `ActionUserUpdate`. Правка своей учётки разрешена (так admin@oiapp.kz сам себе ставит username).
- Bootstrap: новые `ADMIN_BOOTSTRAP_USERNAME` и `ADMIN_BOOTSTRAP_PHONE` (`Config.BootstrapUsername/BootstrapPhone`); нужен пароль и хотя бы одно из трёх; как и сейчас — только при пустой таблице (живых нет).
- Прод autogas.oiapp.kz: существующему admin@oiapp.kz username `superadmin` ставится через новую правку на `/users` после выкатки (без простоя, без кода в autogas-kit); `ADMIN_BOOTSTRAP_USERNAME=superadmin` — в `.env.example`/README autogas-kit для новых стендов. Релиз platform-go (v0.13.0 — новое без поломок) и bump в autogas-kit — после влития, вне этого плана.

## Можно ли без кода
Нет — у учётки админки только email (`email NOT NULL UNIQUE`, `ByEmail`, форма `type=email`); телефона и username нет ни в схеме, ни в коде, настройкой не добавить.

## План реализации
1. adminx: учётка с тремя логинами — `User.Phone/Username/DeletedAt`, `Name()`; `NormalizePhone`, `NormalizeUsername`, разбор логина; `NewAccount`, `CreateAccount`, `UpdateLogins`, `ErrNoLogin`, `ErrLoginTaken`; `LoginRepo.ByLogin`; `Login` по логину (фолбэк `ByEmail`); `MemoryStore`: `ByLogin`, уникальность трёх полей среди живых, мягкое удаление · файлы: kit/adminx/users.go, auth.go, memory.go, auth_service_test.go, auth_test.go · зависит от: —
2. admin: схема и репо — шаг 2 схемы; колонки в `userColumns`/scan/insert/update; `ByLogin`; фильтр живых; мягкий `Delete` + удаление сессий; 23505 → `ErrLoginTaken` · файлы: kit/modules/admin/repo.go, db_test.go · зависит от: 1
3. admin: вход, /users, bootstrap — поле «Логин», `/users` три колонки, создание и `POST /users/update`, `Name()` вместо `Email` в аудите/шапке/логах, i18n ru, `ADMIN_BOOTSTRAP_USERNAME/PHONE`; docs/modules.md, CHANGELOG.md (Unreleased) · файлы: kit/modules/admin/routes.go, ui.go, i18n.go, admin.go, admin_test.go, module_lifecycle_test.go, testdata/login.html, docs/modules.md, CHANGELOG.md · зависит от: 1

## План тестирования
- Затронутые: `go test -race ./kit/adminx/... ./kit/modules/admin/...`; `make test-db` (DATABASE_TEST_URL) для db_test.go; `make apicheck` (совместимость API); `make lint`; golden testdata/login.html.
- Новые unit (adminx): нормализация и разбор логина (email/username/телефон, `8…`→`+7…`, мусор); `CreateAccount` без всех трёх → `ErrNoLogin`; дубль любого поля → `ErrLoginTaken`; дубль у удалённого не мешает; вход по каждому из трёх; старый `CreateUser`+вход по email; удалённый не входит, его сессия недействительна; `UpdateLogins` (очистить все → ошибка).
- Новые integration (Postgres): шаг 2 на таблице версии 1 со старой учёткой — она входит по email; частичные индексы (дубль живого → `ErrLoginTaken`, после мягкого удаления — можно); CHECK; `ByLogin` по трём полям; удалённый не в `List`/`ByID`.
- HTTP (admin_test): вход полем `login` по username/телефону/email и старым полем `email`; создание с одним полем, без полей — ошибка; `/users/update` (свою учётку тоже), не-admin → 403; аудит пишет `Name()`; bootstrap по username.
- E2E/UI: живой прогон на этапе check — локально модуль admin с Postgres: вход по трём логинам, создание/правка на `/users`.

## Лог
- 2026-12-21: start — ветка feature/GEN-21120 от main
- 2026-12-21: заход 1: Гейт A без вопросов, решения записаны, черновик плана (3 стадии) к Гейту B
- 2026-12-21: план утверждён (3 стадии)
- 2026-12-21: build — старт
- 2026-12-21: build — built: 74fe837 22d009b 214c81b
- 2026-12-21: check — 0 blocking, 0 recommended, 1 nit; доки: не требуется (CHANGELOG/modules.md уже в диффе); сценарий ✓ (HTTP+Postgres)
- 2026-12-21: ship — go
