package parser

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/parser-app/pkg/pathutil"
	"github.com/parser-app/pkg/types"
)

// ParseGoogleForm парсит Google Form и возвращает её структуру
func ParseGoogleForm(url string) (*types.Form, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP статус: %s", resp.Status)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка парсинга HTML: %w", err)
	}

	form := &types.Form{
		Title:     extractTitle(doc),
		Questions: []types.Question{},
	}

	// 1. Контейнер вопросов
	listContainer := doc.Find("div[role=list]").First()
	if listContainer.Length() == 0 {
		return nil, fmt.Errorf("не найден div[role=list]")
	}

	// 2. Перебираем непосредственных детей (блоки вопросов)
	listContainer.Children().Each(func(i int, qBlock *goquery.Selection) {
		var que *types.Question
		if qBlock.Find("[role=radio]").Length() > 0 {
			que = parseRadio(qBlock)
		} else if qBlock.Find("[role=checkbox]").Length() > 0 {
			que = parseCheckbox(qBlock)
		}

		if que != nil {
			form.Questions = append(form.Questions, *que)
		}
	})

	return form, nil
}

func extractTitle(doc *goquery.Document) string {
	title := doc.Find(".freebirdFormviewerViewHeaderHeaderTitle").First().Text()
	if title == "" {
		title = doc.Find("title").First().Text()
	}
	return strings.TrimSpace(title)
}

func parseRadio(block *goquery.Selection) (que *types.Question) {
	var hasError bool
	que = &types.Question{
		Type:  "radio",
		Title: block.Find("span").First().Text(),
	}

	block.Find("label").Each(func(i int, label *goquery.Selection) {
		var option [2]string

		if hasError {
			return
		}

		buttonSelector, find := label.Attr("for")
		if find {
			option[0] = buttonSelector
			buttonTitle := label.Find("span").Last()
			option[1] = buttonTitle.Text()
			que.Options = append(que.Options, option)
		} else {
			fmt.Printf("[ERROR PARSING]: cant find tag 'for' of %d label. Parse radio for que: %s\n", i, que.Title)
			fmt.Println("[PARSER]: will try parse 'scale' type ")

			que = parseScale(block)
			hasError = true
		}
	})

	return
}

func parseCheckbox(block *goquery.Selection) (que *types.Question) {
	que = &types.Question{
		Type:  "checkbox",
		Title: block.Find("span").First().Text(),
	}

	block.Find("label").Each(func(i int, label *goquery.Selection) {
		var option [2]string

		buttonSelector, find := label.Attr("for")
		if find {
			option[0] = buttonSelector
		} else {
			fmt.Printf("[ERROR PARSING]: cant find tag 'for' of %d label. Parse select for que: %s\n", i, que.Title)
		}

		buttonTitle := label.Find("span").Last()
		option[1] = buttonTitle.Text()
		que.Options = append(que.Options, option)
	})

	return
}

func parseScale(block *goquery.Selection) (que *types.Question) {
	que = &types.Question{
		Type:  "scale",
		Title: block.Find("span").First().Text(),
	}

	var options []types.MatrixOption
	block.Find("label").Each(func(i int, label *goquery.Selection) {
		var opt types.MatrixOption
		title := label.Find("div").First()
		if title.Length() > 0 {
			opt.Title = title.Text()
		} else {
			opt.Title = label.Text()
		}

		button := label.Find("[role=radio]").First()
		if button.Length() > 0 {
			opt.Selector = pathutil.PathForNode(button.Get(0))
		}

		options = append(options, opt)
	})

	que.MatrixOptions = options
	return
}
