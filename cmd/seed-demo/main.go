// seed-demo creates an isolated fixture for manual testing against the local DB.
// It is deliberately separate from bootstrap, migrations and API startup.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	core_pgx_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool/pgx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const credentialsPath = "out/demo-accounts.md"

type organization struct {
	slug, name, venueType, city, street string
	departments                         []string
}

var organizations = []organization{
	{
		"sever", "Север · демо", "coworking", "Москва", "Тестовая",
		[]string{"Ресепшен", "Клиентский сервис", "Эксплуатация"},
	},
	{
		"pulse", "Пульс · демо", "club", "Санкт-Петербург", "Примерная",
		[]string{"Входная группа", "Бар", "События", "Безопасность"},
	},
	{
		"kontur", "Контур · демо", "other", "Казань", "Учебная",
		[]string{"Ресепшен", "Кафе", "Выставки", "Мастерские", "События", "Эксплуатация"},
	},
}

type account struct {
	id, organizationID, subdivisionID                  uuid.UUID
	organization, role, firstName, lastName, position  string
	login, password, hash, status, phone, telegram, vk string
	hiredAt                                            time.Time
	subdivisionIDs                                     []uuid.UUID
	subdivisionNames                                   []string
}

func fixtureID(key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("training-system/demo/v1/"+key))
}

func organizationID(org organization) uuid.UUID { return fixtureID(org.slug) }
func subdivisionID(org organization, index int) uuid.UUID {
	return fixtureID(fmt.Sprintf("%s/subdivision/%d", org.slug, index+1))
}

func employeeCount(orgIndex, subdivisionIndex int) int {
	return 10 + (orgIndex*3+subdivisionIndex*2)%11
}

func buildAccounts() []account {
	firstNames := []string{"Александр", "Анна", "Михаил", "Мария", "Дмитрий", "Елена", "Артём", "Ольга", "Сергей", "Наталья"}
	lastNames := []string{"Соколов", "Морозова", "Волков", "Лебедева", "Орлов", "Кузнецова", "Мельников", "Зайцева", "Попов", "Смирнова"}
	accounts := []account{}
	for orgIndex, org := range organizations {
		add := func(key, role, firstName, lastName, position string, departments []int, status string) {
			login := org.slug + "." + key
			a := account{
				id: fixtureID(login), organizationID: organizationID(org),
				subdivisionID: subdivisionID(org, departments[0]), organization: org.name,
				role: role, firstName: firstName, lastName: lastName, position: position,
				login: login, status: status, phone: fmt.Sprintf("+700%08d", len(accounts)+1),
				telegram: "@demo_" + strings.ReplaceAll(login, ".", "_"), vk: "Демо: " + login,
				hiredAt: time.Date(2024, time.Month(orgIndex+1), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, len(accounts)%180),
			}
			for _, department := range departments {
				a.subdivisionIDs = append(a.subdivisionIDs, subdivisionID(org, department))
				a.subdivisionNames = append(a.subdivisionNames, org.departments[department])
			}
			accounts = append(accounts, a)
		}
		add("owner", "owner", []string{"Илья", "Виктория", "Павел"}[orgIndex], []string{"Новиков", "Крылова", "Белов"}[orgIndex], "Руководитель", []int{0}, "active")
		add("admin1", "admin", "Алексей", "Тестов", "Администратор", []int{0}, "active")
		add("admin2", "admin", "Марина", "Примерова", "Администратор", []int{1}, "active")
		multiple := []int{}
		for index := 1; index < len(org.departments); index++ {
			multiple = append(multiple, index)
		}
		add("admin3", "admin", "Никита", "Демин", "Старший администратор", multiple, "active")
		for department := range org.departments {
			for index := 0; index < employeeCount(orgIndex, department); index++ {
				person := (index + department*3 + orgIndex) % len(firstNames)
				status := "active"
				switch index % 10 {
				case 7, 8:
					status = "training"
				case 9:
					status = "vacation"
				}
				position := []string{"Специалист", "Координатор", "Старший специалист", "Ассистент"}[index%4]
				add(fmt.Sprintf("d%02d.e%02d", department+1, index+1), "employee", firstNames[person], lastNames[person], position, []int{department}, status)
			}
		}
	}
	return accounts
}

// Each account has a distinct random password and salted bcrypt hash. Bound
// concurrency so preparing a full fixture does not spawn hundreds of verifiers.
func preparePasswords(ctx context.Context, accounts []account) error {
	jobs := make(chan int)
	errors := make(chan error, 4)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for index := range jobs {
				if err := ctx.Err(); err != nil {
					errors <- err
					return
				}
				var random [12]byte
				if _, err := rand.Read(random[:]); err != nil {
					errors <- fmt.Errorf("generate demo password: %w", err)
					return
				}
				password := base64.RawURLEncoding.EncodeToString(random[:])
				hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
				if err != nil {
					errors <- fmt.Errorf("hash demo password: %w", err)
					return
				}
				accounts[index].password, accounts[index].hash = password, string(hash)
			}
		})
	}
	sendErr := func() error {
		defer close(jobs)
		for index := range accounts {
			select {
			case jobs <- index:
			case err := <-errors:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	}()
	workers.Wait()
	if sendErr != nil {
		return sendErr
	}
	select {
	case err := <-errors:
		return err
	default:
		return nil
	}
}

func writeCredentials(accounts []account) error {
	if err := os.MkdirAll("out", 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(credentialsPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create credentials report (existing reports are preserved): %w", err)
	}
	var report strings.Builder
	report.WriteString("# Тестовые учётные записи\n\nТолько для локального тестирования. Пароли сгенерированы при заполнении БД; в базе хранятся только bcrypt-хеши.\n\n")
	for _, employees := range []bool{false, true} {
		if employees {
			report.WriteString("## Сотрудники\n\nЭти учётные записи предназначены для кабинета сотрудника и не дают доступа в админку.\n\n")
		} else {
			report.WriteString("## Руководители и администраторы\n\n")
		}
		report.WriteString("| Организация | Роль | Подразделения | Логин | Пароль |\n|---|---|---|---|---|\n")
		for _, a := range accounts {
			if (a.role == "employee") != employees {
				continue
			}
			scope := strings.Join(a.subdivisionNames, ", ")
			role := map[string]string{"owner": "Руководитель", "admin": "Администратор", "employee": "Сотрудник"}[a.role]
			if a.role == "owner" {
				scope = "Вся организация"
			}
			fmt.Fprintf(&report, "| %s | %s | %s | `%s` | `%s` |\n", a.organization, role, scope, a.login, a.password)
		}
		report.WriteString("\n")
	}
	if _, err = file.WriteString(report.String()); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(credentialsPath)
	}
	return err
}

func insertAccounts(ctx context.Context, tx pgx.Tx, accounts []account) error {
	for _, a := range accounts {
		var email *string
		if a.role != "employee" {
			address := a.login + "@demo.example.test"
			email = &address
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.users
			(id,organization_id,subdivision_id,first_name,last_name,role,status,position,email,phone_number,hired_at,telegram,whatsapp,vk)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$10,$13)`,
			a.id, a.organizationID, a.subdivisionID, a.firstName, a.lastName, a.role, a.status,
			a.position, email, a.phone, a.hiredAt, a.telegram, a.vk); err != nil {
			return fmt.Errorf("create demo user %s: %w", a.login, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash) VALUES($1,$2,$3)`, a.id, a.login, a.hash); err != nil {
			return fmt.Errorf("create demo credentials %s: %w", a.login, err)
		}
		if a.role == "admin" {
			for _, id := range a.subdivisionIDs {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.admin_subdivisions(organization_id,user_id,subdivision_id) VALUES($1,$2,$3)`, a.organizationID, a.id, id); err != nil {
					return fmt.Errorf("grant demo subdivision: %w", err)
				}
			}
		}
	}
	return nil
}

func run(ctx context.Context) error {
	config, err := core_pgx_pool.NewConfig()
	if err != nil {
		return err
	}
	if ip := net.ParseIP(config.Host); config.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("demo seeding requires a local database host")
	}
	pool, err := core_pgx_pool.NewPool(ctx, config)
	if err != nil {
		return err
	}
	defer pool.Close()
	tx, err := pool.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), config.Timeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1782638125)`); err != nil {
		return err
	}
	ids := []uuid.UUID{}
	for _, org := range organizations {
		ids = append(ids, organizationID(org))
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM lmsapp.organizations WHERE id=ANY($1::uuid[])`, ids).Scan(&existing); err != nil {
		return err
	}
	if existing == len(organizations) {
		fmt.Printf("Demo organizations already exist. Accounts and passwords are unchanged. Original credentials: %s\n", credentialsPath)
		return nil
	}
	if existing != 0 {
		return fmt.Errorf("partial demo dataset already exists; refusing to overwrite test changes")
	}
	if _, err := os.Lstat(credentialsPath); err == nil || !os.IsNotExist(err) {
		return fmt.Errorf("credentials report %s already exists or cannot be checked; preserve or move it before seeding a new DB", credentialsPath)
	}
	accounts := buildAccounts()
	fmt.Printf("Preparing %d demo accounts with individual password hashes…\n", len(accounts))
	if err := preparePasswords(ctx, accounts); err != nil {
		return err
	}
	for _, org := range organizations {
		if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.organizations(id,name,email,city,street,house_number,venue_type) VALUES($1,$2,$3,$4,$5,'1',$6)`,
			organizationID(org), org.name, org.slug+"@demo.example.test", org.city, org.street, org.venueType); err != nil {
			return fmt.Errorf("create demo organization: %w", err)
		}
		for index, name := range org.departments {
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.subdivisions(id,organization_id,name,description) VALUES($1,$2,$3,'Тестовое подразделение для проверки админ-панели')`, subdivisionID(org, index), organizationID(org), name); err != nil {
				return fmt.Errorf("create demo subdivision: %w", err)
			}
		}
	}
	if err := insertAccounts(ctx, tx, accounts); err != nil {
		return err
	}
	// Save passwords before committing so a disk error cannot leave accounts
	// without recoverable credentials. Keep the report if commit outcome is unknown.
	if err := writeCredentials(accounts); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit demo data (credentials report retained): %w", err)
	}
	fmt.Printf("Created 3 demo organizations, 13 subdivisions, 193 employees, 3 owners and 9 administrators.\nCredentials: %s\n", credentialsPath)
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	ctx, timeout := context.WithTimeout(ctx, 5*time.Minute)
	defer timeout()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
