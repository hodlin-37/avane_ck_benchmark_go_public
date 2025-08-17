package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

const (
	key_path         = "********.json" // Google Servis Hesabı JSON anahtar dosyası
	offset_file_path = "column_offset.json"
	spreadsheet_id   = "********" // Google Spreadsheet Sayfası ID'si
	scopes           = "https://www.googleapis.com/auth/spreadsheets"
	maxRetries       = 3 // 403 için maksimum retry sayısı
	userAgentURL     = "https://raw.githubusercontent.com/microlinkhq/top-user-agents/master/src/index.json"
)

type Offset struct {
	Offset int `json:"offset"`
}

type UpdateEntry struct {
	RowIndex    int
	ColumnIndex int
	Value       interface{}
}

func authorize() (*sheets.Service, error) {
	ctx := context.Background()
	cred_bytes, err := os.ReadFile(key_path)
	if err != nil {
		return nil, fmt.Errorf("kimlik dosyası okuma hatası: %v", err)
	}

	creds, err := google.CredentialsFromJSON(ctx, cred_bytes, scopes)
	if err != nil {
		return nil, fmt.Errorf("kimlik doğrulama hatası: %v", err)
	}

	srv, err := sheets.NewService(ctx, option.WithCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("servis oluşturma hatası: %v", err)
	}
	return srv, nil
}

func get_sheet_values(srv *sheets.Service) ([][]interface{}, error) {
	resp, err := srv.Spreadsheets.Values.Get(spreadsheet_id, "Benchmark Yemeksepeti!D2:F").Do()
	if err != nil {
		return nil, fmt.Errorf("veri alma hatası: %v", err)
	}
	return resp.Values, nil
}

func batch_update_sheet_values(srv *sheets.Service, updates []UpdateEntry) error {
	if len(updates) == 0 {
		return nil
	}

	var valueRanges []*sheets.ValueRange
	for _, update := range updates {
		ds_column_index := 9
		range_name := fmt.Sprintf("'Benchmark Yemeksepeti'!%s%d", column_to_letter(ds_column_index+update.ColumnIndex), update.RowIndex+2)
		fmt.Printf("Preparing update for range: %s with value: %v\n", range_name, update.Value)
		valueRanges = append(valueRanges, &sheets.ValueRange{
			Range:  range_name,
			Values: [][]interface{}{{update.Value}},
		})
	}

	batchUpdateRequest := &sheets.BatchUpdateValuesRequest{
		ValueInputOption: "RAW",
		Data:             valueRanges,
	}

	_, err := srv.Spreadsheets.Values.BatchUpdate(spreadsheet_id, batchUpdateRequest).Do()
	if err != nil {
		return fmt.Errorf("toplu güncelleme hatası: %v", err)
	}
	return nil
}

func column_to_letter(column int) string {
	letter := ""
	for column > 0 {
		temp := (column - 1) % 26
		letter = string(rune('A'+temp)) + letter
		column = (column - temp) / 26
	}
	return letter
}

func read_column_offset() int {
	data, err := os.ReadFile(offset_file_path)
	if err != nil {
		log.Printf("Could not read offset file: %v", err)
		return 0
	}
	var offset Offset
	if err := json.Unmarshal(data, &offset); err != nil {
		log.Printf("Offset parse hatası: %v", err)
		return 0
	}
	return offset.Offset
}

func write_column_offset(offset int) error {
	data := Offset{Offset: offset}
	json_data, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("JSON marshal hatası: %v", err)
	}
	return os.WriteFile(offset_file_path, json_data, 0644)
}

type VendorResponse struct {
	Data struct {
		Menus []struct {
			MenuCategories []struct {
				Products []struct {
					Name              string `json:"name"`
					ProductVariations []struct {
						Price float64 `json:"price"`
					} `json:"product_variations"`
				} `json:"products"`
			} `json:"menu_categories"`
		} `json:"menus"`
	} `json:"data"`
}

func get_perseus_headers() perseus_headers {
	perseus_client_id, perseus_session_id, dps_session_id := Get_yemeksepeti_perseus()
	return perseus_headers{Perseus_client_id: perseus_client_id, Perseus_session_id: perseus_session_id, Dps_session_id: dps_session_id}
}

type perseus_headers struct {
	Perseus_client_id  string `json:"perseusClientId"`
	Perseus_session_id string `json:"perseusSessionId"`
	Dps_session_id     string `json:"dpsSessionId"`
}

// Sabit header'lar (User-Agent kaldırıldı)
var fixedHeaders = map[string]string{
	"Api-Version":        "7",
	"Authorization":      "",
	"x-fp-api-key":       "volo",
	"User-Logged-In":     "false",
	"dps-session-id":     get_perseus_headers().Dps_session_id,
	"perseus-client-id":  get_perseus_headers().Perseus_client_id,
	"perseus-session-id": get_perseus_headers().Perseus_session_id,
}

// Rastgele seçilecek header'lar
var optionalHeaders = map[string]string{
	"Accept":                    "application/json, text/plain, */*",
	"accept-encoding":           "gzip, deflate, br, zstd",
	"accept-language":           "tr-TR,tr;q=0.8,en-US;q=0.5,en;q=0.3",
	"origin":                    "https://www.yemeksepeti.com",
	"priority":                  "u=1, i",
	"referer":                   "https://www.yemeksepeti.com/",
	"host":                      "tr.fd-api.com",
	"Pragma":                    "no-cache",
	"Cache-Control":             "no-cache",
	"sec-fetch-dest":            "empty",
	"sec-fetch-mode":            "cors",
	"sec-fetch-site":            "cross-site",
	"sec-gpc":                   "1",
	"x-pd-language-id":          "2",
	"Connection":                "keep-alive",
	"DNT":                       "1",
	"Upgrade-Insecure-Requests": "1",
	"X-Requested-With":          "XMLHttpRequest",
}

// User-Agent listesini GitHub'dan çeken fonksiyon
func fetchUserAgents() ([]string, error) {
	resp, err := http.Get(userAgentURL)
	if err != nil {
		return nil, fmt.Errorf("User-Agent listesi çekilemedi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("User-Agent listesi çekilemedi, durum kodu: %d", resp.StatusCode)
	}

	var userAgents []string
	err = json.NewDecoder(resp.Body).Decode(&userAgents)
	if err != nil {
		return nil, fmt.Errorf("User-Agent JSON parse hatası: %v", err)
	}

	return userAgents, nil
}

func setRandomHeaders(req *http.Request, userAgents []string, r *rand.Rand) {
	// Sabit header'ları ekle
	for key, value := range fixedHeaders {
		req.Header.Set(key, value)
	}

	// Rastgele bir User-Agent ekle
	if len(userAgents) > 0 {
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36")
	} else {
		// Varsayılan User-Agent (yedek)
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36")
	}

	// Opsiyonel header'lardan rastgele 7 tane seç
	keys := make([]string, 0, len(optionalHeaders))
	for key := range optionalHeaders {
		keys = append(keys, key)
	}

	// Rastgele karıştır
	r.Shuffle(len(keys), func(i, j int) {
		keys[i], keys[j] = keys[j], keys[i]
	})

	// İlk 7'sini ekle
	for i := 0; i < 7 && i < len(keys); i++ {
		req.Header.Set(keys[i], optionalHeaders[keys[i]])
	}
}

func fetchVendorData(client *http.Client, url string, rowIndex int, userAgents []string, r *rand.Rand) (*VendorResponse, error) {
	for attempt := 0; attempt < maxRetries; attempt++ {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("request oluşturma hatası: %v", err)
		}

		// Rastgele header'ları ve User-Agent'ı ekle
		setRandomHeaders(req, userAgents, r)

		delay := time.Duration(r.Intn(2500)+2500) * time.Millisecond // 1-3 saniye arası rastgele
		time.Sleep(delay)

		resp, err := client.Do(req)
		if err != nil {
			log.Printf("Error fetching data for row %d (attempt %d): %v", rowIndex+2, attempt+1, err)
			continue
		}
		defer resp.Body.Close()

		// 403 kontrolü
		if resp.StatusCode == http.StatusForbidden {
			log.Printf("Row %d - 403 Forbidden alındı (attempt %d), header'lar karıştırılıp tekrar deneniyor", rowIndex+2, attempt+1)
			continue
		}

		// Başarılı yanıt kontrolü (örneğin 200 OK)
		if resp.StatusCode != http.StatusOK {
			log.Printf("Row %d - Beklenmeyen durum kodu: %d", rowIndex+2, resp.StatusCode)
			continue
		}

		var body []byte
		if resp.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(resp.Body)
			if err != nil {
				log.Printf("Gzip açma hatası (row %d): %v", rowIndex+2, err)
				continue
			}
			defer gz.Close()
			body, err = io.ReadAll(gz)
			if err != nil {
				log.Printf("Gzip okuma hatası (row %d): %v", rowIndex+2, err)
				continue
			}
		} else {
			body, err = io.ReadAll(resp.Body)
			if err != nil {
				log.Printf("Response okuma hatası (row %d): %v", rowIndex+2, err)
				continue
			}
		}

		var content VendorResponse
		if err := json.Unmarshal(body, &content); err != nil {
			log.Printf("Row %d - JSON parse hatası: %v", rowIndex+2, err)
			continue
		}

		return &content, nil
	}

	return nil, fmt.Errorf("row %d - %d deneme sonrası başarılı yanıt alınamadı", rowIndex+2, maxRetries)
}

func tr_ys_benchmark_automation() error {
	srv, err := authorize()
	if err != nil {
		return err
	}

	rows, err := get_sheet_values(srv)
	if err != nil {
		return err
	}

	// User-Agent listesini çek
	userAgents, err := fetchUserAgents()
	if err != nil {
		log.Printf("User-Agent listesi alınamadı, varsayılan kullanılacak: %v", err)
		userAgents = []string{} // Boş liste, varsayılan User-Agent kullanılacak
	}

	client := &http.Client{}
	column_offset := read_column_offset()

	var prevURL string
	var prevContent *VendorResponse
	productMap := make(map[string]float64)
	var updates []UpdateEntry

	// Yerel bir rand nesnesi oluştur
	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	for row_index, row := range rows {
		taslak_url, ok := row[0].(string)
		if !ok || taslak_url == "" {
			break
		}
		item_name, ok := row[2].(string)
		if !ok {
			continue
		}

		if taslak_url == "Gel Otur" {
			continue
		}

		vendor_id, _ := split_url(taslak_url)
		url := fmt.Sprintf(
			"https://tr.fd-api.com/api/v5/vendors/%s?include=menus,bundles,multiple_discounts,payment_types&language_id=2&opening_type=delivery&basket_currency=TRY",
			vendor_id,
		)

		if url != prevURL {
			// Önceki URL için birikmiş güncellemeleri yaz
			if len(updates) > 0 {
				if err := batch_update_sheet_values(srv, updates); err != nil {
					log.Printf("Toplu güncelleme hatası: %v", err)
				}
				updates = nil
			}

			// Yeni URL için veri çek
			prevContent, err = fetchVendorData(client, url, row_index, userAgents, r)
			if err != nil {
				log.Printf("Veri çekme hatası: %v", err)
				continue
			}

			// Ürünleri map'e kaydet
			productMap = make(map[string]float64)
			for _, menu := range prevContent.Data.Menus {
				for _, category := range menu.MenuCategories {
					for _, product := range category.Products {
						if len(product.ProductVariations) > 0 {
							productMap[product.Name] = product.ProductVariations[0].Price
						}
					}
				}
			}

			prevURL = url
		}

		// Fiyatı map üzerinden ara ve güncellemeyi biriktir
		price, found := productMap[item_name]
		if !found {
			price = 0.0
		}

		value := interface{}("Fiyat Bulunamadı!")
		if price != 0.0 {
			value = price
		}

		updates = append(updates, UpdateEntry{
			RowIndex:    row_index,
			ColumnIndex: column_offset,
			Value:       value,
		})
	}

	// Döngü sonunda kalan güncellemeleri yaz
	if len(updates) > 0 {
		if err := batch_update_sheet_values(srv, updates); err != nil {
			return fmt.Errorf("son toplu güncelleme hatası: %v", err)
		}
	}

	column_offset += 2
	if err := write_column_offset(column_offset); err != nil {
		return fmt.Errorf("offset yazma hatası: %v", err)
	}

	return nil
}

func split_url(url string) (string, []string) {
	parts := strings.Split(url, "/")
	re := regexp.MustCompile(`restaurant/([^/]+)`)
	matches := re.FindStringSubmatch(url)

	if len(matches) > 1 {
		return matches[1], nil
	}
	return "", parts
}

func main() {
	if err := tr_ys_benchmark_automation(); err != nil {
		log.Fatalf("Otomasyon hatası: %v", err)
	}
}
