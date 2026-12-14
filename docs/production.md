# Один VPS: подготовка и эксплуатация

В репозитории подготовлен контейнерный запуск с HTTPS, отдельными ролями PostgreSQL, зашифрованным резервированием и проверкой восстановления. Эти файлы сами по себе ничего не развёртывают. Рабочий VPS, DNS, сертификат, внешний репозиторий резервирования и фактическая приёмка проверяются перед пилотом.

## Состав

`Dockerfile` собирает API и одноразовый `bootstrap` на Go 1.26.11. API работает как UID/GID 10001. Web собирается с Node 22.23.5, production nginx работает без root на внутреннем 8080. Сборочные и инфраструктурные образы закреплены по digest. В `deploy/compose.production.yaml`:

- PostgreSQL 18.7 хранит данные в отдельном volume и работает как 999:999 во внутренней сети. Отдельный migration job завершается до запуска API.
- Caddy принимает только 80/443 и выдаёт HTTPS для `LMS_DOMAIN`; `/api/*` направляет в API, остальные запросы — в web. `/api/v1/internal` и весь его подкаталог закрыты на шлюзе.
- База, API и web не публикуют порты. Caddy admin API отключён. Prometheus и Alertmanager включаются отдельным профилем, их UI слушают только `127.0.0.1:9090/9093`.
- У процессов файловая система read-only, убраны capabilities, включены `no-new-privileges`, healthchecks и ротация JSON-логов 5 × 10 MiB. Permissions job проверяет наличие всех volumes и подготавливает права их корней. У API отдельные тома для media, временных ZIP и read-only статуса backup.
- API получает `APP_ENV=production`, `AUTH_COOKIE_SECURE=true`, ровно `https://LMS_DOMAIN` в `CORS_ORIGINS`, JSON-логи в stdout и доверяет `X-Real-IP` только адресу Caddy. Если отдельным проектам на одном хосте нужны непересекающиеся сети, задайте ему свои `FRONTEND_SUBNET` и `CADDY_FRONTEND_IP`.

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

Программы обучения и общая аналитика доступны при стандартной сборке. Область данных определяется ролью и подразделениями пользователя.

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

В API используются `POSTGRES_PASSWORD_FILE`, `AUTH_TOKEN_KEY_FILE`, `METRICS_TOKEN_FILE`, `OPERATIONS_TOKEN_FILE`. Одновременное значение `NAME` и `NAME_FILE` запрещено. Секретный файл имеет размер до 16 KiB. Общий статус backup читается из `/var/lib/lms-status/backup-status.json`.

Начальные пределы CPU/RAM и удержания Prometheus заданы в `deploy/.env.example`. Согласуйте их по суммарной нагрузке узла, включая backup и restore. На VPS отдельно оцените диск для БД, media, staging, exports и локального restic. Имя Docker-тома не резервирует ему место. Для раздельных бюджетов используйте отдельные разделы или дисковые квоты поддерживаемого volume driver. Проверяйте свободное место перед обновлением и пробное заполнение на стенде.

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

На внешнем адресе проверьте сертификат, перенаправление HTTP на HTTPS и ответы `204` у `/api/v1/healthz` и `/api/v1/readyz`. Запрос к `/api/v1/internal/metrics` через public домен возвращает `404`. Проверьте вход с Secure/HttpOnly cookie, загрузку и выдачу защищённого файла, PWA и поведение после перезапуска контейнеров.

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
2. Оценивает свободное место для capture и резерва `BACKUP_FREE_RESERVE_BYTES`. Через read-only `lms_backup` делает `pg_dump --format=custom` всей базы, копирует media в закрытый staging и фиксирует контрольные количества строк. Символические ссылки и специальные файлы отклоняются.
3. Проверяет, что lease не истекла, и снимает её в `finally`. Хеширование, зашифрованная загрузка и retention выполняются **после** возобновления записей.
4. Создаёт SHA-256 manifest дампа и всех файлов, выполняет настоящий `restic backup`, затем `forget --prune` с `BACKUP_KEEP_DAILY=7`, `BACKUP_KEEP_WEEKLY=4`, `BACKUP_KEEP_MONTHLY=6`. Это [правила retention restic](https://restic.readthedocs.io/en/stable/060_forget.html), значения настраиваются в env.
5. Атомарно пишет `last_capture_unix`, `last_success_unix`, `duration_seconds`, `last_error` в общий status volume и удаляет plaintext staging. Время restic snapshot совпадает со временем начала захвата БД. Ошибки в status и CLI не содержат DSN, SQL или секретов. При SIGTERM/SIGINT выполняется снятие lease. При SIGKILL страховкой остаётся истечение lease.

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

Drill расшифровывает snapshot restic, проверяет SHA-256 дампа и каждого media-файла, создаёт собственную случайную `lms_restore_*` базу и выполняет `pg_restore`. По manifest сверяются количества строк, в новых копиях включая сессии, назначения, прогресс и версии. Каждая запись с локальным `storage_key` сопоставляется с файлом и сохранённым размером. Затем drill удаляет свою scratch database и временные файлы. Успех записывает `last_restore_test_unix` и `restore_duration_seconds` в status. Механика восстановления restic описана в [официальном руководстве](https://restic.readthedocs.io/en/stable/050_restore.html).

Полное восстановление подготовлено только в новую базу и новый media-каталог:

```sh
python3 scripts/production.py restore --snapshot latest \
  --database lms_recovered_20261120 \
  --confirm restore:lms_recovered_20261120
```

Команда требует совпадающее подтверждение имени, отказывает существующей базе или каталогу, проверяет данные и включает runtime/backup grants для новой базы. Она выводит имя новой базы и `/recovered-media/...` в отдельном volume. Для приёмки запустите отдельный API с новым `POSTGRES_DB` и смонтируйте соответствующий подкаталог `recovered_media` в `/var/lib/lms/media`. Подтвердите readiness, вход, историю завершённого курса и выдачу защищённого файла. Запишите интервал до предыдущей принятой записи и время от начала восстановления до рабочей проверки API. Для продвижения копии остановите приём записей, сверяйте результаты и переключайте доступ только после приёмки.

## Обновление и rollback

До обновления выполните backup/restore drill, сохраните image IDs старого релиза и проверьте совместимость прежнего API с новой схемой на стенде с восстановленной синтетической копией. Для пакета из CI проверьте `sha256sum -c lms-release-images.tar.gz.sha256`, загрузите образы и сопоставьте IDs с `lms-release-manifest.json`. Измените `RELEASE_TAG` и запустите `up`. Пока tools снимает backup, предыдущий API обслуживает чтение и приостанавливает записи на capture. После зашифрованной загрузки новая lease закрывает записи на время миграции. Ошибка backup или SQL останавливает следующий шаг. Если прежний API недоступен на существующей базе, сначала восстановите управляемое состояние.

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

Alertmanager отправляет внутренний аутентифицированный webhook `/api/v1/internal/alerts`. Доступ к локальным UI можно проверить через `http://127.0.0.1:9090/-/ready` и `http://127.0.0.1:9093/-/ready` на VPS. Для просмотра с рабочего места используйте SSH tunnel к loopback-портам.

На отдельном узле запланируйте `deploy/external_check.py` каждые пять минут. Ему нужны Python 3, restic, доступ к offsite S3/SFTP только на чтение и файл `RESTIC_PASSWORD_FILE`. Для SFTP проверьте host key и настройте ключ мониторинга для alias из `RESTIC_REPOSITORY`. Предоставьте эти параметры через секреты мониторинга. Подключите результат ненулевого exit code к каналу дежурного за пределами VPS.

```sh
python3 deploy/external_check.py \
  --readiness-url https://training.example.com/api/v1/readyz \
  --backup-host lms-vps --max-age-seconds 90000
```

Чек проверяет HTTPS/readiness и возраст последней копии с указанным `BACKUP_HOST`, возвращает JSON и ненулевой exit code при отказе. Для приёмки назначьте владельца мониторинга и проведите два сценария на отдельном стенде: отключите API и укажите отсутствующий backup host. Сверьте доставку обеих тревог дежурному и время реакции. После успешного restore из фактической offsite-копии сохраните протокол.

`.github/workflows/ci.yml` проверяет Go, Vue, Python и проходит изолированный Docker-сценарий с HTTPS, Caddy, PWA, зашифрованным backup и восстановленным API. `.github/workflows/release-package.yml` собирает образы с commit tag, manifest и контрольные суммы в скачиваемый артефакт. Приёмка на рабочем VPS включает публичный сертификат, независимую копию и проверенный откат выбранного артефакта.
