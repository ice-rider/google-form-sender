package gui

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/parser-app/cmd/form-sender"
	"github.com/parser-app/pkg/parser"
	"github.com/parser-app/pkg/types"
)

type AppState int

const (
	StateURLInput AppState = iota
	StateParsing
	StateNumSubmissions
	StateQuestion
	StateFinish
	StateSending
	StateDone
)

var (
	config         types.Form
	formURL        string
	preferences    []types.QuestionPreference
	numSubmissions int
	currentIdx     int = -1
	currentState   AppState = StateURLInput
	mainWindow     fyne.Window
	contentArea    *fyne.Container
	statusLabel    *widget.Label
	sendLog        *widget.Label
)

// Run запускает GUI с полным циклом: настройка → отправка
func Run() {
	myApp := app.New()
	mainWindow = myApp.NewWindow("Parser App - Отправка Google Forms")
	mainWindow.Resize(fyne.NewSize(1000, 700))

	contentArea = container.NewVBox()
	updateUI()

	mainWindow.SetContent(contentArea)
	mainWindow.ShowAndRun()
}

func updateUI() {
	contentArea.Objects = nil

	switch currentState {
	case StateURLInput:
		showURLInput()
	case StateParsing:
		showParsingLoader()
	case StateNumSubmissions:
		showSubmissionsInput()
	case StateQuestion:
		showQuestion(currentIdx)
	case StateFinish:
		showFinishScreen()
	case StateSending:
		showSendingScreen()
	case StateDone:
		showDoneScreen()
	}

	contentArea.Refresh()
}

func showURLInput() {
	title := widget.NewLabelWithStyle("🔬 Parser App", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	contentArea.Add(title)

	contentArea.Add(widget.NewLabel(""))
	contentArea.Add(widget.NewLabelWithStyle("Настройка и отправка Google Forms", fyne.TextAlignCenter, fyne.TextStyle{}))
	contentArea.Add(widget.NewLabel(""))

	contentArea.Add(widget.NewLabel("Введите URL Google Forms:"))

	urlEntry := widget.NewEntry()
	urlEntry.SetPlaceHolder("https://docs.google.com/forms/d/e/.../viewform")
	urlEntry.Validator = func(s string) error {
		if s == "" {
			return nil
		}
		_, err := url.ParseRequestURI(s)
		if err != nil {
			return fmt.Errorf("некорректный URL")
		}
		return nil
	}
	contentArea.Add(urlEntry)

	btn := widget.NewButton("Далее →", func() {
		val := strings.TrimSpace(urlEntry.Text)
		if val == "" {
			return
		}
		if _, err := url.ParseRequestURI(val); err != nil {
			return
		}
		formURL = val
		currentState = StateParsing
		updateUI()
	})
	btn.Importance = widget.HighImportance
	contentArea.Add(btn)

	contentArea.Add(widget.NewLabel(""))
	contentArea.Add(widget.NewLabel("💡 URL должен вести на публичную Google Form"))
}

func showParsingLoader() {
	contentArea.Add(widget.NewLabelWithStyle("⏳ Парсинг формы...", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}))

	progress := widget.NewProgressBarInfinite()
	contentArea.Add(progress)

	statusLabel = widget.NewLabel("Загрузка и анализ структуры формы...")
	statusLabel.Alignment = fyne.TextAlignCenter
	contentArea.Add(statusLabel)

	go func() {
		form, err := parser.ParseGoogleForm(formURL)
		if err != nil {
			fmt.Printf("Ошибка парсинга: %v\n", err)
			fyne.CurrentApp().SendNotification(&fyne.Notification{
				Title:   "Ошибка",
				Content: "Не удалось спарсить форму: " + err.Error(),
			})
			currentState = StateURLInput
			updateUI()
			return
		}

		config = *form
		preferences = make([]types.QuestionPreference, len(config.Questions))
		currentState = StateNumSubmissions

		fyne.CurrentApp().SendNotification(&fyne.Notification{
			Title:   "Готово",
			Content: fmt.Sprintf("Найдено вопросов: %d", len(config.Questions)),
		})
		updateUI()
	}()

	time.Sleep(100 * time.Millisecond)
}

func showSubmissionsInput() {
	title := widget.NewLabelWithStyle("✅ Форма загружена!", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	contentArea.Add(title)

	infoLabel := widget.NewLabel(fmt.Sprintf("Название: %s", config.Title))
	infoLabel.Alignment = fyne.TextAlignCenter
	contentArea.Add(infoLabel)

	infoLabel2 := widget.NewLabel(fmt.Sprintf("Найдено вопросов: %d", len(config.Questions)))
	infoLabel2.Alignment = fyne.TextAlignCenter
	contentArea.Add(infoLabel2)

	contentArea.Add(widget.NewLabel(""))
	contentArea.Add(widget.NewLabel("Введите количество отправок (целое число > 0):"))

	entry := widget.NewEntry()
	entry.SetPlaceHolder("например, 10")
	contentArea.Add(entry)

	btn := widget.NewButton("Далее →", func() {
		val := entry.Text
		if val == "" {
			return
		}
		num, err := strconv.Atoi(val)
		if err != nil || num <= 0 {
			entry.SetText("")
			return
		}
		numSubmissions = num
		currentIdx = 0
		currentState = StateQuestion
		updateUI()
	})
	btn.Importance = widget.HighImportance
	contentArea.Add(btn)

	backBtn := widget.NewButton("← Назад", func() {
		currentState = StateURLInput
		updateUI()
	})
	contentArea.Add(backBtn)
}

func showQuestion(idx int) {
	q := config.Questions[idx]

	header := widget.NewLabelWithStyle(
		fmt.Sprintf("Вопрос %d из %d", idx+1, len(config.Questions)),
		fyne.TextAlignCenter,
		fyne.TextStyle{Bold: true},
	)
	contentArea.Add(header)

	questionLabel := widget.NewLabelWithStyle(q.Title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	questionLabel.Wrapping = fyne.TextWrapWord
	contentArea.Add(questionLabel)
	contentArea.Add(widget.NewLabel(fmt.Sprintf("Тип: %s", q.Type)))

	var optionTitles []string
	switch q.Type {
	case "radio", "checkbox":
		for _, opt := range q.Options {
			optionTitles = append(optionTitles, opt[1])
		}
	case "scale":
		for _, mo := range q.MatrixOptions {
			optionTitles = append(optionTitles, mo.Title)
		}
	}

	sliders := make([]*widget.Slider, len(optionTitles))
	entries := make([]*widget.Entry, len(optionTitles))
	sumLabel := widget.NewLabel("")

	updateConstraints := func(changedIdx int) {
		if q.Type != "radio" && q.Type != "scale" {
			return
		}
		values := make([]float64, len(sliders))
		for i, s := range sliders {
			values[i] = s.Value
		}

		for i := 0; i < len(sliders); i++ {
			sumOthers := 0.0
			for j, v := range values {
				if j != i {
					sumOthers += v
				}
			}
			maxVal := 100 - sumOthers
			if maxVal < 0 {
				maxVal = 0
			}
			if values[i] > maxVal {
				values[i] = maxVal
				sliders[i].SetValue(maxVal)
				entries[i].SetText(fmt.Sprintf("%d", int(maxVal)))
			}
		}

		total := 0.0
		for _, v := range values {
			total += v
		}
		if total == 100 {
			sumLabel.SetText(fmt.Sprintf("✅ Сумма: %d%%", int(total)))
		} else {
			sumLabel.SetText(fmt.Sprintf("❌ Сумма: %d%% (должна быть 100%%)", int(total)))
		}

		for i, v := range values {
			sumOthers := 0.0
			for j, vj := range values {
				if j != i {
					sumOthers += vj
				}
			}
			maxVal := 100 - sumOthers
			if maxVal < 0 {
				maxVal = 0
			}
			if v == maxVal && maxVal > 0 {
				entries[i].TextStyle = fyne.TextStyle{Bold: true}
				entries[i].Refresh()
			} else {
				entries[i].TextStyle = fyne.TextStyle{}
				entries[i].Refresh()
			}
		}
	}

	updateSumOnly := func() {
		if q.Type != "radio" && q.Type != "scale" {
			return
		}
		total := 0.0
		for _, s := range sliders {
			total += s.Value
		}
		if total == 100 {
			sumLabel.SetText(fmt.Sprintf("✅ Сумма: %d%%", int(total)))
		} else {
			sumLabel.SetText(fmt.Sprintf("❌ Сумма: %d%% (должна быть 100%%)", int(total)))
		}
	}

	for i, title := range optionTitles {
		leftLabel := widget.NewLabel(fmt.Sprintf("%d. %s", i+1, title))

		entry := widget.NewEntry()
		entry.SetText("0")
		entry.SetPlaceHolder("0")

		slider := widget.NewSlider(0, 100)
		slider.Step = 1
		slider.Value = 0

		func(idx int) {
			slider.OnChanged = func(f float64) {
				sumOthers := 0.0
				for j, s := range sliders {
					if j != idx {
						sumOthers += s.Value
					}
				}
				maxVal := 100 - sumOthers
				if maxVal < 0 {
					maxVal = 0
				}
				if f > maxVal {
					slider.SetValue(maxVal)
					entry.SetText(fmt.Sprintf("%d", int(maxVal)))
					updateConstraints(idx)
				} else {
					entry.SetText(fmt.Sprintf("%d", int(f)))
					updateSumOnly()
				}
				updateConstraints(idx)
			}
		}(i)

		func(idx int) {
			entry.OnSubmitted = func(s string) {
				val, err := strconv.Atoi(s)
				if err != nil {
					entry.SetText(fmt.Sprintf("%d", int(sliders[idx].Value)))
					return
				}
				if val < 0 {
					val = 0
				}
				sumOthers := 0.0
				for j, s := range sliders {
					if j != idx {
						sumOthers += s.Value
					}
				}
				maxVal := 100 - sumOthers
				if maxVal < 0 {
					maxVal = 0
				}
				if val > int(maxVal) {
					val = int(maxVal)
				}
				sliders[idx].SetValue(float64(val))
				entry.SetText(fmt.Sprintf("%d", val))
				updateConstraints(idx)
			}
		}(i)

		sliders[i] = slider
		entries[i] = entry

		row := container.NewBorder(
			nil, nil,
			leftLabel,
			entry,
			slider,
		)
		contentArea.Add(container.NewPadded(row))
	}

	contentArea.Add(sumLabel)

	backBtn := widget.NewButton("← Назад", func() {
		if currentIdx > 0 {
			currentIdx--
			updateUI()
		}
	})
	if idx == 0 {
		backBtn.Disable()
	}

	nextBtn := widget.NewButton("Далее →", func() {
		if q.Type == "radio" || q.Type == "scale" {
			sum := 0.0
			for _, s := range sliders {
				sum += s.Value
			}
			if sum != 100 {
				fyne.CurrentApp().SendNotification(&fyne.Notification{
					Title:   "Ошибка",
					Content: "Сумма вероятностей должна быть 100%",
				})
				return
			}
		}
		probs := make([]float64, len(sliders))
		for i, s := range sliders {
			probs[i] = s.Value / 100.0
		}
		prefType := "independent"
		if q.Type == "radio" || q.Type == "scale" {
			prefType = "distribution"
		}
		preferences[idx] = types.QuestionPreference{
			Type:         prefType,
			Probabilities: probs,
		}
		currentIdx++
		if currentIdx >= len(config.Questions) {
			currentState = StateFinish
		}
		updateUI()
	})
	nextBtn.Importance = widget.HighImportance

	navRow := container.NewHBox(backBtn, nextBtn)
	contentArea.Add(navRow)

	if q.Type == "radio" || q.Type == "scale" {
		updateConstraints(-1)
	}
}

func showFinishScreen() {
	title := widget.NewLabelWithStyle("✅ Настройка завершена!", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	contentArea.Add(title)

	contentArea.Add(widget.NewLabel(fmt.Sprintf("Всего вопросов: %d", len(config.Questions))))
	contentArea.Add(widget.NewLabel(fmt.Sprintf("URL формы: %s", formURL)))
	contentArea.Add(widget.NewLabel(fmt.Sprintf("Количество отправок: %d", numSubmissions)))

	contentArea.Add(widget.NewLabel(""))
	contentArea.Add(widget.NewLabel("Сохранить конфигурацию и запустить отправку?"))

	saveBtn := widget.NewButton("🚀 Запустить отправку", func() {
		if err := savePreferences(); err != nil {
			fyne.CurrentApp().SendNotification(&fyne.Notification{
				Title:   "Ошибка",
				Content: "Не удалось сохранить: " + err.Error(),
			})
			return
		}
		currentState = StateSending
		updateUI()
	})
	saveBtn.Importance = widget.HighImportance
	contentArea.Add(saveBtn)

	backBtn := widget.NewButton("← Назад", func() {
		currentIdx = len(config.Questions) - 1
		if currentIdx < 0 {
			currentState = StateNumSubmissions
		} else {
			currentState = StateQuestion
		}
		updateUI()
	})
	contentArea.Add(backBtn)

	exportBtn := widget.NewButton("💾 Только сохранить", func() {
		if err := savePreferences(); err != nil {
			fyne.CurrentApp().SendNotification(&fyne.Notification{
				Title:   "Ошибка",
				Content: "Не удалось сохранить: " + err.Error(),
			})
			return
		}
		fyne.CurrentApp().SendNotification(&fyne.Notification{
			Title:   "Успех",
			Content: "Конфигурация сохранена",
		})
	})
	contentArea.Add(exportBtn)
}

func savePreferences() error {
	configWithMeta := map[string]interface{}{
		"url":       formURL,
		"title":     config.Title,
		"questions": config.Questions,
	}
	configData, err := json.MarshalIndent(configWithMeta, "", "  ")
	if err != nil {
		return err
	}
	if err := ioutil.WriteFile("config.json", configData, 0644); err != nil {
		return err
	}

	prefs := types.UserPreferences{
		NumSubmissions: numSubmissions,
		Preferences:    preferences,
	}
	prefsData, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	if err := ioutil.WriteFile("user-preference.json", prefsData, 0644); err != nil {
		return err
	}

	return nil
}

func showSendingScreen() {
	title := widget.NewLabelWithStyle("🚀 Отправка форм...", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	contentArea.Add(title)

	progress := widget.NewProgressBarInfinite()
	contentArea.Add(progress)

	sendLog = widget.NewLabel("Инициализация браузеров...")
	sendLog.Wrapping = fyne.TextWrapWord
	contentArea.Add(sendLog)

	go runFormSender()

	time.Sleep(100 * time.Millisecond)
}

func runFormSender() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("Panic: %v", r)
			fyne.CurrentApp().SendNotification(&fyne.Notification{
				Title:   "Ошибка",
				Content: fmt.Sprintf("Критическая ошибка: %v", r),
			})
			currentState = StateDone
			updateUI()
		}
	}()

	configWithMeta := formsender.ConfigWithMeta{
		URL:       formURL,
		Title:     config.Title,
		Questions: config.Questions,
	}

	prefs := &types.UserPreferences{
		NumSubmissions: numSubmissions,
		Preferences:    preferences,
	}

	successCount, failCount := formsender.RunWithProgress(configWithMeta, prefs, func(msg string) {
		if sendLog != nil {
			sendLog.SetText(msg)
		}
	})

	fmt.Printf("Отправка завершена: успешно=%d, ошибок=%d\n", successCount, failCount)

	if failCount == 0 {
		fyne.CurrentApp().SendNotification(&fyne.Notification{
			Title:   "Успех",
			Content: fmt.Sprintf("Все %d форм отправлены!", successCount),
		})
	} else {
		fyne.CurrentApp().SendNotification(&fyne.Notification{
			Title:   "Завершено",
			Content: fmt.Sprintf("Отправлено: %d, Ошибок: %d", successCount, failCount),
		})
	}

	currentState = StateDone
	updateUI()
}

func showDoneScreen() {
	title := widget.NewLabelWithStyle("✅ Готово!", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	contentArea.Add(title)

	contentArea.Add(widget.NewLabel(""))
	contentArea.Add(widget.NewLabel("Отправка форм завершена"))

	restartBtn := widget.NewButton("🔄 Запустить ещё раз", func() {
		currentState = StateURLInput
		formURL = ""
		currentIdx = -1
		updateUI()
	})
	restartBtn.Importance = widget.HighImportance
	contentArea.Add(restartBtn)

	exitBtn := widget.NewButton("❌ Выход", func() {
		mainWindow.Close()
	})
	contentArea.Add(exitBtn)
}
