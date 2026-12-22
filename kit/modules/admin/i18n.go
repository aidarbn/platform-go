package admin

// translations of the panel, keyed by the English text. A missing text stays English.
var translations = map[string]map[string]string{
	"ru": {
		"Sign in": "Вход", "Sign out": "Выйти", "Email": "Почта", "Phone": "Телефон", "Username": "Username", "Login": "Логин", "phone": "телефон", "username": "username", "%s updated": "%s обновлена", "Password": "Пароль",
		"Signed in as": "Вы вошли как", "roles": "роли", "Business settings": "Бизнес-настройки",
		"changed": "изменено", "the settings module is off": "модуль настроек выключен", "Accounts": "Учётные записи",
		"Recent actions": "Последние действия", "The project has no business settings: describe them in settings.yaml.": "У проекта нет бизнес-настроек: опишите их в settings.yaml.",
		"Setting": "Настройка", "Value": "Значение", "Default": "По умолчанию", "applies after a restart": "применится после перезапуска",
		"Save": "Сохранить", "min": "мин.", "max": "макс.", "Reset": "Сбросить", "Roles": "Роли",
		"State": "Состояние", "Last sign in": "Последний вход", "disabled": "отключена",
		"active": "активна", "never": "никогда", "Enable": "Включить", "Disable": "Отключить", "Delete": "Удалить",
		"Add an account": "Новая учётная запись", "email": "почта", "password": "пароль", "unknown role %q": "неизвестная роль %q",
		"Everything, including accounts and settings": "Всё, включая учётные записи и настройки", "all pages": "все страницы",
		"you cannot take the admin role from your own account":                                                     "нельзя снять роль admin со своей учётной записи",
		"An account gets access to the pages of the roles it has. Tick the roles when you add or edit an account.": "Учётная запись открывает страницы своих ролей. Роли отмечаются галочками при создании и редактировании.",
		"Role": "Роль", "What it is for": "Для чего", "Pages": "Страницы", "no description": "без описания", "unknown role": "неизвестная роль",
		"only an admin can give the admin role":                              "роль admin может выдать только admin",
		"only an admin can change an admin account":                          "учётную запись admin может менять только admin",
		"you cannot take the right to manage accounts from your own account": "нельзя снять с себя право управлять учётными записями",
		"admin account": "учётная запись admin",
		"Add":           "Добавить", "Older": "Раньше",
		"The page needs a role this account does not have.": "Для страницы нужна роль, которой у этой учётной записи нет.",
		"No records.": "Записей нет.", "When": "Когда", "Who": "Кто", "What": "Что", "Target": "Над чем", "Details": "Подробности",
		"Address": "Адрес", "Not enough rights": "Недостаточно прав", "Overview": "Обзор", "System": "Система", "The block failed to load": "Блок не загрузился", "Settings": "Настройки", "Audit": "Журнал",
		"All": "Все", "Who can sign in and what they can open": "Кто может войти и что ему открыто", "+ Add an account": "+ Добавить учётную запись",
		"Email, phone, username": "Почта, телефон, логин", "Edit": "Изменить", "No accounts found.": "Учётных записей нет.",
		"Active": "Активен", "Disabled": "Отключён", "Account": "Учётная запись",
		"Audit log": "Журнал действий", "%s saved": "%s сохранено",
		"%s back to the default": "%s: значение по умолчанию", "%s added": "%s добавлена", "%s enabled": "%s включена",
		"%s disabled": "%s отключена", "%s deleted": "%s удалена", "you cannot disable your own account": "нельзя отключить свою учётную запись",
		"you cannot delete your own account":        "нельзя удалить свою учётную запись",
		"the form has expired, open the page again": "форма устарела, откройте страницу заново",
		"The account is disabled.":                  "Учётная запись отключена.",
		"Wrong login or password.":                  "Неверный логин или пароль.",
	},
}

func (s *server) language() string {
	if s.cfg.Language == "" {
		return "en"
	}
	return s.cfg.Language
}

// t translates a text of the panel into its language.
func (s *server) t(text string) string {
	if translated, ok := translations[s.language()][text]; ok {
		return translated
	}
	return text
}
