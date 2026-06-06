package normalize

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"
)

type BICMap map[int]string

func LoadBICMap(path string) (BICMap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.Comma = ','
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read bic map: %w", err)
	}
	m := make(BICMap)
	for i, row := range records {
		if i == 0 || len(row) < 2 {
			continue
		}
		code := Int(strings.TrimSpace(row[0]))
		bic := strings.TrimSpace(row[1])
		if code > 0 && bic != "" {
			m[code] = bic
		}
	}
	return m, nil
}

func (m BICMap) Lookup(banco int) string {
	if bic, ok := m[banco]; ok {
		return bic
	}
	return ""
}
