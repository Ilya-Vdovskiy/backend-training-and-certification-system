# Контракт админского API v1

Базовый адрес: `/api/v1`. Все запросы и ответы JSON (`Content-Type: application/json; charset=utf-8`), кроме CSV-экспорта и ответов `204`. Идентификаторы — UUID; время — RFC 3339 с часовым поясом, даты найма — `YYYY-MM-DD`. Размер JSON-тела ограничен 1 МиБ; отдельные методы имеют меньший предел. Неизвестные поля и дополнительные JSON-значения отклоняются. Пользовательский ввод валидируется до записи в БД.

## Вход и изоляция данных

`POST /auth/login` принимает `{"login":"admin@example.com","password":"..."}`. Успех: `{"access_token":"...","token_type":"Bearer","expires_in":28800}`. Токен передаётся как `Authorization: Bearer <access_token>`; фронтенд хранит его в памяти приложения и очищает при `401`. `GET /auth/me` возвращает `id`, `organization_id`, `subdivision_id`, ФИО, роль, статус и email текущего администратора. Публичных регистраций нет. Вход ограничен до 5 попыток на адрес и логин и 30 попыток на адрес за 15 минут в каждом процессе; одновременных проверок пароля — не более 4. Превышение возвращает `429`. Неверные учётные данные дают одинаковый ответ.

`POST /auth/change-password` принимает `{"current_password":"...","new_password":"..."}` и возвращает `204`. Новый пароль должен иметь длину 12–72 байта. После успешной смены текущий токен теряет силу, нужен повторный вход. Администратор может сбросить логин или пароль подчинённого через `PATCH /admin/users/{id}/credentials` с `{"login":"..."}` и/или `{"password":"..."}`; ответ `204`. Это действие ограничено той же иерархией ролей, что изменение пользователя.

Организация берётся **только из токена**, а не из query/body. Ресурсы чужой организации недоступны. Статусы `blocked` и `archived`, выключенная организация, смена роли или пароля инвалидируют уже выданный токен. Роли: `manager` может читать справочники и управлять учебными материалами/назначениями, а пользователей создаёт и меняет только с ролью `employee`; `admin` может также управлять подразделениями и ролями `manager`/`employee`; `super_admin` может управлять организациями и назначать роли `admin`/`manager`/`employee`. Никто не может создать второго `super_admin` через API; первый создаётся командой bootstrap.

Ошибки имеют HTTP-статус `400` (неверный ввод), `401` (нет входа), `403` (нет прав), `404` (ресурс не найден в доступной области), `409` (конфликт состояния), `429` (лимит входа) или `5xx` (ошибка сервера). Тело ошибки — JSON с коротким `message` или `error`; фронтенд должен опираться прежде всего на статус. Подробности БД и panic не возвращаются.

Списки используют `limit` и `offset`, по умолчанию 50 и 0. Максимум 100 для организаций/сотрудников/подразделений, 200 для назначений/отчётов; курсы и тесты используют собственный лимит из OpenAPI. Пустая коллекция возвращается `[]` или `{ "items": [] }` согласно контракту маршрута.

## Маршруты

| Раздел | Метод и путь | Назначение |
| --- | --- | --- |
| Состояние | `GET /healthz`, `GET /readyz` | Процесс работает / PostgreSQL доступен; `204` при успехе. |
| Организации | `GET, POST /admin/organizations` | Список; создание доступно `super_admin`. |
| Организации | `GET, PATCH, DELETE /admin/organizations/{id}` | Детали, частичное изменение (`admin` — своя организация, `super_admin` — любая), мягкая деактивация (`super_admin`). |
| Организации | `POST /admin/organizations/{id}/activate` | Повторная активация; `super_admin`. |
| Организации | `POST /admin/organizations/{id}/initial-admin` | Создать первого `admin` новой организации; `super_admin`, однократно для организации. |
| Подразделения | `GET, POST /admin/subdivisions` | Список, создание (`admin`/`super_admin`). |
| Подразделения | `GET, PATCH, DELETE /admin/subdivisions/{id}` | Детали, изменение, архивация; запись `admin`/`super_admin`. |
| Пользователи | `GET, POST /admin/users` | Список с фильтрами `q`, `role`, `status`, `subdivision_id`; создание с начальным паролем. |
| Пользователи | `GET, PATCH, DELETE /admin/users/{id}` | Детали, частичное изменение, архивация; нельзя менять/архивировать себя. |
| Пользователи | `PATCH /admin/users/{id}/credentials` | Сброс логина/пароля подчинённого. |
| Пользователи | `GET /admin/users/{id}/progress` | Назначенные курсы, прогресс и результаты экзаменов сотрудника. |
| Медиа | `GET, POST /admin/media` | Метаданные готового HTTPS-объекта. |
| Медиа | `GET, DELETE /admin/media/{id}` | Детали и удаление, если медиа не используется в блоках. |
| Справочник | `GET, POST /admin/collections` | Коллекции материалов для подразделений. |
| Справочник | `GET, PUT, DELETE /admin/collections/{id}` | Детали, полная замена связей с подразделениями, архивация. |
| Справочник | `POST /admin/collections/{id}/archive` | Архивация коллекции. |
| Справочник | `GET, POST /admin/collections/{id}/items` | Элементы коллекции. |
| Справочник | `GET, PUT, DELETE /admin/collections/{id}/items/{item_id}` | Детали, замена и удаление элемента. |
| Курсы | `GET, POST /admin/courses` | Список и создание черновика. |
| Курсы | `GET, PUT, DELETE /admin/courses/{id}` | Детали с модулями и блоками; полная замена содержимого; архивация. |
| Курсы | `POST /admin/courses/{id}/publish`, `POST /admin/courses/{id}/archive` | Публикация / архивация. |
| Тесты | `GET, POST /admin/exams` | Список (необязательный `course_id`) и создание. |
| Тесты | `GET, PUT, DELETE /admin/exams/{id}` | Детали с вопросами и вариантами; полная замена; выключение. |
| Тесты | `POST /admin/exams/{id}/activate`, `POST /admin/exams/{id}/archive` | Включение / выключение. |
| Назначения | `GET, POST /admin/assignments` | Список, назначение курса. |
| Назначения | `POST /admin/assignments/{id}/cancel` | Отмена активного назначения. |
| Статистика | `GET /admin/dashboard/summary`, `GET /admin/analytics/summary` | Одинаковая сводка. |
| Статистика | `GET /admin/analytics` | Сводка и ежедневная активность за 30 дней. |
| Статистика | `GET /admin/analytics/results` | Попытки экзаменов с фильтрами и пагинацией. |
| Отчёт | `GET /admin/reports` | Пары сотрудник–курс с результатом и прогрессом. |
| Отчёт | `GET /admin/reports/export.csv` | CSV до 10 000 строк, безопасный для открытия в таблицах. |
| Настройки | `GET, PATCH /admin/settings` | Локаль, часовой пояс, флаги уведомлений; PATCH доступен `admin`/`super_admin`. |

## Основные JSON-схемы

### Организация

Создание требует `name`, `email`, `city`, `street`, `house_number`, `venue_type`; необязательные поля `logo_url` (только HTTPS) и `phone_number` (международный формат `+...`). `venue_type` — свободная категория длиной до 50 символов, например `cafe`, `club`, `hookah_lounge`, `coworking` или `other`. PATCH принимает любое непустое подмножество этих полей. Ответ содержит также `id`, `is_active`, `archived_at`, `created_at`, `updated_at`. `DELETE` сохраняет данные и связи.

После создания новой организации `super_admin` вызывает `POST /admin/organizations/{id}/initial-admin` с `first_name`, `last_name`, `email`, `login`, `password` и необязательным `subdivision_name` (по умолчанию `Main`). Операция создаёт подразделение при необходимости, администратора и учётные данные атомарно; повторный вызов после появления активного администратора даёт `409`. Новый `admin` входит через обычный `/auth/login` и видит только свою организацию.

### Пользователь и подразделение

`POST /admin/subdivisions`:

```json
{"name":"Смена зала","description":"Основной зал"}
```

`POST /admin/users`:

```json
{
  "subdivision_id":"11111111-1111-4111-8111-111111111111",
  "last_name":"Иванов",
  "first_name":"Иван",
  "role":"employee",
  "status":"training",
  "position":"Бариста",
  "email":"ivan@example.com",
  "login":"ivan@example.com",
  "password":"уникальный-пароль-длиной-не-меньше-12"
}
```

Допустимые статусы при создании/изменении: `active`, `training`, `vacation`, `blocked`; `archived` создаёт DELETE. Пользователь всегда относится к организации токена и одному её подразделению. Пароль не появляется в ответе. Администратор может сменить логин/пароль подчинённого через `/credentials`; самостоятельное восстановление доступа пока не входит в API. `GET /admin/users` отдаёт массив и принимает `q` (поиск по имени, email и должности), `role`, `status`, `subdivision_id`, `limit` (1–100) и `offset`. PATCH принимает только изменяемые поля профиля, роли и статуса. Профиль поддерживает `hired_at` (`YYYY-MM-DD`) и `avatar_url` (HTTPS).

`GET /admin/users/{id}/progress` возвращает `user_id`, `organization_id`, `courses`, `recent_exam_results`, `limit`, `offset`. Каждый курс содержит название, статус, процент прогресса и последний результат экзамена; `recent_exam_results` — до десяти последних завершённых попыток. `limit` (1–100) и `offset` пагинируют список курсов.

### Медиа

`POST /admin/media`: `{ "kind":"image", "url":"https://cdn.example.com/onboarding.png", "title":"Схема зала", "mime_type":"image/png", "size_bytes":12345 }`. Допустимые `kind`: `video`, `image`, `file`, `audio`. API хранит только метаданные; объект загружается в доверенное файловое хранилище вне этого API, после чего его HTTPS URL регистрируется здесь. Сервер URL не запрашивает. Удаление объекта, связанного с уроком, даёт `409`; удаление записи не удаляет файл из хранилища.

### Справочные коллекции

`POST /admin/collections` и `PUT /admin/collections/{id}` принимают `{ "title":"Стандарты сервиса", "subtitle":"Смена зала", "subdivision_ids":["..."] }`. Ответ добавляет `id` и `is_active`. `subdivision_ids` должны принадлежать той же организации и быть активными; PUT полностью заменяет список. Пустой список хранится как отсутствие связей. Значение пустого списка для будущей панели сотрудника (доступно всем или никому) будет определено на её этапе.

`POST /admin/collections/{id}/items` и `PUT /admin/collections/{id}/items/{item_id}` принимают `{ "type":"service", "name":"Открытие смены", "description":"...", "instructions":"...", "content":{"steps":["..."]}, "position":1 }`. Тип: `recipe`, `service`, `information`; `content` — непустой JSON-объект или массив. Ответ добавляет `id` и `collection_id`. Содержимое не проходит HTML-санацию: фронтенд выводит строки как текст, не через `innerHTML`/`v-html`.

### Курсы

`POST /admin/courses` и `PUT /admin/courses/{id}` принимают:

```json
{
  "title":"Вводный курс",
  "description":"Основы работы на площадке",
  "category":"mandatory",
  "duration":45,
  "modules":[{
    "title":"Безопасность",
    "position":1,
    "blocks":[{"type":"text","position":1,"content":{"text":"Правила площадки"}}]
  }]
}
```

Категория: `mandatory`, `urgent`, `additional`; блок: `text`, `video`, `image`, `file`, `list`, `checklist`, `quote`, `warning`, `recipe`. Для `video`/`image`/`file` нужен `media_asset_id` из той же организации. `position` положителен и уникален внутри родителя. `content` — непустой JSON-объект. Ответы содержат серверные ID всех вложенных объектов и статус `draft`/`published`/`archived`. PUT заменяет весь набор модулей и блоков в одной транзакции; ID вложенных объектов в запросе не передаются. После назначения/начала обучения изменение опубликованного содержания даёт `409`, чтобы не повреждать историю. Публикация требует минимум один модуль.

### Тесты

`POST /admin/exams` и `PUT /admin/exams/{id}` принимают:

```json
{
  "course_id":"22222222-2222-4222-8222-222222222222",
  "title":"Проверка знаний",
  "passing_score_percent":80,
  "max_attempts":3,
  "time_limit_minutes":20,
  "shuffle_questions":true,
  "shuffle_options":true,
  "questions":[{
    "type":"single_choice",
    "question_text":"Как начать смену?",
    "position":1,
    "points":1,
    "options":[
      {"option_text":"Проверить рабочее место","position":1,"is_correct":true},
      {"option_text":"Пропустить инструктаж","position":2,"is_correct":false}
    ]
  }]
}
```

`max_attempts: null` означает отсутствие лимита. `passing_score_percent` от 1 до 100. Тип вопроса: `single_choice` (ровно один правильный вариант), `multiple_choice` (один или больше), `free_text` (без вариантов). Для выбора нужно минимум два варианта. PUT заменяет вопросы и варианты целиком; `course_id` менять нельзя. При существующих попытках изменение теста даёт `409`. Список можно фильтровать `?course_id=<uuid>`.

### Назначения и отчёт

`POST /admin/assignments`: `{ "course_id":"...", "target_type":"organization", "due_at":"2026-12-01T15:00:00Z" }`, либо `target_type:"subdivision"` + `subdivision_id`, либо `target_type:"user"` + `user_id`. Ровно одна цель. Курс должен принадлежать организации администратора и быть опубликованным. Ответ содержит статус, даты и ID. Один активный курс нельзя повторно назначить той же цели; API вернёт `409`.

Сводка возвращает `employees`, `published_courses`, `active_exams`, `active_assignments`, `assigned_employees`, `assigned_trainings`, `completed_trainings`, `overdue_trainings`, `average_progress_percent`, `exam_pass_rate_percent`. `assigned_trainings` считает уникальные пары сотрудник–курс, даже если сотрудник попал под несколько назначений. `GET /admin/analytics` добавляет `daily_activity` с `date`, `courses_completed`, `exams_passed`, `exams_failed`.

`GET /admin/reports` возвращает `{ "items": [ ... ], "total": N, "limit": 50, "offset": 0 }`. Строка содержит `user_id`, `employee_name`, `subdivision_id`, `course_id`, `course_title`, `assigned_at`, `due_at`, `progress_status`, `progress_percent`, `completed_at`, `exam_status`, `exam_score_percent`, `exam_finished_at`. Даты/баллы могут быть `null`. CSV имеет те же поля в заголовке. Оба маршрута отчётов и `/admin/analytics/results` принимают `user_id`, `subdivision_id`, `course_id` (UUID), `from` и `to` (`YYYY-MM-DD`). Даты указывают парой; интервал включителен по UTC и не длиннее 366 дней. Отчёт фильтрует по дате назначения, результаты — по дате завершения или начала попытки. JSON-маршруты поддерживают `limit` (1–200) и `offset`; CSV ограничен 10 000 строками и возвращает `422` при превышении.

`GET /admin/analytics/results` возвращает `{ "items": [ ... ], "total": N, "limit": 50, "offset": 0 }`. Строка содержит `attempt_id`, `user_id`, `employee_name`, `subdivision_id`, `course_id`, `course_title`, `exam_id`, `exam_title`, `status`, `attempt_number`, `score_points`, `score_percent`, `is_final`, `started_at`, `finished_at`.

`GET /admin/settings` возвращает `organization_id`, `locale` (например, `ru-RU`), `timezone` (IANA, например, `Europe/Moscow`), `email_notifications`, `in_app_notifications`. PATCH принимает непустое подмножество этих четырёх полей, `null` отклоняется. Эти флаги сохраняют предпочтения организации; сервис доставки уведомлений пока не реализован.

## Последовательность для фронтенда

1. Выполнить `POST /auth/login`, сохранить токен в памяти, затем `GET /auth/me` и выбрать навигацию по роли.
2. Загрузить подразделения и сотрудников; для выбора учебных материалов — курсы, тесты, медиа.
3. Создать курс как черновик, затем опубликовать. Создать тест и назначить опубликованный курс.
4. Для dashboard запросить `/admin/dashboard/summary`; для детализации — `/admin/analytics` и `/admin/reports`.
5. При `401` очистить токен и предложить вход; при `409` обновить ресурс и показать конфликт. Использовать `limit`/`offset`, не строить tenant ID из клиентского состояния.
