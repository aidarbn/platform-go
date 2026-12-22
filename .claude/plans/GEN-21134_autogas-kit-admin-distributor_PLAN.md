---
ticket: GEN-21134
title: autogas-kit: роли кабинета admin и distributor
url: https://app.notion.com/p/autogas-kit-admin-distributor-43e15785aa0981c3a882d7e73b3cdcde
branch: feature/GEN-21134
base: main
stage: shipped
mode: full
profile: default
created: 2026-12-22
pr: https://github.com/aidarbn/platform-go/pull/41
---

# GEN-21134: autogas-kit: роли кабинета admin и distributor

## Тикет
Зачем
Роли кабинета technical/operator не отражают реальных пользователей. Нужны: admin — мы (разработчики), distributor — главная роль у клиента.
Что сделать
admin — всё: настройки, журнал действий, ключи 1С, журнал обменов, пользователи.
distributor — дилеры, сервисы, города, номенклатура и баллы, товары, нарушения; заводит своих сотрудников в /users, но не может выдать admin и менять аккаунты с admin.
platform-go: доступ к /users для настраиваемой роли проекта с этими ограничениями, новая версия.
Убрать роли technical и operator (на проде их ни у кого нет).
Критерии приёмки
distributor видит свои страницы и /users, не видит ключи 1С, журнал обменов, настройки, журнал действий.
distributor не может назначить admin и изменить/отключить/удалить аккаунт admin (сервер отклоняет).
admin может всё, как раньше.
Выкатка без простоя.

## Решения
Гейт A (решения пользователя, переданы оркестратором, 2026-12-22):
- A1. admin — мы (разработчики), может всё, как раньше.
- A2. distributor управляет /users без прав на admin (не выдаёт admin, не меняет/не отключает/не удаляет аккаунты с admin).
- A3. Дополнительные роли и роли внутри дилера/сервиса — вне скоупа.
Вопросов Гейта A нет.

Гейт B: утверждён как есть (2026-12-22).

Решено без вопроса (по коду и тикету):
- Механизм в platform-go — поле `ManageAccounts bool` в `admin.Role` (через `AddRole`), а не отдельное поле Config: роли проекта уже описываются `AddRole`, Config.Roles заполняется из реестра. Добавление поля в структуру — совместимое изменение для apidiff (Role остаётся comparable: string+string+bool), ручной шаг в docs/upgrades.md не нужен; всё равно прогнать `scripts/apicheck.sh` до тега.
- Для роли с ManageAccounts открыты только `/users` (GET и POST create/update/toggle/delete) и пункт «Accounts» в меню; `/settings`, `/audit` и журнал на обзоре — только admin, как сейчас.
- Ограничения на сервере для актёра без admin: в create/update набор ролей с `admin` — отказ; update/toggle/delete аккаунта, у которого есть `admin`, — отказ (в т.ч. если актёр подменит id в форме). Себе admin добавить нельзя тем же правилом. Своё право на /users снять у себя нельзя (обобщение текущего «нельзя снять admin с себя»).
- UI для не-admin: чекбокс admin не показывается, у строк аккаунтов с admin нет форм правки/отключения/удаления (только просмотр). Сервер всё равно проверяет.
- В каталоге ролей у роли с ManageAccounts в списке страниц — «Accounts» (RoleInfo.ManageAccounts).
- Пустые `Page.Roles` = любой вошедший (adminx.User.HasAny) — поэтому в autogas-kit ключи 1С и журнал обменов получают явный `[]string{adminx.RoleAdmin}`.
- Версия platform-go — v0.15.0 (новая возможность, минор по ТЗ); релиз — как v0.14.x: CHANGELOG, internal/version, тег.
- autogas-kit: роли technical/operator удаляются вместе с AddRole; на проде их ни у кого нет (тикет), миграция данных не нужна; аккаунт со старой ролью покажется как «unknown» — допустимо.

## Можно ли без кода
Нет — в v0.14.1 `/users` жёстко под `adminx.RoleAdmin` (routes.go), настройкой роль-менеджера аккаунтов не задать; нужна новая версия kit и правка autogas-kit.

## План реализации
1. platform-go: роль-менеджер аккаунтов — `Role.ManageAccounts`, `RoleInfo.ManageAccounts`; guard `/users*` по admin + ролям с ManageAccounts; меню «Accounts» для них; проверки актёра без admin в createUser/updateUser/toggleUser/deleteUser (+ запрет снять с себя доступ к /users); roleChoices/шаблон users скрывают admin и формы admin-аккаунтов для не-admin; переводы ru в i18n.go.
   · файлы: kit/modules/admin/roles.go, routes.go, ui.go, i18n.go, admin_test.go, roles_test.go · зависит от: —
2. platform-go: документация и релиз v0.15.0 — docs/modules.md (раздел ролей: ManageAccounts, пример distributor), CHANGELOG.md, internal/version/version.go; `scripts/apicheck.sh` без несовместимых изменений; тег после мержа.
   · файлы: docs/modules.md, CHANGELOG.md, internal/version/version.go · зависит от: 1
3. autogas-kit (/tmp/oi-wt/autogas-kit-wt-GEN-21134): `platformgo upgrade v0.15.0`; `RoleDistributor = "distributor"` вместо technical/operator; `AddRole(distributor, ManageAccounts: true, «Дистрибьютор: дилеры, сервисы, города, номенклатура и баллы, товары, нарушения, свои сотрудники»)`; «Ключи 1С» и «Журнал обменов» — `Roles: []string{adminx.RoleAdmin}`, остальные 6 страниц — distributor.
   · файлы: go.mod, go.sum, platformgo.yaml, platformgo.lock (+ генерируемое upgrade), cmd/app/wire.go, internal/adapters/in/admin/admin.go · зависит от: 2 (нужен тег v0.15.0)

## План тестирования
- Затронутые: kit/modules/admin (admin_test.go, roles_test.go, db_test.go), `go test ./...` platform-go; autogas-kit `go test ./...`, `platformgo verify`.
- Новые unit (platform-go, httptest на in-memory): distributor открывает GET /users и видит «Accounts» в меню, получает 403 на /settings и /audit; create с admin → отказ и аккаунт не создан; create с distributor → ок; update аккаунта admin / toggle / delete admin → отказ, аккаунт не изменён (подмена id); update себе +admin → отказ; снять с себя distributor → отказ; правка/отключение/удаление не-admin аккаунта → ок; admin — всё как раньше; роль без ManageAccounts → 403 на /users; страница users для distributor без чекбокса admin и без форм у admin-строк; каталог: RoleInfo.ManageAccounts и «Accounts» в страницах.
- apicheck: `scripts/apicheck.sh` — нет несовместимых изменений против v0.14.1.
- autogas-kit: тест страниц — ключи/обмены имеют Roles=[admin], остальные — [distributor]; живая проверка локально: вход distributor → видит 6 страниц + Accounts, 403 на /keys/, /exchanges/, /settings, /audit.

## Лог
- 2026-12-22: start — ветка feature/GEN-21134 от main
- 2026-12-22: заход 1+2: вопросов Гейта A нет, черновик плана (3 стадии) к Гейту B
- 2026-12-22: план утверждён (3 стадии)
- 2026-12-22: build — старт
- 2026-12-22: build — built
- 2026-12-22: check — 0 blocking, 1 nit (гонка read-then-write: админ, выданный целевому аккаунту параллельно, может быть затёрт менеджером; эскалации нет); доки: обновлены в build; сценарий ✓ (httptest + postgres:18, apicheck compatible)
- 2026-12-22: ship — go
