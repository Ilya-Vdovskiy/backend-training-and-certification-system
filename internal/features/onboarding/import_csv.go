package onboarding

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
	"golang.org/x/text/unicode/norm"
)

var csvHeader = []string{"Фамилия", "Имя", "Должность", "Подразделения", "Телефон", "Почта", "ТГ", "Ватсап", "ВК", "Дата найма"}

const requiredColumns = 4

type importRow struct {
	Line        int
	Subdivision string
	User        user.BulkRecord
}

func csvColumns(header []string) ([]int, bool) {
	indexes := make([]int, len(csvHeader))
	for i := range indexes {
		indexes[i] = -1
	}
	for column, name := range header {
		matched := false
		for i, known := range csvHeader {
			if strings.EqualFold(strings.TrimSpace(name), known) && indexes[i] == -1 {
				indexes[i] = column
				matched = true
				break
			}
		}
		if !matched {
			return nil, false
		}
	}
	for _, index := range indexes[:requiredColumns] {
		if index == -1 {
			return nil, false
		}
	}
	return indexes, true
}

func parseCSV(raw string) ([]importRow, []rowError) {
	if len(raw) > 512*1024 {
		return nil, []rowError{{0, "Файл должен быть не больше 512 КБ."}}
	}
	if !utf8.ValidString(raw) {
		return nil, []rowError{{0, "Сохраните CSV в кодировке UTF-8."}}
	}
	raw = strings.TrimPrefix(raw, "\ufeff")
	for _, delimiter := range []rune{';', ','} {
		reader := csv.NewReader(strings.NewReader(raw))
		reader.Comma = delimiter
		header, err := reader.Read()
		if err != nil {
			continue
		}
		if columns, ok := csvColumns(header); ok {
			return parseEmployees(reader, columns)
		}
	}
	return nil, []rowError{{1, "Проверьте заголовок CSV по шаблону."}}
}

func parseEmployees(reader *csv.Reader, columns []int) ([]importRow, []rowError) {
	rows := []importRow{}
	rowErrors := []rowError{}
	emails := map[string]bool{}
	for count := 0; ; count++ {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var invalid *csv.ParseError
		if errors.As(err, &invalid) {
			rowErrors = append(rowErrors, rowError{invalid.StartLine, "Неверный формат строки CSV."})
			if len(rowErrors) >= 50 {
				break
			}
			continue
		}
		if err != nil {
			return nil, []rowError{{0, "Не удалось прочитать CSV."}}
		}
		line, _ := reader.FieldPos(0)
		if count >= 500 {
			rowErrors = append(rowErrors, rowError{line, "Не более 500 сотрудников в одном файле."})
			break
		}
		data := make([]string, len(csvHeader))
		for i, column := range columns {
			if column >= 0 {
				data[i] = strings.TrimSpace(fields[column])
			}
		}
		empty := false
		for i, value := range data[:requiredColumns] {
			if value == "" {
				rowErrors = append(rowErrors, rowError{line, "Заполните столбец «" + csvHeader[i] + "»."})
				empty = true
			}
		}
		if empty {
			continue
		}
		date, ok := normalizeHireDate(data[9])
		if !ok {
			rowErrors = append(rowErrors, rowError{line, "Дата найма должна быть в формате ДД.ММ.ГГГГ или ГГГГ-ММ-ДД."})
			continue
		}
		v := user.BulkRecord{
			LastName: data[0], FirstName: data[1], Position: data[2], Login: loginBase(data[0], data[1]),
			PhoneNumber: optionalCSV(normalizePhone(data[4])), Email: strings.ToLower(data[5]),
			Telegram: optionalCSV(data[6]), Whatsapp: optionalCSV(data[7]), VK: optionalCSV(data[8]), HiredAt: optionalCSV(date),
		}
		if v.Email != "" && emails[v.Email] {
			rowErrors = append(rowErrors, rowError{line, "Почта повторяется в файле."})
		}
		if v.Email != "" {
			emails[v.Email] = true
		}
		rows = append(rows, importRow{Line: line, Subdivision: data[3], User: v})
	}
	if len(rows) == 0 && len(rowErrors) == 0 {
		rowErrors = append(rowErrors, rowError{2, "Добавьте хотя бы одного сотрудника."})
	}
	return rows, rowErrors
}

func optionalCSV(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func normalizeHireDate(value string) (string, bool) {
	if value == "" {
		return "", true
	}
	for _, layout := range []string{"02.01.2006", "2006-01-02", "2.1.2006"} {
		if date, err := time.Parse(layout, value); err == nil {
			return date.Format("2006-01-02"), true
		}
	}
	return "", false
}

func normalizePhone(value string) string {
	var digits strings.Builder
	explicit := strings.HasPrefix(value, "+")
	for _, r := range strings.TrimPrefix(value, "+") {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case unicode.IsSpace(r) || strings.ContainsRune("()-", r):
		default:
			return value
		}
	}
	number := digits.String()
	if number == "" {
		return value
	}
	if !explicit && len(number) == 11 && strings.HasPrefix(number, "8") {
		return "+7" + number[1:]
	}
	return "+" + number
}

var russianLatin = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh",
	'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ы': "y", 'э': "e", 'ю': "yu", 'я': "ya",
}

func loginBase(lastName, firstName string) string {
	latin := func(value string) string {
		var result strings.Builder
		for _, r := range strings.ToLower(norm.NFC.String(value)) {
			if letter, ok := russianLatin[r]; ok {
				result.WriteString(letter)
				continue
			}
			for _, ch := range norm.NFD.String(string(r)) {
				if ch >= 'a' && ch <= 'z' {
					result.WriteRune(ch)
				}
			}
		}
		return result.String()
	}
	last, first := latin(lastName), latin(firstName)
	if len(last) > 60 {
		last = last[:60]
	}
	if last != "" && first != "" {
		return last + "." + first[:1]
	}
	if len(last) >= 3 {
		return last
	}
	return "employee"
}
