# Один VPS: подготовка и эксплуатация

В репозитории подготовлен контейнерный запуск с HTTPS, отдельными ролями PostgreSQL, зашифрованным резервированием и проверкой восстановления. Эти файлы сами по себе ничего не развёртывают. Рабочий VPS, DNS, сертификат, внешний репозиторий резервирования и фактическая приёмка проверяются перед пилотом.

## Состав

`Dockerfile` собирает API и одноразовый `bootstrap` на Go 1.26.4. API работает как UID/GID 10001. Web собирается существующим `web/Dockerfile`; production nginx работает без root на внутреннем 8080. В `deploy/compose.production.yaml`:

- PostgreSQL 18.1 хранит данные в отдельном volume, работает как 999:999 во внутренней сети; отдельный migration job завершается до запуска API.
- Caddy принимает только 80/443 и выдаёт HTTPS для `LMS_DOMAIN`; `/api/*` направляет в API, остальные запросы — в web. `/api/v1/internal` и весь его подкаталог закрыты на шлюзе.
- База, API и web не публикуют порты. Caddy admin API отключён. Prometheus и Alertmanager включаются отдельным профилем, их UI слушают только `127.0.0.1:9090/9093`.
- У процессов файловая система read-only, убраны capabilities, включены `no-new-privileges`, healthchecks и ротация JSON-логов 5 × 10 MiB. Одноразовый permissions job подготавливает только корни именованных volumes; инструменты восстановления имеют необходимые файловые capabilities.
- API получает `AUTH_COOKIE_SECURE=true`, ровно `https://LMS_DOMAIN` в `CORS_ORIGINS`, JSON-логи в stdout и доверяет `X-Real-IP` только адресу Caddy `172.29.10.10/32`.

Зависимости `service_completed_successfully` и файловые Compose secrets описаны в [документации Docker](https://docs.docker.com/reference/compose-file/services/). Сертификаты и перенаправление HTTP→HTTPS управляются [Automatic HTTPS Caddy](https://caddyserver.com/docs/automatic-https).

## Подготовить конфигурацию

На сервере предполагаются Linux, Docker Engine с Compose plugin, Python 3 и checkout в `/opt/lms`. Доступ оператора к Docker равнозначен административному доступу к этому серверу. Порты 80/443 должны быть доступны; DNS A/AAAA должен указывать на VPS. Удалите ошибочный AAAA, если IPv6 на сервере не работает.

```sh
python3 scripts/production.py prepare
```

Команда создаст `deploy/.env.production` с текущим Git commit в `RELEASE_TAG` и `deploy/secrets` с восемью отдельными случайными секретами. Уже существующие файлы не перезаписываются; значения не печатаются. Каталог secrets имеет режим 0700, файлы — 0444: Docker монтирует каждый отдельный файл в контейнер, где его читает непривилегированный API. Сам каталог secrets в контейнер API не монтируется. `.gitignore` и `.dockerignore` исключают production env и секреты.

Измените `LMS_DOMAIN` на реальный домен, проверьте `POSTGRES_DB`, уникальный `COMPOSE_PROJECT_NAME` и `RELEASE_TAG` (7–40 hex-символов Git commit). Настройте offsite до приёмки. В env-файле храните настройки и пути, значения паролей туда не записывайте. Секреты и пароль restic сохраните в независимом хранилище для восстановления.

```sh
python3 scripts/production.py config
python3 scripts/production.py build
```

`config` работает с примером домена и не показывает содержимое секретов. `build` только собирает локальные release images. `up` требует настоящий домен и commit tag и не принимает пример. У каждого релиза сохраняйте commit, image IDs/digests, успешный backup ID и версию схемы; повторно опубликованные теги вместо новых commit tags не используйте.

CLI намеренно удаляет наследованные `POSTGRES_*`, `AUTH_*`, `CORS_*`, `COMPOSE_*`, `RELEASE_TAG`, `RESTIC_*` и другие настройки из окружения процесса перед запуском Compose. Поэтому экспортированные локальным Makefile переменные `.env` не подменяют production env. Сохраняются только системные переменные и настройки самого Docker client. Все production команды вызывайте через `scripts/production.py`; прямые команды Compose в CI ниже предназначены для изолированной проверки.

## Секреты и настройки

| Секрет в `SECRETS_DIR` | Назначение |
| --- | --- |
| `postgres_admin_password` | Отдельный привилегированный `lms_admin` для миграций и восстановления; API его не получает |
| `postgres_runtime_password` | Роль `lms_runtime`, только DML приложения |
| `postgres_backup_password` | Роль `lms_backup`, только чтение для pg_dump |
| `auth_token_key` | Подпись сессий API |
| `metrics_token` | Bearer scrape Prometheus |
| `operations_token` | Bearer maintenance и внутреннего alert webhook |
| `restic_password` | Шифрование и доступ к restic repository |
| `bootstrap_password` | Одноразовый пароль первоначального администратора; в логи не выводится |

В API используются `POSTGRES_PASSWORD_FILE`, `AUTH_TOKEN_KEY_FILE`, `METRICS_TOKEN_FILE`, `OPERATIONS_TOKEN_FILE`; одновременное значение `NAME` и `NAME_FILE` запрещено. Секретный файл — не более 16 KiB. Полезные настройки: `POSTGRES_MAX_CONNS=20`, `POSTGRES_MIN_CONNS=2`, `LOGGER_OUTPUT=stdout`, `LOGGER_FORMAT=json`, `OPERATIONS_STATUS_PATH=/var/lib/lms/backup-status.json`.

Миграции создают таблицы под `lms_admin`; после каждой миграции tools обновляет текущие и default grants. `lms_runtime` имеет SELECT/INSERT/UPDATE/DELETE в `lmsapp`, доступ к последовательностям и USAGE схемы, без CREATE схемы/базы, superuser, CREATEDB или CREATEROLE. `lms_backup` имеет SELECT таблиц и последовательностей `lmsapp`/`public`, без INSERT. Ежедневный backup container не получает admin/runtime пароль. Migration/recovery tools получают admin пароль отдельно и не доступны через public HTTP.

```sh
python3 scripts/production.py verify-roles
```

## Первый запуск и bootstrap

После проверки домена, свободного места и offsite-настроек:

```sh
python3 scripts/production.py up
```

CLI запускает PostgreSQL, проверяет/инициализирует restic repository, выполняет migration job, затем запускает API/web и HTTPS-шлюз с проверкой readiness. Если база уже содержит приложение, перед миграцией обязательно создаётся настоящий зашифрованный backup; его ошибка останавливает обновление. На совершенно новой пустой базе до первой миграции ещё нет данных для резервирования.

Заполните `BOOTSTRAP_*` в production env: имя/почту организации, тип, город, улицу, дом, имя/фамилию и email первоначального администратора. Это учётный адрес, отправка писем не выполняется. Пароль берётся из `bootstrap_password`.

```sh
python3 scripts/production.py bootstrap
```

Bootstrap одноразовый, повторный запуск блокируется существованием super admin. Создайте рабочую организацию/подразделения и пользователей через административный интерфейс, проверьте права владельца и администратора. Демонстрационные seed-команды в production не запускаются.

Внешние проверки: HTTPS без ошибки сертификата; HTTP перенаправляется в HTTPS; `/api/v1/healthz` и `/api/v1/readyz` возвращают 200; `/api/v1/internal/metrics` через public домен возвращает 404; вход устанавливает Secure/HttpOnly cookie. Проверьте загрузку защищённого файла, PWA и поведение после перезапуска контейнеров.

## Зашифрованное резервирование

По умолчанию `RESTIC_REPOSITORY=/repository` — локальный зашифрованный volume **для проверки**. Он не защищает от потери VPS. До приёмки выберите независимый offsite S3/SFTP и проверьте восстановление оттуда. Restic поддерживает [локальные, SFTP и S3 repositories](https://restic.readthedocs.io/en/stable/030_preparing_a_new_repo.html).

S3: установите `RESTIC_REPOSITORY=s3:https://storage.example.net/bucket/lms`, `COMPOSE_OVERLAYS=compose.offsite-s3.yaml`. Добавьте в защищённый `SECRETS_DIR` файлы `aws_access_key_id` и `aws_secret_access_key` с учётными данными отдельного backup bucket/account, затем задайте им 0444. SFTP: используйте `RESTIC_REPOSITORY=sftp:backup@backup.example.net:/srv/lms-restic`, `COMPOSE_OVERLAYS=compose.offsite-sftp.yaml`, файлы `offsite_ssh_key` и `offsite_known_hosts`; host key сверяется независимо, `StrictHostKeyChecking=yes`. Операции retention требуют прав удаления; при append-only policy очистку выполняйте отдельным доверенным процессом и настройте команды соответствующим образом.

```sh
python3 scripts/production.py repo-init
python3 scripts/production.py backup
python3 scripts/production.py status
```

Backup выполняет последовательность:

1. Берёт эксклюзивный lock операций и maintenance lease на 900 секунд через приватный Bearer endpoint. Дожидается `active_mutations=0`, иначе останавливается и снимает свою lease.
2. Через read-only `lms_backup` делает `pg_dump --format=custom` всей базы, копирует media в закрытый staging, фиксирует контрольные количества строк. Символические ссылки и специальные файлы отклоняются.
3. Проверяет, что lease не истекла, и снимает её в `finally`. Хеширование, зашифрованная загрузка и retention выполняются **после** возобновления записей.
4. Создаёт SHA-256 manifest дампа и всех файлов, выполняет настоящий `restic backup`, затем `forget --prune` с `BACKUP_KEEP_DAILY=7`, `BACKUP_KEEP_WEEKLY=4`, `BACKUP_KEEP_MONTHLY=6`. Это [правила retention restic](https://restic.readthedocs.io/en/stable/060_forget.html), значения настраиваются в env.
5. Атомарно пишет `last_success_unix`, `duration_seconds`, `last_error` в общий status volume и удаляет plaintext staging. Ошибки в status и CLI не содержат DSN, SQL или секретов. При SIGTERM/SIGINT выполняется снятие lease; при SIGKILL страховкой остаётся истечение lease.

Lease рассчитана на единственный API node. При длительности локального capture более 900 секунд backup отклоняется как потенциально несогласованный: нужны измерение объёмов и другой способ snapshot, а не принятие непроверенной копии. Во время backup не запускайте ручные SQL-записи или внешние процессы, обходящие API maintenance.

Для ежедневного запуска подготовлены `deploy/lms-backup.service/.timer`, для еженедельной проверки — `lms-restore-drill.service/.timer`. Они рассчитаны на `/opt/lms` и системный Docker. Просмотрите файлы, установите их в `/etc/systemd/system`, затем:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now lms-backup.timer lms-restore-drill.timer
```

Эти команды здесь не выполнялись. Проверяйте фактическое время следующего запуска и журнал unit; отсутствие успешного backup отражается в метриках и alert.

## Проверка восстановления

```sh
python3 scripts/production.py restore-drill
```

Drill реально расшифровывает snapshot restic, проверяет SHA-256 дампа и каждого media-файла, создаёт собственную случайную `lms_restore_*` базу, выполняет `pg_restore`, сравнивает количество организаций, пользователей, курсов, коллекций, файлов и попыток. Затем удаляет **только свою** scratch database и временные файлы. Рабочая база и media не изменяются. Успех записывает `last_restore_test_unix` в status. Механика восстановления restic описана в [официальном руководстве](https://restic.readthedocs.io/en/stable/050_restore.html).

Полное восстановление подготовлено только в новую базу и новый media-каталог:

```sh
python3 scripts/production.py restore --snapshot latest \
  --database lms_recovered_20261120 \
  --confirm restore:lms_recovered_20261120
```

Команда требует совпадающее подтверждение имени, отказывает существующей базе/каталогу, восстанавливает и проверяет данные, выводит имя новой базы и `/recovered-media/...` в отдельном volume. Рабочая база не удаляется и не перезаписывается. Продвижение восстановленной копии — отдельная операция: остановить приём записей, проверить полученную базу и media, применить grants к выбранной базе, обновить `POSTGRES_DB` и mapping media volume, проверить readiness и выборочные пользовательские истории, после этого открыть доступ. Частично неудачную новую копию не продвигайте; исходная база остаётся доступна. Live restore здесь не выполняется.

## Обновление и rollback

До обновления: успешный backup/restore drill, сохранённые image IDs старого релиза, просмотр SQL и совместимости старого кода с новой схемой. Соберите новый commit-tagged release, измените `RELEASE_TAG`, запустите `up`. Пока tools снимает backup, предыдущий API продолжает обслуживать чтение и приостанавливает записи только на capture; после зашифрованной загрузки новая lease закрывает записи на время миграции. Ошибка backup/SQL останавливает следующий шаг. Если прежний API недоступен на существующей базе, автоматическое обновление остановится: сначала восстановите управляемое состояние, не обходите проверку согласованности.

```sh
python3 scripts/production.py rollback-plan
```

Обратные миграции данных автоматически не запускаются. Для явно проверенной совместимости прежнего image с **текущей** схемой:

```sh
python3 scripts/production.py rollback-image --release OLD_COMMIT \
  --confirm compatible:OLD_COMMIT
```

Команда использует только уже имеющиеся images (`--pull never`), меняет API/web и проверяет readiness; база и media сохраняются. Если схема несовместима, исправление — roll forward или проверенное восстановление в новую базу/media. Сначала замените `OLD_COMMIT` реальным сохранённым commit tag.

## Наблюдение и CI

```sh
python3 scripts/production.py monitoring
```

Prometheus с Bearer scrape читает `lms_http_requests_total{method,route,status}`, histogram длительности, pool/DB probe, свободное место media, blocked jobs, возраст backup и незавершённый audit. Правила `deploy/alerts.yml`: API недоступен, высокий 5xx, p95 >1 s, DB недоступна/пул >90%, место <15%/<1 GiB, blocked jobs, backup старше 25 часов и незавершённый audit. Пороги — исходные для пилота; скорректируйте после измерений нагрузки.

Alertmanager держит локальный UI и отправляет только внутренний аутентифицированный webhook `/api/v1/internal/alerts` со стандартным телом `{status,alerts:[{status,labels,annotations,startsAt,endsAt,fingerprint}]}`. Внешние получатели, почта и 2FA не настроены. Для просмотра локальных UI используйте SSH tunnel, не публикуйте эти порты наружу.

`.github/workflows/ci.yml` выполняет Go formatting/vet/unit race, Vue types/build/PWA, Python safety tests и disposable Docker-сценарий PostgreSQL→миграции→bootstrap→проверка DB ролей→зашифрованный backup→scratch restore. Все его volumes имеют отдельный CI project и удаляются после проверки. `.github/workflows/release-package.yml` запускается вручную и собирает images с commit tag в скачиваемый artifact; registry push, SSH и автоматическое развёртывание отсутствуют.

Локально без запуска сервисов проверены Compose configuration, синтаксис Python и unit tests безопасности tools. Docker build, HTTPS и фактический restore drill должны иметь отдельный успешный протокол QA/приёмки; подготовленные workflow не равнозначны уже выполненной проверке.
