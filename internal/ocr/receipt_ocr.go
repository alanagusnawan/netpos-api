package ocr

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

type ReceiptItem struct {
	Name      string          `json:"name" example:"Kopi Susu 250ml"`
	Qty       int             `json:"qty" example:"2"`
	CostPrice decimal.Decimal `json:"cost_price" example:"15000"`
}

type ReceiptOCRResult struct {
	RawText     string          `json:"raw_text"`
	Items       []ReceiptItem   `json:"items"`
	TotalAmount decimal.Decimal `json:"total_amount"`
}

var linePriceRe = regexp.MustCompile(`^(.+?)\s+(?:(\d+)\s*[xX*]\s*)?(?:Rp\.?\s*)?([\d.,]+)\s*$`)

func ParseReceiptImage(imgBytes []byte) (*ReceiptOCRResult, error) {
	tmp, err := os.CreateTemp("", "receipt-*.png")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(imgBytes); err != nil {
		tmp.Close()
		return nil, err
	}
	tmp.Close()

	cmd := exec.Command("tesseract", tmpPath, "stdout", "-l", "eng")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("tesseract ocr failed: %w", err)
	}

	raw := string(out)
	res := &ReceiptOCRResult{
		RawText:     raw,
		Items:       []ReceiptItem{},
		TotalAmount: decimal.Zero,
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "total") || strings.Contains(lower, "tunai") || strings.Contains(lower, "kembali") {
			continue
		}
		m := linePriceRe.FindStringSubmatch(line)
		if len(m) != 4 {
			continue
		}
		name := strings.TrimSpace(m[1])
		qty := 1
		if m[2] != "" {
			if q, err := strconv.Atoi(m[2]); err == nil && q > 0 {
				qty = q
			}
		}
		priceStr := strings.ReplaceAll(strings.ReplaceAll(m[3], ".", ""), ",", "")
		price, err := decimal.NewFromString(priceStr)
		if err != nil || price.LessThanOrEqual(decimal.Zero) {
			continue
		}
		res.Items = append(res.Items, ReceiptItem{
			Name:      name,
			Qty:       qty,
			CostPrice: price,
		})
		res.TotalAmount = res.TotalAmount.Add(price.Mul(decimal.NewFromInt(int64(qty))))
	}

	return res, nil
}
