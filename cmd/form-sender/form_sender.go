package formsender

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"math/rand"
	"time"

	"github.com/parser-app/pkg/types"
	"github.com/playwright-community/playwright-go"
)

// ConfigWithMeta - структура config.json с URL
type ConfigWithMeta struct {
	URL       string           `json:"url"`
	Title     string           `json:"title"`
	Questions []types.Question `json:"questions"`
}

func loadUserPreferences(filename string) (*types.UserPreferences, error) {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	var prefs types.UserPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil, err
	}
	return &prefs, nil
}

// weightedChoice выбирает индекс согласно весам вероятностей
func weightedChoice(probabilities []float64) int {
	r := rand.Float64()
	cumulative := 0.0
	for i, p := range probabilities {
		cumulative += p
		if r < cumulative {
			return i
		}
	}
	return len(probabilities) - 1
}

// independentChoices выбирает несколько индексов независимо
func independentChoices(probabilities []float64) []int {
	var result []int
	for i, p := range probabilities {
		if rand.Float64() < p {
			result = append(result, i)
		}
	}
	return result
}

func generateAnswers(questions []types.Question, prefs *types.UserPreferences) []interface{} {
	answers := make([]interface{}, len(questions))
	for i, q := range questions {
		if i >= len(prefs.Preferences) {
			log.Printf("Предупреждение: нет предпочтений для вопроса %d", i)
			break
		}
		pref := prefs.Preferences[i]

		switch q.Type {
		case "radio":
			answers[i] = weightedChoice(pref.Probabilities)
		case "checkbox":
			choices := independentChoices(pref.Probabilities)
			if len(choices) == 0 {
				choices = []int{weightedChoice(pref.Probabilities)}
			}
			answers[i] = choices
		case "scale":
			answers[i] = weightedChoice(pref.Probabilities)
		}
	}
	return answers
}

func clickElementByPath(page playwright.Page, path []int) error {
	_, err := page.Evaluate(`(path) => {
		let node = document;
		for (let i = 0; i < path.length; i++) {
			const idx = path[i];
			let child = node.firstChild;
			let elementCount = 0;
			let found = false;
			while (child) {
				if (child.nodeType === 1) {
					if (elementCount === idx) {
						node = child;
						found = true;
						break;
					}
					elementCount++;
				}
				child = child.nextSibling;
			}
			if (!found) {
				console.error('Element not found at path index', i, 'idx', idx);
				return false;
			}
		}
		node.click();
		return true;
	}`, path)
	return err
}

func submitForm(page playwright.Page, config ConfigWithMeta, prefs *types.UserPreferences) error {
	answers := generateAnswers(config.Questions, prefs)

	for i, q := range config.Questions {
		switch q.Type {
		case "radio":
			choiceIdx := answers[i].(int)
			id := q.Options[choiceIdx][0]

			if _, err := page.WaitForSelector("#" + id); err != nil {
				log.Printf("Предупреждение: элемент #%s не найден для вопроса %d", id, i)
				continue
			}
			if err := page.Click("#" + id); err != nil {
				log.Printf("Ошибка клика по #%s: %v", id, err)
			}

		case "checkbox":
			choices := answers[i].([]int)
			for _, idx := range choices {
				id := q.Options[idx][0]
				if _, err := page.WaitForSelector("#" + id); err != nil {
					log.Printf("Предупреждение: элемент #%s не найден", id)
					continue
				}
				if err := page.Click("#" + id); err != nil {
					log.Printf("Ошибка клика по #%s: %v", id, err)
				}
			}

		case "scale":
			value := answers[i].(int) + 1

			var targetSelector []int
			for _, mo := range q.MatrixOptions {
				if mo.Title == fmt.Sprintf("%d", value) {
					targetSelector = mo.Selector
					break
				}
			}
			if targetSelector == nil {
				log.Printf("Не найден selector для значения %d в вопросе %d", value, i)
				continue
			}

			if err := clickElementByPath(page, targetSelector); err != nil {
				log.Printf("Ошибка клика по пути (вопрос %d): %v", i, err)
			}
		}
	}

	return nil
}

// RunWithProgress запускает отправку форм с прогрессом
// progressFn вызывается для обновления статуса
func RunWithProgress(config ConfigWithMeta, prefs *types.UserPreferences, progressFn func(string)) (int, int) {
	rand.Seed(time.Now().UnixNano())

	log.Printf("Загружено предпочтений: %d, количество отправок: %d", len(prefs.Preferences), prefs.NumSubmissions)
	log.Printf("URL формы: %s", config.URL)

	pw, err := playwright.Run()
	if err != nil {
		log.Printf("Не удалось запустить Playwright: %v", err)
		return 0, prefs.NumSubmissions
	}
	defer pw.Stop()

	type result struct {
		num     int
		success bool
	}
	results := make(chan result, prefs.NumSubmissions)

	for i := 0; i < prefs.NumSubmissions; i++ {
		go func(num int) {
			progressFn(fmt.Sprintf("=== Отправка %d/%d ===", num+1, prefs.NumSubmissions))

			browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
				Headless: playwright.Bool(false),
			})
			if err != nil {
				log.Printf("Не удалось запустить браузер: %v", err)
				results <- result{num, false}
				return
			}

			page, err := browser.NewPage(playwright.BrowserNewPageOptions{
				Viewport: &playwright.Size{
					Width:  400,
					Height: 300,
				},
			})
			if err != nil {
				log.Printf("Не удалось создать страницу: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn(fmt.Sprintf("Загрузка формы: %s", config.URL))
			if _, err = page.Goto(config.URL); err != nil {
				log.Printf("Ошибка перехода на форму: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn("Ожидание загрузки формы...")
			if _, err = page.WaitForSelector("div[role='listitem']"); err != nil {
				log.Printf("Форма не загрузилась: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn("Заполнение формы...")
			if err := submitForm(page, config, prefs); err != nil {
				log.Printf("Ошибка заполнения формы: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn("Поиск кнопки отправки...")
			submitBtn, err := page.WaitForSelector(`div[aria-label="Submit"]`, playwright.PageWaitForSelectorOptions{
				Timeout: playwright.Float(5000),
			})
			if err != nil || submitBtn == nil {
				log.Printf("Кнопка отправки не найдена: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn("Отправка формы...")
			if err := submitBtn.Click(); err != nil {
				log.Printf("Ошибка клика по кнопке отправки: %v", err)
				page.Close()
				browser.Close()
				results <- result{num, false}
				return
			}

			progressFn(fmt.Sprintf("=== Отправка %d завершена ===", num+1))
			page.Close()
			browser.Close()
			results <- result{num, true}
		}(i)

		time.Sleep(1000 * time.Millisecond)
	}

	successCount := 0
	failCount := 0
	for i := 0; i < prefs.NumSubmissions; i++ {
		r := <-results
		if r.success {
			successCount++
		} else {
			failCount++
		}
	}

	return successCount, failCount
}

// Run запускает отправку форм (CLI версия)
func Run() {
	rand.Seed(time.Now().UnixNano())

	data, err := ioutil.ReadFile("config.json")
	if err != nil {
		log.Fatalf("Ошибка чтения config.json: %v", err)
	}
	var config ConfigWithMeta
	if err := json.Unmarshal(data, &config); err != nil {
		log.Fatalf("Ошибка парсинга JSON: %v", err)
	}

	if config.URL == "" {
		log.Fatal("URL формы не найден в config.json")
	}

	prefs, err := loadUserPreferences("user-preference.json")
	if err != nil {
		log.Fatalf("Ошибка чтения user-preference.json: %v", err)
	}

	successCount, failCount := RunWithProgress(config, prefs, func(msg string) {
		log.Println(msg)
	})

	log.Printf("\n=== Все отправки завершены ===")
	log.Printf("Успешно: %d, Ошибок: %d", successCount, failCount)
}
